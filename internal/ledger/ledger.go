package ledger

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"strconv"
	"time"

	"github.com/gofrs/uuid"
	"github.com/google/btree"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"

	"encoding/json"

	"github.com/ananthakumaran/paisa/internal/binary"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/utils"
)

type LedgerFileError struct {
	FileName string `json:"file_name,omitempty"`
	LineFrom uint64 `json:"line_from"`
	LineTo   uint64 `json:"line_to"`
	Error    string `json:"error"`
	Message  string `json:"message"`
}

func (e LedgerFileError) String() string {
	if e.FileName == "" {
		return e.Message
	}
	location := fmt.Sprintf("%s:%d", e.FileName, e.LineFrom)
	if e.LineTo > e.LineFrom {
		location += fmt.Sprintf("-%d", e.LineTo)
	}
	return location + "\n" + e.Message
}

type Ledger interface {
	ValidateFile(journalPath string) ([]LedgerFileError, string, error)
	Parse(journalPath string, prices []price.Price) ([]*posting.Posting, error)
	Prices(jornalPath string) ([]price.Price, error)
	Files(journalPath string) ([]string, error)
}

type LedgerCLI struct{}
type HLedgerCLI struct{}
type Beancount struct{}

func Cli() Ledger {
	if config.GetConfig().LedgerCli == "hledger" {
		return HLedgerCLI{}
	}

	if config.GetConfig().LedgerCli == "beancount" {
		return Beancount{}
	}

	return LedgerCLI{}
}

func (LedgerCLI) ValidateFile(journalPath string) ([]LedgerFileError, string, error) {
	errors := []LedgerFileError{}

	ledgerPath, err := binary.LedgerBinaryPath()
	if err != nil {
		return errors, "", err
	}

	var output, errBuf bytes.Buffer
	args := []string{"--args-only"}
	if config.GetConfig().Strict == config.Yes {
		args = append(args, "--pedantic")
	}
	args = append(args, "-f", journalPath, "balance")
	err = utils.Exec(ledgerPath, &output, &errBuf, args...)
	if err == nil {
		return errors, utils.Dos2Unix(output.String()), nil
	}

	errors = parseLedgerErrors(utils.Dos2Unix(errBuf.String()), journalPath)

	if len(errors) == 0 {
		if stderr := strings.TrimSpace(utils.Dos2Unix(errBuf.String())); stderr != "" {
			errors = append(errors, LedgerFileError{LineFrom: 1, LineTo: 1, Message: stderr})
		}
	}

	return errors, "", nil
}

func parseLedgerErrors(output string, journalPath string) []LedgerFileError {
	errors := []LedgerFileError{}
	journalDir, dirErr := filepath.Abs(filepath.Dir(journalPath))
	re := regexp.MustCompile(`(?m)While parsing file "([^"]+)", line ([0-9]+):\s*\n(?:(?:While|>).*\n)*((?:.*\n)*?Error: .*\n)`)
	transactionRE := regexp.MustCompile(`While balancing transaction from "([^"]+)", lines ([0-9]+)-([0-9]+):`)

	for _, match := range re.FindAllStringSubmatch(output, -1) {
		fileName := match[1]
		lineFrom, _ := strconv.ParseUint(match[2], 10, 64)
		lineTo := lineFrom
		if transaction := transactionRE.FindStringSubmatch(match[0]); transaction != nil {
			fileName = transaction[1]
			lineFrom, _ = strconv.ParseUint(transaction[2], 10, 64)
			lineTo, _ = strconv.ParseUint(transaction[3], 10, 64)
		}
		if dirErr == nil && filepath.IsAbs(fileName) {
			if relativePath, err := filepath.Rel(journalDir, fileName); err == nil {
				fileName = relativePath
			}
		}
		errors = append(errors, LedgerFileError{FileName: fileName, LineFrom: lineFrom, LineTo: lineTo, Message: match[3]})
	}
	return errors
}

func (LedgerCLI) Parse(journalPath string, _prices []price.Price) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	postings, err := execLedgerCommand(journalPath, []string{})

	if err != nil {
		return nil, err
	}

	budgetPostings, err := execLedgerCommand(journalPath, []string{"--now", strconv.Itoa(utils.Now().Year() + 3), "--budget"})
	budgetPostings = lo.Filter(budgetPostings, func(p *posting.Posting, _ int) bool {
		return p.Payee == "Budget transaction"
	})

	if err != nil {
		return nil, err
	}

	return append(postings, budgetPostings...), nil
}

func (LedgerCLI) Prices(journalPath string) ([]price.Price, error) {
	var prices []price.Price

	ledgerPath, err := binary.LedgerBinaryPath()
	if err != nil {
		return prices, err
	}

	var output, error bytes.Buffer
	err = utils.Exec(ledgerPath, &output, &error, "--args-only", "-f", journalPath, "pricesdb", "--pricedb-format", "P %(datetime) %(display_account) %(quantity(scrub(display_amount))) %(commodity(scrub(display_amount)))\n")
	if err != nil {
		log.Error(error.String())
		return prices, err
	}

	return parseLedgerPrices(utils.Dos2Unix(output.String()))
}

