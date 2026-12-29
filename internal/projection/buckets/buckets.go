package buckets

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
)

type BucketKey string

const (
	Bucket1       BucketKey = "b1"
	Bucket2       BucketKey = "b2"
	Bucket3       BucketKey = "b3"
	BucketExclude BucketKey = "exclude"
)

type RefillRule string

const (
	RefillOpportunistic RefillRule = "opportunistic"
	RefillAnnual        RefillRule = "annual"
	RefillThreshold     RefillRule = "threshold"
)

type Scenario string

const (
	ScenarioNormal    Scenario = "normal"
	ScenarioCrash     Scenario = "crash"
	ScenarioInflation Scenario = "inflation"
)

type Holding struct {
	ID         string    `json:"id"`
	Account    string    `json:"account"`
	Commodity  string    `json:"commodity"`
	Value      float64   `json:"value"`
	AutoBucket BucketKey `json:"auto_bucket"`
	Bucket     BucketKey `json:"bucket"`
	Hint       string    `json:"hint"`
}

type SimulationRequest struct {
	AnnualExpenses float64              `json:"annual_expenses"`
	InflationRate  float64              `json:"inflation_rate"`
	HorizonYears   int                  `json:"horizon_years"`
	B1TargetYears  float64              `json:"b1_target_years"`
	B2TargetYears  float64              `json:"b2_target_years"`
	B1Return       *float64             `json:"b1_return,omitempty"`
	B2Return       *float64             `json:"b2_return,omitempty"`
	B3Return       *float64             `json:"b3_return,omitempty"`
	RefillRule     RefillRule           `json:"refill_rule"`
	Scenario       Scenario             `json:"scenario"`
	Overrides      map[string]BucketKey `json:"overrides,omitempty"`
}

type YearRow struct {
	Year            int     `json:"year"`
	MarketRegime    string  `json:"market_regime"`
	EquityReturnPct float64 `json:"equity_return_pct"`
	Expense         float64 `json:"expense"`
	B1End           float64 `json:"b1_end"`
	B2End           float64 `json:"b2_end"`
	B3End           float64 `json:"b3_end"`
	TotalEnd        float64 `json:"total_end"`
	RefillAction    string  `json:"refill_action"`
	Shortfall       float64 `json:"shortfall"`
}

type SetupTransfer struct {
	From   BucketKey `json:"from"`
	To     BucketKey `json:"to"`
	Amount float64   `json:"amount"`
}

type SimulationResult struct {
	TotalCorpus       float64         `json:"total_corpus"`
	AnnualExpenses    float64         `json:"annual_expenses"`
	InflationRate     float64         `json:"inflation_rate"`
	CrashBufferYears  float64         `json:"crash_buffer_years"`
	TargetBufferYears float64         `json:"target_buffer_years"`
	SurvivedYears     int             `json:"survived_years"`
	EndCorpus         float64         `json:"end_corpus"`
	B1Current         float64         `json:"b1_current"`
	B2Current         float64         `json:"b2_current"`
	B3Current         float64         `json:"b3_current"`
	B1Target          float64         `json:"b1_target"`
	B2Target          float64         `json:"b2_target"`
	B3Target          float64         `json:"b3_target"`
	SetupTransfers    []SetupTransfer `json:"setup_transfers"`
	Schedule          []YearRow       `json:"schedule"`
}

func isValidBucket(b BucketKey) bool {
	return b == Bucket1 || b == Bucket2 || b == Bucket3 || b == BucketExclude
}

func isFutureDateStr(raw string, asOf time.Time) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	for _, layout := range []string{"2006-01-02", "2006-01"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.After(asOf)
		}
	}
	return false
}

func findCommodity(commodities []config.Commodity, name string) *config.Commodity {
	for i := range commodities {
		if commodities[i].Name == name {
			return &commodities[i]
		}
	}
	return nil
}

func findAccountAttr(accounts []config.Account, account string, getter func(config.Account) string) string {
	bestLen := -1
	bestVal := ""
	for _, a := range accounts {
		val := strings.TrimSpace(getter(a))
		if val == "" {
			continue
		}
		if a.Name == account || strings.HasPrefix(account, a.Name+":") {
			if len(a.Name) > bestLen {
				bestLen = len(a.Name)
				bestVal = val
			}
		}
	}
	return bestVal
}

