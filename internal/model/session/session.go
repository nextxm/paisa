package session

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gofrs/uuid"
	"gorm.io/gorm"
)

// sessionDuration is how long a newly-issued session token remains valid.
const sessionDuration = 24 * time.Hour

// Session represents an authenticated user session persisted in the database.
type Session struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Token     string    `gorm:"uniqueIndex;not null" json:"token"`
	Username  string    `gorm:"not null" json:"username"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// Create inserts a new session for username and returns the persisted record
// with the raw (unhashed) token populated once for setting the client cookie.
func Create(db *gorm.DB, username string) (*Session, error) {
	id, err := uuid.NewV4()
	if err != nil {
		return nil, err
	}

	rawToken := id.String()
	tokenHash := utils.Sha256(rawToken)
	now := time.Now()
	row, err := dbutil.Queries(db).InsertSession(context.Background(), sqlcdb.InsertSessionParams{
		Token:     tokenHash,
		Username:  username,
		ExpiresAt: dbutil.NullTime(now.Add(sessionDuration)),
		CreatedAt: dbutil.NullTime(now),
	})
	if err != nil {
		return nil, err
	}
	return &Session{
		ID:        uint(row.ID),
		Token:     rawToken,
		Username:  row.Username,
		ExpiresAt: row.ExpiresAt.Time,
		CreatedAt: row.CreatedAt.Time,
	}, nil
}

// FindByToken returns the unexpired session matching token, or an error
// (including gorm.ErrRecordNotFound) if it does not exist or has expired.
func FindByToken(db *gorm.DB, token string) (*Session, error) {
	tokenHash := utils.Sha256(token)
	row, err := dbutil.Queries(db).GetValidSessionByToken(context.Background(), sqlcdb.GetValidSessionByTokenParams{
		Token:     tokenHash,
		ExpiresAt: dbutil.NullTime(time.Now()),
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	return &Session{
		ID:        uint(row.ID),
		Token:     token,
		Username:  row.Username,
		ExpiresAt: row.ExpiresAt.Time,
		CreatedAt: row.CreatedAt.Time,
	}, nil
}

// DeleteByToken removes the session that matches the given token.
func DeleteByToken(db *gorm.DB, token string) error {
	return dbutil.Queries(db).DeleteSessionByToken(context.Background(), utils.Sha256(token))
}

// DeleteExpired removes all sessions whose expiry time is in the past.
func DeleteExpired(db *gorm.DB) error {
	return dbutil.Queries(db).DeleteExpiredSessions(context.Background(), dbutil.NullTime(time.Now()))
}