func (LedgerCLI) Files(journalPath string) ([]string, error) {
	ledgerPath, err := binary.LedgerBinaryPath()
	if err != nil {
		return nil, err
	}

	var output, errBuf bytes.Buffer
	err = utils.Exec(ledgerPath, &output, &errBuf, "-f", journalPath, "files")
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(utils.Dos2Unix(output.String()))
	if trimmed == "" {
		return nil, nil
	}
	return strings.Split(trimmed, "\n"), nil
}

func (HLedgerCLI) ValidateFile(journalPath string) ([]LedgerFileError, string, error) {
	errors := []LedgerFileError{}
	path, err := binary.LookPath("hledger")
	if err != nil {
		return errors, "", err
	}

	var output, errBuf bytes.Buffer
	args := []string{"-f", journalPath, "--auto"}
	if config.GetConfig().Strict == config.Yes {
		args = append(args, "--strict")
	}
	args = append(args, "balance")
	err = utils.Exec(path, &output, &errBuf, args...)
	if err == nil {
		return errors, utils.Dos2Unix(output.String()), nil
	}

	re := regexp.MustCompile(`(?m)hledger: Error: [^:]*:([0-9:-]+)\n((?:.*\n)*)`)
	matches := re.FindAllStringSubmatch(utils.Dos2Unix(errBuf.String()), -1)

	for _, match := range matches {
		lineRange := match[1]
		var lineFrom uint64 = 1
		var lineTo uint64 = 1

		multiline := regexp.MustCompile(`^([0-9]+)-([0-9]+):?$`)
		if lineMatch := multiline.FindStringSubmatch(lineRange); len(lineMatch) >= 3 {
			lineFrom, _ = strconv.ParseUint(lineMatch[1], 10, 64)
			lineTo, _ = strconv.ParseUint(lineMatch[2], 10, 64)
		} else if lineMatch := regexp.MustCompile(`^([0-9]+)`).FindStringSubmatch(lineRange); len(lineMatch) >= 2 {
			lineFrom, _ = strconv.ParseUint(lineMatch[1], 10, 64)
			lineTo = lineFrom
		}

		errors = append(errors, LedgerFileError{LineFrom: lineFrom, LineTo: lineTo, Message: match[2]})
	}

	if len(errors) == 0 {
		if stderr := strings.TrimSpace(utils.Dos2Unix(errBuf.String())); stderr != "" {
			errors = append(errors, LedgerFileError{LineFrom: 1, LineTo: 1, Message: stderr})
		}
	}

	return errors, "", nil
}

func (HLedgerCLI) Parse(journalPath string, prices []price.Price) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	postings, err := execHLedgerCommand(journalPath, prices, []string{})
	if err != nil {
		return nil, err
	}

	timeRange := fmt.Sprintf("%d..%d", utils.Now().Year()-3, utils.Now().Year()+3)
	budgetPostings, err := execHLedgerCommand(journalPath, prices, []string{"--ignore-assertions", "--forecast=" + timeRange, "tag:_generated-transaction"})

	if err != nil {
		return nil, err
	}

	return append(postings, budgetPostings...), nil

}

func (HLedgerCLI) Prices(journalPath string) ([]price.Price, error) {
	var prices []price.Price

	path, err := binary.LookPath("hledger")
	if err != nil {
		log.Error(err)
		return prices, err
	}

	commodities, err := parseHLedgerCommodities(journalPath)
	if err != nil {
		log.Error(err)
		return prices, err
	}

	commoditiesStyles := lo.Map(commodities, func(c string, _ int) string {
		return fmt.Sprintf(`--commodity-style=%s 1,000.########`, c)
	})

	args := append([]string{"-f", journalPath, "--infer-market-prices", "--infer-costs", "prices"}, commoditiesStyles...)

	var output, error bytes.Buffer
	err = utils.Exec(path, &output, &error, args...)
	if err != nil {
		log.Error(error.String())
		return prices, err
	}

	return parseHLedgerPrices(utils.Dos2Unix(output.String()))
}

func (HLedgerCLI) Files(journalPath string) ([]string, error) {
	path, err := binary.LookPath("hledger")
	if err != nil {
		return nil, err
	}

	var output, errBuf bytes.Buffer
	err = utils.Exec(path, &output, &errBuf, "-f", journalPath, "files")
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(utils.Dos2Unix(output.String()))
	if trimmed == "" {
		return nil, nil
	}
	return strings.Split(trimmed, "\n"), nil
}

