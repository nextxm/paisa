package server

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// PortfolioTrade represents a single FIFO/SpecID-matched round-trip (closed) or open lot trade.
type PortfolioTrade struct {
	Account     string          `json:"account"`
	Commodity   string          `json:"commodity"`
	Status      string          `json:"status"` // "closed" | "open"
	EntryDate   string          `json:"entry_date"`
	ExitDate    string          `json:"exit_date,omitempty"`
	HoldingDays int             `json:"holding_days"`
	Units       decimal.Decimal `json:"units"`
	EntryPrice  decimal.Decimal `json:"entry_price"`
	ExitPrice   decimal.Decimal `json:"exit_price"`
	CostBasis   decimal.Decimal `json:"cost_basis"`
	Proceeds    decimal.Decimal `json:"proceeds"`
	NetPnL      decimal.Decimal `json:"net_pnl"`
	ReturnPct   float64         `json:"return_pct"`
	MatchMethod string          `json:"match_method,omitempty"`
}

// PortfolioTradesSummary aggregates trade counts, win rate, holding period, and P&L.
type PortfolioTradesSummary struct {
	TotalTrades    int             `json:"total_trades"`
	ClosedTrades   int             `json:"closed_trades"`
	OpenTrades     int             `json:"open_trades"`
	WinningClosed  int             `json:"winning_closed"`
	WinRatePct     float64         `json:"win_rate_pct"`
	AvgHoldingDays float64         `json:"avg_holding_days"`
	RealizedPnL    decimal.Decimal `json:"realized_pnl"`
	UnrealizedPnL  decimal.Decimal `json:"unrealized_pnl"`
	TotalPnL       decimal.Decimal `json:"total_pnl"`
}

// PortfolioTradesResponse is returned by GET /api/gain/trades.
type PortfolioTradesResponse struct {
	Summary PortfolioTradesSummary `json:"summary"`
	Trades  []PortfolioTrade       `json:"trades"`
}

// GetPortfolioTradesAsOf pairs buys and sells (FIFO/SpecID) across non-checking investment
// accounts up to asOfDate into closed and open trades.
func GetPortfolioTradesAsOf(db *gorm.DB, asOfDate time.Time, includeClosed bool, startDate ...*time.Time) PortfolioTradesResponse {
	postings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	res := computePortfolioTradesFromPostings(db, postings, asOfDate, includeClosed)
	if len(startDate) > 0 && startDate[0] != nil {
		return filterTradesByStartDate(res, *startDate[0])
	}
	return res
}

func filterTradesByStartDate(res PortfolioTradesResponse, startDate time.Time) PortfolioTradesResponse {
	startStr := utils.ToDate(startDate).Format("2006-01-02")
	filtered := make([]PortfolioTrade, 0, len(res.Trades))
	for _, tr := range res.Trades {
		if tr.Status == "closed" && tr.ExitDate < startStr {
			continue
		}
		filtered = append(filtered, tr)
	}
	return PortfolioTradesResponse{
		Summary: summarizePortfolioTrades(filtered),
		Trades:  filtered,
	}
}

// ConvertTradesToCurrency converts trade monetary amounts into reportCurrency using the
// asOfDate exchange rate when reportCurrency differs from the configured default currency.
func ConvertTradesToCurrency(db *gorm.DB, res PortfolioTradesResponse, reportCurrency string, asOfDate time.Time) PortfolioTradesResponse {
	target := strings.TrimSpace(reportCurrency)
	dc := config.DefaultCurrency()
	if target == "" || target == dc || db == nil {
		return res
	}
	rate, ok := service.GetRate(db, target, dc, utils.EndOfDay(asOfDate))
	if !ok || !rate.GreaterThan(decimal.Zero) {
		return res
	}
	converted := make([]PortfolioTrade, len(res.Trades))
	for i, tr := range res.Trades {
		tr.EntryPrice = tr.EntryPrice.Div(rate).Round(4)
		tr.ExitPrice = tr.ExitPrice.Div(rate).Round(4)
		tr.CostBasis = tr.CostBasis.Div(rate).Round(2)
		tr.Proceeds = tr.Proceeds.Div(rate).Round(2)
		tr.NetPnL = tr.NetPnL.Div(rate).Round(2)
		converted[i] = tr
	}
	return PortfolioTradesResponse{
		Summary: summarizePortfolioTrades(converted),
		Trades:  converted,
	}
}

