package import_preset

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"gorm.io/gorm"
)

type PresetType string

const (
	Builtin PresetType = "builtin"
	Custom  PresetType = "custom"
)

// Preset stores user-defined import preset configuration in SQLite.
type Preset struct {
	ID              uint              `gorm:"primaryKey"`
	Name            string            `gorm:"uniqueIndex;not null"`
	ColumnMappings  map[string]string `gorm:"serializer:json;type:text;not null"`
	DateFormat      string            `gorm:"not null"`
	DefaultAccounts map[string]string `gorm:"serializer:json;type:text;not null"`
	Delimiter       string            `gorm:"not null;default:','"`
}

// ImportPreset is the API shape returned to frontend clients.
type ImportPreset struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	ColumnMappings  map[string]string `json:"column_mappings"`
	DateFormat      string            `json:"date_format"`
	DefaultAccounts map[string]string `json:"default_accounts"`
	Delimiter       string            `json:"delimiter"`
	PresetType      PresetType        `json:"preset_type"`
}

func presetFromSQLCRow(r sqlcdb.Preset) Preset {
	var colMappings map[string]string
	_ = json.Unmarshal([]byte(r.ColumnMappings), &colMappings)
	var defAccounts map[string]string
	_ = json.Unmarshal([]byte(r.DefaultAccounts), &defAccounts)
	return Preset{
		ID:              uint(r.ID),
		Name:            r.Name,
		ColumnMappings:  colMappings,
		DateFormat:      r.DateFormat,
		DefaultAccounts: defAccounts,
		Delimiter:       r.Delimiter,
	}
}

func All(db *gorm.DB) ([]ImportPreset, error) {
	rows, err := dbutil.Queries(db).ListPresets(context.Background())
	if err != nil {
		return nil, err
	}

	presets := make([]ImportPreset, 0, len(rows)+len(BuiltinPresets()))
	for _, r := range rows {
		presets = append(presets, toCustomAPI(presetFromSQLCRow(r)))
	}
	presets = append(presets, BuiltinPresets()...)
	sort.SliceStable(presets, func(i, j int) bool {
		if presets[i].PresetType != presets[j].PresetType {
			return presets[i].PresetType < presets[j].PresetType
		}
		return presets[i].Name < presets[j].Name
	})
	return presets, nil
}

func Upsert(db *gorm.DB, preset ImportPreset) (ImportPreset, error) {
	if isBuiltin(preset.Name) {
		return ImportPreset{}, fmt.Errorf("cannot overwrite builtin preset %q", preset.Name)
	}

	colMappings := preset.ColumnMappings
	if colMappings == nil {
		colMappings = map[string]string{}
	}
	defAccounts := preset.DefaultAccounts
	if defAccounts == nil {
		defAccounts = map[string]string{}
	}
	delimiter := preset.Delimiter
	if delimiter == "" {
		delimiter = ","
	}

	colJSON, err := json.Marshal(colMappings)
	if err != nil {
		return ImportPreset{}, err
	}
	defJSON, err := json.Marshal(defAccounts)
	if err != nil {
		return ImportPreset{}, err
	}

	saved, err := dbutil.Queries(db).UpsertPreset(context.Background(), sqlcdb.UpsertPresetParams{
		Name:            preset.Name,
		ColumnMappings:  string(colJSON),
		DateFormat:      preset.DateFormat,
		DefaultAccounts: string(defJSON),
		Delimiter:       delimiter,
	})
	if err != nil {
		return ImportPreset{}, err
	}
	return toCustomAPI(presetFromSQLCRow(saved)), nil
}

func Delete(db *gorm.DB, name string) error {
	if isBuiltin(name) {
		return fmt.Errorf("cannot delete builtin preset %q", name)
	}
	return dbutil.Queries(db).DeletePreset(context.Background(), name)
}

func BuiltinPresets() []ImportPreset {
	return []ImportPreset{
		{
			ID:   buildID("Generic Bank CSV", Builtin),
			Name: "Generic Bank CSV",
			ColumnMappings: map[string]string{
				"date": "A", "description": "B", "debit": "C", "credit": "D", "balance": "E",
			},
			DateFormat:      "YYYY-MM-DD",
			DefaultAccounts: map[string]string{"asset": "Assets:Checking"},
			Delimiter:       ",",
			PresetType:      Builtin,
		},
		{
			ID:   buildID("Chase Credit Card CSV", Builtin),
			Name: "Chase Credit Card CSV",
			ColumnMappings: map[string]string{
				"date": "A", "description": "B", "category": "C", "type": "D", "amount": "E",
			},
			DateFormat:      "MM/DD/YYYY",
			DefaultAccounts: map[string]string{"liability": "Liabilities:CreditCard:Chase"},
			Delimiter:       ",",
			PresetType:      Builtin,
		},
		{
			ID:   buildID("SBI Account Statement CSV", Builtin),
			Name: "SBI Account Statement CSV",
			ColumnMappings: map[string]string{
				"date": "A", "description": "C", "debit": "E", "credit": "F",
			},
			DateFormat:      "D MMM YYYY",
			DefaultAccounts: map[string]string{"asset": "Assets:Checking:SBI"},
			Delimiter:       ",",
			PresetType:      Builtin,
		},
		{
			ID:   buildID("ICICI Credit Card CSV", Builtin),
			Name: "ICICI Credit Card CSV",
			ColumnMappings: map[string]string{
				"date": "A", "description": "C", "amount": "F", "dr_cr": "G",
			},
			DateFormat:      "DD/MM/YYYY",
			DefaultAccounts: map[string]string{"liability": "Liabilities:CreditCard:ICICI"},
			Delimiter:       ",",
			PresetType:      Builtin,
		},
		{
			ID:   buildID("Kotak Bank Statement CSV", Builtin),
			Name: "Kotak Bank Statement CSV",
			ColumnMappings: map[string]string{
				"date": "B", "description": "D", "amount": "F", "dr_cr": "G", "balance": "H",
			},
			DateFormat:      "DD-MM-YY",
			DefaultAccounts: map[string]string{"asset": "Assets:Checking:Kotak"},
			Delimiter:       ",",
			PresetType:      Builtin,
		},
	}
}

func toCustomAPI(p Preset) ImportPreset {
	return ImportPreset{
		ID:              buildID(p.Name, Custom),
		Name:            p.Name,
		ColumnMappings:  p.ColumnMappings,
		DateFormat:      p.DateFormat,
		DefaultAccounts: p.DefaultAccounts,
		Delimiter:       p.Delimiter,
		PresetType:      Custom,
	}
}

func buildID(name string, presetType PresetType) string {
	return fmt.Sprintf("%s:%s", presetType, name)
}

func isBuiltin(name string) bool {
	for _, preset := range BuiltinPresets() {
		if preset.Name == name {
			return true
		}
	}
	return false
}

// FindByName returns a custom or builtin preset matching name (case-insensitive).
func FindByName(db *gorm.DB, name string) (ImportPreset, bool, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ImportPreset{}, false, nil
	}
	if db != nil {
		var custom Preset
		err := db.Where("LOWER(name) = ?", strings.ToLower(trimmed)).First(&custom).Error
		if err == nil {
			return toCustomAPI(custom), true, nil
		}
		if err != gorm.ErrRecordNotFound {
			return ImportPreset{}, false, err
		}
	}
	for _, preset := range BuiltinPresets() {
		if strings.EqualFold(preset.Name, trimmed) {
			return preset, true, nil
		}
	}
	return ImportPreset{}, false, nil
}
