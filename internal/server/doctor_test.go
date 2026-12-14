package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/duplicate_suppression"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makePosting is a test helper that creates a posting row with the given fields.
func makePosting(id uint, account string, amount float64, date string, payee string) posting.Posting {
	t, _ := time.Parse("2006-01-02", date)
	return posting.Posting{
		ID:        id,
		Account:   account,
		Amount:    decimal.NewFromFloat(amount),
		Quantity:  decimal.NewFromFloat(amount),
		Commodity: "INR",
		Date:      t,
		Payee:     payee,
	}
}

// ---------------------------------------------------------------------------
// Duplicate detection
// ---------------------------------------------------------------------------

func TestDetectDuplicates_SameAmountSameDateSameAccount(t *testing.T) {
	db := openTestDB(t)

	// Insert two postings with the same amount, account, and date.
	p1 := makePosting(1, "Expenses:Food", 500.0, "2024-01-10", "Restaurant A")
	p2 := makePosting(2, "Expenses:Food", 500.0, "2024-01-10", "Restaurant A")
	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)

	pairs := DetectDuplicates(db)
	require.Len(t, pairs, 1)
	// Same date + same payee: 0.5 (amount) + 0.2 (date=0 days) + 0.2 (payee) = 0.9
	assert.GreaterOrEqual(t, pairs[0].Confidence, 0.8)
}

func TestDetectDuplicates_SameAmountWithinTwoDays(t *testing.T) {
	db := openTestDB(t)

	p1 := makePosting(1, "Expenses:Food", 500.0, "2024-01-10", "Shop")
	p2 := makePosting(2, "Expenses:Food", 500.0, "2024-01-12", "Shop")
	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)

	pairs := DetectDuplicates(db)
	require.Len(t, pairs, 1)
	assert.Greater(t, pairs[0].Confidence, 0.0)
}

func TestDetectDuplicates_SameAmountBeyondTwoDays(t *testing.T) {
	db := openTestDB(t)

	p1 := makePosting(1, "Expenses:Food", 500.0, "2024-01-10", "Shop")
	p2 := makePosting(2, "Expenses:Food", 500.0, "2024-01-15", "Shop")
	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)

	pairs := DetectDuplicates(db)
	assert.Empty(t, pairs)
}

func TestDetectDuplicates_DifferentAccountsNotFlagged(t *testing.T) {
	db := openTestDB(t)

	p1 := makePosting(1, "Expenses:Food", 500.0, "2024-01-10", "Shop")
	p2 := makePosting(2, "Expenses:Transport", 500.0, "2024-01-10", "Shop")
	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)

	pairs := DetectDuplicates(db)
	assert.Empty(t, pairs)
}

func TestDetectDuplicates_SuppressedPairExcluded(t *testing.T) {
	db := openTestDB(t)

	p1 := makePosting(1, "Expenses:Food", 500.0, "2024-01-10", "Shop")
	p2 := makePosting(2, "Expenses:Food", 500.0, "2024-01-10", "Shop")
	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)

	// Suppress the pair.
	require.NoError(t, db.Create(&duplicate_suppression.DuplicateSuppression{
		PostingID1: 1,
		PostingID2: 2,
		CreatedAt:  time.Now(),
	}).Error)

	pairs := DetectDuplicates(db)
	assert.Empty(t, pairs)
}

func TestDetectDuplicates_SortedByConfidenceDescending(t *testing.T) {
	db := openTestDB(t)

	// Pair A: same date → higher confidence.
	a1 := makePosting(1, "Expenses:Food", 100.0, "2024-01-10", "X")
	a2 := makePosting(2, "Expenses:Food", 100.0, "2024-01-10", "X")
	// Pair B: 2 days apart → lower confidence.
	b1 := makePosting(3, "Expenses:Transport", 200.0, "2024-01-10", "Y")
	b2 := makePosting(4, "Expenses:Transport", 200.0, "2024-01-12", "Y")

	require.NoError(t, db.Create(&a1).Error)
	require.NoError(t, db.Create(&a2).Error)
	require.NoError(t, db.Create(&b1).Error)
	require.NoError(t, db.Create(&b2).Error)

	pairs := DetectDuplicates(db)
	require.Len(t, pairs, 2)
	assert.GreaterOrEqual(t, pairs[0].Confidence, pairs[1].Confidence)
}

