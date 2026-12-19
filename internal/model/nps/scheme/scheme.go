package scheme

import (
	"context"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/ananthakumaran/paisa/internal/model/price"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type Scheme struct {
	ID         uint `gorm:"primaryKey" json:"id"`
	PFMName    string
	SchemeID   string
	SchemeName string
}

func (Scheme) TableName() string {
	return "nps_schemes"
}

func Count(db *gorm.DB) int64 {
	count, err := dbutil.Queries(db).CountNPSSchemes(context.Background())
	if err != nil {
		return 0
	}
	return count
}

func UpsertAll(db *gorm.DB, schemes []*Scheme) {
	err := db.Transaction(func(tx *gorm.DB) error {
		ctx := context.Background()
		q := dbutil.Queries(tx)
		if err := q.DeleteAllNPSSchemes(ctx); err != nil {
			return err
		}
		for _, s := range schemes {
			if err := q.InsertNPSScheme(ctx, sqlcdb.InsertNPSSchemeParams{
				PfmName:    dbutil.NullString(s.PFMName),
				SchemeID:   dbutil.NullString(s.SchemeID),
				SchemeName: dbutil.NullString(s.SchemeName),
			}); err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		log.Fatal(err)
	}
}

func GetPFMCompletions(db *gorm.DB) []price.AutoCompleteItem {
	pfms, err := dbutil.Queries(db).ListNPSSchemePFMs(context.Background())
	if err != nil {
		return nil
	}
	items := make([]price.AutoCompleteItem, 0, len(pfms))
	for _, pfm := range pfms {
		if pfm.Valid {
			items = append(items, price.AutoCompleteItem{Label: pfm.String, ID: pfm.String})
		}
	}
	return items
}

func GetSchemeNameCompletions(db *gorm.DB, pfm string) []price.AutoCompleteItem {
	rows, err := dbutil.Queries(db).ListNPSSchemesByPFM(context.Background(), dbutil.NullString(pfm))
	if err != nil {
		return nil
	}
	items := make([]price.AutoCompleteItem, len(rows))
	for i, r := range rows {
		items[i] = price.AutoCompleteItem{Label: r.SchemeName.String, ID: r.SchemeID.String}
	}
	return items
}
