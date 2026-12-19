package server

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type ScheduleFAEntry struct {
	Account           string          `json:"account"`
	Commodity         string          `json:"commodity"`
	SourceCurrency    string          `json:"source_currency"`
	BaseCurrency      string          `json:"base_currency"`
	FirstAcquiredDate string          `json:"first_acquired_date"`
	InitialValue      decimal.Decimal `json:"initial_value"`
	PeakValue         decimal.Decimal `json:"peak_value"`
	PeakDate          string          `json:"peak_date"`
	ClosingValue      decimal.Decimal `json:"closing_value"`
	ClosingUnits      decimal.Decimal `json:"closing_units"`
	GrossProceeds     decimal.Decimal `json:"gross_proceeds"`
	GrossDividends    decimal.Decimal `json:"gross_dividends"`
}

type ScheduleFAResponse struct {
	CalendarYear   int               `json:"calendar_year"`
	AvailableYears []int             `json:"available_years"`
	BaseCurrency   string            `json:"base_currency"`
	PeriodStart    string            `json:"period_start"`
	PeriodEnd      string            `json:"period_end"`
	Entries        []ScheduleFAEntry `json:"entries"`
	TotalPeak      decimal.Decimal   `json:"total_peak"`
	TotalClosing   decimal.Decimal   `json:"total_closing"`
	TotalProceeds  decimal.Decimal   `json:"total_proceeds"`
	TotalDividends decimal.Decimal   `json:"total_dividends"`
}

func resolveForeignSourceCurrency(db *gorm.DB, commodityName, baseCurrency string) (string, bool) {
	baseUpper := strings.ToUpper(strings.TrimSpace(baseCurrency))
	if baseUpper == "" {
		baseUpper = "INR"
	}
	commUpper := strings.ToUpper(strings.TrimSpace(commodityName))
	if commUpper == "" || commUpper == baseUpper {
		return baseUpper, false
	}
	// Foreign currency cash holding (e.g. USD, EUR, GBP)
	if service.IsForeignCurrency(commUpper) {
		return commUpper, true
	}
	// Check latest price quote currency for security
	if priceRows, err := dbutil.Queries(db).ListPricesByCommodityDesc(context.Background(), dbutil.NullString(commodityName)); err == nil && len(priceRows) > 0 {
		q := strings.ToUpper(strings.TrimSpace(priceRows[0].QuoteCommodity.String))
		if q != "" && q != baseUpper {
			return q, true
		}
	}
	return baseUpper, false
}

