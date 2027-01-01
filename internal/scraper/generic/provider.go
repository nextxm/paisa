// Package generic implements configurable URL-based PriceProviders for
// JSON endpoints ("json-url") and HTML tables ("html-table").
package generic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/scraper/httpclient"
	"github.com/shopspring/decimal"
	"golang.org/x/net/html"
	"gorm.io/gorm"
)

var (
	_ price.PriceProvider = (*JSONURLPriceProvider)(nil)
	_ price.PriceProvider = (*HTMLTablePriceProvider)(nil)
)

const maxResponseBytes = 10 << 20 // 10 MiB

type jsonSpec struct {
	URL        string `json:"url"`
	ValuePath  string `json:"value_path"`
	DatePath   string `json:"date_path"`
	DateFormat string `json:"date_format"`
	Quote      string `json:"quote"`
}

type htmlSpec struct {
	URL        string `json:"url"`
	Table      int    `json:"table"`
	DateCol    int    `json:"date_col"`
	ValueCol   int    `json:"value_col"`
	DateFormat string `json:"date_format"`
	Quote      string `json:"quote"`
}

// JSONURLPriceProvider fetches quotes from any HTTP/HTTPS JSON endpoint using dot/bracket paths.
type JSONURLPriceProvider struct{}

func (p *JSONURLPriceProvider) Code() string  { return "json-url" }
func (p *JSONURLPriceProvider) Label() string { return "Generic JSON URL" }
func (p *JSONURLPriceProvider) Description() string {
	return "Fetches commodity prices from a JSON URL using dot/bracket paths. " +
		"Code format: <url>|<value_path>[|<date_path>][|<quote_currency>] or a JSON object " +
		`{"url":"...","value_path":"data.nav","date_path":"data.date","date_format":"2006-01-02","quote":"INR"}.`
}
func (p *JSONURLPriceProvider) AutoCompleteFields() []price.AutoCompleteField {
	return []price.AutoCompleteField{
		{
			Label:     "Endpoint & Path Spec",
			ID:        "spec",
			Help:      "Example: https://example.com/quote.json|data.price|data.date|INR",
			InputType: "text",
		},
	}
}
func (p *JSONURLPriceProvider) AutoComplete(_ *gorm.DB, _ string, _ map[string]string) []price.AutoCompleteItem {
	return []price.AutoCompleteItem{}
}
func (p *JSONURLPriceProvider) ClearCache(_ *gorm.DB) {}