func (Beancount) ValidateFile(journalPath string) ([]LedgerFileError, string, error) {
	errors := []LedgerFileError{}

	path, err := binary.BeancountBinaryPath("bean-check")
	if err != nil {
		return errors, "", err
	}

	var output, errBuf bytes.Buffer
	err = utils.Exec(path, &output, &errBuf, journalPath)
	if err == nil {
		preview, err := runBeanQuery(journalPath, "text", "SELECT account, sum(position) AS balance GROUP BY account ORDER BY account")
		return errors, utils.Dos2Unix(string(preview)), err
	}

	re := regexp.MustCompile(`(?:.*):([0-9]+):\s+(.+)`)

	lines := strings.Split(utils.Dos2Unix(errBuf.String()), "\n")
	for _, line := range lines {
		match := re.FindStringSubmatch(line)
		if len(match) == 0 {
			if len(errors) > 0 {
				lastError := errors[len(errors)-1]
				lastError.Message = lastError.Message + "\n" + line
				errors[len(errors)-1] = lastError
			}
		} else {
			lineno, _ := strconv.ParseUint(match[1], 10, 64)
			errors = append(errors, LedgerFileError{LineFrom: lineno, LineTo: lineno, Message: match[2]})
		}
	}

	if len(errors) == 0 {
		if stderr := strings.TrimSpace(utils.Dos2Unix(errBuf.String())); stderr != "" {
			errors = append(errors, LedgerFileError{LineFrom: 1, LineTo: 1, Message: stderr})
		}
	}

	return errors, "", nil
}

func parseBeancountNumber(value string) (decimal.Decimal, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "Decimal('")
	value = strings.TrimSuffix(value, "')")
	return decimal.NewFromString(value)
}

func (Beancount) Parse(journalPath string, prices []price.Price) ([]*posting.Posting, error) {
	pricesTree := buildPricesTree(prices)

	type Range struct {
		Begin uint64
		End   uint64
	}

	transactionRanges := make(map[string]Range)

	var postings []*posting.Posting
	const (
		Date = iota
		Payee
		Narration
		Account
		Commodity
		Quantity
		Amount
		CostCurrency
		FileName
		LineNumber
		TransactionID
		Status
		TagRecurring
		TagPeriod
		BeanTags
		BeanLinks
	)
	// Stringify decimals to bypass bean-query's precision-losing numeric CSV renderer.
	// Look up source metadata directly: standalone beanquery's filename and
	// location columns can fail on generated postings from Beancount 2.
	output, err := runBeanQuery(journalPath, "csv", "select date,payee,narration,account,currency,str(number(units(position))),str(number(cost(position))),currency(cost(position)),ANY_META('filename'),ANY_META('lineno'),id,flag,ANY_META('recurring'),ANY_META('period'),str(tags),str(links)")
	if err != nil {
		return nil, err
	}

	records, err := csv.NewReader(bytes.NewReader(output)).ReadAll()
	if err != nil || len(records) == 0 {
		return nil, err
	}

	effectiveJournalPath := journalPath
	if effectiveJournalPath == "" {
		effectiveJournalPath = config.GetJournalPath()
	}
	dir := filepath.Dir(effectiveJournalPath)

	for _, record := range records[1:] {
		if len(record) <= BeanLinks {
			continue
		}
		date, err := time.ParseInLocation("2006-01-02", record[Date], config.TimeZone())
		if err != nil {
			return nil, err
		}

		quantity, err := parseBeancountNumber(record[Quantity])
		if err != nil {
			return nil, err
		}

		amount, err := parseBeancountNumber(record[Amount])
		if err != nil {
			return nil, err
		}

		costCurrency := strings.TrimSpace(record[CostCurrency])

		if costCurrency != "" && costCurrency != config.DefaultCurrency() {
			pr := lookupPrice(pricesTree, costCurrency, date)
			if !pr.Equal(decimal.Zero) {
				amount = amount.Mul(pr)
			} else {
				log.WithFields(log.Fields{"currency": costCurrency, "date": date.Format("2006-01-02")}).Warn("No exchange price found for foreign currency; leaving amount unconverted")
			}
		}

		fileName, err := filepath.Rel(dir, record[FileName])
		if err != nil {
			fileName = record[FileName]
		}

		payee := strings.TrimSpace(record[Payee])
		narration := strings.TrimSpace(record[Narration])
		if narration != "" {
			if payee != "" {
				payee += " | "
			}
			payee += narration
		}

		var status string
		if record[Status] == "*" {
			status = "cleared"
		} else if record[Status] == "!" {
			status = "pending"
		} else {
			status = "unmarked"
		}

		// Padding is generated from directives, not a transaction that can be edited.
		// Older bean-query versions report line 0; newer ones report the balance line.
		if record[Status] != "P" {
			lineNumber, err := strconv.ParseUint(strings.TrimSpace(record[LineNumber]), 10, 64)
			if err != nil {
				return nil, err
			}

			r := transactionRanges[record[TransactionID]]
			if r.Begin == 0 || r.Begin > lineNumber {
				r.Begin = lineNumber
			}

			if r.End == 0 || r.End < lineNumber {
				r.End = lineNumber
			}
			transactionRanges[record[TransactionID]] = r
		}

		ann := ExtractAnnotations(
			[]string{payee, narration},
			nil,
			record[BeanTags],
			record[BeanLinks],
		)

		posting := posting.Posting{
			Date:           date,
			Payee:          payee,
			Account:        strings.TrimSpace(record[Account]),
			Commodity:      utils.UnQuote(strings.TrimSpace(record[Commodity])),
			Quantity:       quantity,
			Amount:         amount,
			OriginalAmount: quantity,
			TransactionID:  record[TransactionID],
			Status:         status,
			TagRecurring:   strings.TrimSpace(record[TagRecurring]),
			TagPeriod:      strings.TrimSpace(record[TagPeriod]),
			Tags:           ann.Tags,
			Links:          ann.Links,
			Metadata:       ann.Metadata,
			Forecast:       false,
			FileName:       fileName}
		postings = append(postings, &posting)

	}

	postings = lo.Map(postings, func(p *posting.Posting, _ int) *posting.Posting {
		r := transactionRanges[p.TransactionID]
		p.TransactionBeginLine = max(r.Begin, 1) - 1
		p.TransactionEndLine = r.End + 1
		return p
	})

	return postings, nil
}