// ---------------------------------------------------------------------------
// Suppress duplicate
// ---------------------------------------------------------------------------

func TestSuppressDuplicate_CreatesRecord(t *testing.T) {
	db := openTestDB(t)

	err := SuppressDuplicate(db, SuppressRequest{PostingID1: 5, PostingID2: 10})
	require.NoError(t, err)

	var count int64
	db.Model(&duplicate_suppression.DuplicateSuppression{}).
		Where("posting_id_1 = ? AND posting_id_2 = ?", 5, 10).
		Count(&count)
	assert.Equal(t, int64(1), count)
}

func TestSuppressDuplicate_Idempotent(t *testing.T) {
	db := openTestDB(t)

	require.NoError(t, SuppressDuplicate(db, SuppressRequest{PostingID1: 3, PostingID2: 7}))
	require.NoError(t, SuppressDuplicate(db, SuppressRequest{PostingID1: 3, PostingID2: 7}))

	var count int64
	db.Model(&duplicate_suppression.DuplicateSuppression{}).Count(&count)
	assert.Equal(t, int64(1), count)
}

func TestSuppressDuplicate_NormalisesOrder(t *testing.T) {
	db := openTestDB(t)

	// Store with reversed IDs — should normalise to (low, high).
	require.NoError(t, SuppressDuplicate(db, SuppressRequest{PostingID1: 9, PostingID2: 2}))

	var s duplicate_suppression.DuplicateSuppression
	require.NoError(t, db.First(&s).Error)
	assert.Equal(t, uint(2), s.PostingID1)
	assert.Equal(t, uint(9), s.PostingID2)
}

// ---------------------------------------------------------------------------
// Outlier detection
// ---------------------------------------------------------------------------

func TestDetectOutliers_FlagsExtremValue(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	// 9 normal postings of 100 and 1 extreme posting of 10000.
	for i := uint(1); i <= 9; i++ {
		p := makePosting(i, "Expenses:Food", 100.0, "2024-01-10", "Normal")
		require.NoError(t, db.Create(&p).Error)
	}
	extreme := makePosting(10, "Expenses:Food", 10000.0, "2024-01-10", "Extreme")
	require.NoError(t, db.Create(&extreme).Error)

	outliers := DetectOutliers(db)
	require.Len(t, outliers, 1)
	assert.Equal(t, uint(10), outliers[0].Posting.ID)
	assert.GreaterOrEqual(t, outliers[0].Sigma, 3.0)
}

func TestDetectOutliers_SkipsTooFewPostings(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	// Only 3 postings — below the minimum of 5.
	for i := uint(1); i <= 3; i++ {
		p := makePosting(i, "Expenses:Misc", 100.0, "2024-01-10", "A")
		require.NoError(t, db.Create(&p).Error)
	}

	outliers := DetectOutliers(db)
	assert.Empty(t, outliers)
}

func TestDetectOutliers_UniformAmountsNoOutlier(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	// All amounts identical — standard deviation is 0, no outliers should be reported.
	for i := uint(1); i <= 10; i++ {
		p := makePosting(i, "Expenses:Uniform", 500.0, "2024-01-10", "A")
		require.NoError(t, db.Create(&p).Error)
	}

	outliers := DetectOutliers(db)
	assert.Empty(t, outliers)
}