func (p *JSONURLPriceProvider) GetPrices(code string, commodityName string, since time.Time) ([]*price.Price, error) {
	spec, err := parseJSONSpec(code)
	if err != nil {
		return nil, err
	}
	body, err := fetchURL(spec.URL)
	if err != nil {
		return nil, err
	}
	prices, err := parseJSONPrices(body, commodityName, spec, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return price.FilterSince(prices, since), nil
}

// HTMLTablePriceProvider scrapes quotes from an HTML <table> at a given HTTP/HTTPS URL.
type HTMLTablePriceProvider struct{}

func (p *HTMLTablePriceProvider) Code() string  { return "html-table" }
func (p *HTMLTablePriceProvider) Label() string { return "Generic HTML Table" }
func (p *HTMLTablePriceProvider) Description() string {
	return "Scrapes commodity prices from an HTML table. " +
		"Code format: <url>|<value_col>[|<date_col>][|<table_index>][|<quote_currency>] or a JSON object " +
		`{"url":"...","table":0,"date_col":0,"value_col":1,"date_format":"2006-01-02","quote":"INR"}.`
}
func (p *HTMLTablePriceProvider) AutoCompleteFields() []price.AutoCompleteField {
	return []price.AutoCompleteField{
		{
			Label:     "URL & Column Spec",
			ID:        "spec",
			Help:      "Example: https://example.com/nav.html|1|0|0|INR",
			InputType: "text",
		},
	}
}
func (p *HTMLTablePriceProvider) AutoComplete(_ *gorm.DB, _ string, _ map[string]string) []price.AutoCompleteItem {
	return []price.AutoCompleteItem{}
}
func (p *HTMLTablePriceProvider) ClearCache(_ *gorm.DB) {}

func (p *HTMLTablePriceProvider) GetPrices(code string, commodityName string, since time.Time) ([]*price.Price, error) {
	spec, err := parseHTMLSpec(code)
	if err != nil {
		return nil, err
	}
	body, err := fetchURL(spec.URL)
	if err != nil {
		return nil, err
	}
	prices, err := parseHTMLTablePrices(body, commodityName, spec, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return price.FilterSince(prices, since), nil
}

func parseJSONSpec(raw string) (jsonSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var spec jsonSpec
		if err := json.Unmarshal([]byte(trimmed), &spec); err != nil {
			return spec, fmt.Errorf("json-url: invalid JSON spec: %w", err)
		}
		if err := validateHTTPURL(spec.URL); err != nil {
			return spec, err
		}
		if strings.TrimSpace(spec.ValuePath) == "" {
			return spec, fmt.Errorf("json-url: value_path is required")
		}
		return spec, nil
	}

	parts := strings.Split(trimmed, "|")
	if len(parts) < 2 {
		return jsonSpec{}, fmt.Errorf("json-url: expected <url>|<value_path>[|<date_path>][|<quote>]")
	}
	spec := jsonSpec{
		URL:       strings.TrimSpace(parts[0]),
		ValuePath: strings.TrimSpace(parts[1]),
	}
	if len(parts) >= 3 {
		spec.DatePath = strings.TrimSpace(parts[2])
	}
	if len(parts) >= 4 {
		spec.Quote = strings.TrimSpace(parts[3])
	}
	if err := validateHTTPURL(spec.URL); err != nil {
		return spec, err
	}
	if spec.ValuePath == "" {
		return spec, fmt.Errorf("json-url: value_path is required")
	}
	return spec, nil
}

func parseHTMLSpec(raw string) (htmlSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var spec htmlSpec
		if err := json.Unmarshal([]byte(trimmed), &spec); err != nil {
			return spec, fmt.Errorf("html-table: invalid JSON spec: %w", err)
		}
		if err := validateHTTPURL(spec.URL); err != nil {
			return spec, err
		}
		return spec, nil
	}

	parts := strings.Split(trimmed, "|")
	if len(parts) < 2 {
		return htmlSpec{}, fmt.Errorf("html-table: expected <url>|<value_col>[|<date_col>][|<table_index>][|<quote>]")
	}
	valCol, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || valCol < 0 {
		return htmlSpec{}, fmt.Errorf("html-table: invalid value_col %q", parts[1])
	}
	spec := htmlSpec{
		URL:      strings.TrimSpace(parts[0]),
		ValueCol: valCol,
		DateCol:  -1,
	}
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		dc, err := strconv.Atoi(strings.TrimSpace(parts[2]))
		if err != nil {
			return spec, fmt.Errorf("html-table: invalid date_col %q", parts[2])
		}
		spec.DateCol = dc
	}
	if len(parts) >= 4 && strings.TrimSpace(parts[3]) != "" {
		ti, err := strconv.Atoi(strings.TrimSpace(parts[3]))
		if err != nil || ti < 0 {
			return spec, fmt.Errorf("html-table: invalid table index %q", parts[3])
		}
		spec.Table = ti
	}
	if len(parts) >= 5 {
		spec.Quote = strings.TrimSpace(parts[4])
	}
	if err := validateHTTPURL(spec.URL); err != nil {
		return spec, err
	}
	return spec, nil
}

func isDisallowedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

func validateHTTPURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid quote URL %q: must be http or https", rawURL)
	}
	hostname := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if hostname == "" ||
		hostname == "localhost" ||
		strings.HasSuffix(hostname, ".localhost") ||
		strings.HasSuffix(hostname, ".local") ||
		strings.HasSuffix(hostname, ".internal") {
		return fmt.Errorf("disallowed quote URL host %q", u.Hostname())
	}
	if ip := net.ParseIP(hostname); ip != nil && isDisallowedIP(ip) {
		return fmt.Errorf("disallowed private or loopback IP %q", hostname)
	}
	return nil
}

func fetchURL(rawURL string) ([]byte, error) {
	if err := validateHTTPURL(rawURL); err != nil {
		return nil, err
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(u.Hostname()) == nil {
		ips, err := net.LookupIP(u.Hostname())
		if err != nil {
			return nil, fmt.Errorf("failed to resolve host %q: %w", u.Hostname(), err)
		}
		for _, ip := range ips {
			if isDisallowedIP(ip) {
				return nil, fmt.Errorf("disallowed private or loopback IP resolved for %q", u.Hostname())
			}
		}
	}

	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Paisa/1.0")
	resp, err := httpclient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
}

func parseJSONPrices(body []byte, commodityName string, spec jsonSpec, fallbackDate time.Time) ([]*price.Price, error) {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("json-url: invalid JSON response: %w", err)
	}

	values := evalJSONPath(root, spec.ValuePath)
	if len(values) == 0 {
		return nil, fmt.Errorf("json-url: no values matched path %q", spec.ValuePath)
	}

	var dates []any
	if spec.DatePath != "" {
		dates = evalJSONPath(root, spec.DatePath)
	}

	quote := spec.Quote
	if quote == "" {
		quote = config.DefaultCurrency()
	}

	out := make([]*price.Price, 0, len(values))
	for i, rawVal := range values {
		val, ok := parseDecimalValue(rawVal)
		if !ok || val.LessThanOrEqual(decimal.Zero) {
			continue
		}
		dt := fallbackDate
		if len(dates) > 0 {
			dIdx := i
			if dIdx >= len(dates) {
				dIdx = len(dates) - 1
			}
			if parsed, ok := parseDateValue(dates[dIdx], spec.DateFormat); ok {
				dt = parsed
			}
		}
		out = append(out, &price.Price{
			Date:           dt,
			Value:          val,
			CommodityName:  commodityName,
			QuoteCommodity: quote,
			Source:         "json-url",
		})
	}
	return out, nil
}

