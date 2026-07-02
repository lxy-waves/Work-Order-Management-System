package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"ops-ticket/database"
)

func ReportOverview(c *gin.Context) {
	var total, pending, resolvedToday, timeoutCount int64

	database.DB.Table("tickets").Count(&total)
	database.DB.Table("tickets").Where("status NOT IN ('resolved','closed')").Count(&pending)
	database.DB.Table("tickets").Where("DATE(updated_at) = ? AND status IN ('resolved','closed')", time.Now().Format("2006-01-02")).Count(&resolvedToday)
	database.DB.Table("tickets").Where("is_timeout = ? AND status NOT IN ('resolved','closed')", true).Count(&timeoutCount)

	c.JSON(http.StatusOK, gin.H{
		"total":         total,
		"pending":       pending,
		"resolved_today": resolvedToday,
		"timeout_count":  timeoutCount,
	})
}

func ReportByStatus(c *gin.Context) {
	type row struct {
		Status string `json:"status"`
		Count  int64  `json:"count"`
	}
	var rows []row
	database.DB.Table("tickets").Select("status, COUNT(*) as count").Group("status").Scan(&rows)
	if rows == nil {
		rows = []row{}
	}
	c.JSON(http.StatusOK, rows)
}

func ReportDaily(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	if days < 1 || days > 365 {
		days = 7
	}

	type row struct {
		Date  string `json:"date"`
		Count int64  `json:"count"`
	}

	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
	var rows []row
	database.DB.Table("tickets").
		Select("DATE(created_at) as date, COUNT(*) as count").
		Where("created_at >= ?", cutoff).
		Group("DATE(created_at)").
		Order("date ASC").
		Scan(&rows)

	if rows == nil {
		rows = []row{}
	}
	c.JSON(http.StatusOK, rows)
}
