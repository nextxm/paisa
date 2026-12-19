package account_note

import (
	"context"
	"database/sql"
	"errors"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"gorm.io/gorm"
)

// AccountNote stores a user-supplied note for a named account.
// Account names are unique; calling Upsert on an existing name updates the note.
type AccountNote struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	Account string `gorm:"uniqueIndex;not null" json:"account"`
	Note    string `gorm:"not null" json:"note"`
}

// GetAll returns all account notes ordered by account name.
func GetAll(db *gorm.DB) ([]AccountNote, error) {
	rows, err := dbutil.Queries(db).ListAccountNotes(context.Background())
	if err != nil {
		return nil, err
	}
	notes := make([]AccountNote, len(rows))
	for i, r := range rows {
		notes[i] = AccountNote{
			ID:      uint(r.ID),
			Account: r.Account,
			Note:    r.Note,
		}
	}
	return notes, nil
}

// Get returns the note for the given account, or gorm.ErrRecordNotFound if absent.
func Get(db *gorm.DB, account string) (*AccountNote, error) {
	row, err := dbutil.Queries(db).GetAccountNote(context.Background(), account)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	return &AccountNote{
		ID:      uint(row.ID),
		Account: row.Account,
		Note:    row.Note,
	}, nil
}

// Upsert inserts or updates the note for the given account name.
// An empty note string is stored as-is; callers should use Delete to remove notes.
func Upsert(db *gorm.DB, account, note string) (*AccountNote, error) {
	row, err := dbutil.Queries(db).UpsertAccountNote(context.Background(), sqlcdb.UpsertAccountNoteParams{
		Account: account,
		Note:    note,
	})
	if err != nil {
		return nil, err
	}
	return &AccountNote{
		ID:      uint(row.ID),
		Account: row.Account,
		Note:    row.Note,
	}, nil
}

// Delete removes the note for the given account name.
// It is not an error if the account has no note.
func Delete(db *gorm.DB, account string) error {
	return dbutil.Queries(db).DeleteAccountNote(context.Background(), account)
}
