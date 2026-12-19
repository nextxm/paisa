package posting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	ASSETS               = "assets"
	ASSETS_CASH          = "assets:cash"
	INCOME               = "income"
	INCOME_INTEREST      = "income:interest"
	INCOME_DIVIDEND      = "income:dividend"
	INCOME_CAPITAL_GAINS = "income:capital_gains"
	EXPENSES             = "expenses"
	EXPENSES_CHARGES     = "expenses:charges"
	EXPENSES_TAXES       = "expenses:taxes"
	LIABILITIES          = "liabilities"
)

type Posting struct {
	ID                   uint            `gorm:"primaryKey" json:"id"`
	TransactionID        string          `json:"transaction_id"`
	Date                 time.Time       `json:"date"`
	Payee                string          `json:"payee"`
	Account              string          `json:"account"`
	Commodity            string          `json:"commodity"`
	Quantity             decimal.Decimal `json:"quantity"`
	Amount               decimal.Decimal `json:"amount"`
	OriginalAmount       decimal.Decimal `json:"original_amount"`
	QuantityNum          float64         `gorm:"not null;default:0" json:"-"`
	AmountNum            float64         `gorm:"not null;default:0" json:"-"`
	OriginalAmountNum    float64         `gorm:"not null;default:0" json:"-"`
	Status               string          `json:"status"`
	TagRecurring         string          `json:"tag_recurring"`
	TagPeriod            string          `json:"tag_period"`
	TransactionBeginLine uint64          `json:"transaction_begin_line"`
	TransactionEndLine   uint64          `json:"transaction_end_line"`
	FileName             string          `json:"file_name"`
	Forecast             bool            `json:"forecast"`
	Note                 string          `json:"note"`
	TransactionNote      string          `json:"transaction_note"`
	// TransactionHash is a SHA-256 content hash of all postings that belong to
	// the same transaction.  It is identical for every posting row in the same
	// transaction and is used by DeltaUpsert to skip unchanged transactions.
	TransactionHash string `gorm:"index" json:"-"`

	MarketAmount decimal.Decimal   `gorm:"-:all" json:"market_amount"`
	Balance      decimal.Decimal   `gorm:"-:all" json:"balance"`
	Tags         []string          `gorm:"-:all" json:"tags,omitempty"`
	Links        []string          `gorm:"-:all" json:"links,omitempty"`
	Metadata     map[string]string `gorm:"-:all" json:"metadata,omitempty"`

	behaviours []string `gorm:"-:all"`
}

// PreserveOriginalAmount sets the OriginalAmount field to match Amount if it
// is currently zero. This should be called on postings loaded from the
// database or parsed from ledger files to ensure the field is always
// populated for the frontend.
func (p *Posting) PreserveOriginalAmount() {
	if p.OriginalAmount.IsZero() {
		p.OriginalAmount = p.Amount
	}
}

func (p Posting) GroupDate() time.Time {
	return p.Date
}

func (p *Posting) RestName(level int) string {
	parts := strings.Split(p.Account, ":")
	if level < 0 {
		level = 0
	}
	if level >= len(parts) {
		return ""
	}
	return strings.Join(parts[level:], ":")
}

func (p Posting) Negate() Posting {
	clone := p
	clone.Quantity = p.Quantity.Neg()
	clone.Amount = p.Amount.Neg()
	return clone
}

func (p *Posting) Price() decimal.Decimal {
	if p.Quantity.IsZero() {
		return decimal.Zero
	}
	return p.Amount.Div(p.Quantity)
}

func (p *Posting) AddAmount(amount decimal.Decimal) {
	p.Amount = p.Amount.Add(amount)
}

func (p *Posting) AddQuantity(quantity decimal.Decimal) {
	price := p.Price()
	p.Quantity = p.Quantity.Add(quantity)
	p.Amount = p.Quantity.Mul(price)
}

func (p Posting) WithQuantity(quantity decimal.Decimal) Posting {
	clone := p
	clone.Quantity = quantity
	clone.Amount = quantity.Mul(p.Price())
	return clone
}

func (p Posting) WithAmount(amount decimal.Decimal) Posting {
	clone := p
	clone.Amount = amount
	price := p.Price()
	if price.IsZero() {
		clone.Quantity = decimal.Zero
	} else {
		clone.Quantity = amount.Div(price)
	}
	return clone
}

func (p Posting) Split(amount decimal.Decimal) (Posting, Posting) {
	return p.WithAmount(amount), p.WithAmount(p.Amount.Sub(amount))
}

func (p Posting) Behaviours() []string {
	if p.behaviours == nil {
		p.behaviours = Behaviours(p.Account)
	}
	return p.behaviours
}

func (p Posting) HasBehaviour(behaviour string) bool {
	for _, b := range p.Behaviours() {
		if b == behaviour {
			return true
		}
	}
	return false
}

