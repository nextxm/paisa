package server

import (
	"archive/zip"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"github.com/ananthakumaran/paisa/internal/model"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/scraper"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// priceQueryLayout is the date format accepted by the price filter query parameters.
const priceQueryLayout = "2006-01-02"

const (
	priceHistoryLatest = "latest"
	priceHistoryAll    = "all"
)

// PriceQuery holds the optional query parameters supported by GET /api/price.
// All fields are optional; omitting all of them activates backward-compatible mode.
type PriceQuery struct {
	Base           string `form:"base"`
	Quote          string `form:"quote"`
	From           string `form:"from"`
	To             string `form:"to"`
	Source         string `form:"source"`
	ReportCurrency string `form:"report_currency"`
	History        string `form:"history"`
}

func (q PriceQuery) historyMode() string {
	if q.History == "" {
		return priceHistoryLatest
	}
	return q.History
}

// hasFilters returns true when at least one filter (other than history mode)
// has been set: Base, Quote, From, To, Source, or ReportCurrency.  When no
// filters are active the handler also fills in all non-default commodities
// from postings so that the caller sees empty slices for commodities that
// have no price data.
func (q PriceQuery) hasFilters() bool {
	return q.Base != "" || q.Quote != "" || q.From != "" || q.To != "" || q.Source != "" || q.ReportCurrency != ""
}

// GetPricesHandler is the unified handler for GET /api/price.
//
// Returns grouped prices keyed by base commodity for both default and filtered
// requests. By default, only the latest matching row per commodity is loaded;
// pass history=all to load full history for each matching commodity.
//
// Error responses use the standard error envelope (see apierror.go).
func GetPricesHandler(db *gorm.DB, c *gin.Context) {
	var q PriceQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
		return
	}
	if q.historyMode() != priceHistoryLatest && q.historyMode() != priceHistoryAll {
		RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
			"invalid 'history' value: expected latest or all")
		return
	}

	// Build the model-layer filter, parsing date strings.
	filter := price.PriceFilter{
		Base:       q.Base,
		Quote:      q.Quote,
		Source:     q.Source,
		LatestOnly: q.historyMode() != priceHistoryAll,
	}

	if q.From != "" {
		t, err := time.Parse(priceQueryLayout, q.From)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
				"invalid 'from' date: expected YYYY-MM-DD format")
			return
		}
		filter.From = t
	}
	if q.To != "" {
		t, err := time.Parse(priceQueryLayout, q.To)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
				"invalid 'to' date: expected YYYY-MM-DD format")
			return
		}
		filter.To = t
	}
	if !filter.From.IsZero() && !filter.To.IsZero() && filter.From.After(filter.To) {
		RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
			"'from' date must not be after 'to' date")
		return
	}

	prices, err := price.FindFiltered(db, filter)
	if err != nil {
		log.WithError(err).Error("GetPricesHandler: FindFiltered failed")
		RespondError(c, http.StatusInternalServerError, ErrCodeInternalError,
			"failed to query prices")
		return
	}

	// Apply report-currency conversion when requested and the feature flag is on.
	if q.ReportCurrency != "" && config.IsMultiCurrencyPricesEnabled() {
		prices = convertToReportCurrency(db, prices, q.ReportCurrency)
	}

	grouped := groupPricesByCommodity(prices)

	// When no filters are active, match the legacy GetPrices behaviour:
	// - include all non-default commodities from postings as empty slices
	//   so the UI shows them even when no price data exists; and
	// - remove the default currency itself, since hledger records reverse
	//   price entries (e.g. INR→NIFTY) that we don't want to surface here.
	if !q.hasFilters() {
		dc := config.DefaultCurrency()
		delete(grouped, dc)
		rows, err := dbutil.Queries(db).ListDistinctPostingCommodities(context.Background())
		if err != nil {
			log.WithError(err).Warn("GetPricesHandler: failed to load commodities from postings; some commodities without prices may be missing from the response")
		} else {
			for _, r := range rows {
				if r.Valid && r.String != "" && r.String != dc {
					if _, ok := grouped[r.String]; !ok {
						grouped[r.String] = []price.Price{}
					}
				}
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"prices":       grouped,
		"history_mode": q.historyMode(),
	})
}