func computePortfolioTradesFromPostings(
	db *gorm.DB,
	postings []posting.Posting,
	asOfDate time.Time,
	includeClosed bool,
) PortfolioTradesResponse {
	type groupKey struct {
		account   string
		commodity string
	}
	grouped := make(map[groupKey][]posting.Posting)
	for _, p := range postings {
		if utils.IsCheckingAccount(p.Account) || utils.IsCurrency(p.Commodity) || p.Quantity.IsZero() {
			continue
		}
		if !includeClosed && utils.IsInactiveAccount(p.Account) {
			continue
		}
		k := groupKey{account: p.Account, commodity: p.Commodity}
		grouped[k] = append(grouped[k], p)
	}

	trades := make([]PortfolioTrade, 0)
	dust := decimal.NewFromFloat(0.0001)
	hundred := decimal.NewFromInt(100)

	keys := make([]groupKey, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].account != keys[j].account {
			return keys[i].account < keys[j].account
		}
		return keys[i].commodity < keys[j].commodity
	})

	for _, k := range keys {
		sorted := make([]posting.Posting, len(grouped[k]))
		copy(sorted, grouped[k])
		sort.SliceStable(sorted, func(i, j int) bool {
			if !sorted[i].Date.Equal(sorted[j].Date) {
				return sorted[i].Date.Before(sorted[j].Date)
			}
			return sorted[i].ID < sorted[j].ID
		})

		splitRatios := collectSplitTxRatios(db, sorted)
		cgByTx := loadCapitalGainsByTx(db, sorted)
		appliedSplits := make(map[string]bool)
		var available []posting.Posting

		for _, p := range sorted {
			if ratio, isSplit := splitRatios[p.TransactionID]; isSplit {
				if !appliedSplits[p.TransactionID] {
					available = applySplitToLots(available, ratio)
					appliedSplits[p.TransactionID] = true
				}
				continue
			}

			if p.Quantity.GreaterThan(decimal.Zero) {
				available = append(available, p)
				continue
			}

			sellQty := p.Quantity.Neg()
			sellUnitPrice := resolveSellUnitPrice(p, cgByTx)
			if len(cgByTx[p.TransactionID]) == 0 && sellUnitPrice.IsZero() && !p.Amount.IsZero() && sellQty.GreaterThan(decimal.Zero) {
				sellUnitPrice = p.Amount.Abs().Div(sellQty)
			}

			var matched []matchedLotSlice
			matched, available = matchSellAgainstLots(available, p, sellQty)
			for _, m := range matched {
				if m.Quantity.LessThanOrEqual(dust) {
					continue
				}
				entryPrice := m.Lot.Price()
				costBasis := entryPrice.Mul(m.Quantity).Round(2)
				proceeds := sellUnitPrice.Mul(m.Quantity).Round(2)
				pnl := proceeds.Sub(costBasis).Round(2)
				retPct := 0.0
				if costBasis.GreaterThan(decimal.Zero) {
					rf, _ := pnl.Mul(hundred).Div(costBasis).Float64()
					retPct = math.Round(rf*100) / 100
				}
				days := int(p.Date.Sub(m.Lot.Date).Hours() / 24)
				if days < 0 {
					days = 0
				}
				trades = append(trades, PortfolioTrade{
					Account:     k.account,
					Commodity:   k.commodity,
					Status:      "closed",
					EntryDate:   m.Lot.Date.Format("2006-01-02"),
					ExitDate:    p.Date.Format("2006-01-02"),
					HoldingDays: days,
					Units:       m.Quantity.Round(4),
					EntryPrice:  entryPrice.Round(4),
					ExitPrice:   sellUnitPrice.Round(4),
					CostBasis:   costBasis,
					Proceeds:    proceeds,
					NetPnL:      pnl,
					ReturnPct:   retPct,
					MatchMethod: m.MatchMethod,
				})
			}
		}

		if len(available) == 0 {
			continue
		}
		var currentPrice decimal.Decimal
		if db != nil {
			currentPrice = service.GetUnitPrice(db, k.commodity, asOfDate).Value
		}

		for _, lot := range available {
			if lot.Quantity.LessThanOrEqual(dust) {
				continue
			}
			entryPrice := lot.Price()
			costBasis := lot.Amount
			if costBasis.IsZero() && !entryPrice.IsZero() {
				costBasis = entryPrice.Mul(lot.Quantity)
			}
			costBasis = costBasis.Round(2)
			exitPrice := currentPrice
			if exitPrice.IsZero() && !lot.MarketAmount.IsZero() {
				exitPrice = lot.MarketAmount.Div(lot.Quantity)
			}
			marketVal := exitPrice.Mul(lot.Quantity).Round(2)
			pnl := marketVal.Sub(costBasis).Round(2)
			retPct := 0.0
			if costBasis.GreaterThan(decimal.Zero) {
				rf, _ := pnl.Mul(hundred).Div(costBasis).Float64()
				retPct = math.Round(rf*100) / 100
			}
			days := int(asOfDate.Sub(lot.Date).Hours() / 24)
			if days < 0 {
				days = 0
			}
			trades = append(trades, PortfolioTrade{
				Account:     k.account,
				Commodity:   k.commodity,
				Status:      "open",
				EntryDate:   lot.Date.Format("2006-01-02"),
				HoldingDays: days,
				Units:       lot.Quantity.Round(4),
				EntryPrice:  entryPrice.Round(4),
				ExitPrice:   exitPrice.Round(4),
				CostBasis:   costBasis,
				Proceeds:    marketVal,
				NetPnL:      pnl,
				ReturnPct:   retPct,
			})
		}
	}

	sort.SliceStable(trades, func(i, j int) bool {
		di := trades[i].ExitDate
		if di == "" {
			di = trades[i].EntryDate
		}
		dj := trades[j].ExitDate
		if dj == "" {
			dj = trades[j].EntryDate
		}
		if di != dj {
			return di > dj
		}
		if trades[i].Account != trades[j].Account {
			return trades[i].Account < trades[j].Account
		}
		return trades[i].Commodity < trades[j].Commodity
	})

	return PortfolioTradesResponse{
		Summary: summarizePortfolioTrades(trades),
		Trades:  trades,
	}
}

