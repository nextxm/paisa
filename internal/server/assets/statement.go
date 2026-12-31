package assets

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// HorizonMetric holds valuation, absolute performance, simple %, and annualized XIRR
// for a single horizon (e.g. "1d", "2m", "ytd", "3y", "since:2025-10-06", "val:2024-01-01").
type HorizonMetric struct {
	StartDate string          `json:"start_date"`
	EndDate   string          `json:"end_date"`
	PastValue decimal.Decimal `json:"past_value"`
	AbsPerf   decimal.Decimal `json:"abs_perf"`
	PerfPct   *float64        `json:"perf_pct,omitempty"`
	XIRR      *float64        `json:"xirr,omitempty"`
}

// StatementRow represents a holding, account, or category group in Statement of Assets.
type StatementRow struct {
	ID             string                   `json:"id"`
	Name           string                   `json:"name"`
	Kind           string                   `json:"kind"` // "group" | "account" | "holding"
	Color          string                   `json:"color,omitempty"`
	Account        string                   `json:"account,omitempty"`
	Commodity      string                   `json:"commodity,omitempty"`
	Shares         decimal.Decimal          `json:"shares"`
	NativeQuote    decimal.Decimal          `json:"native_quote"`
	NativeCurrency string                   `json:"native_currency,omitempty"`
	Quote          decimal.Decimal          `json:"quote"`
	PurchasePrice  decimal.Decimal          `json:"purchase_price"`
	PurchaseValue  decimal.Decimal          `json:"purchase_value"`
	MarketValue    decimal.Decimal          `json:"market_value"`
	SharePct       float64                  `json:"share_pct"`
	Note           string                   `json:"note,omitempty"`
	Horizons       map[string]HorizonMetric `json:"horizons,omitempty"`
	Children       []StatementRow           `json:"children,omitempty"`
}

// StatementResponse is returned by GET /api/assets/statement.
type StatementResponse struct {
	AsOfDate       string                   `json:"as_of_date"`
	ReportCurrency string                   `json:"report_currency"`
	GroupBy        string                   `json:"group_by"`
	TotalPurchase  decimal.Decimal          `json:"total_purchase"`
	TotalMarket    decimal.Decimal          `json:"total_market"`
	TotalHorizons  map[string]HorizonMetric `json:"total_horizons,omitempty"`
	Rows           []StatementRow           `json:"rows"`
}

type horizonSpec struct {
	Key       string
	StartDate time.Time
	EndDate   time.Time
	NeedXIRR  bool
}

// GetStatementAsOf computes the Statement of Assets as of asOfDate.
func GetStatementAsOf(
	db *gorm.DB,
	reportCurrency string,
	groupBy string,
	horizonsParam string,
	includeClosed bool,
	asOfDate time.Time,
) StatementResponse {
	dc := config.DefaultCurrency()
	targetCurr := strings.TrimSpace(reportCurrency)
	if targetCurr == "" {
		targetCurr = dc
	}
	if groupBy == "" {
		groupBy = "flat"
	}

	postings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	specs := parseHorizonSpecs(horizonsParam, asOfDate)
	return buildStatementFromPostings(db, postings, targetCurr, groupBy, specs, includeClosed, asOfDate)
}