// GetScheduleFA computes India Schedule FA (Calendar Year Jan 1 – Dec 31) disclosure metrics
// for all non-base-currency foreign holdings.
func GetScheduleFA(db *gorm.DB, year int, asOfDate time.Time) ScheduleFAResponse {
	baseCurrency := strings.ToUpper(strings.TrimSpace(config.DefaultCurrency()))
	if baseCurrency == "" {
		baseCurrency = "INR"
	}
	if year <= 0 {
		year = asOfDate.Year()
	}

	loc := config.TimeZone()
	calStart := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	calEnd := time.Date(year, time.December, 31, 23, 59, 59, 0, loc)
	effectiveEnd := calEnd
	if asOfDate.Before(effectiveEnd) {
		effectiveEnd = asOfDate
	}

	allAssets := query.Init(db).Like("Assets:%").UntilDate(effectiveEnd).All()
	yearSet := map[int]bool{year: true, asOfDate.Year(): true}
	for _, p := range allAssets {
		yearSet[p.Date.Year()] = true
	}
	availableYears := make([]int, 0, len(yearSet))
	for y := range yearSet {
		availableYears = append(availableYears, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(availableYears)))

	// Load dividend / interest postings in the calendar year
	incomePostings := query.Init(db).
		Like(investmentIncomeLikePatterns()...).
		Where("date >= ? AND date <= ?", calStart, effectiveEnd).
		All()

	grouped := lo.GroupBy(allAssets, func(p posting.Posting) accountCommodityKey {
		return accountCommodityKey{Account: p.Account, Commodity: p.Commodity}
	})

	keys := make([]accountCommodityKey, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Account != keys[j].Account {
			return keys[i].Account < keys[j].Account
		}
		return keys[i].Commodity < keys[j].Commodity
	})

	entries := make([]ScheduleFAEntry, 0)
	totalPeak := decimal.Zero
	totalClosing := decimal.Zero
	totalProceeds := decimal.Zero
	totalDividends := decimal.Zero

	// Count foreign commodities per account to avoid double-counting account-level dividends
	foreignCountByAccount := make(map[string]int)
	for _, key := range keys {
		if _, isForeign := resolveForeignSourceCurrency(db, key.Commodity, baseCurrency); isForeign {
			foreignCountByAccount[key.Account]++
		}
	}
	attributedIncomeIdx := make(map[int]bool)

	for _, key := range keys {
		ps := grouped[key]
		cgByTx := loadCapitalGainsByTx(db, ps)
		srcCurr, isForeign := resolveForeignSourceCurrency(db, key.Commodity, baseCurrency)
		if !isForeign {
			for _, cgs := range cgByTx {
				for _, cg := range cgs {
					c := strings.ToUpper(strings.TrimSpace(cg.Commodity))
					if c != "" && c != baseCurrency {
						srcCurr = c
						isForeign = true
						break
					}
				}
				if isForeign {
					break
				}
			}
		}
		if !isForeign {
			continue
		}

		sort.SliceStable(ps, func(i, j int) bool {
			if !ps[i].Date.Equal(ps[j].Date) {
				return ps[i].Date.Before(ps[j].Date)
			}
			return ps[i].ID < ps[j].ID
		})

		// Determine units held before calStart, first acquired date, and activity during year
		splitRatios := collectSplitTxRatios(db, ps)
		unitsBeforeYear := decimal.Zero
		firstAcquired := time.Time{}
		hadActivityInYear := false
		grossProceeds := decimal.Zero

		type preLot struct {
			qty  decimal.Decimal
			cost decimal.Decimal
		}
		var preLots []preLot
		for _, p := range ps {
			if _, isSplit := splitRatios[p.TransactionID]; isSplit {
				if p.Date.Before(calStart) {
					unitsBeforeYear = unitsBeforeYear.Add(p.Quantity)
					ratio := splitRatios[p.TransactionID]
					if ratio.GreaterThan(decimal.Zero) {
						for i := range preLots {
							preLots[i].qty = preLots[i].qty.Mul(ratio)
						}
					}
				} else if !p.Date.After(effectiveEnd) {
					hadActivityInYear = true
				}
				continue
			}
			if p.Quantity.GreaterThan(decimal.Zero) && firstAcquired.IsZero() {
				firstAcquired = p.Date
			}
			if p.Date.Before(calStart) {
				unitsBeforeYear = unitsBeforeYear.Add(p.Quantity)
				if p.Quantity.GreaterThan(decimal.Zero) {
					c := p.Amount.Abs()
					if c.IsZero() {
						c = service.GetPrice(db, key.Commodity, p.Quantity, p.Date)
					}
					preLots = append(preLots, preLot{qty: p.Quantity, cost: c})
				} else if p.Quantity.IsNegative() {
					remSell := p.Quantity.Abs()
					for i := 0; i < len(preLots) && remSell.GreaterThan(decimal.Zero); i++ {
						if !preLots[i].qty.GreaterThan(decimal.Zero) {
							continue
						}
						if preLots[i].qty.LessThanOrEqual(remSell) {
							remSell = remSell.Sub(preLots[i].qty)
							preLots[i].qty = decimal.Zero
							preLots[i].cost = decimal.Zero
						} else {
							frac := remSell.Div(preLots[i].qty)
							preLots[i].cost = preLots[i].cost.Sub(preLots[i].cost.Mul(frac))
							preLots[i].qty = preLots[i].qty.Sub(remSell)
							remSell = decimal.Zero
						}
					}
				}
			} else if !p.Date.After(effectiveEnd) {
				hadActivityInYear = true
				if p.Quantity.IsNegative() {
					// Sale proceeds in base currency
					proc := resolveSellProceeds(p, cgByTx).Abs()
					if proc.IsZero() {
						proc = service.GetPrice(db, key.Commodity, p.Quantity.Abs(), p.Date)
					}
					grossProceeds = grossProceeds.Add(proc)
				}
			}
		}

		if unitsBeforeYear.LessThanOrEqual(decimal.Zero) && !hadActivityInYear {
			continue
		}

		// Collect candidate valuation dates in the calendar year: calStart, posting dates, price dates, effectiveEnd
		dateMap := map[string]time.Time{
			calStart.Format("2006-01-02"):     calStart,
			effectiveEnd.Format("2006-01-02"): effectiveEnd,
		}
		for _, p := range ps {
			if !p.Date.Before(calStart) && !p.Date.After(effectiveEnd) {
				d := utils.ToDate(p.Date)
				dateMap[d.Format("2006-01-02")] = d
			}
		}
		priceDates, _ := dbutil.Queries(db).ListPriceDatesInRange(context.Background(), sqlcdb.ListPriceDatesInRangeParams{
			JsonArrayLength: dbutil.JSONStringArray([]string{key.Commodity, srcCurr}),
			Date:            dbutil.NullTime(calStart),
			Date_2:          dbutil.NullTime(effectiveEnd),
		})
		for _, d := range priceDates {
			if d.Valid {
				nd := utils.ToDate(d.Time)
				dateMap[nd.Format("2006-01-02")] = nd
			}
		}

		evalDates := make([]time.Time, 0, len(dateMap))
		for _, d := range dateMap {
			evalDates = append(evalDates, d)
		}
		sort.Slice(evalDates, func(i, j int) bool { return evalDates[i].Before(evalDates[j]) })

		valAt := func(units decimal.Decimal, dt time.Time) decimal.Decimal {
			if !units.GreaterThan(decimal.Zero) {
				return decimal.Zero
			}
			return service.GetPrice(db, key.Commodity, units, utils.EndOfDay(dt)).Round(2)
		}

		preCostBasis := decimal.Zero
		for _, lot := range preLots {
			if lot.qty.GreaterThan(decimal.Zero) {
				preCostBasis = preCostBasis.Add(lot.cost)
			}
		}

		initialVal := decimal.Zero
		if unitsBeforeYear.GreaterThan(decimal.Zero) {
			if preCostBasis.GreaterThan(decimal.Zero) {
				initialVal = preCostBasis.Round(2)
			} else {
				initialVal = valAt(unitsBeforeYear, calStart)
			}
		} else {
			// First purchase inside the calendar year
			for _, p := range ps {
				if !p.Date.Before(calStart) && p.Quantity.GreaterThan(decimal.Zero) {
					initialVal = p.Amount.Abs().Round(2)
					if initialVal.IsZero() {
						initialVal = valAt(p.Quantity, p.Date)
					}
					break
				}
			}
		}

		peakVal := decimal.Zero
		peakDate := calStart
		runningUnits := unitsBeforeYear
		pIdx := 0
		for pIdx < len(ps) && ps[pIdx].Date.Before(calStart) {
			pIdx++
		}

		closingVal := decimal.Zero
		closingUnits := runningUnits
		for _, dt := range evalDates {
			dayEnd := utils.EndOfDay(dt)
			for pIdx < len(ps) && !ps[pIdx].Date.After(dayEnd) {
				runningUnits = runningUnits.Add(ps[pIdx].Quantity)
				pIdx++
			}
			v := valAt(runningUnits, dt)
			if v.GreaterThan(peakVal) {
				peakVal = v
				peakDate = dt
			}
			closingVal = v
			closingUnits = runningUnits
		}

		// Match dividend/interest income for this account in calendar year without double-counting
		grossDividends := decimal.Zero
		multiForeignInAcc := foreignCountByAccount[key.Account] > 1
		commLower := strings.ToLower(key.Commodity)
		for incIdx, inc := range incomePostings {
			if attributedIncomeIdx[incIdx] {
				continue
			}
			mapped := investmentIncomeHoldingAccount(inc.Account)
			accMatch := mapped == key.Account || strings.HasPrefix(mapped, key.Account+":") ||
				strings.HasSuffix(key.Account, ":"+strings.TrimPrefix(mapped, "Assets:"))
			if !accMatch {
				continue
			}
			if multiForeignInAcc {
				// For multi-commodity foreign accounts, match by commodity ticker in account/payee/note
				haystack := strings.ToLower(inc.Account + " " + inc.Payee + " " + inc.Note)
				if !strings.Contains(haystack, commLower) {
					continue
				}
			}
			amt := inc.Amount.Neg()
			if amt.GreaterThan(decimal.Zero) {
				grossDividends = grossDividends.Add(amt)
				attributedIncomeIdx[incIdx] = true
			}
		}

		firstAcqStr := ""
		if !firstAcquired.IsZero() {
			firstAcqStr = firstAcquired.Format("2006-01-02")
		}

		entry := ScheduleFAEntry{
			Account:           key.Account,
			Commodity:         key.Commodity,
			SourceCurrency:    srcCurr,
			BaseCurrency:      baseCurrency,
			FirstAcquiredDate: firstAcqStr,
			InitialValue:      initialVal.Round(2),
			PeakValue:         peakVal.Round(2),
			PeakDate:          peakDate.Format("2006-01-02"),
			ClosingValue:      closingVal.Round(2),
			ClosingUnits:      closingUnits.Round(4),
			GrossProceeds:     grossProceeds.Round(2),
			GrossDividends:    grossDividends.Round(2),
		}
		entries = append(entries, entry)
		totalPeak = totalPeak.Add(entry.PeakValue)
		totalClosing = totalClosing.Add(entry.ClosingValue)
		totalProceeds = totalProceeds.Add(entry.GrossProceeds)
		totalDividends = totalDividends.Add(entry.GrossDividends)
	}

	return ScheduleFAResponse{
		CalendarYear:   year,
		AvailableYears: availableYears,
		BaseCurrency:   baseCurrency,
		PeriodStart:    calStart.Format("2006-01-02"),
		PeriodEnd:      effectiveEnd.Format("2006-01-02"),
		Entries:        entries,
		TotalPeak:      totalPeak.Round(2),
		TotalClosing:   totalClosing.Round(2),
		TotalProceeds:  totalProceeds.Round(2),
		TotalDividends: totalDividends.Round(2),
	}
}

