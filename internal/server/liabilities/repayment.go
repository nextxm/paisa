package liabilities

import (
	"time"

	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func GetRepayment(db *gorm.DB) gin.H {
	return GetRepaymentAsOf(db, utils.ToDate(utils.Now()))
}

func GetRepaymentAsOf(db *gorm.DB, asOfDate time.Time) gin.H {
	postings := query.Init(db).UntilDate(asOfDate).Like("Liabilities:%").Credit().All()
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)
	expenses := query.Init(db).UntilDate(asOfDate).Like("Expenses:Interest:%").All()
	postings = append(postings, expenses...)
	return gin.H{"repayments": postings}
}