func parseHorizonSpecs(param string, asOfDate time.Time) []horizonSpec {
	eDate := utils.ToDate(asOfDate)
	parts := strings.Split(param, ",")
	seen := make(map[string]bool)
	specs := make([]horizonSpec, 0, len(parts))

	for _, raw := range parts {
		k := strings.TrimSpace(raw)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true

		switch k {
		case "1d":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(0, 0, -1), EndDate: eDate})
		case "1m":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(0, -1, 0), EndDate: eDate})
		case "2m":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(0, -2, 0), EndDate: eDate})
		case "6m":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(0, -6, 0), EndDate: eDate})
		case "ytd":
			ytdStart := time.Date(eDate.Year(), 1, 1, 0, 0, 0, 0, eDate.Location()).AddDate(0, 0, -1)
			specs = append(specs, horizonSpec{Key: k, StartDate: ytdStart, EndDate: eDate, NeedXIRR: true})
		case "1y":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(-1, 0, 0), EndDate: eDate, NeedXIRR: true})
		case "3y":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(-3, 0, 0), EndDate: eDate, NeedXIRR: true})
		case "5y":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(-5, 0, 0), EndDate: eDate, NeedXIRR: true})
		case "10y":
			specs = append(specs, horizonSpec{Key: k, StartDate: eDate.AddDate(-10, 0, 0), EndDate: eDate, NeedXIRR: true})
		default:
			if strings.HasPrefix(k, "val:") || strings.HasPrefix(k, "since:") {
				dateStr := strings.TrimPrefix(strings.TrimPrefix(k, "val:"), "since:")
				if dt, err := time.Parse("2006-01-02", dateStr); err == nil {
					specs = append(specs, horizonSpec{
						Key:       k,
						StartDate: utils.ToDate(dt),
						EndDate:   eDate,
						NeedXIRR:  strings.HasPrefix(k, "since:"),
					})
				}
			} else if strings.HasPrefix(k, "irr:") || strings.HasPrefix(k, "abs:") {
				rangeStr := strings.TrimPrefix(strings.TrimPrefix(k, "irr:"), "abs:")
				bounds := strings.Split(rangeStr, "..")
				if len(bounds) == 2 {
					s, err1 := time.Parse("2006-01-02", strings.TrimSpace(bounds[0]))
					e, err2 := time.Parse("2006-01-02", strings.TrimSpace(bounds[1]))
					if err1 == nil && err2 == nil && !s.After(e) {
						specs = append(specs, horizonSpec{
							Key:       k,
							StartDate: utils.ToDate(s),
							EndDate:   utils.ToDate(e),
							NeedXIRR:  strings.HasPrefix(k, "irr:"),
						})
					}
				}
			}
		}
	}
	return specs
}