// evalJSONPath evaluates dot/bracket paths with optional [*] wildcard (e.g. "chart.result[0].meta.price" or "items[*].nav").
func evalJSONPath(node any, path string) []any {
	clean := strings.TrimSpace(path)
	clean = strings.TrimPrefix(clean, "$.")
	clean = strings.TrimPrefix(clean, "$")
	if clean == "" {
		return []any{node}
	}

	// Normalize bracket notation: a[0].b -> a.0.b, a[*].b -> a.*.b
	clean = strings.ReplaceAll(clean, "[", ".")
	clean = strings.ReplaceAll(clean, "]", "")
	tokens := strings.Split(clean, ".")

	current := []any{node}
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		next := make([]any, 0, len(current))
		for _, item := range current {
			switch v := item.(type) {
			case map[string]any:
				if child, ok := v[tok]; ok {
					next = append(next, child)
				}
			case []any:
				if tok == "*" {
					next = append(next, v...)
				} else if idx, err := strconv.Atoi(tok); err == nil && idx >= 0 && idx < len(v) {
					next = append(next, v[idx])
				}
			}
		}
		current = next
		if len(current) == 0 {
			break
		}
	}
	return current
}

func parseHTMLTablePrices(body []byte, commodityName string, spec htmlSpec, fallbackDate time.Time) ([]*price.Price, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("html-table: failed to parse HTML: %w", err)
	}

	tables := extractHTMLTables(doc)
	if spec.Table < 0 || spec.Table >= len(tables) {
		return nil, fmt.Errorf("html-table: table index %d out of range (found %d)", spec.Table, len(tables))
	}

	quote := spec.Quote
	if quote == "" {
		quote = config.DefaultCurrency()
	}

	rows := tables[spec.Table]
	out := make([]*price.Price, 0, len(rows))
	for _, row := range rows {
		if spec.ValueCol >= len(row) {
			continue
		}
		val, ok := parseDecimalValue(row[spec.ValueCol])
		if !ok || val.LessThanOrEqual(decimal.Zero) {
			continue
		}
		dt := fallbackDate
		if spec.DateCol >= 0 && spec.DateCol < len(row) {
			parsed, ok := parseDateValue(row[spec.DateCol], spec.DateFormat)
			if !ok {
				continue
			}
			dt = parsed
		}
		out = append(out, &price.Price{
			Date:           dt,
			Value:          val,
			CommodityName:  commodityName,
			QuoteCommodity: quote,
			Source:         "html-table",
		})
	}
	return out, nil
}

func extractHTMLTables(root *html.Node) [][][]string {
	var tables [][][]string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "table" {
			var rows [][]string
			var walkRows func(*html.Node)
			walkRows = func(rn *html.Node) {
				if rn.Type == html.ElementNode && rn.Data == "tr" {
					var cells []string
					for c := rn.FirstChild; c != nil; c = c.NextSibling {
						if c.Type == html.ElementNode && (c.Data == "td" || c.Data == "th") {
							cells = append(cells, strings.TrimSpace(extractNodeText(c)))
						}
					}
					if len(cells) > 0 {
						rows = append(rows, cells)
					}
					return
				}
				for c := rn.FirstChild; c != nil; c = c.NextSibling {
					walkRows(c)
				}
			}
			walkRows(n)
			tables = append(tables, rows)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return tables
}

func extractNodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(extractNodeText(c))
	}
	return b.String()
}

func parseDecimalValue(v any) (decimal.Decimal, bool) {
	switch x := v.(type) {
	case float64:
		return decimal.NewFromFloat(x), true
	case int:
		return decimal.NewFromInt(int64(x)), true
	case string:
		cleaned := strings.TrimSpace(x)
		cleaned = strings.NewReplacer(",", "", "₹", "", "$", "", "€", "", "£", "", " ", "").Replace(cleaned)
		if cleaned == "" {
			return decimal.Zero, false
		}
		d, err := decimal.NewFromString(cleaned)
		return d, err == nil
	default:
		return decimal.Zero, false
	}
}

func parseDateValue(v any, layout string) (time.Time, bool) {
	switch x := v.(type) {
	case float64:
		if x > 1e9 {
			return time.Unix(int64(x), 0).UTC(), true
		}
		return time.Time{}, false
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return time.Time{}, false
		}
		layouts := []string{time.RFC3339, "2006-01-02", "02-01-2006", "02/01/2006", "2006/01/02", "02-Jan-2006", "Jan 2, 2006"}
		if layout != "" {
			layouts = append([]string{layout}, layouts...)
		}
		for _, l := range layouts {
			if t, err := time.Parse(l, s); err == nil {
				return t.UTC(), true
			}
		}
		return time.Time{}, false
	default:
		return time.Time{}, false
	}
}