func TestGetUnifiedFindings_StructureAndDismissal(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	// Create a duplicate pair
	p1 := makePosting(1, "Expenses:Food", 500.0, "2024-01-10", "Shop")
	p2 := makePosting(2, "Expenses:Food", 500.0, "2024-01-10", "Shop")
	// Create an income credit entry error (positive amount on Income account)
	p3 := makePosting(3, "Income:Salary", 1000.0, "2024-01-10", "Employer")

	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)
	require.NoError(t, db.Create(&p3).Error)

	res := GetUnifiedFindings(db)
	assert.GreaterOrEqual(t, len(res.Findings), 2)
	assert.GreaterOrEqual(t, res.Summary.FixCount, 1)

	// Find the credit entry finding
	var creditFinding DoctorFinding
	found := false
	for _, f := range res.Findings {
		if f.RuleID == "credit_entry" {
			creditFinding = f
			found = true
			break
		}
	}
	require.True(t, found)
	assert.Equal(t, SeverityFix, creditFinding.Severity)
	assert.Equal(t, KindRule, creditFinding.Kind)
	assert.NotEmpty(t, creditFinding.WhyItMatters)
	assert.NotEmpty(t, creditFinding.HowToFix)
	assert.NotEmpty(t, creditFinding.Evidence)

	// Dismiss the credit finding
	err := DismissFinding(db, DismissRequest{
		Fingerprint: creditFinding.ID,
		RuleID:      creditFinding.RuleID,
		Note:        "Verified manual override",
	})
	require.NoError(t, err)

	resAfter := GetUnifiedFindings(db)
	var dismissedFinding DoctorFinding
	foundAfter := false
	for _, f := range resAfter.Findings {
		if f.ID == creditFinding.ID {
			dismissedFinding = f
			foundAfter = true
			break
		}
	}
	require.True(t, foundAfter)
	assert.True(t, dismissedFinding.Dismissed)
	assert.Equal(t, "Verified manual override", dismissedFinding.DismissNote)
	assert.Equal(t, 1, resAfter.Summary.DismissedCount)

	// Undismiss finding
	err = UndismissFinding(db, UndismissRequest{Fingerprint: creditFinding.ID})
	require.NoError(t, err)

	resUndismissed := GetUnifiedFindings(db)
	var restoredFinding DoctorFinding
	for _, f := range resUndismissed.Findings {
		if f.ID == creditFinding.ID {
			restoredFinding = f
			break
		}
	}
	assert.False(t, restoredFinding.Dismissed)
}

func TestEvaluateAssetRegisterNonNegative_IncludesFileLocationAndAction(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	p1 := makePosting(1, "Assets:Checking", 100.0, "2024-02-01", "Deposit")
	p1.FileName = "2024.ledger"
	p1.TransactionBeginLine = 10

	p2 := makePosting(2, "Assets:Checking", -250.0, "2024-02-05", "Rent")
	p2.FileName = "2024.ledger"
	p2.TransactionBeginLine = 24

	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)

	findings := evaluateAssetRegisterNonNegative(db)
	require.Len(t, findings, 1)

	f := findings[0]
	assert.Equal(t, "negative_balance", f.RuleID)
	assert.Contains(t, f.Details, "Assets:Checking")
	assert.Contains(t, f.Details, "05 Feb 2024")
	require.Len(t, f.Evidence, 1)
	assert.Equal(t, "Assets:Checking", f.Evidence[0].Account)
	assert.Equal(t, "2024-02-05", f.Evidence[0].Date)
	assert.Equal(t, "2024.ledger", f.Evidence[0].FileName)
	assert.Equal(t, uint64(24), f.Evidence[0].LineNumber)
	assert.Equal(t, "/ledger?tab=editor&file=2024.ledger&line=24", f.Evidence[0].TargetURL)
	require.Len(t, f.Actions, 1)
	assert.Equal(t, "open_editor", f.Actions[0].Type)
	assert.Equal(t, "/ledger?tab=editor&file=2024.ledger&line=24", f.Actions[0].URL)
}

func TestEvaluateAssetRegisterNonNegative_SameDayNetNonNegativeNoFalsePositive(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	// Outflow inserted before inflow on the same date; net end-of-day balance is +500.
	outflow := makePosting(1, "Assets:Checking", -500.0, "2024-02-01", "Rent")
	inflow := makePosting(2, "Assets:Checking", 1000.0, "2024-02-01", "Salary")

	require.NoError(t, db.Create(&outflow).Error)
	require.NoError(t, db.Create(&inflow).Error)

	findings := evaluateAssetRegisterNonNegative(db)
	assert.Empty(t, findings)
	assert.Empty(t, ruleAssetRegisterNonNegative(db))
}