func tokenizeForHeuristics(raw string) []string {
	var tokens []string
	var buf []rune
	flush := func() {
		if len(buf) > 0 {
			tokens = append(tokens, strings.ToLower(string(buf)))
			buf = buf[:0]
		}
	}
	runes := []rune(raw)
	for i, r := range runes {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAlphaNum {
			flush()
			continue
		}
		if len(buf) > 0 {
			prev := runes[i-1]
			prevLower := prev >= 'a' && prev <= 'z'
			currUpper := r >= 'A' && r <= 'Z'
			if prevLower && currUpper {
				flush()
			}
		}
		buf = append(buf, r)
	}
	flush()
	return tokens
}

func matchesHeuristic(account, commodity string, exactTokens, containsWords []string) bool {
	tokens := tokenizeForHeuristics(account + " " + commodity)
	for _, tok := range tokens {
		for _, exact := range exactTokens {
			if tok == exact {
				return true
			}
		}
		for _, sub := range containsWords {
			if strings.Contains(tok, sub) {
				return true
			}
		}
	}
	return false
}

// ClassifyHolding determines the default 3-bucket assignment for an (account, commodity) holding
// using Paisa's account liquidity, lock-in dates, commodity metadata, and name heuristics.
func ClassifyHolding(account, commodity string, asOf time.Time) (BucketKey, string) {
	cfg := config.GetConfig()
	liq := config.ClassifyAccountLiquidity(account)
	if liq == "illiquid" || liq == "primary_residence" {
		return BucketExclude, "Liquidity: " + liq
	}

	if accLockIn := findAccountAttr(cfg.Accounts, account, func(a config.Account) string { return a.LockInUntil }); isFutureDateStr(accLockIn, asOf) {
		return BucketExclude, "LockInUntil: " + accLockIn
	}

	comm := findCommodity(cfg.Commodities, commodity)
	if comm != nil && isFutureDateStr(comm.LockInUntil, asOf) {
		return BucketExclude, "LockInUntil: " + comm.LockInUntil
	}

	if liq == "liquid" {
		return Bucket1, "Liquidity: liquid"
	}

	if comm != nil {
		taxCat := strings.ToLower(string(comm.TaxCategory))
		if taxCat == string(config.Debt) || taxCat == string(config.ListedDebt) {
			return Bucket2, "TaxCategory: " + taxCat
		}
		if comm.MaturityDate != "" {
			return Bucket2, "MaturityDate: " + comm.MaturityDate
		}
		if taxCat == string(config.Equity) || taxCat == string(config.Equity65) || taxCat == string(config.UnlistedEquity) {
			return Bucket3, "TaxCategory: " + taxCat
		}
	}

	if accMaturity := findAccountAttr(cfg.Accounts, account, func(a config.Account) string { return a.MaturityDate }); accMaturity != "" {
		return Bucket2, "MaturityDate: " + accMaturity
	}

	if comm != nil && comm.Type == config.Stock {
		return Bucket3, "Type: " + string(comm.Type)
	}

	if matchesHeuristic(
		account,
		commodity,
		[]string{"liquid", "cash", "checking", "savings", "bank", "mmf", "overnight", "moneymarket"},
		[]string{"liquid", "overnight", "moneymarket"},
	) {
		return Bucket1, "Name heuristic: liquid"
	}
	if matchesHeuristic(
		account,
		commodity,
		[]string{"debt", "bond", "bonds", "gilt", "gilts", "fd", "deposit", "deposits", "fixed", "treasury", "tbill"},
		[]string{"debt", "bond", "gilt", "treasury", "fixeddeposit"},
	) {
		return Bucket2, "Name heuristic: debt"
	}

	if comm != nil && comm.Type != "" && comm.Type != config.Unknown {
		return Bucket3, "Type: " + string(comm.Type)
	}
	return Bucket3, "Default: growth"
}

// ApplyOverrides resolves each holding's effective bucket from overrides (by holding ID or account).
func ApplyOverrides(holdings []Holding, overrides map[string]BucketKey) []Holding {
	out := make([]Holding, len(holdings))
	for i, h := range holdings {
		out[i] = h
		if overrides != nil {
			if b, ok := overrides[h.ID]; ok && isValidBucket(b) {
				out[i].Bucket = b
				continue
			}
			if b, ok := overrides[h.Account]; ok && isValidBucket(b) {
				out[i].Bucket = b
				continue
			}
		}
		if !isValidBucket(out[i].Bucket) {
			out[i].Bucket = out[i].AutoBucket
		}
	}
	return out
}