// convertToReportCurrency converts each price's value to the given report
// currency using GetRate.  When the price is already in the report currency no
// conversion is applied.  When a conversion rate cannot be resolved, the
// original price is kept unchanged so the caller always receives a complete
// (if unconverted) result set rather than a partial error.
func convertToReportCurrency(db *gorm.DB, prices []price.Price, reportCurrency string) []price.Price {
	result := make([]price.Price, 0, len(prices))
	for _, p := range prices {
		if p.QuoteCommodity == reportCurrency {
			result = append(result, p)
			continue
		}
		rate, ok := service.GetRate(db, p.QuoteCommodity, reportCurrency, p.Date)
		if !ok {
			// Cannot convert; include the price unchanged and log for observability.
			log.WithFields(log.Fields{
				"from": p.QuoteCommodity,
				"to":   reportCurrency,
				"date": p.Date.Format("2006-01-02"),
			}).Debug("convertToReportCurrency: no rate found, keeping original price")
			result = append(result, p)
			continue
		}
		converted := p
		converted.Value = p.Value.Mul(rate)
		converted.QuoteCommodity = reportCurrency
		result = append(result, converted)
	}
	return result
}

func groupPricesByCommodity(prices []price.Price) map[string][]price.Price {
	grouped := make(map[string][]price.Price)
	for _, p := range prices {
		grouped[p.CommodityName] = append(grouped[p.CommodityName], p)
	}
	for commodity := range grouped {
		sort.Slice(grouped[commodity], func(i, j int) bool {
			left := grouped[commodity][i]
			right := grouped[commodity][j]
			if !left.Date.Equal(right.Date) {
				return left.Date.After(right.Date)
			}
			if left.QuoteCommodity != right.QuoteCommodity {
				return left.QuoteCommodity < right.QuoteCommodity
			}
			if left.Source != right.Source {
				return left.Source < right.Source
			}
			return left.ID > right.ID
		})
	}
	return grouped
}

// GetPriceCurrencies returns the distinct quote commodities (currencies) present
// in the prices table.  This is used by the UI to populate report-currency
// selectors on valuation pages.
func GetPriceCurrencies(db *gorm.DB, c *gin.Context) {
	rows, err := dbutil.Queries(db).ListDistinctPriceQuotes(context.Background())
	if err != nil {
		log.WithError(err).Error("GetPriceCurrencies: query failed")
		RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to query currencies")
		return
	}

	filtered := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Valid && r.String != "" {
			filtered = append(filtered, r.String)
		}
	}
	sort.Strings(filtered)

	c.JSON(http.StatusOK, gin.H{"currencies": filtered})
}

// GetPriceFilters returns the distinct base commodities, quote currencies, and
// sources present in the prices table for populating the price page filters.
func GetPriceFilters(db *gorm.DB, c *gin.Context) {
	ctx := context.Background()
	q := dbutil.Queries(db)
	baseRows, err := q.ListDistinctPriceCommodities(ctx)
	if err != nil {
		log.WithError(err).Error("GetPriceFilters: base query failed")
		RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to query price filters")
		return
	}

	quoteRows, err := q.ListDistinctPriceQuotes(ctx)
	if err != nil {
		log.WithError(err).Error("GetPriceFilters: quote query failed")
		RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to query price filters")
		return
	}

	sourceRows, err := q.ListDistinctPriceSources(ctx)
	if err != nil {
		log.WithError(err).Error("GetPriceFilters: source query failed")
		RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to query price filters")
		return
	}

	toStrings := func(rows []sql.NullString) []string {
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.Valid && r.String != "" {
				out = append(out, r.String)
			}
		}
		sort.Strings(out)
		return out
	}

	c.JSON(http.StatusOK, gin.H{
		"bases":   toStrings(baseRows),
		"quotes":  toStrings(quoteRows),
		"sources": toStrings(sourceRows),
	})
}