func TestEvaluateAssetRegisterNonNegative_GroupsByCommodity(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	// +5000 INR should not mask -5 AAPL in the same account, and each commodity gets a unique ID.
	inrDeposit := makePosting(1, "Assets:Broker", 5000.0, "2024-02-01", "Deposit")
	inrDeposit.Commodity = "INR"

	aaplSale := makePosting(2, "Assets:Broker", -5.0, "2024-02-02", "Sell AAPL")
	aaplSale.Commodity = "AAPL"

	usdWithdrawal := makePosting(3, "Assets:Broker", -100.0, "2024-02-03", "Withdraw USD")
	usdWithdrawal.Commodity = "USD"

	require.NoError(t, db.Create(&inrDeposit).Error)
	require.NoError(t, db.Create(&aaplSale).Error)
	require.NoError(t, db.Create(&usdWithdrawal).Error)

	findings := evaluateAssetRegisterNonNegative(db)
	require.Len(t, findings, 2)
	assert.Equal(t, "negative_balance:Assets:Broker:AAPL", findings[0].ID)
	assert.Contains(t, findings[0].Details, "-5.00 AAPL")
	assert.Equal(t, "negative_balance:Assets:Broker:USD", findings[1].ID)
	assert.Contains(t, findings[1].Details, "-100.00 USD")

	errs := ruleAssetRegisterNonNegative(db)
	require.Len(t, errs, 2)
}

func TestEvaluateDuplicates_PlainDetailsWithoutHTML(t *testing.T) {
	db := openTestDB(t)

	p1 := makePosting(1, "Expenses:Food", 500.0, "2024-01-10", "Cafe")
	p1.FileName = "food.ledger"
	p1.TransactionBeginLine = 12
	p2 := makePosting(2, "Expenses:Food", 500.0, "2024-01-10", "Cafe")
	p2.FileName = "food.ledger"
	p2.TransactionBeginLine = 18
	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)

	findings := evaluateDuplicates(db, nil)
	require.Len(t, findings, 1)
	assert.NotContains(t, findings[0].Details, "<b>")
	assert.Contains(t, findings[0].Details, "Expenses:Food")
	assert.Equal(t, "/ledger?tab=editor&file=food.ledger&line=12", findings[0].Evidence[0].TargetURL)
}

func TestDetectDuplicates_SkipsSameTransactionAndRestoresDismissed(t *testing.T) {
	db := openTestDB(t)

	// Two identical postings inside the SAME transaction must NOT be flagged as duplicates.
	sameTx1 := makePosting(1, "Expenses:Food", 200.0, "2024-02-01", "Split")
	sameTx1.TransactionID = "tx-same"
	sameTx2 := makePosting(2, "Expenses:Food", 200.0, "2024-02-01", "Split")
	sameTx2.TransactionID = "tx-same"

	// Two postings in DIFFERENT transactions ARE duplicates.
	dup1 := makePosting(3, "Expenses:Food", 500.0, "2024-02-02", "Cafe")
	dup1.TransactionID = "tx-a"
	dup2 := makePosting(4, "Expenses:Food", 500.0, "2024-02-02", "Cafe")
	dup2.TransactionID = "tx-b"

	for _, p := range []posting.Posting{sameTx1, sameTx2, dup1, dup2} {
		require.NoError(t, db.Create(&p).Error)
	}

	pairs := DetectDuplicates(db)
	require.Len(t, pairs, 1)
	assert.Equal(t, uint(3), pairs[0].Posting1.ID)

	// Dismiss the duplicate finding and verify it remains visible in GetDismissedFindings and can be undismissed.
	fp := "duplicate:3:4"
	require.NoError(t, DismissFinding(db, DismissRequest{Fingerprint: fp, RuleID: "duplicate_transaction", Note: "legit"}))

	dismissed := GetDismissedFindings(db)
	require.Len(t, dismissed.Findings, 1)
	assert.Equal(t, fp, dismissed.Findings[0].ID)
	assert.True(t, dismissed.Findings[0].Dismissed)

	// Legacy DetectDuplicates still hides suppressed pairs.
	assert.Empty(t, DetectDuplicates(db))

	// Undismissing restores it to active findings.
	require.NoError(t, UndismissFinding(db, UndismissRequest{Fingerprint: fp}))
	assert.Empty(t, GetDismissedFindings(db).Findings)
	assert.Len(t, DetectDuplicates(db), 1)
}
