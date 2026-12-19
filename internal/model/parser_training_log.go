package model

import (
	"context"
	"database/sql"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ParserTrainingLog represents a single parsing result logged for ML training.
// Each successful transaction creation creates one log entry containing:
// - The original user input
// - What the parser predicted
// - The confidence scores for each field
// - What the user actually confirmed (if it differs from prediction)
// - Whether the user corrected any suggestions
//
// This data is collected non-invasively and used in Phase 3 to train ML models
// to improve prediction accuracy over time.
//
// Privacy: Stored locally in SQLite, never uploaded, user can delete anytime.
type ParserTrainingLog struct {
	ID        uint      `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"autoCreateTime"`

	// Input: Raw user text
	InputText string

	// Predictions: What the parser extracted
	PredictedDate        *time.Time
	PredictedAmount      decimal.Decimal
	PredictedCurrency    string
	PredictedPayee       string
	PredictedFromAccount string
	PredictedToAccount   string
	PredictedDirection   string // "expense", "income", "transfer"

	// Confidence scores (0.0 to 1.0) for each field
	ConfidenceDate        float64
	ConfidenceAmount      float64
	ConfidenceCurrency    float64
	ConfidencePayee       float64
	ConfidenceFromAccount float64
	ConfidenceToAccount   float64
	ConfidenceDirection   float64
	ConfidenceOverall     float64

	// Actual user confirmation: What the user ended up using
	// If null, user accepted parser prediction
	ActualDate        *time.Time
	ActualAmount      *decimal.Decimal
	ActualCurrency    *string
	ActualPayee       *string
	ActualFromAccount *string
	ActualToAccount   *string
	ActualDirection   *string

	// User correction feedback
	UserCorrected   bool   // true if ActualX differs from PredictedX
	CorrectionNotes string `gorm:"type:text"` // Optional user notes about why they corrected

	// Engagement metrics (Phase 3)
	SuggestionsShown int // How many suggestions were displayed to user
	SuggestionUsed   int // Which suggestion index user selected (0-based, -1 if custom)
	TimeToConfirm    int // Milliseconds from parse to confirmation
}

// TableName specifies the database table name.
func (ParserTrainingLog) TableName() string {
	return "parser_training_log"
}

// CreateParserTrainingLog inserts a new training log record.
func CreateParserTrainingLog(db *gorm.DB, log *ParserTrainingLog) error {
	createdAt := log.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	var predDate, actDate sql.NullTime
	if log.PredictedDate != nil {
		predDate = dbutil.NullTime(*log.PredictedDate)
	}
	if log.ActualDate != nil {
		actDate = dbutil.NullTime(*log.ActualDate)
	}
	var actAmt, actCurr, actPayee, actFrom, actTo, actDir sql.NullString
	if log.ActualAmount != nil {
		actAmt = dbutil.NullString(log.ActualAmount.String())
	}
	if log.ActualCurrency != nil {
		actCurr = dbutil.NullString(*log.ActualCurrency)
	}
	if log.ActualPayee != nil {
		actPayee = dbutil.NullString(*log.ActualPayee)
	}
	if log.ActualFromAccount != nil {
		actFrom = dbutil.NullString(*log.ActualFromAccount)
	}
	if log.ActualToAccount != nil {
		actTo = dbutil.NullString(*log.ActualToAccount)
	}
	if log.ActualDirection != nil {
		actDir = dbutil.NullString(*log.ActualDirection)
	}

	return dbutil.Queries(db).InsertParserTrainingLog(context.Background(), sqlcdb.InsertParserTrainingLogParams{
		CreatedAt:             dbutil.NullTime(createdAt),
		InputText:             dbutil.NullString(log.InputText),
		PredictedDate:         predDate,
		PredictedAmount:       dbutil.NullString(log.PredictedAmount.String()),
		PredictedCurrency:     dbutil.NullString(log.PredictedCurrency),
		PredictedPayee:        dbutil.NullString(log.PredictedPayee),
		PredictedFromAccount:  dbutil.NullString(log.PredictedFromAccount),
		PredictedToAccount:    dbutil.NullString(log.PredictedToAccount),
		PredictedDirection:    dbutil.NullString(log.PredictedDirection),
		ConfidenceDate:        sql.NullFloat64{Float64: log.ConfidenceDate, Valid: true},
		ConfidenceAmount:      sql.NullFloat64{Float64: log.ConfidenceAmount, Valid: true},
		ConfidenceCurrency:    sql.NullFloat64{Float64: log.ConfidenceCurrency, Valid: true},
		ConfidencePayee:       sql.NullFloat64{Float64: log.ConfidencePayee, Valid: true},
		ConfidenceFromAccount: sql.NullFloat64{Float64: log.ConfidenceFromAccount, Valid: true},
		ConfidenceToAccount:   sql.NullFloat64{Float64: log.ConfidenceToAccount, Valid: true},
		ConfidenceDirection:   sql.NullFloat64{Float64: log.ConfidenceDirection, Valid: true},
		ConfidenceOverall:     sql.NullFloat64{Float64: log.ConfidenceOverall, Valid: true},
		ActualDate:            actDate,
		ActualAmount:          actAmt,
		ActualCurrency:        actCurr,
		ActualPayee:           actPayee,
		ActualFromAccount:     actFrom,
		ActualToAccount:       actTo,
		ActualDirection:       actDir,
		UserCorrected:         dbutil.NullBool(log.UserCorrected),
		CorrectionNotes:       dbutil.NullString(log.CorrectionNotes),
		SuggestionsShown:      dbutil.NullInt64(int64(log.SuggestionsShown)),
		SuggestionUsed:        dbutil.NullInt64(int64(log.SuggestionUsed)),
		TimeToConfirm:         dbutil.NullInt64(int64(log.TimeToConfirm)),
	})
}

func trainingLogFromSQLCRow(r sqlcdb.ParserTrainingLog) ParserTrainingLog {
	predAmt, _ := decimal.NewFromString(r.PredictedAmount.String)
	var predDate, actDate *time.Time
	if r.PredictedDate.Valid {
		t := r.PredictedDate.Time
		predDate = &t
	}
	if r.ActualDate.Valid {
		t := r.ActualDate.Time
		actDate = &t
	}
	var actAmt *decimal.Decimal
	if r.ActualAmount.Valid {
		if d, err := decimal.NewFromString(r.ActualAmount.String); err == nil {
			actAmt = &d
		}
	}
	strPtr := func(s sql.NullString) *string {
		if !s.Valid {
			return nil
		}
		v := s.String
		return &v
	}
	return ParserTrainingLog{
		ID:                    uint(r.ID),
		CreatedAt:             r.CreatedAt.Time,
		InputText:             r.InputText.String,
		PredictedDate:         predDate,
		PredictedAmount:       predAmt,
		PredictedCurrency:     r.PredictedCurrency.String,
		PredictedPayee:        r.PredictedPayee.String,
		PredictedFromAccount:  r.PredictedFromAccount.String,
		PredictedToAccount:    r.PredictedToAccount.String,
		PredictedDirection:    r.PredictedDirection.String,
		ConfidenceDate:        r.ConfidenceDate.Float64,
		ConfidenceAmount:      r.ConfidenceAmount.Float64,
		ConfidenceCurrency:    r.ConfidenceCurrency.Float64,
		ConfidencePayee:       r.ConfidencePayee.Float64,
		ConfidenceFromAccount: r.ConfidenceFromAccount.Float64,
		ConfidenceToAccount:   r.ConfidenceToAccount.Float64,
		ConfidenceDirection:   r.ConfidenceDirection.Float64,
		ConfidenceOverall:     r.ConfidenceOverall.Float64,
		ActualDate:            actDate,
		ActualAmount:          actAmt,
		ActualCurrency:        strPtr(r.ActualCurrency),
		ActualPayee:           strPtr(r.ActualPayee),
		ActualFromAccount:     strPtr(r.ActualFromAccount),
		ActualToAccount:       strPtr(r.ActualToAccount),
		ActualDirection:       strPtr(r.ActualDirection),
		UserCorrected:         r.UserCorrected.Bool,
		CorrectionNotes:       r.CorrectionNotes.String,
		SuggestionsShown:      int(r.SuggestionsShown.Int64),
		SuggestionUsed:        int(r.SuggestionUsed.Int64),
		TimeToConfirm:         int(r.TimeToConfirm.Int64),
	}
}

// GetParserTrainingLogs retrieves training logs for analysis.
// Filters by date range and returns paginated results.
func GetParserTrainingLogs(db *gorm.DB, startDate, endDate time.Time, limit, offset int) ([]ParserTrainingLog, error) {
	rows, err := dbutil.Queries(db).ListParserTrainingLogs(context.Background(), sqlcdb.ListParserTrainingLogsParams{
		CreatedAt:   dbutil.NullTime(startDate),
		CreatedAt_2: dbutil.NullTime(endDate),
		Limit:       int64(limit),
		Offset:      int64(offset),
	})
	if err != nil {
		return nil, err
	}
	logs := make([]ParserTrainingLog, len(rows))
	for i, r := range rows {
		logs[i] = trainingLogFromSQLCRow(r)
	}
	return logs, nil
}

// GetCorrectedLogs retrieves only logs where user made corrections.
// Used for analyzing which predictions were wrong.
func GetCorrectedLogs(db *gorm.DB, startDate, endDate time.Time) ([]ParserTrainingLog, error) {
	rows, err := dbutil.Queries(db).ListCorrectedParserTrainingLogs(context.Background(), sqlcdb.ListCorrectedParserTrainingLogsParams{
		CreatedAt:   dbutil.NullTime(startDate),
		CreatedAt_2: dbutil.NullTime(endDate),
	})
	if err != nil {
		return nil, err
	}
	logs := make([]ParserTrainingLog, len(rows))
	for i, r := range rows {
		logs[i] = trainingLogFromSQLCRow(r)
	}
	return logs, nil
}

// AnalyzeConfidenceAccuracy computes how well confidence scores correlate with actual accuracy.
// Returns a structure with statistics about prediction quality.
type ConfidenceAnalysis struct {
	TotalLogs               int
	TotalCorrected          int
	CorrectionRate          float64            // Percentage of logs user corrected
	AvgConfidenceByAccuracy map[string]float64 // Avg confidence for correct vs incorrect predictions
	FieldAccuracies         map[string]float64 // Per-field accuracy (amount, payee, accounts, etc)
}

// AnalyzeConfidence analyzes the relationship between confidence scores and prediction accuracy.
// Used to validate confidence scoring and detect systematic bias.
func AnalyzeConfidence(db *gorm.DB, startDate, endDate time.Time) (*ConfidenceAnalysis, error) {
	logs, err := GetCorrectedLogs(db, startDate, endDate)
	if err != nil {
		return nil, err
	}

	// TODO: Implement analysis
	// - Count correct vs corrected predictions
	// - Compare confidence scores to accuracy
	// - Identify which fields are over/under-confident
	// - Output statistics for Phase 3 model training

	return &ConfidenceAnalysis{
		TotalLogs:       len(logs),
		TotalCorrected:  0, // Count from logs
		CorrectionRate:  0, // Calculated
		FieldAccuracies: make(map[string]float64),
	}, nil
}

// PruneOldLogs deletes training logs older than retentionDays.
// Use this to manage database growth if training log table gets large.
// Phase 3+: Implement archival strategy (e.g., export before deleting).
func PruneOldLogs(db *gorm.DB, retentionDays int) error {
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	return dbutil.Queries(db).DeleteOldParserTrainingLogs(context.Background(), dbutil.NullTime(cutoff))
}

// ExportTrainingData exports logs in a format suitable for ML training.
// Used for Phase 3 when building ML models.
// Format: CSV or JSON with normalized fields.
func ExportTrainingData(db *gorm.DB, startDate, endDate time.Time) (string, error) {
	// TODO: Implement export
	// Export format options:
	// 1. CSV: input_text, predicted_amount, actual_amount, confidence_amount, user_corrected
	// 2. JSON: Array of {input, predictions, actuals, confidences}
	// Used by data scientists for model training in Phase 3
	return "", nil
}

// HidePersonalData scrubs sensitive data from training logs for sharing with data scientists.
// Removes payee names, amounts, account names - keeps only structural patterns.
func HidePersonalData(log *ParserTrainingLog) *ParserTrainingLog {
	// TODO: Implement data anonymization
	// Keep: confidence scores, pattern types, field types
	// Remove: specific amounts, account names, payee names, dates
	// This allows sharing for model improvement without privacy concerns
	return log
}