func runBeanQuery(journalPath, format, query string) ([]byte, error) {
	path, err := binary.BeancountBinaryPath("bean-query")
	if err != nil {
		return nil, fmt.Errorf("bean-query is required (install beanquery for Beancount 3): %w", err)
	}
	var output, stderr bytes.Buffer
	if err := utils.Exec(path, &output, &stderr, "-f", format, journalPath, query); err != nil {
		return nil, fmt.Errorf("bean-query: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return output.Bytes(), nil
}

func (Beancount) Prices(journalPath string) ([]price.Price, error) {
	path, err := binary.BeancountBinaryPath("bean-query")
	if err != nil {
		return nil, fmt.Errorf("bean-query is required (install beanquery for Beancount 3): %w", err)
	}
	var output, stderr bytes.Buffer
	if err := utils.Exec(path, &output, &stderr, "--version"); err != nil {
		return nil, fmt.Errorf("bean-query --version: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	// Beancount 2's bundled bean-query doesn't support the #prices table.
	if strings.HasPrefix(strings.TrimSpace(output.String()), "Beancount 2.") {
		path, err := binary.BeancountBinaryPath("bean-report")
		if err != nil {
			return nil, err
		}
		output.Reset()
		stderr.Reset()
		if err := utils.Exec(path, &output, &stderr, journalPath, "pricesdb"); err != nil {
			return nil, fmt.Errorf("bean-report pricesdb: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return parseBeancountPrices(utils.Dos2Unix(output.String()))
	}

	data, err := runBeanQuery(journalPath, "csv", "SELECT date, currency, str(number(amount)), currency(amount) FROM #prices ORDER BY currency, date")
	if err != nil {
		return nil, err
	}
	return parseBeanQueryPrices(data)
}

func parseBeancountIncludes(journalPath string, visited map[string]bool) []string {
	absPath, err := filepath.Abs(journalPath)
	if err != nil {
		absPath = journalPath
	}
	absPath = filepath.Clean(absPath)
	if visited[absPath] {
		return nil
	}
	visited[absPath] = true

	var files []string
	content, err := os.ReadFile(absPath)
	if err != nil {
		return files
	}
	files = append(files, absPath)

	dir := filepath.Dir(absPath)
	re := regexp.MustCompile(`(?m)^\s*include\s+(?:["']([^"']+)["']|([^\s#;]+))`)
	matches := re.FindAllStringSubmatch(string(content), -1)

	for _, match := range matches {
		incPath := match[1]
		if incPath == "" {
			incPath = match[2]
		}
		if incPath == "" {
			continue
		}
		fullIncPath := incPath
		if !filepath.IsAbs(incPath) {
			fullIncPath = filepath.Join(dir, incPath)
		}

		if strings.ContainsAny(incPath, "*?[") {
			globMatches, err := filepath.Glob(fullIncPath)
			if err == nil {
				for _, g := range globMatches {
					files = append(files, parseBeancountIncludes(g, visited)...)
				}
			}
		} else {
			files = append(files, parseBeancountIncludes(fullIncPath, visited)...)
		}
	}

	return files
}

// IsFileIncluded reports whether targetPath is the main journalPath itself or
// is transitively reached via include directives from journalPath.
func IsFileIncluded(journalPath, targetPath string) bool {
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		absTarget = targetPath
	}
	absTarget = filepath.Clean(absTarget)

	visited := make(map[string]bool)
	for _, f := range parseBeancountIncludes(journalPath, visited) {
		if strings.EqualFold(filepath.Clean(f), absTarget) {
			return true
		}
	}
	return false
}

func (Beancount) Files(journalPath string) ([]string, error) {
	visited := make(map[string]bool)
	files := parseBeancountIncludes(journalPath, visited)

	path, err := binary.BeancountBinaryPath("bean-query")
	if err == nil {
		var output, errBuf bytes.Buffer
		err = utils.Exec(path, &output, &errBuf, "-f", "csv", journalPath, "select distinct filename")
		if err == nil {
			reader := csv.NewReader(bytes.NewBuffer(output.Bytes()))
			records, err := reader.ReadAll()
			if err == nil && len(records) > 1 {
				for _, record := range records[1:] {
					f := strings.TrimSpace(record[0])
					if f != "" {
						abs, err := filepath.Abs(f)
						if err == nil {
							abs = filepath.Clean(abs)
						} else {
							abs = f
						}
						if !visited[abs] {
							visited[abs] = true
							files = append(files, abs)
						}
					}
				}
			}
		}
	}

	if len(files) == 0 {
		return []string{journalPath}, nil
	}

	return files, nil
}

func parseHLedgerCommodities(journalPath string) ([]string, error) {
	var commodities []string

	path, err := binary.LookPath("hledger")
	if err != nil {
		return commodities, err
	}

	var output, error bytes.Buffer
	err = utils.Exec(path, &output, &error, "-f", journalPath, "commodities")
	if err != nil {
		log.Error(error.String())
		return commodities, err
	}

	lines := strings.Split(utils.Dos2Unix(output.String()), "\n")

	for _, line := range lines {
		trimmed := utils.UnQuote(strings.TrimSpace(line))
		if trimmed != "" {
			commodities = append(commodities, trimmed)
		}
	}

	return commodities, nil
}

// A quote starts a quoted commodity, never a bare one.
const priceCommodityPattern = `("[^"\r\n]+"|[^\s\d."-]+)`

func parseLedgerPrices(output string) ([]price.Price, error) {
	var prices []price.Price
	re := regexp.MustCompile(`P (\d{4}/\d{2}/\d{2}) (?:\d{2}:\d{2}:\d{2}) ` + priceCommodityPattern + ` ([^\n]+)\n`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		target, value, err := parseAmount(match[3])
		if err != nil {
			return nil, err
		}

		commodity := utils.UnQuote(match[2])

		date, err := time.ParseInLocation("2006/01/02", match[1], config.TimeZone())
		if err != nil {
			return nil, err
		}

		prices = append(prices, price.Price{Date: date, CommodityName: commodity, CommodityID: commodity, CommodityType: config.Unknown, Value: value, QuoteCommodity: target, Source: "journal"})

	}
	return prices, nil
}

func parseHLedgerPrices(output string) ([]price.Price, error) {
	var prices []price.Price
	re := regexp.MustCompile(`P (\d{4}-\d{2}-\d{2}) ` + priceCommodityPattern + ` ([^\n]+)\n`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		target, value, err := parseAmount(match[3])
		if err != nil {
			return nil, err
		}

		commodity := utils.UnQuote(match[2])

		date, err := time.ParseInLocation("2006-01-02", match[1], config.TimeZone())
		if err != nil {
			return nil, err
		}

		prices = append(prices, price.Price{Date: date, CommodityName: commodity, CommodityID: commodity, CommodityType: config.Unknown, Value: value, QuoteCommodity: target, Source: "journal"})

	}
	return prices, nil
}

func parseBeanQueryPrices(data []byte) ([]price.Price, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = 4
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("bean-query returned no price CSV header")
	}

	var prices []price.Price
	for _, record := range records[1:] {
		value, err := parseBeancountNumber(record[2])
		if err != nil {
			return nil, err
		}
		p, err := beancountPrice(record[0], record[1], record[3], value)
		if err != nil {
			return nil, err
		}
		prices = append(prices, p)
	}
	return prices, nil
}

func parseBeancountPrices(output string) ([]price.Price, error) {
	var prices []price.Price
	re := regexp.MustCompile(`(\d{4}-\d{2}-\d{2}) price ([^ ]+)\s*([^\n]+)\n`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		target, value, err := parseAmount(match[3])
		if err != nil {
			return nil, err
		}

		p, err := beancountPrice(match[1], utils.UnQuote(match[2]), target, value)
		if err != nil {
			return nil, err
		}
		prices = append(prices, p)
	}
	return prices, nil
}

func beancountPrice(dateString, commodity, target string, value decimal.Decimal) (price.Price, error) {
	commodity = strings.TrimSpace(commodity)
	target = strings.TrimSpace(target)
	date, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateString), config.TimeZone())
	if err != nil {
		return price.Price{}, err
	}

	return price.Price{Date: date, CommodityName: commodity, CommodityID: commodity, CommodityType: config.Unknown, Value: value, QuoteCommodity: target, Source: "journal"}, nil
}

func parseAmount(amount string) (string, decimal.Decimal, error) {
	match := regexp.MustCompile(`^(?:(-?[0-9.,]+(?:[Ee][+-]?[0-9]+)?)([^\d,.-]+|\s*"[^"]+")|([^\d,.-]+|\s*"[^"]+"\s*)(-?[0-9.,]+(?:[Ee][+-]?[0-9]+)?))$`).FindStringSubmatch(amount)
	if len(match) == 0 {
		log.Errorf("Could not parse amount: <%s>", amount)
		return "", decimal.Zero, fmt.Errorf("Could not parse amount: <%s>", amount)
	}

	if match[1] != "" {
		value, err := decimal.NewFromString(strings.ReplaceAll(match[1], ",", ""))
		return utils.UnQuote(strings.Trim(match[2], " ")), value, err

	}
	value, err := decimal.NewFromString(strings.ReplaceAll(match[4], ",", ""))
	return utils.UnQuote(strings.Trim(match[3], " ")), value, err

}

func execLedgerCommand(journalPath string, flags []string) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	const (
		Date = iota
		Payee
		Account
		Commodity
		Quantity
		Amount
		FileName
		SequenceID
		Status
		TransactionBeginLine
		TransactionEndLine
		LotPrice
		LotCommodity
		TagRecurring
		TagPeriod
		Note
		TransactionNote
	)
	args := append(append([]string{"--args-only", "-f", journalPath}, flags...), "csv", "--csv-format", "%(quoted(date)),%(quoted(payee)),%(quoted(display_account)),%(quoted(commodity(scrub(display_amount)))),%(quoted(quantity(scrub(display_amount)))),%(quoted(quantity(scrub(market(amount,date,'"+config.DefaultCurrency()+"') * 100000000)))),%(quoted(xact.filename)),%(quoted(xact.id)),%(quoted(cleared ? \"*\" : (pending ? \"!\" : \"\"))),%(quoted(xact.beg_line)),%(quoted(xact.end_line)),%(quoted(quantity(lot_price(amount)))),%(quoted(commodity(lot_price(amount)))),%(quoted(tag('Recurring'))),%(quoted(tag('Period'))),%(quoted(note)),%(quoted(xact.note))\n")

	ledgerPath, err := binary.LedgerBinaryPath()
	if err != nil {
		return postings, err
	}

	var output, error bytes.Buffer
	err = utils.Exec(ledgerPath, &output, &error, args...)
	if err != nil {
		log.Error(error.String())
		return nil, err
	}

	// https://github.com/ledger/ledger/issues/2007
	fixedOutput := bytes.ReplaceAll(output.Bytes(), []byte(`\"`), []byte(`""`))
	reader := csv.NewReader(bytes.NewBuffer(fixedOutput))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	effectiveJournalPath := journalPath
	if effectiveJournalPath == "" {
		effectiveJournalPath = config.GetJournalPath()
	}
	dir := filepath.Dir(effectiveJournalPath)

	for _, record := range records {
		date, err := time.ParseInLocation("2006/01/02", record[Date], config.TimeZone())
		if err != nil {
			return nil, err
		}

		quantity, err := decimal.NewFromString(record[Quantity])
		if err != nil {
			return nil, err
		}

		var amount decimal.Decimal
		amountAvailable := false

		lotString := record[LotPrice]
		if lotString != "" && lotString != "0" {
			lotAmount, err := decimal.NewFromString(record[LotPrice])
			if err != nil {
				return nil, err
			}

			lotCurrency := utils.UnQuote(record[LotCommodity])
			if lotCurrency == config.DefaultCurrency() {
				amount = lotAmount.Mul(quantity)
				amountAvailable = true
			}
		}

		if !amountAvailable {
			amount, err = decimal.NewFromString(record[Amount])
			if err != nil {
				return nil, err
			}
			amount = amount.Div(decimal.NewFromInt(100000000))
		}

		if record[Payee] == "Budget transaction" {
			amount = amount.Neg()
		}

		namespace := uuid.Must(uuid.FromString("45964a1b-b24c-4a73-835a-9335a7aa7de5"))
		var transactionID string
		var fileName string
		var forecast bool

		if record[Payee] == "Budget transaction" || record[Payee] == "Forecast transaction" {
			transactionID = uuid.NewV5(namespace, record[Date]+":"+record[Payee]).String()
			forecast = true
		} else {
			fileName, err = filepath.Rel(dir, record[FileName])
			if err != nil {
				fileName = record[FileName]
			}

			transactionID = uuid.NewV5(namespace, fileName+":"+record[SequenceID]).String()
			forecast = false
		}

		var status string
		if record[Status] == "*" {
			status = "cleared"
		} else if record[Status] == "!" {
			status = "pending"
		} else {
			status = "unmarked"
		}

		transactionBeginLine, err := strconv.ParseUint(record[TransactionBeginLine], 10, 64)
		if err != nil {
			return nil, err
		}

		transactionEndLine, err := strconv.ParseUint(record[TransactionEndLine], 10, 64)
		if err != nil {
			return nil, err
		}

		var tagRecurring string
		if record[TagRecurring] != "" {
			tagRecurring = record[TagRecurring]
		}

		var tagPeriod string
		if record[TagPeriod] != "" {
			tagPeriod = record[TagPeriod]
		}

		note := record[Note]
		transactionNote := record[TransactionNote]
		if transactionNote != "" {
			note = utils.ReplaceLast(note, transactionNote, "")
		}

		ann := ExtractAnnotations([]string{note, transactionNote}, nil, "", "")

		posting := posting.Posting{
			Date:                 date,
			Payee:                record[Payee],
			Account:              record[Account],
			Commodity:            utils.UnQuote(record[Commodity]),
			Quantity:             quantity,
			Amount:               amount,
			OriginalAmount:       quantity,
			TransactionID:        transactionID,
			Status:               status,
			TagRecurring:         tagRecurring,
			TagPeriod:            tagPeriod,
			Tags:                 ann.Tags,
			Links:                ann.Links,
			Metadata:             ann.Metadata,
			TransactionBeginLine: transactionBeginLine,
			TransactionEndLine:   transactionEndLine,
			Forecast:             forecast,
			FileName:             fileName,
			Note:                 note,
			TransactionNote:      transactionNote}
		postings = append(postings, &posting)

	}

	return postings, nil
}

type HLedgerPosting struct {
	Account string     `json:"paccount"`
	Comment string     `json:"pcomment"`
	Tags    [][]string `json:"ptags"`
	Amount  []struct {
		Commodity string `json:"acommodity"`
		Quantity  struct {
			Value float64 `json:"floatingPoint"`
		} `json:"aquantity"`
		Price struct {
			Contents struct {
				Commodity string `json:"acommodity"`
				Quantity  struct {
					Value float64 `json:"floatingPoint"`
				} `json:"aquantity"`
			} `json:"contents"`
			Tag string `json:"tag"`
		} `json:"aprice"`
	} `json:"pamount"`
}

type HLedgerTransaction struct {
	Date        string     `json:"tdate"`
	Description string     `json:"tdescription"`
	ID          int64      `json:"tindex"`
	Status      string     `json:"tstatus"`
	Comment     string     `json:"tcomment"`
	Tags        [][]string `json:"ttags"`
	TSourcePos  []struct {
		SourceColumn uint64 `json:"sourceColumn"`
		SourceLine   uint64 `json:"sourceLine"`
		SourceName   string `json:"sourceName"`
	} `json:"tsourcepos"`
	Postings []HLedgerPosting `json:"tpostings"`
}

func execHLedgerCommand(journalPath string, prices []price.Price, flags []string) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	path, err := binary.LookPath("hledger")
	if err != nil {
		return nil, err
	}

	args := append([]string{"-f", journalPath, "--auto", "print", "-Ojson"}, flags...)

	var output, error bytes.Buffer
	err = utils.Exec(path, &output, &error, args...)
	if err != nil {
		log.Error(error.String())
		return nil, err
	}

	var transactions []HLedgerTransaction
	err = json.Unmarshal(output.Bytes(), &transactions)
	if err != nil {
		return nil, err
	}

	pricesTree := buildPricesTree(prices)
	for _, t := range transactions {
		date, err := time.ParseInLocation("2006-01-02", t.Date, config.TimeZone())
		if err != nil {
			return nil, err
		}

		for _, p := range t.Postings {
			// ignore balance assertions
			if len(p.Amount) == 0 {
				continue
			}

			ps, err := buildHLedgerPostings(journalPath, p, t, pricesTree, date)
			if err != nil {
				return nil, err
			}
			postings = append(postings, ps...)

		}

	}

	return postings, nil
}

