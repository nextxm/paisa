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
	ID       uint `gorm:"primaryKey" json:"id"`
	AMC      string
	Code     string
	Name     string
	Type     string
	Category string
	NAVName  string
}

func Count(db *gorm.DB) int64 {
	count, err := dbutil.Queries(db).CountMFSchemes(context.Background())
	if err != nil {
		return 0
	}
	return count
}

func UpsertAll(db *gorm.DB, schemes []*Scheme) {
	err := db.Transaction(func(tx *gorm.DB) error {
		ctx := context.Background()
		q := dbutil.Queries(tx)
		if err := q.DeleteAllMFSchemes(ctx); err != nil {
			return err
		}
		for _, s := range schemes {
			if err := q.InsertMFScheme(ctx, sqlcdb.InsertMFSchemeParams{
				Amc:      dbutil.NullString(s.AMC),
				Code:     dbutil.NullString(s.Code),
				Name:     dbutil.NullString(s.Name),
				Type:     dbutil.NullString(s.Type),
				Category: dbutil.NullString(s.Category),
				NavName:  dbutil.NullString(s.NAVName),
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

func GetAMCCompletions(db *gorm.DB) []price.AutoCompleteItem {
	amcs, err := dbutil.Queries(db).ListMFSchemeAMCs(context.Background())
	if err != nil {
		return nil
	}
	items := make([]price.AutoCompleteItem, 0, len(amcs))
	for _, amc := range amcs {
		if amc.Valid {
			items = append(items, price.AutoCompleteItem{Label: amc.String, ID: amc.String})
		}
	}
	return items
}

func GetNAVNameCompletions(db *gorm.DB, amc string) []price.AutoCompleteItem {
	rows, err := dbutil.Queries(db).ListOpenEndedMFSchemesByAMC(context.Background(), dbutil.NullString(amc))
	if err != nil {
		return nil
	}
	items := make([]price.AutoCompleteItem, len(rows))
	for i, r := range rows {
		items[i] = price.AutoCompleteItem{Label: r.NavName.String, ID: r.Code.String}
	}
	return items
}