// contentHash computes a deterministic SHA-256 digest of the stable fields
// that make up a single posting.  It is called once per posting; callers
// accumulate the digests of all postings in a transaction and combine them
// (via ComputeTransactionHash) into a single per-transaction hash.
func contentHash(p *Posting) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%d|%d|%s|%v|%s|%s",
		p.TransactionID,
		p.Date.Format("2006-01-02"),
		p.Payee,
		p.Account,
		p.Commodity,
		p.Quantity.String(),
		p.Amount.String(),
		p.OriginalAmount.String(),
		p.Status,
		p.TagRecurring,
		p.TagPeriod,
		p.FileName,
		p.TransactionBeginLine,
		p.TransactionEndLine,
		"",
		p.Forecast,
		p.Note,
		p.TransactionNote,
	)
	return hex.EncodeToString(h.Sum(nil))
}

// ComputeTransactionHash returns a deterministic hash representing the full set
// of postings in a single transaction.  The postings are sorted by account name
// before hashing so that re-ordering within a transaction does not produce a
// spurious "changed" signal.
func ComputeTransactionHash(postings []*Posting) string {
	// Sort a copy by account to get a stable order within the transaction.
	sorted := make([]*Posting, len(postings))
	copy(sorted, postings)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Account < sorted[j].Account
	})
	h := sha256.New()
	for _, p := range sorted {
		fmt.Fprintf(h, "%s;", contentHash(p))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// StampTransactionHash groups postings by TransactionID, computes
// ComputeTransactionHash for each group, and sets the TransactionHash field
// on every posting row.  This must be called before persisting postings to the
// database.
func StampTransactionHash(postings []*Posting) {
	groups := make(map[string][]*Posting, len(postings))
	for _, p := range postings {
		groups[p.TransactionID] = append(groups[p.TransactionID], p)
	}
	for _, group := range groups {
		hash := ComputeTransactionHash(group)
		for _, p := range group {
			p.TransactionHash = hash
		}
	}
}

// FromSQLCRow converts a generated sqlc Posting row into a domain Posting.
func FromSQLCRow(row sqlcdb.Posting) Posting {
	p := Posting{
		ID:                   uint(row.ID),
		TransactionID:        row.TransactionID.String,
		Date:                 utils.ToDate(row.Date.Time),
		Payee:                row.Payee.String,
		Account:              row.Account.String,
		Commodity:            row.Commodity.String,
		Quantity:             row.Quantity,
		Amount:               row.Amount,
		OriginalAmount:       row.OriginalAmount,
		Status:               row.Status.String,
		TagRecurring:         row.TagRecurring.String,
		TagPeriod:            row.TagPeriod.String,
		TransactionBeginLine: uint64(row.TransactionBeginLine.Int64),
		TransactionEndLine:   uint64(row.TransactionEndLine.Int64),
		FileName:             row.FileName.String,
		Forecast:             row.Forecast.Bool,
		Note:                 row.Note.String,
		TransactionNote:      row.TransactionNote.String,
		TransactionHash:      row.TransactionHash.String,
	}
	p.PreserveOriginalAmount()
	return p
}

func insertPostingParams(p *Posting) sqlcdb.InsertPostingParams {
	return sqlcdb.InsertPostingParams{
		TransactionID:        dbutil.NullString(p.TransactionID),
		Date:                 dbutil.NullTime(p.Date),
		Payee:                dbutil.NullString(p.Payee),
		Account:              dbutil.NullString(p.Account),
		Commodity:            dbutil.NullString(p.Commodity),
		Quantity:             p.Quantity,
		Amount:               p.Amount,
		OriginalAmount:       p.OriginalAmount,
		QuantityNum:          p.Quantity.InexactFloat64(),
		AmountNum:            p.Amount.InexactFloat64(),
		OriginalAmountNum:    p.OriginalAmount.InexactFloat64(),
		Status:               dbutil.NullString(p.Status),
		TagRecurring:         dbutil.NullString(p.TagRecurring),
		TagPeriod:            dbutil.NullString(p.TagPeriod),
		TransactionBeginLine: dbutil.NullInt64(int64(p.TransactionBeginLine)),
		TransactionEndLine:   dbutil.NullInt64(int64(p.TransactionEndLine)),
		FileName:             dbutil.NullString(p.FileName),
		Forecast:             dbutil.NullBool(p.Forecast),
		Note:                 dbutil.NullString(p.Note),
		TransactionNote:      dbutil.NullString(p.TransactionNote),
		TransactionHash:      dbutil.NullString(p.TransactionHash),
	}
}

// DeltaUpsert performs an incremental update of the postings table.
// It stamps a per-transaction content hash on every new posting, then:
//   - Deletes rows for transaction IDs that are no longer present.
//   - Inserts rows for brand-new transaction IDs.
//   - Replaces (delete + insert) rows for transaction IDs whose content hash
//     changed since the last sync.
//   - Skips posting rows whose transaction hash is identical to what is
//     already stored, avoiding unnecessary I/O for unchanged transactions.
//
// The whole operation runs inside a single SQLite transaction so the postings
// table is never in a partially-updated state.
func DeltaUpsert(db *gorm.DB, newPostings []*Posting) (added, updated, removed, unchanged int, err error) {
	// Stamp per-transaction hashes before any DB work.
	StampTransactionHash(newPostings)

	// Group incoming postings by TransactionID.
	newGroups := make(map[string][]*Posting, len(newPostings))
	for _, p := range newPostings {
		newGroups[p.TransactionID] = append(newGroups[p.TransactionID], p)
	}

	// Load existing (transaction_id, transaction_hash) pairs.
	rows, err2 := dbutil.Queries(db).ListPostingTransactionHashes(context.Background())
	if err2 != nil {
		err = err2
		return
	}

	existing := make(map[string]string, len(rows))
	for _, r := range rows {
		existing[r.TransactionID.String] = r.TransactionHash.String
	}

	// Classify each existing transaction.
	var txIDsToDelete []string
	for txID := range existing {
		if _, ok := newGroups[txID]; !ok {
			txIDsToDelete = append(txIDsToDelete, txID)
			removed++
		}
	}

	// Classify each incoming transaction.
	// We use a separate "to-insert" set here so that we can then collect
	// postings in the original journal order (iterating newPostings rather
	// than the newGroups map), ensuring consistent SQLite rowid assignment
	// and deterministic ordering for all downstream queries.
	txIDsToInsert := make(map[string]bool)
	for txID, group := range newGroups {
		existingHash, inDB := existing[txID]
		switch {
		case !inDB:
			// Brand new transaction.
			added++
			txIDsToInsert[txID] = true
		case group[0].TransactionHash != existingHash:
			// Transaction content changed — delete old rows, insert new ones.
			updated++
			txIDsToDelete = append(txIDsToDelete, txID)
			txIDsToInsert[txID] = true
		default:
			unchanged++
		}
	}

	// Collect postings to insert in their original journal order.  Walking
	// the input slice (not the map) guarantees a repeatable insertion
	// sequence that matches what UpsertAll produces for the same input.
	var postingsToInsert []*Posting
	for _, p := range newPostings {
		if txIDsToInsert[p.TransactionID] {
			postingsToInsert = append(postingsToInsert, p)
		}
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		queries := dbutil.Queries(tx)
		if len(txIDsToDelete) > 0 {
			for _, txID := range txIDsToDelete {
				if e := queries.DeletePostingsByTransactionID(context.Background(), dbutil.NullString(txID)); e != nil {
					return e
				}
			}
		}
		if len(postingsToInsert) > 0 {
			for _, posting := range postingsToInsert {
				if e := queries.InsertPosting(context.Background(), insertPostingParams(posting)); e != nil {
					return e
				}
			}
		}
		return nil
	})
	return
}

