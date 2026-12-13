package server

import (
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type PolicyRenewalStatus struct {
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	CoverAmount   decimal.Decimal `json:"cover_amount"`
	RenewalDate   string          `json:"renewal_date,omitempty"`
	DaysRemaining *int            `json:"days_remaining,omitempty"`
	Status        string          `json:"status"` // "active" | "renewing_soon" | "expired"
}

type ProtectionChecklistResponse struct {
	AsOfDate                string                `json:"as_of_date"`
	TermLifeCover           decimal.Decimal       `json:"term_life_cover"`
	RecommendedTermLife     decimal.Decimal       `json:"recommended_term_life"`
	TermLifeGap             decimal.Decimal       `json:"term_life_gap"`
	TermLifeAdequate        bool                  `json:"term_life_adequate"`
	HealthCover             decimal.Decimal       `json:"health_cover"`
	RecommendedHealthCover  decimal.Decimal       `json:"recommended_health_cover"`
	HealthCoverAdequate     bool                  `json:"health_cover_adequate"`
	Policies                []PolicyRenewalStatus `json:"policies"`
	VerifiedNomineeCount    int                   `json:"verified_nominee_count"`
	TotalActiveAssetCount   int                   `json:"total_active_asset_count"`
	UnverifiedNomineeSample []string              `json:"unverified_nominee_accounts"`
	ReadinessScore          int                   `json:"readiness_score"`
}

func GetProtectionChecklistAsOf(db *gorm.DB, asOfDate time.Time) ProtectionChecklistResponse {
	cfg := config.GetConfig()
	prot := cfg.Protection

	// Estimate annual income & liabilities for recommended Term Life (12x income + liabilities)
	sc := GetFinancialHealthScorecardAsOf(db, asOfDate)
	recTerm := sc.AnnualIncome.Mul(decimal.NewFromInt(12)).Add(sc.TotalLiabilities).Round(0)
	recHealth := decimal.NewFromInt(1000000) // ₹10L baseline
	if sc.AnnualIncome.GreaterThan(decimal.NewFromInt(2000000)) {
		recHealth = decimal.NewFromInt(1500000) // ₹15L for higher income households
	}

	termCover := decimal.NewFromFloat(prot.TermLifeCover)
	healthCover := decimal.NewFromFloat(prot.HealthCover)
	policyTermSum := decimal.Zero
	policyHealthSum := decimal.Zero

	policies := make([]PolicyRenewalStatus, 0, len(prot.Policies))
	for _, pol := range prot.Policies {
		cov := decimal.NewFromFloat(pol.CoverAmount)
		if pol.Type == "term_life" {
			policyTermSum = policyTermSum.Add(cov)
		} else if pol.Type == "health" {
			policyHealthSum = policyHealthSum.Add(cov)
		}

		status := "active"
		var daysPtr *int
		if trimmed := strings.TrimSpace(pol.RenewalDate); trimmed != "" {
			if dt, err := time.Parse("2006-01-02", trimmed); err == nil {
				days := int(dt.Sub(asOfDate).Hours() / 24)
				daysPtr = &days
				if days < 0 {
					status = "expired"
				} else if days <= 60 {
					status = "renewing_soon"
				}
			}
		}
		policies = append(policies, PolicyRenewalStatus{
			Name:          pol.Name,
			Type:          pol.Type,
			CoverAmount:   cov.Round(2),
			RenewalDate:   pol.RenewalDate,
			DaysRemaining: daysPtr,
			Status:        status,
		})
	}

	if policyTermSum.GreaterThan(termCover) {
		termCover = policyTermSum
	}
	if policyHealthSum.GreaterThan(healthCover) {
		healthCover = policyHealthSum
	}

	termGap := recTerm.Sub(termCover)
	if termGap.IsNegative() {
		termGap = decimal.Zero
	}
	termAdequate := !recTerm.GreaterThan(decimal.Zero) || termCover.GreaterThanOrEqual(recTerm)
	healthAdequate := healthCover.GreaterThanOrEqual(recHealth)

	// Nominee audit across active positive-balance Assets:% accounts
	assetPostings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	assetPostings = service.PopulateMarketPriceAt(db, assetPostings, asOfDate)
	byAcc := lo.GroupBy(assetPostings, func(p posting.Posting) string { return p.Account })

	isNomineeVerified := func(acc string) bool {
		for _, ac := range cfg.Accounts {
			if ac.NomineeVerified != nil && *ac.NomineeVerified {
				if ac.Name == acc || utils.MatchAccount(acc, ac.Name) {
					return true
				}
			}
		}
		return false
	}

	verifiedCount := 0
	totalActive := 0
	unverified := make([]string, 0)
	for _, acc := range utils.SortedKeys(byAcc) {
		if utils.IsInactiveAccount(acc) {
			continue
		}
		if !accounting.CurrentBalance(byAcc[acc]).GreaterThan(decimal.Zero) {
			continue
		}
		totalActive++
		if isNomineeVerified(acc) {
			verifiedCount++
		} else {
			unverified = append(unverified, acc)
		}
	}

	// Readiness Score (0–100): 40 pts term life, 30 pts health, 30 pts nominee verification
	score := 0
	if termAdequate {
		score += 40
	} else if termCover.GreaterThan(decimal.Zero) && recTerm.GreaterThan(decimal.Zero) {
		frac := termCover.Div(recTerm).InexactFloat64()
		if frac > 1 {
			frac = 1
		}
		score += int(40 * frac)
	}
	if healthAdequate {
		score += 30
	} else if healthCover.GreaterThan(decimal.Zero) {
		frac := healthCover.Div(recHealth).InexactFloat64()
		if frac > 1 {
			frac = 1
		}
		score += int(30 * frac)
	}
	if totalActive == 0 {
		score += 30
	} else {
		score += int(30.0 * float64(verifiedCount) / float64(totalActive))
	}

	return ProtectionChecklistResponse{
		AsOfDate:                asOfDate.Format("2006-01-02"),
		TermLifeCover:           termCover.Round(2),
		RecommendedTermLife:     recTerm.Round(2),
		TermLifeGap:             termGap.Round(2),
		TermLifeAdequate:        termAdequate,
		HealthCover:             healthCover.Round(2),
		RecommendedHealthCover:  recHealth.Round(2),
		HealthCoverAdequate:     healthAdequate,
		Policies:                policies,
		VerifiedNomineeCount:    verifiedCount,
		TotalActiveAssetCount:   totalActive,
		UnverifiedNomineeSample: unverified,
		ReadinessScore:          score,
	}
}