func buildStatementFromPostings(
	db *gorm.DB,
	postings []posting.Posting,
	targetCurr string,
	groupBy string,
	specs []horizonSpec,
	includeClosed bool,
	asOfDate time.Time,
) StatementResponse {
	type holdingKey struct {
		account   string
		commodity string
	}
	grouped := make(map[holdingKey][]posting.Posting)
	var allIncluded []posting.Posting

	for _, p := range postings {
		if !includeClosed && utils.IsInactiveAccount(p.Account) {
			continue
		}
		k := holdingKey{account: p.Account, commodity: p.Commodity}
		grouped[k] = append(grouped[k], p)
		allIncluded = append(allIncluded, p)
	}

	keys := make([]holdingKey, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].account != keys[j].account {
			return keys[i].account < keys[j].account
		}
		return keys[i].commodity < keys[j].commodity
	})

	dc := config.DefaultCurrency()
	endOfAsOf := utils.EndOfDay(asOfDate)
	var asOfRate decimal.Decimal
	var hasAsOfRate bool
	if targetCurr != dc && db != nil {
		asOfRate, hasAsOfRate = service.GetRate(db, targetCurr, dc, endOfAsOf)
	}

	dust := decimal.NewFromFloat(0.0001)
	rows := make([]StatementRow, 0, len(keys))
	totalPurchase := decimal.Zero
	totalMarket := decimal.Zero

	for _, k := range keys {
		ps := grouped[k]
		units := decimal.Zero
		for _, p := range ps {
			units = units.Add(p.Quantity)
		}
		if units.Abs().LessThanOrEqual(dust) {
			continue
		}

		// Market value in targetCurr
		mkt := decimal.Zero
		if db != nil {
			mkt = service.MarketValueInCurrencyAt(db, ps, targetCurr, asOfDate)
		} else {
			for _, p := range ps {
				mkt = mkt.Add(p.MarketAmount)
			}
		}

		// Cost basis in targetCurr
		costDefault := accounting.CostBalance(ps)
		purchaseVal := costDefault
		if targetCurr != dc {
			if k.commodity == targetCurr {
				purchaseVal = units
			} else if hasAsOfRate && asOfRate.GreaterThan(decimal.Zero) {
				purchaseVal = costDefault.Div(asOfRate)
			}
		}

		var quote, nativeQuote decimal.Decimal
		nativeCurr := k.commodity
		if utils.IsCurrency(k.commodity) {
			nativeQuote = decimal.NewFromInt(1)
			quote = decimal.NewFromInt(1)
			if k.commodity != targetCurr && !units.IsZero() {
				quote = mkt.Div(units)
			}
		} else {
			if db != nil {
				up := service.GetUnitPrice(db, k.commodity, endOfAsOf)
				if np, nq, ok := service.GetNativeUnitPrice(db, k.commodity, endOfAsOf); ok {
					nativeQuote = np
					nativeCurr = nq
				} else {
					nativeQuote = up.Value
					nativeCurr = up.QuoteCommodity
				}
			}
			if !units.IsZero() {
				quote = mkt.Div(units)
			}
		}

		purchasePrice := decimal.Zero
		if !units.IsZero() {
			purchasePrice = purchaseVal.Div(units)
		}

		horizons := computeHorizonsForPostings(db, ps, targetCurr, specs, mkt, asOfDate)
		totalPurchase = totalPurchase.Add(purchaseVal)
		totalMarket = totalMarket.Add(mkt)

		rows = append(rows, StatementRow{
			ID:             k.account + "|" + k.commodity,
			Name:           k.account,
			Kind:           "holding",
			Account:        k.account,
			Commodity:      k.commodity,
			Shares:         units.Round(4),
			NativeQuote:    nativeQuote.Round(4),
			NativeCurrency: nativeCurr,
			Quote:          quote.Round(4),
			PurchasePrice:  purchasePrice.Round(4),
			PurchaseValue:  purchaseVal.Round(2),
			MarketValue:    mkt.Round(2),
			Horizons:       horizons,
		})
	}

	hundred := decimal.NewFromInt(100)
	for i := range rows {
		if totalMarket.GreaterThan(decimal.Zero) {
			pct, _ := rows[i].MarketValue.Mul(hundred).Div(totalMarket).Float64()
			rows[i].SharePct = math.Round(pct*10) / 10
		}
	}

	totalHorizons := computeHorizonsForPostings(db, allIncluded, targetCurr, specs, totalMarket, asOfDate)

	outRows := rows
	if groupBy == "tree" {
		outRows = buildAccountTreeRows(rows, totalMarket)
	} else if strings.HasPrefix(groupBy, "taxonomy:") {
		taxID := strings.TrimPrefix(groupBy, "taxonomy:")
		outRows = buildTaxonomyGroupRows(rows, taxID, totalMarket)
	} else {
		sort.Slice(outRows, func(i, j int) bool {
			return outRows[i].MarketValue.GreaterThan(outRows[j].MarketValue)
		})
	}

	return StatementResponse{
		AsOfDate:       utils.ToDate(asOfDate).Format("2006-01-02"),
		ReportCurrency: targetCurr,
		GroupBy:        groupBy,
		TotalPurchase:  totalPurchase.Round(2),
		TotalMarket:    totalMarket.Round(2),
		TotalHorizons:  totalHorizons,
		Rows:           outRows,
	}
}