func summarizePortfolioTrades(trades []PortfolioTrade) PortfolioTradesSummary {
	summary := PortfolioTradesSummary{
		TotalTrades:   len(trades),
		RealizedPnL:   decimal.Zero,
		UnrealizedPnL: decimal.Zero,
		TotalPnL:      decimal.Zero,
	}
	totalDays := 0
	for _, tr := range trades {
		totalDays += tr.HoldingDays
		if tr.Status == "closed" {
			summary.ClosedTrades++
			summary.RealizedPnL = summary.RealizedPnL.Add(tr.NetPnL)
			if tr.NetPnL.GreaterThan(decimal.Zero) {
				summary.WinningClosed++
			}
		} else {
			summary.OpenTrades++
			summary.UnrealizedPnL = summary.UnrealizedPnL.Add(tr.NetPnL)
		}
	}
	summary.TotalPnL = summary.RealizedPnL.Add(summary.UnrealizedPnL)
	if summary.ClosedTrades > 0 {
		summary.WinRatePct = math.Round((float64(summary.WinningClosed)/float64(summary.ClosedTrades))*1000) / 10
	}
	if summary.TotalTrades > 0 {
		summary.AvgHoldingDays = math.Round((float64(totalDays)/float64(summary.TotalTrades))*10) / 10
	}
	return summary
}