func buildScheduleFACSV(resp ScheduleFAResponse) ([]string, [][]string) {
	headers := []string{
		"CalendarYear", "Account", "Commodity", "SourceCurrency", "BaseCurrency",
		"FirstAcquiredDate", "InitialValue", "PeakValue", "PeakDate",
		"ClosingValue", "ClosingUnits", "GrossProceeds", "GrossDividends",
	}
	rows := make([][]string, 0, len(resp.Entries))
	for _, e := range resp.Entries {
		rows = append(rows, []string{
			strconv.Itoa(resp.CalendarYear),
			e.Account,
			e.Commodity,
			e.SourceCurrency,
			e.BaseCurrency,
			e.FirstAcquiredDate,
			e.InitialValue.StringFixed(2),
			e.PeakValue.StringFixed(2),
			e.PeakDate,
			e.ClosingValue.StringFixed(2),
			e.ClosingUnits.StringFixed(4),
			e.GrossProceeds.StringFixed(2),
			e.GrossDividends.StringFixed(2),
		})
	}
	return headers, rows
}

func GetScheduleFAHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		year := 0
		if raw := strings.TrimSpace(c.Query("year")); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 1970 && parsed <= 2200 {
				year = parsed
			}
		}
		res := GetScheduleFA(db, year, asOfDate)
		if strings.EqualFold(c.Query("format"), "csv") {
			headers, rows := buildScheduleFACSV(res)
			var buf bytes.Buffer
			cw := csv.NewWriter(&buf)
			_ = cw.Write(headers)
			for _, r := range rows {
				_ = cw.Write(r)
			}
			cw.Flush()
			c.Header("Content-Type", "text/csv; charset=utf-8")
			c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="schedule_fa_%d.csv"`, res.CalendarYear))
			c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
			return
		}
		c.JSON(http.StatusOK, res)
	}
}