func computeHorizonsForPostings(
	db *gorm.DB,
	ps []posting.Posting,
	targetCurr string,
	specs []horizonSpec,
	asOfMarket decimal.Decimal,
	asOfDate time.Time,
) map[string]HorizonMetric {
	if len(specs) == 0 || db == nil {
		return nil
	}
	dc := config.DefaultCurrency()
	useDefault := targetCurr == "" || targetCurr == dc
	eAsOf := utils.ToDate(asOfDate)
	out := make(map[string]HorizonMetric, len(specs))

	for _, spec := range specs {
		pastVal := service.MarketValueInCurrencyAt(db, ps, targetCurr, spec.StartDate)
		endVal := asOfMarket
		if !utils.ToDate(spec.EndDate).Equal(eAsOf) {
			endVal = service.MarketValueInCurrencyAt(db, ps, targetCurr, spec.EndDate)
		}

		netFlows := decimal.Zero
		for _, p := range ps {
			d := utils.ToDate(p.Date)
			if !d.After(spec.StartDate) || d.After(spec.EndDate) {
				continue
			}
			if service.IsCapitalGains(p) || service.IsInvestmentIncome(p) {
				continue
			}
			var flow decimal.Decimal
			if useDefault {
				flow = service.GetMarketPrice(db, p, p.Date)
			} else if p.Commodity == targetCurr {
				flow = p.Quantity
			} else if rate, ok := service.GetRate(db, targetCurr, dc, p.Date); ok && rate.GreaterThan(decimal.Zero) {
				flow = service.GetMarketPrice(db, p, p.Date).Div(rate)
			} else if np, nq, ok := service.GetNativeUnitPrice(db, p.Commodity, p.Date); ok && nq == targetCurr && !np.IsZero() {
				flow = p.Quantity.Mul(np)
			}
			netFlows = netFlows.Add(flow)
		}

		absPerf := endVal.Sub(pastVal).Sub(netFlows)
		var perfPctPtr *float64
		if pastVal.GreaterThan(decimal.Zero) {
			pf, _ := absPerf.Mul(decimal.NewFromInt(100)).Div(pastVal).Float64()
			r := math.Round(pf*100) / 100
			perfPctPtr = &r
		}

		var xirrPtr *float64
		if spec.NeedXIRR && spec.EndDate.Sub(spec.StartDate) >= 30*24*time.Hour {
			x := service.XIRRForRangeAt(db, ps, spec.StartDate, spec.EndDate, targetCurr)
			xf, _ := x.Float64()
			r := math.Round(xf*100) / 100
			xirrPtr = &r
		}

		out[spec.Key] = HorizonMetric{
			StartDate: spec.StartDate.Format("2006-01-02"),
			EndDate:   spec.EndDate.Format("2006-01-02"),
			PastValue: pastVal.Round(2),
			AbsPerf:   absPerf.Round(2),
			PerfPct:   perfPctPtr,
			XIRR:      xirrPtr,
		}
	}
	return out
}

func buildAccountTreeRows(holdings []StatementRow, totalMarket decimal.Decimal) []StatementRow {
	byAccount := make(map[string][]StatementRow)
	for _, h := range holdings {
		byAccount[h.Account] = append(byAccount[h.Account], h)
	}

	accounts := make([]string, 0, len(byAccount))
	for acc := range byAccount {
		accounts = append(accounts, acc)
	}
	sort.Strings(accounts)

	hundred := decimal.NewFromInt(100)
	out := make([]StatementRow, 0, len(accounts))
	for _, acc := range accounts {
		children := byAccount[acc]
		if len(children) == 1 {
			out = append(out, children[0])
			continue
		}
		purch := decimal.Zero
		mkt := decimal.Zero
		for _, ch := range children {
			purch = purch.Add(ch.PurchaseValue)
			mkt = mkt.Add(ch.MarketValue)
		}
		var sharePct float64
		if totalMarket.GreaterThan(decimal.Zero) {
			sf, _ := mkt.Mul(hundred).Div(totalMarket).Float64()
			sharePct = math.Round(sf*10) / 10
		}
		out = append(out, StatementRow{
			ID:            acc,
			Name:          acc,
			Kind:          "account",
			Account:       acc,
			PurchaseValue: purch.Round(2),
			MarketValue:   mkt.Round(2),
			SharePct:      sharePct,
			Horizons:      aggregateChildHorizons(children),
			Children:      children,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].MarketValue.GreaterThan(out[j].MarketValue)
	})
	return out
}

