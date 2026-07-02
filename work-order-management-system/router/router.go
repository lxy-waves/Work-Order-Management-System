package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ops-ticket/config"
	"ops-ticket/handler"
	"ops-ticket/middleware"
)

func Setup(cfg *config.Config) *gin.Engine {
	r := gin.Default()

	authHandler := &handler.AuthHandler{JWTConfig: cfg.JWT}

	api := r.Group("/api")
	{
		api.POST("/login", authHandler.Login)
		api.GET("/ping", handler.Ping)
		api.GET("/me", middleware.AuthMiddleware(cfg.JWT), handler.GetMe)
	}

	auth := api.Group("")
	auth.Use(middleware.AuthMiddleware(cfg.JWT))
	{
		auth.GET("/tickets/timeout-warning", handler.TimeoutWarning)
		auth.GET("/tickets/my-todo", handler.MyTodoTickets)
		auth.POST("/tickets", handler.CreateTicket)
		auth.GET("/tickets", handler.ListTickets)
		auth.GET("/tickets/:id", handler.GetTicket)
		auth.PUT("/tickets/:id", handler.UpdateTicket)
		auth.POST("/tickets/:id/submit", handler.SubmitTicket)
		auth.POST("/tickets/:id/approve", handler.ApproveTicket)
		auth.POST("/tickets/:id/reject", handler.RejectTicket)
		auth.POST("/tickets/:id/start", handler.StartTicket)
		auth.POST("/tickets/:id/resolve", handler.ResolveTicket)
		auth.POST("/tickets/:id/close", handler.CloseTicket)
		auth.POST("/tickets/:id/transfer", handler.TransferTicket)
		auth.GET("/reports/overview", handler.ReportOverview)
		auth.GET("/reports/by-status", handler.ReportByStatus)
		auth.GET("/reports/daily", handler.ReportDaily)
	}

	r.Static("/static", "./static")
	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/static/login.html") })

	return r
}