func buildHLedgerPostings(journalPath string, p HLedgerPosting, t HLedgerTransaction, pricesTree map[string]*btree.BTree, date time.Time) ([]*posting.Posting, error) {
	forecast := false
	postings := []*posting.Posting{}

	var tagRecurring, tagPeriod string
	for _, tag := range t.Tags {
		if len(tag) == 2 {
			if tag[0] == "Recurring" {
				tagRecurring = tag[1]
			}

			if tag[0] == "Period" {
				tagPeriod = tag[1]
			}

			if tag[0] == "_generated-transaction" {
				forecast = true
			}
		}
	}

	for _, tag := range p.Tags {
		if len(tag) == 2 && tag[0] == "Recurring" {
			tagRecurring = tag[1]
		}

		if len(tag) == 2 && tag[0] == "Period" {
			tagPeriod = tag[1]
		}
	}

	effectiveJournalPath := journalPath
	if effectiveJournalPath == "" {
		effectiveJournalPath = config.GetJournalPath()
	}
	dir := filepath.Dir(effectiveJournalPath)
	var fileName string
	var beginLine, endLine uint64
	var err error
	if len(t.TSourcePos) > 0 {
		beginLine = t.TSourcePos[0].SourceLine
		endLine = beginLine
		if len(t.TSourcePos) > 1 {
			endLine = t.TSourcePos[1].SourceLine
		}
		if !forecast {
			fileName, err = filepath.Rel(dir, t.TSourcePos[0].SourceName)
			if err != nil {
				fileName = t.TSourcePos[0].SourceName
			}
		}
	}

	combinedTags := make([][]string, 0, len(t.Tags)+len(p.Tags))
	combinedTags = append(combinedTags, t.Tags...)
	combinedTags = append(combinedTags, p.Tags...)
	ann := ExtractAnnotations([]string{p.Comment, t.Comment}, combinedTags, "", "")

	for _, amount := range p.Amount {
		totalAmount := decimal.NewFromFloat(amount.Quantity.Value)
		totalAmountSet := false

		if amount.Commodity != config.DefaultCurrency() {
			if amount.Price.Contents.Quantity.Value != 0 {
				var unconvertedTotal decimal.Decimal
				if amount.Price.Tag == "TotalPrice" {
					unconvertedTotal = decimal.NewFromFloat(amount.Price.Contents.Quantity.Value)
					if amount.Quantity.Value < 0 && unconvertedTotal.IsPositive() {
						unconvertedTotal = unconvertedTotal.Neg()
					}
				} else {
					unconvertedTotal = decimal.NewFromFloat(amount.Price.Contents.Quantity.Value).Mul(decimal.NewFromFloat(amount.Quantity.Value))
				}

				if amount.Price.Contents.Commodity != config.DefaultCurrency() {
					pr := lookupPrice(pricesTree, amount.Commodity, date)
					if !pr.Equal(decimal.Zero) {
						totalAmount = decimal.NewFromFloat(amount.Quantity.Value).Mul(pr)
						totalAmountSet = true
					}
					if !totalAmountSet {
						pr = lookupPrice(pricesTree, amount.Price.Contents.Commodity, date)
						if !pr.Equal(decimal.Zero) {
							totalAmount = unconvertedTotal.Mul(pr)
							totalAmountSet = true
						}
					}
					if !totalAmountSet {
						log.WithFields(log.Fields{"commodity": amount.Commodity, "priceCurrency": amount.Price.Contents.Commodity, "date": date.Format("2006-01-02")}).Warn("No exchange price found for foreign currency; leaving amount unconverted")
					}
				} else {
					totalAmount = unconvertedTotal
				}
			} else {
				pr := lookupPrice(pricesTree, amount.Commodity, date)
				if !pr.Equal(decimal.Zero) {
					totalAmount = decimal.NewFromFloat(amount.Quantity.Value).Mul(pr)
				} else {
					log.WithFields(log.Fields{"commodity": amount.Commodity, "date": date.Format("2006-01-02")}).Warn("No exchange price found for foreign currency; leaving amount unconverted")
				}
			}
		}

		posting := posting.Posting{
			Date:                 date,
			Payee:                t.Description,
			Account:              p.Account,
			Commodity:            amount.Commodity,
			Quantity:             decimal.NewFromFloat(amount.Quantity.Value),
			Amount:               totalAmount,
			OriginalAmount:       decimal.NewFromFloat(amount.Quantity.Value),
			TransactionID:        strconv.FormatInt(t.ID, 10),
			Status:               strings.ToLower(t.Status),
			TagRecurring:         tagRecurring,
			TagPeriod:            tagPeriod,
			Tags:                 ann.Tags,
			Links:                ann.Links,
			Metadata:             ann.Metadata,
			TransactionBeginLine: beginLine,
			TransactionEndLine:   endLine,
			Forecast:             forecast,
			FileName:             fileName,
			Note:                 p.Comment,
			TransactionNote:      t.Comment}
		postings = append(postings, &posting)
	}

	return postings, nil
}

