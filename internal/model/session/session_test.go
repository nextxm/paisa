package session

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openSessionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, migration.RunMigrations(db))
	return db
}

func TestSessionLifecycle(t *testing.T) {
	db := openSessionTestDB(t)

	sess, err := Create(db, "alice")
	require.NoError(t, err)
	assert.NotEmpty(t, sess.Token)
	assert.Equal(t, "alice", sess.Username)
	assert.True(t, sess.ExpiresAt.After(time.Now()))

	// Database must store only the SHA-256 hash, never the raw token.
	var stored Session
	require.NoError(t, db.First(&stored, sess.ID).Error)
	assert.NotEqual(t, sess.Token, stored.Token)
	assert.Equal(t, utils.Sha256(sess.Token), stored.Token)

	found, err := FindByToken(db, sess.Token)
	require.NoError(t, err)
	assert.Equal(t, sess.Token, found.Token)
	assert.Equal(t, "alice", found.Username)

	// Missing token returns ErrRecordNotFound
	_, err = FindByToken(db, "does-not-exist")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// DeleteByToken removes session
	require.NoError(t, DeleteByToken(db, sess.Token))
	_, err = FindByToken(db, sess.Token)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// Expired session is ignored by FindByToken and removed by DeleteExpired
	expired := Session{
		Token:     "expired-token",
		Username:  "bob",
		ExpiresAt: time.Now().Add(-1 * time.Hour),
		CreatedAt: time.Now().Add(-25 * time.Hour),
	}
	require.NoError(t, db.Create(&expired).Error)
	_, err = FindByToken(db, "expired-token")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	require.NoError(t, DeleteExpired(db))
	var count int64
	require.NoError(t, db.Model(&Session{}).Where("token = ?", "expired-token").Count(&count).Error)
	assert.Equal(t, int64(0), count)
}
