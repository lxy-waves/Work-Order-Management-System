package main

import (
	"fmt"
	"log"
	"math/rand"
	"time"

	"golang.org/x/crypto/bcrypt"

	"ops-ticket/config"
	"ops-ticket/database"
	"ops-ticket/model"
)

func main() {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	database.Init(cfg.Database)

	// Auto migrate
	if err := database.DB.AutoMigrate(&model.User{}, &model.Department{}, &model.Ticket{}, &model.TicketLog{}); err != nil {
		log.Fatalf("Failed to migrate: %v", err)
	}

	// Clean existing data
	database.DB.Exec("DELETE FROM ticket_logs")
	database.DB.Exec("DELETE FROM tickets")
	database.DB.Exec("DELETE FROM users")

	// Create 5 users
	users := []model.User{
		{Username: "admin", RealName: "管理员", Role: "admin", DeptName: "总部"},
		{Username: "approver1", RealName: "审批员张三", Role: "approver", DeptName: "技术部"},
		{Username: "approver2", RealName: "审批员李四", Role: "approver", DeptName: "运维部"},
		{Username: "operator1", RealName: "运维员王五", Role: "operator", DeptName: "技术部"},
		{Username: "operator2", RealName: "运维员赵六", Role: "operator", DeptName: "运维部"},
	}
	for i := range users {
		hashed, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
		users[i].Password = string(hashed)
		database.DB.Create(&users[i])
	}
	fmt.Printf("Created %d users\n", len(users))

	// Ticket data: title, type, priority, status, desc
	ticketDefs := []struct {
		Title    string
		Type     string
		Priority string
		Status   string
		Desc     string
	}{
		{"数据库连接池耗尽告警", "fault", "high", "draft", "生产环境数据库连接池频繁报警"},
		{"Redis缓存穿透导致响应延迟", "fault", "high", "draft", "高峰期Redis命中率下降至60%"},
		{"监控告警规则优化需求", "demand", "medium", "submitting", "需要新增磁盘IO和网络流量监控"},
		{"OA系统单点登录集成", "demand", "high", "submitting", "对接企业微信SSO实现统一认证"},
		{"API网关限流策略调整", "fault", "medium", "approving", "部分接口被恶意刷量需紧急限流"},
		{"日志采集Agent内存泄漏", "fault", "high", "approving", "filebeat进程占用内存持续增长"},
		{"应用发布流水线构建失败", "fault", "high", "approving", "Jenkins构建报错缺少依赖包"},
		{"堡垒机账号权限回收需求", "demand", "low", "approved", "离职员工堡垒机账号未及时回收"},
		{"K8s集群节点扩容申请", "demand", "medium", "approved", "业务增长需要新增3个worker节点"},
		{"CDN加速静态资源配置", "demand", "medium", "approved", "前端静态资源加载过慢需接入CDN"},
		{"Nginx配置热加载失效", "fault", "high", "in_progress", "修改配置后reload不生效"},
		{"消息队列积压超过阈值", "fault", "high", "in_progress", "Kafka consumer lag超过10万条"},
		{"定时任务调度异常排查", "fault", "medium", "in_progress", "crontab任务未按时执行"},
		{"服务器SSL证书即将过期", "fault", "high", "resolved", "*.example.com证书3天后过期"},
		{"分布式锁死锁问题修复", "fault", "medium", "resolved", "Redis分布式锁未正确释放"},
		{"微服务链路追踪接入", "demand", "low", "resolved", "接入SkyWalking实现全链路追踪"},
		{"数据库主从同步延迟修复", "fault", "high", "closed", "主从延迟超过30秒影响读库"},
		{"存储空间扩容至2TB", "demand", "medium", "closed", "NAS存储使用率已达85%需扩容"},
		{"DNS解析异常导致服务不可用", "fault", "high", "closed", "内网DNS解析偶发超时"},
		{"统一日志平台搭建", "demand", "medium", "rejected", "搭建ELK统一日志收集分析平台"},
	}

	tickets := make([]model.Ticket, 0, len(ticketDefs))
	for i, td := range ticketDefs {
		creatorID := users[rand.Intn(len(users))].ID
		var handlerID *uint
		if td.Status != "draft" {
			hID := users[2+rand.Intn(3)].ID // operator1 or operator2
			handlerID = &hID
		}

		ticket := model.Ticket{
			TicketNo:    fmt.Sprintf("OPS%s%05d", time.Now().AddDate(0, 0, -i).Format("20060102"), 1000+i+1),
			Title:       td.Title,
			Description: td.Desc,
			Type:        td.Type,
			Priority:    td.Priority,
			Status:      td.Status,
			CreatorID:   creatorID,
			HandlerID:   handlerID,
			DeptName:    users[rand.Intn(len(users))].DeptName,
			CreatedAt:   time.Now().AddDate(0, 0, -i),
			UpdatedAt:   time.Now().AddDate(0, 0, -i+rand.Intn(3)),
		}
		database.DB.Create(&ticket)
		tickets = append(tickets, ticket)
	}
	fmt.Printf("Created %d tickets\n", len(tickets))

	// Timeout tickets: set 5 tickets deadline to past
	timeoutIDs := []uint{tickets[0].ID, tickets[4].ID, tickets[8].ID, tickets[12].ID, tickets[16].ID}
	for _, id := range timeoutIDs {
		database.DB.Model(&model.Ticket{}).Where("id = ?", id).Updates(map[string]interface{}{
			"deadline_at": time.Now().Add(-24 * time.Hour),
			"is_timeout":  true,
		})
	}
	fmt.Printf("Set %d tickets as timeout\n", len(timeoutIDs))

	// Create 2-4 log entries per ticket
	actions := map[string][]string{
		"draft":       {"create"},
		"submitting":  {"create", "submit"},
		"approving":   {"create", "submit"},
		"approved":    {"create", "submit", "approve"},
		"in_progress": {"create", "submit", "approve", "start"},
		"resolved":    {"create", "submit", "approve", "start", "resolve"},
		"closed":      {"create", "submit", "approve", "start", "resolve", "close"},
		"rejected":    {"create", "submit", "reject"},
	}

	comments := map[string]string{
		"create":  "创建工单",
		"submit":  "提交审批",
		"approve": "审批通过，请尽快处理",
		"start":   "开始处理该工单",
		"resolve": "问题已修复，请确认",
		"close":   "确认完成，关闭工单",
		"reject":  "需求不明确，请补充详细说明后重新提交",
	}

	// Build user lookup by ID
	userMap := make(map[uint]model.User)
	for _, u := range users {
		userMap[u.ID] = u
	}

	logCount := 0
	for _, t := range tickets {
		actList := actions[t.Status]
		for j, act := range actList {
			var operatorID uint
			var operatorName string
			switch act {
			case "create":
				operatorID = t.CreatorID
				operatorName = userMap[operatorID].RealName
			case "submit":
				operatorID = t.CreatorID
				operatorName = userMap[operatorID].RealName
			case "approve", "reject":
				operatorID = users[1+rand.Intn(2)].ID // approver1 or approver2
				operatorName = userMap[operatorID].RealName
			default:
				operatorID = *t.HandlerID
				operatorName = userMap[operatorID].RealName
			}

			logEntry := model.TicketLog{
				TicketID:     t.ID,
				OperatorID:   operatorID,
				OperatorName: operatorName,
				Action:       act,
				Comment:      comments[act],
				CreatedAt:    t.CreatedAt.Add(time.Duration(j*30) * time.Minute),
			}
			database.DB.Create(&logEntry)
			logCount++
		}
	}
	fmt.Printf("Created %d log entries\n", logCount)
	fmt.Println("\n=== Seed data ready ===")
	fmt.Println("Users: admin/approver1/approver2/operator1/operator2 (password: 123456)")
	fmt.Printf("Tickets: %d (draft:%d submitting:%d approving:%d approved:%d in_progress:%d resolved:%d closed:%d rejected:%d)\n",
		len(tickets),
		countByStatus(tickets, "draft"),
		countByStatus(tickets, "submitting"),
		countByStatus(tickets, "approving"),
		countByStatus(tickets, "approved"),
		countByStatus(tickets, "in_progress"),
		countByStatus(tickets, "resolved"),
		countByStatus(tickets, "closed"),
		countByStatus(tickets, "rejected"),
	)
	fmt.Printf("Timeout: 5 tickets\n")
}

func countByStatus(tickets []model.Ticket, status string) int {
	n := 0
	for _, t := range tickets {
		if t.Status == status {
			n++
		}
	}
	return n
}
