package apitoken

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/utils"
	"gorm.io/gorm"
)

// ApiToken represents a user-generated API token for mobile/external clients.
type ApiToken struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	Name       string     `gorm:"not null" json:"name"`
	TokenHash  string     `gorm:"uniqueIndex;not null" json:"-"`
	Prefix     string     `gorm:"not null" json:"prefix"`
	CreatedAt  time.Time  `gorm:"not null" json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

func (ApiToken) TableName() string {
	return "api_tokens"
}

// Create generates a new random API token, persists its SHA-256 hash, and returns the record alongside the raw token once.
func Create(db *gorm.DB, name string) (*ApiToken, string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, "", errors.New("token name is required")
	}

	rawBytes := make([]byte, 20)
	if _, err := rand.Read(rawBytes); err != nil {
		return nil, "", err
	}
	rawToken := "paisa_" + hex.EncodeToString(rawBytes)
	prefix := rawToken[:14]
	hash := utils.Sha256(rawToken)

	record := &ApiToken{
		Name:      trimmed,
		TokenHash: hash,
		Prefix:    prefix,
		CreatedAt: time.Now(),
	}
	if err := db.Create(record).Error; err != nil {
		return nil, "", err
	}
	return record, rawToken, nil
}

// List returns all active API tokens ordered newest-first.
func List(db *gorm.DB) ([]ApiToken, error) {
	var tokens []ApiToken
	if err := db.Order("created_at DESC, id DESC").Find(&tokens).Error; err != nil {
		return nil, err
	}
	return tokens, nil
}

// Delete revokes an API token by its ID.
func Delete(db *gorm.DB, id uint) (bool, error) {
	res := db.Delete(&ApiToken{}, id)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// Verify checks whether rawToken matches a stored API token hash and updates last_used_at.
func Verify(db *gorm.DB, rawToken string) (*ApiToken, bool) {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return nil, false
	}
	hash := utils.Sha256(trimmed)
	var record ApiToken
	if err := db.Where("token_hash = ?", hash).First(&record).Error; err != nil {
		return nil, false
	}
	now := time.Now()
	_ = db.Model(&record).Update("last_used_at", now).Error
	record.LastUsedAt = &now
	return &record, true
}