func defaultReturnPtr(p *float64, fallback float64) *float64 {
	if p != nil {
		v := *p
		return &v
	}
	v := fallback
	return &v
}

func defaultAnnualExpenses() float64 {
	curr := strings.ToUpper(strings.TrimSpace(config.DefaultCurrency()))
	if curr == "" || curr == "INR" {
		return 1200000
	}
	return 60000
}

func normalizeRequest(req SimulationRequest) SimulationRequest {
	if req.HorizonYears <= 0 {
		req.HorizonYears = 30
	} else if req.HorizonYears > 60 {
		req.HorizonYears = 60
	}
	if req.B1TargetYears <= 0 {
		req.B1TargetYears = 2.0
	}
	if req.B2TargetYears <= 0 {
		req.B2TargetYears = 5.0
	}
	req.B1Return = defaultReturnPtr(req.B1Return, 4.0)
	req.B2Return = defaultReturnPtr(req.B2Return, 7.0)
	req.B3Return = defaultReturnPtr(req.B3Return, 11.5)
	if req.InflationRate <= 0 {
		req.InflationRate = 6.0
	}
	if req.Scenario == ScenarioInflation && req.InflationRate < 8.5 {
		req.InflationRate = 8.5
	}
	if req.RefillRule != RefillOpportunistic && req.RefillRule != RefillAnnual && req.RefillRule != RefillThreshold {
		req.RefillRule = RefillOpportunistic
	}
	if req.Scenario != ScenarioNormal && req.Scenario != ScenarioCrash && req.Scenario != ScenarioInflation {
		req.Scenario = ScenarioNormal
	}
	return req
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func computeSetupTransfers(b1Init, b2Init, b3Init, b1Target, b2Target float64) []SetupTransfer {
	curB1, curB2, curB3 := b1Init, b2Init, b3Init
	var transfers []SetupTransfer
	addTransfer := func(from, to BucketKey, amt float64) {
		if amt > 1 {
			transfers = append(transfers, SetupTransfer{From: from, To: to, Amount: round2(amt)})
		}
	}

	// Fund B1 deficit from available B2 first, then remaining deficit from available B3.
	if curB1 < b1Target {
		need := b1Target - curB1
		fromB2 := math.Min(curB2, need)
		if fromB2 > 1 {
			curB2 -= fromB2
			curB1 += fromB2
			need -= fromB2
			addTransfer(Bucket2, Bucket1, fromB2)
		}
		if need > 1 && curB3 > 0 {
			fromB3 := math.Min(curB3, need)
			if fromB3 > 1 {
				curB3 -= fromB3
				curB1 += fromB3
				addTransfer(Bucket3, Bucket1, fromB3)
			}
		}
	}

	// Fund B2 deficit (including replenishment after B2->B1 outflow) from B1 surplus first, then B3.
	if curB2 < b2Target {
		need := b2Target - curB2
		b1Surplus := math.Max(0, curB1-b1Target)
		if b1Surplus > 1 {
			fromB1 := math.Min(b1Surplus, need)
			if fromB1 > 1 {
				curB1 -= fromB1
				curB2 += fromB1
				need -= fromB1
				addTransfer(Bucket1, Bucket2, fromB1)
			}
		}
		if need > 1 && curB3 > 0 {
			fromB3 := math.Min(curB3, need)
			if fromB3 > 1 {
				curB3 -= fromB3
				curB2 += fromB3
				addTransfer(Bucket3, Bucket2, fromB3)
			}
		}
	}

	return transfers
}

// Simulate runs the multi-year 3-bucket withdrawal and refill simulation.
func Simulate(holdings []Holding, rawReq SimulationRequest) SimulationResult {
	req := normalizeRequest(rawReq)
	resolved := ApplyOverrides(holdings, req.Overrides)

	var b1Init, b2Init, b3Init float64
	for _, h := range resolved {
		switch h.Bucket {
		case Bucket1:
			b1Init += h.Value
		case Bucket2:
			b2Init += h.Value
		case Bucket3:
			b3Init += h.Value
		}
	}
	totalCorpus := b1Init + b2Init + b3Init

	annualExp0 := req.AnnualExpenses
	if annualExp0 <= 0 {
		annualExp0 = defaultAnnualExpenses()
	}

	b1Target := annualExp0 * req.B1TargetYears
	b2Target := annualExp0 * req.B2TargetYears
	b3Target := math.Max(0, totalCorpus-b1Target-b2Target)
	transfers := computeSetupTransfers(b1Init, b2Init, b3Init, b1Target, b2Target)

	inflation := req.InflationRate / 100.0
	b1Ret := *req.B1Return / 100.0
	b2Ret := *req.B2Return / 100.0
	b3BaseRet := *req.B3Return / 100.0

	b1, b2, b3 := b1Init, b2Init, b3Init
	schedule := make([]YearRow, 0, req.HorizonYears)
	survivedYears := 0
	depleted := false

	for yr := 1; yr <= req.HorizonYears; yr++ {
		exp := annualExp0 * math.Pow(1+inflation, float64(yr-1))
		eqRet := b3BaseRet
		regime := fmt.Sprintf("Normal (%+.1f%%)", eqRet*100)

		if req.Scenario == ScenarioCrash {
			switch yr {
			case 1:
				eqRet = -0.25
				regime = "Crash (-25.0%)"
			case 2:
				eqRet = -0.10
				regime = "Bear (-10.0%)"
			case 3:
				eqRet = 0.18
				regime = "Rebound (+18.0%)"
			}
		}

		b1 *= (1 + b1Ret)
		b2 *= (1 + b2Ret)
		b3 *= (1 + eqRet)

		rem := exp
		fromB1 := math.Min(b1, rem)
		b1 -= fromB1
		rem -= fromB1
		if rem > 0 {
			fromB2 := math.Min(b2, rem)
			b2 -= fromB2
			rem -= fromB2
		}
		fromB3 := 0.0
		if rem > 0 {
			fromB3 = math.Min(b3, rem)
			b3 -= fromB3
			rem -= fromB3
		}
		if !depleted {
			if rem <= 1 {
				survivedYears = yr
			} else {
				depleted = true
			}
		}

		var actions []string
		b1TargetYr := exp * req.B1TargetYears
		b2TargetYr := exp * req.B2TargetYears

		shouldRefillB1 := b1 < b1TargetYr
		if req.RefillRule == RefillThreshold {
			shouldRefillB1 = b1 < exp
		}
		if shouldRefillB1 && b2 > 0 {
			xfer := math.Min(b2, b1TargetYr-b1)
			if xfer > 1 {
				b2 -= xfer
				b1 += xfer
				actions = append(actions, "B2→B1")
			}
		}

		allowB3Sell := eqRet >= 0.08
		if req.RefillRule == RefillAnnual {
			allowB3Sell = true
		}
		if allowB3Sell && b2 < b2TargetYr && b3 > 0 {
			xfer2 := math.Min(b3, b2TargetYr-b2)
			if xfer2 > 1 {
				b3 -= xfer2
				b2 += xfer2
				actions = append(actions, "B3→B2")
			}
		} else if eqRet < 0 && b3 > 0 && fromB3 <= 1 {
			actions = append(actions, "B3 Protected")
		}
		if fromB3 > 1 {
			actions = append(actions, "B3 Drawdown")
		}

		action := "Hold"
		if len(actions) > 0 {
			action = strings.Join(actions, ", ")
		}

		schedule = append(schedule, YearRow{
			Year:            yr,
			MarketRegime:    regime,
			EquityReturnPct: round2(eqRet * 100),
			Expense:         round2(exp),
			B1End:           round2(b1),
			B2End:           round2(b2),
			B3End:           round2(b3),
			TotalEnd:        round2(b1 + b2 + b3),
			RefillAction:    action,
			Shortfall:       round2(rem),
		})
	}

	endCorpus := 0.0
	if len(schedule) > 0 {
		endCorpus = schedule[len(schedule)-1].TotalEnd
	}

	return SimulationResult{
		TotalCorpus:       round2(totalCorpus),
		AnnualExpenses:    round2(annualExp0),
		InflationRate:     round2(req.InflationRate),
		CrashBufferYears:  round2((b1Init + b2Init) / annualExp0),
		TargetBufferYears: round2(req.B1TargetYears + req.B2TargetYears),
		SurvivedYears:     survivedYears,
		EndCorpus:         round2(endCorpus),
		B1Current:         round2(b1Init),
		B2Current:         round2(b2Init),
		B3Current:         round2(b3Init),
		B1Target:          round2(b1Target),
		B2Target:          round2(b2Target),
		B3Target:          round2(b3Target),
		SetupTransfers:    transfers,
		Schedule:          schedule,
	}
}
