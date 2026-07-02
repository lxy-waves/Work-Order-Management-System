package main

import (
	"fmt"
	"log"
	"time"

	"golang.org/x/crypto/bcrypt"

	"ops-ticket/config"
	"ops-ticket/database"
	"ops-ticket/model"
	"ops-ticket/router"
)

func main() {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	database.Init(cfg.Database)

	if err := database.DB.AutoMigrate(&model.User{}, &model.Department{}, &model.Ticket{}, &model.TicketLog{}); err != nil {
		log.Fatalf("Failed to automigrate: %v", err)
	}

	seedData()

	go startTimeoutCron()

	r := router.Setup(cfg)
	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("Server starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func seedData() {
	users := []struct {
		Username string
		RealName string
		Role     string
		DeptName string
	}{
		{"admin", "管理员", "admin", "总部"},
		{"approver", "审批员", "approver", "总部"},
		{"operator", "运维员", "operator", "总部"},
	}

	for _, u := range users {
		var existing model.User
		if database.DB.Where("username = ?", u.Username).First(&existing).Error == nil {
			continue
		}
		hashed, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
		user := model.User{
			Username: u.Username,
			RealName: u.RealName,
			Password: string(hashed),
			Role:     u.Role,
			DeptName: u.DeptName,
		}
		database.DB.Create(&user)
	}
	log.Println("Seed data inserted")
}

func startTimeoutCron() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	// Also run once at startup
	scanTimeout()

	for range ticker.C {
		scanTimeout()
	}
}

func scanTimeout() {
	result := database.DB.Exec(
		"UPDATE tickets SET is_timeout = true WHERE deadline_at < NOW() AND is_timeout = false AND status NOT IN ('resolved','closed')",
	)
	if result.Error != nil {
		log.Printf("[cron] 超时检测失败: %v", result.Error)
		return
	}
	if result.RowsAffected > 0 {
		log.Printf("[cron] 更新超时工单 %d 条", result.RowsAffected)
	}
}
