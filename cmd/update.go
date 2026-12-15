package cmd

import (
	"github.com/ananthakumaran/paisa/internal/model"
	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/utils"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

var updateJournal bool
var updateCommodities bool
var updatePortfolios bool

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Sync journal data",
	Run: func(cmd *cobra.Command, args []string) {
		db, err := utils.OpenDB()
		if err != nil {
			log.Fatal(err)
		}

		if err := migration.RunMigrations(db); err != nil {
			log.Fatal(err)
		}

		syncAll := !updateJournal && !updateCommodities && !updatePortfolios

		if syncAll || updateJournal {
			result, err := model.SyncJournal(db, false)
			if err != nil {
				log.Fatal(result.Message)
			}
		}

		if syncAll || updateCommodities {
			if _, err := model.SyncCommodities(db, false, nil); err != nil {
				log.Fatal(err)
			}
		}

		if syncAll || updatePortfolios {
			if err := model.SyncPortfolios(db); err != nil {
				log.Fatal(err)
			}
		}

		if syncAll {
			if err := model.SyncCII(db); err != nil {
				log.Fatal(err)
			}
		}
	},
}

func init() {
	rootCmd.AddCommand(updateCmd)
	updateCmd.Flags().BoolVarP(&updateJournal, "journal", "j", false, "update journal")
	updateCmd.Flags().BoolVarP(&updateCommodities, "commodity", "c", false, "update commodities")
	updateCmd.Flags().BoolVarP(&updatePortfolios, "portfolio", "p", false, "update mutualfund portfolios")
}