func nonEmptySortedStrings(values []string) []string {
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			filtered = append(filtered, value)
		}
	}
	sort.Strings(filtered)
	return filtered
}

type AutoCompleteRequest struct {
	Provider string            `json:"provider"`
	Field    string            `json:"field"`
	Filters  map[string]string `json:"filters"`
}

func GetPriceProviders(db *gorm.DB) gin.H {
	providers := scraper.GetAllProviders()
	return gin.H{
		"providers": lo.Map(providers, func(provider price.PriceProvider, _ int) gin.H {
			return gin.H{
				"code":        provider.Code(),
				"label":       provider.Label(),
				"description": provider.Description(),
				"fields":      provider.AutoCompleteFields(),
			}
		}),
	}

}

func ClearPriceCache(db *gorm.DB) gin.H {
	err := price.DeleteAll(db)
	if err != nil {
		return gin.H{"success": false, "message": err.Error()}
	}

	cache.Clear()

	result, err := model.SyncJournal(db, true)
	if err != nil {
		return gin.H{"success": false, "message": result.Message}
	}

	cache.Clear()
	markAllSnapshotsDirty(db)
	return gin.H{"success": true}
}

func ClearPriceProviderCache(db *gorm.DB, code string) gin.H {
	provider := scraper.GetProviderByCode(code)
	if provider == nil {
		return gin.H{"success": false, "message": "unknown price provider"}
	}
	provider.ClearCache(db)
	return gin.H{}
}

func GetPriceAutoCompletions(db *gorm.DB, request AutoCompleteRequest) gin.H {
	provider := scraper.GetProviderByCode(request.Provider)
	if provider == nil {
		return gin.H{"completions": []price.AutoCompleteItem{}}
	}
	completions := provider.AutoComplete(db, request.Field, request.Filters)

	completions = lo.Filter(completions, func(completion price.AutoCompleteItem, _ int) bool {
		item := completion.Label
		item = strings.Replace(strings.ToLower(item), " ", "", -1)
		words := strings.Split(strings.ToLower(request.Filters[request.Field]), " ")
		for _, word := range words {
			if strings.TrimSpace(word) != "" && !strings.Contains(item, word) {
				return false
			}
		}
		return true
	})

	return gin.H{"completions": completions}
}

// exportFormatToExtension maps an ExportFormat to a suggested file extension.
var exportFormatToExtension = map[price.ExportFormat]string{
	price.FormatLedger:    "ledger",
	price.FormatHLedger:   "journal",
	price.FormatBeancount: "beancount",
}