func buildPricesTree(prices []price.Price) map[string]*btree.BTree {
	dc := config.DefaultCurrency()
	pricesTree := make(map[string]*btree.BTree)
	for _, price := range prices {
		// Skip prices quoted in a non-default currency (e.g. ABNB/USD in an INR
		// journal): including them would cause the posting-amount computation to
		// treat a USD rate as an INR rate.  An empty QuoteCommodity is treated as
		// the default currency for backward-compat with parsers that predate the
		// QuoteCommodity field.
		if price.QuoteCommodity != "" && price.QuoteCommodity != dc {
			continue
		}
		if pricesTree[price.CommodityName] == nil {
			pricesTree[price.CommodityName] = btree.New(2)
		}

		pricesTree[price.CommodityName].ReplaceOrInsert(price)
	}

	return pricesTree
}

func lookupPrice(pricesTree map[string]*btree.BTree, commodity string, date time.Time) decimal.Decimal {
	pt := pricesTree[commodity]
	if pt != nil {
		dc := config.DefaultCurrency()
		pivot := utils.EndOfDay(date)
		pc := utils.BTreeDescendFirstLessOrEqual(pt, price.Price{Date: pivot, QuoteCommodity: dc})
		if !pc.Value.Equal(decimal.Zero) {
			return pc.Value
		}
	}

	return decimal.Zero
}