// UpsertAll replaces the entire postings table with the supplied rows.  It
// wraps the operation in a transaction so the table is never partially written.
// Use DeltaUpsert for incremental syncs; UpsertAll is provided for contexts
// (such as tests) that need a complete replace.
func UpsertAll(db *gorm.DB, postings []*Posting) error {
	return db.Transaction(func(tx *gorm.DB) error {
		queries := dbutil.Queries(tx)
		if err := queries.DeleteAllPostings(context.Background()); err != nil {
			return err
		}

		if len(postings) == 0 {
			return nil
		}

		for _, posting := range postings {
			if err := queries.InsertPosting(context.Background(), insertPostingParams(posting)); err != nil {
				return err
			}
		}
		return nil
	})
}

func Behaviours(account string) []string {
	var behaviours []string
	if utils.IsParent(account, "Assets") {
		behaviours = append(behaviours, ASSETS)
	}

	if utils.IsSameOrParent(account, "Assets:Checking") {
		behaviours = append(behaviours, ASSETS_CASH)
	}

	if utils.IsParent(account, "Income") {
		behaviours = append(behaviours, INCOME)
	}

	if utils.IsSameOrParent(account, "Income:Interest") {
		behaviours = append(behaviours, INCOME_INTEREST)
	}

	if utils.IsSameOrParent(account, "Income:Dividend") {
		behaviours = append(behaviours, INCOME_DIVIDEND)
	}

	if utils.IsSameOrParent(account, "Income:CapitalGains") {
		behaviours = append(behaviours, INCOME_CAPITAL_GAINS)
	}

	if utils.IsParent(account, "Expenses") {
		behaviours = append(behaviours, EXPENSES)
	}

	if utils.IsSameOrParent(account, "Expenses:Charges") {
		behaviours = append(behaviours, EXPENSES_CHARGES)
	}

	if utils.IsSameOrParent(account, "Expenses:Tax") {
		behaviours = append(behaviours, EXPENSES_TAXES)
	}

	if utils.IsParent(account, "Liabilities") {
		behaviours = append(behaviours, LIABILITIES)
	}
	return behaviours
}