// ExportPricesHandler handles GET /api/price/export.
//
// Query parameters:
//
//   - format (optional): one of "ledger" (default), "hledger", "beancount".
//   - base   (optional): filter by base commodity name.
//   - quote  (optional): filter by quote commodity.
//   - from   (optional): inclusive lower date bound, YYYY-MM-DD.
//   - to     (optional): inclusive upper date bound, YYYY-MM-DD.
//   - source (optional): filter by price source (e.g. "journal", "com-yahoo").
//
// The response is text/plain in the requested dialect, suitable for appending
// directly to a ledger/hledger/beancount journal file.
func ExportPricesHandler(db *gorm.DB, c *gin.Context) {
	// --- format parameter ---
	formatStr := c.DefaultQuery("format", "ledger")
	format := price.ExportFormat(formatStr)
	if !price.IsValidExportFormat(format) {
		RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
			fmt.Sprintf("invalid format %q: must be one of ledger, hledger, beancount", formatStr))
		return
	}

	// --- optional filter parameters ---
	filter := price.PriceFilter{
		Base:   c.Query("base"),
		Quote:  c.Query("quote"),
		Source: c.Query("source"),
	}

	if fromStr := c.Query("from"); fromStr != "" {
		t, err := time.Parse(priceQueryLayout, fromStr)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
				"invalid 'from' date: expected YYYY-MM-DD format")
			return
		}
		filter.From = t
	}
	if toStr := c.Query("to"); toStr != "" {
		t, err := time.Parse(priceQueryLayout, toStr)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
				"invalid 'to' date: expected YYYY-MM-DD format")
			return
		}
		filter.To = t
	}
	if !filter.From.IsZero() && !filter.To.IsZero() && filter.From.After(filter.To) {
		RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest,
			"'from' date must not be after 'to' date")
		return
	}

	// --- query DB ---
	prices, err := price.FindFiltered(db, filter)
	if err != nil {
		log.WithError(err).Error("ExportPricesHandler: FindFiltered failed")
		RespondError(c, http.StatusInternalServerError, ErrCodeInternalError,
			"failed to query prices")
		return
	}

	// --- render ---
	zipMode := c.Query("zip") == "true"
	ext := exportFormatToExtension[format]

	if zipMode {
		grouped := groupPricesByCommodity(prices)
		c.Header("Content-Disposition", `attachment; filename="prices.zip"`)
		c.Header("Content-Type", "application/zip")

		zw := zip.NewWriter(c.Writer)
		for commodity, pList := range grouped {
			text, err := price.FormatPrices(pList, format)
			if err != nil {
				log.WithError(err).Errorf("ExportPricesHandler: failed to format prices for %s", commodity)
				continue
			}

			f, err := zw.Create(fmt.Sprintf("%s.%s", commodity, ext))
			if err != nil {
				log.WithError(err).Errorf("ExportPricesHandler: failed to create zip entry for %s", commodity)
				continue
			}
			_, _ = f.Write([]byte(text))
		}
		zw.Close()
		return
	}

	text, err := price.FormatPrices(prices, format)
	if err != nil {
		log.WithError(err).Error("ExportPricesHandler: FormatPrices failed")
		RespondError(c, http.StatusInternalServerError, ErrCodeInternalError,
			"failed to format prices")
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="prices.%s"`, ext))
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(text))
}

// GetFXRatesHandler handles GET /api/fx-rates.
func GetFXRatesHandler(db *gorm.DB, c *gin.Context) {
	base := c.Query("base")
	if base == "" {
		base = "USD"
	}
	quote := c.Query("quote")
	if quote == "" {
		quote = config.DefaultCurrency()
	}

	yearStr := c.Query("year")
	monthStr := c.Query("month")

	now := time.Now()
	year := now.Year()
	month := int(now.Month())

	if yearStr != "" {
		y, err := time.Parse("2006", yearStr)
		if err == nil {
			year = y.Year()
		}
	}
	if monthStr != "" {
		if mNum, err := strconv.Atoi(strings.TrimSpace(monthStr)); err == nil && mNum >= 1 && mNum <= 12 {
			month = mNum
		}
	}

	rates := service.GetFXRates(db, base, quote, year, month)
	c.JSON(http.StatusOK, gin.H{
		"rates": rates,
		"base":  base,
		"quote": quote,
		"year":  year,
		"month": month,
	})
}

type PriceSyncHealthItem struct {
	Commodity        string     `json:"commodity"`
	Provider         string     `json:"provider"`
	FallbackProvider string     `json:"fallback_provider,omitempty"`
	ActiveProvider   string     `json:"active_provider,omitempty"`
	Status           string     `json:"status"` // "ok" | "fallback" | "stale" | "error"
	LastAttemptAt    *time.Time `json:"last_attempt_at,omitempty"`
	LastSuccessAt    *time.Time `json:"last_success_at,omitempty"`
	LastPriceDate    *time.Time `json:"last_price_date,omitempty"`
	StaleDays        int        `json:"stale_days"`
	RowsFetched      int        `json:"rows_fetched"`
	Error            string     `json:"error,omitempty"`
	UsedFallback     bool       `json:"used_fallback"`
}

type PriceSyncHealthSummary struct {
	Total    int `json:"total"`
	OK       int `json:"ok"`
	Fallback int `json:"fallback"`
	Stale    int `json:"stale"`
	Error    int `json:"error"`
}

type PriceSyncHealthResponse struct {
	LastPriceSync string                 `json:"last_price_sync"`
	Summary       PriceSyncHealthSummary `json:"summary"`
	Items         []PriceSyncHealthItem  `json:"items"`
}

func GetPriceHealth(db *gorm.DB) PriceSyncHealthResponse {
	lastSync, _ := metadata.GetOrDefault(db, model.LastPriceSyncKey, "")
	healthMap := model.GetPriceSyncHealth(db)

	latestPrices, _ := price.FindFiltered(db, price.PriceFilter{LatestOnly: true})
	latestByCommodity := make(map[string]time.Time)
	for _, p := range latestPrices {
		if existing, ok := latestByCommodity[p.CommodityName]; !ok || p.Date.After(existing) {
			latestByCommodity[p.CommodityName] = p.Date
		}
	}

	now := utils.Now()
	seen := make(map[string]bool)
	items := make([]PriceSyncHealthItem, 0)

	appendEntry := func(name, provider, fallbackProvider string) {
		if seen[name] {
			return
		}
		seen[name] = true
		h, hasHealth := healthMap[name]
		item := PriceSyncHealthItem{
			Commodity:        name,
			Provider:         provider,
			FallbackProvider: fallbackProvider,
			ActiveProvider:   h.ActiveProvider,
			Status:           h.Status,
			LastSuccessAt:    h.LastSuccessAt,
			RowsFetched:      h.RowsFetched,
			Error:            h.Error,
			UsedFallback:     h.UsedFallback,
		}
		if hasHealth && !h.LastAttemptAt.IsZero() {
			t := h.LastAttemptAt
			item.LastAttemptAt = &t
		}
		if lp, ok := latestByCommodity[name]; ok && !lp.IsZero() {
			t := lp
			item.LastPriceDate = &t
			staleDays := int(now.Sub(lp).Hours() / 24)
			if staleDays < 0 {
				staleDays = 0
			}
			item.StaleDays = staleDays
		}

		if item.Status == "" {
			if item.LastPriceDate == nil || item.StaleDays > 7 {
				item.Status = "stale"
			} else {
				item.Status = "ok"
			}
		} else if (item.Status == "ok" || item.Status == "fallback") && (item.LastPriceDate == nil || item.StaleDays > 7) {
			item.Status = "stale"
		}

		items = append(items, item)
	}

	for _, comm := range config.GetConfig().Commodities {
		if comm.Price.Provider == "" {
			continue
		}
		appendEntry(comm.Name, comm.Price.Provider, comm.Price.FallbackProvider)
	}
	for name, h := range healthMap {
		appendEntry(name, h.Provider, h.FallbackProvider)
	}

	statusRank := map[string]int{"error": 0, "stale": 1, "fallback": 2, "ok": 3}
	sort.Slice(items, func(i, j int) bool {
		ri, rj := statusRank[items[i].Status], statusRank[items[j].Status]
		if ri != rj {
			return ri < rj
		}
		return items[i].Commodity < items[j].Commodity
	})

	var summary PriceSyncHealthSummary
	summary.Total = len(items)
	for _, it := range items {
		switch it.Status {
		case "error":
			summary.Error++
		case "stale":
			summary.Stale++
		case "fallback":
			summary.Fallback++
		default:
			summary.OK++
		}
	}

	return PriceSyncHealthResponse{
		LastPriceSync: lastSync,
		Summary:       summary,
		Items:         items,
	}
}

func GetPriceHealthHandler(db *gorm.DB, c *gin.Context) {
	c.JSON(http.StatusOK, GetPriceHealth(db))
}