func aggregateChildHorizons(children []StatementRow) map[string]HorizonMetric {
	if len(children) == 0 {
		return nil
	}
	out := make(map[string]HorizonMetric)
	xirrWeightedSum := make(map[string]float64)
	xirrWeightTotal := make(map[string]float64)
	for _, ch := range children {
		w, _ := ch.MarketValue.Float64()
		if w <= 0 {
			w = 1
		}
		for k, hm := range ch.Horizons {
			agg, ok := out[k]
			if !ok {
				agg = HorizonMetric{StartDate: hm.StartDate, EndDate: hm.EndDate}
			}
			agg.PastValue = agg.PastValue.Add(hm.PastValue)
			agg.AbsPerf = agg.AbsPerf.Add(hm.AbsPerf)
			if hm.XIRR != nil {
				xirrWeightedSum[k] += (*hm.XIRR) * w
				xirrWeightTotal[k] += w
			}
			out[k] = agg
		}
	}
	hundred := decimal.NewFromInt(100)
	for k, agg := range out {
		if agg.PastValue.GreaterThan(decimal.Zero) {
			pf, _ := agg.AbsPerf.Mul(hundred).Div(agg.PastValue).Float64()
			r := math.Round(pf*100) / 100
			agg.PerfPct = &r
		}
		if wt := xirrWeightTotal[k]; wt > 0 {
			xr := math.Round((xirrWeightedSum[k]/wt)*100) / 100
			agg.XIRR = &xr
		}
		out[k] = agg
	}
	return out
}

type taxAssignmentRef struct {
	CategoryID string
	Assignment config.TaxonomyAssignmentConfig
}

func collectTaxAssignmentRefs(cats []config.TaxonomyCategoryConfig) []taxAssignmentRef {
	var refs []taxAssignmentRef
	for _, c := range cats {
		for _, a := range c.Assignments {
			refs = append(refs, taxAssignmentRef{CategoryID: c.ID, Assignment: a})
		}
		refs = append(refs, collectTaxAssignmentRefs(c.Children)...)
	}
	return refs
}

func resolveStatementHoldingAssignments(account, commodity string, refs []taxAssignmentRef) []taxAssignmentRef {
	var holdingMatches, commodityMatches, accountMatches []taxAssignmentRef
	longestPrefix := 0
	for _, r := range refs {
		acc := strings.TrimSpace(r.Assignment.Account)
		comm := strings.TrimSpace(r.Assignment.Commodity)
		switch {
		case acc != "" && comm != "":
			if acc == account && comm == commodity {
				holdingMatches = append(holdingMatches, r)
			}
		case acc == "" && comm != "":
			if comm == commodity {
				commodityMatches = append(commodityMatches, r)
			}
		case acc != "" && comm == "":
			prefix := strings.TrimSuffix(acc, "*")
			isMatch := acc == account || (strings.HasSuffix(acc, "*") && strings.HasPrefix(account, prefix)) || strings.HasPrefix(account, acc+":")
			if isMatch {
				if len(prefix) > longestPrefix {
					longestPrefix = len(prefix)
					accountMatches = []taxAssignmentRef{r}
				} else if len(prefix) == longestPrefix {
					accountMatches = append(accountMatches, r)
				}
			}
		}
	}
	if len(holdingMatches) > 0 {
		return holdingMatches
	}
	if len(commodityMatches) > 0 {
		return commodityMatches
	}
	return accountMatches
}

func scaleStatementRow(row StatementRow, weightPct float64, suffix string, totalMarket decimal.Decimal) StatementRow {
	frac := decimal.NewFromFloat(weightPct).Div(decimal.NewFromInt(100))
	scaled := row
	scaled.ID = row.ID + "|" + suffix
	scaled.Shares = row.Shares.Mul(frac).Round(4)
	scaled.PurchaseValue = row.PurchaseValue.Mul(frac).Round(2)
	scaled.MarketValue = row.MarketValue.Mul(frac).Round(2)
	if totalMarket.GreaterThan(decimal.Zero) {
		sf, _ := scaled.MarketValue.Mul(decimal.NewFromInt(100)).Div(totalMarket).Float64()
		scaled.SharePct = math.Round(sf*10) / 10
	}
	if len(row.Horizons) > 0 {
		sh := make(map[string]HorizonMetric, len(row.Horizons))
		for k, hm := range row.Horizons {
			sh[k] = HorizonMetric{
				StartDate: hm.StartDate,
				EndDate:   hm.EndDate,
				PastValue: hm.PastValue.Mul(frac).Round(2),
				AbsPerf:   hm.AbsPerf.Mul(frac).Round(2),
				PerfPct:   hm.PerfPct,
				XIRR:      hm.XIRR,
			}
		}
		scaled.Horizons = sh
	}
	return scaled
}

func buildTaxonomyGroupRows(holdings []StatementRow, taxID string, totalMarket decimal.Decimal) []StatementRow {
	var tax *config.TaxonomyConfig
	for i := range config.GetConfig().Taxonomies {
		if config.GetConfig().Taxonomies[i].ID == taxID {
			tax = &config.GetConfig().Taxonomies[i]
			break
		}
	}
	if tax == nil {
		return holdings
	}

	refs := collectTaxAssignmentRefs(tax.Categories)
	directByCat := make(map[string][]StatementRow)
	var unclassified []StatementRow

	for _, h := range holdings {
		matched := resolveStatementHoldingAssignments(h.Account, h.Commodity, refs)
		var totalW float64
		for _, m := range matched {
			if m.Assignment.Weight <= 0 {
				continue
			}
			totalW += m.Assignment.Weight
			directByCat[m.CategoryID] = append(directByCat[m.CategoryID], scaleStatementRow(h, m.Assignment.Weight, m.CategoryID, totalMarket))
		}
		if totalW < 99.9999 {
			rem := 100.0 - totalW
			unclassified = append(unclassified, scaleStatementRow(h, rem, "unclassified", totalMarket))
		}
	}

	hundred := decimal.NewFromInt(100)
	var buildCat func(cats []config.TaxonomyCategoryConfig) []StatementRow
	buildCat = func(cats []config.TaxonomyCategoryConfig) []StatementRow {
		out := make([]StatementRow, 0, len(cats))
		for _, c := range cats {
			children := make([]StatementRow, 0)
			children = append(children, buildCat(c.Children)...)
			children = append(children, directByCat[c.ID]...)
			if len(children) == 0 {
				continue
			}
			purch := decimal.Zero
			mkt := decimal.Zero
			for _, ch := range children {
				purch = purch.Add(ch.PurchaseValue)
				mkt = mkt.Add(ch.MarketValue)
			}
			var sharePct float64
			if totalMarket.GreaterThan(decimal.Zero) {
				sf, _ := mkt.Mul(hundred).Div(totalMarket).Float64()
				sharePct = math.Round(sf*10) / 10
			}
			out = append(out, StatementRow{
				ID:            "tax:" + c.ID,
				Name:          c.Name,
				Kind:          "group",
				Color:         c.Color,
				PurchaseValue: purch.Round(2),
				MarketValue:   mkt.Round(2),
				SharePct:      sharePct,
				Horizons:      aggregateChildHorizons(children),
				Children:      children,
			})
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].MarketValue.GreaterThan(out[j].MarketValue)
		})
		return out
	}

	res := buildCat(tax.Categories)
	if len(unclassified) > 0 {
		purch := decimal.Zero
		mkt := decimal.Zero
		for _, u := range unclassified {
			purch = purch.Add(u.PurchaseValue)
			mkt = mkt.Add(u.MarketValue)
		}
		var sharePct float64
		if totalMarket.GreaterThan(decimal.Zero) {
			sf, _ := mkt.Mul(hundred).Div(totalMarket).Float64()
			sharePct = math.Round(sf*10) / 10
		}
		res = append(res, StatementRow{
			ID:            "tax:__unclassified__",
			Name:          "Without Classification",
			Kind:          "group",
			Color:         "#94a3b8",
			PurchaseValue: purch.Round(2),
			MarketValue:   mkt.Round(2),
			SharePct:      sharePct,
			Horizons:      aggregateChildHorizons(unclassified),
			Children:      unclassified,
		})
	}
	return res
}

var _ = gin.H{}
