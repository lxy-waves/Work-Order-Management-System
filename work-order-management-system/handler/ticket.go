package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"ops-ticket/database"
	"ops-ticket/model"
)

// ---- state machine ----

var transitions = map[string]map[string]bool{
	"draft":       {"approving": true},
	"approving":   {"approved": true, "rejected": true},
	"approved":    {"in_progress": true, "rejected": true},
	"in_progress": {"resolved": true, "rejected": true},
	"resolved":    {"closed": true, "rejected": true},
	"rejected":    {"approving": true},
	"closed":      {},
}

func canTransit(from, to string) bool {
	if to == "rejected" && from != "closed" && from != "rejected" {
		return true
	}
	allowed, ok := transitions[from]
	if !ok {
		return false
	}
	return allowed[to]
}

// ---- helpers ----

func getUintParam(c *gin.Context, key string) uint {
	v, _ := strconv.ParseUint(c.Param(key), 10, 64)
	return uint(v)
}

func addLog(ticketID, operatorID uint, operatorName, action, comment string) {
	database.DB.Create(&model.TicketLog{
		TicketID:     ticketID,
		OperatorID:   operatorID,
		OperatorName: operatorName,
		Action:       action,
		Comment:      comment,
	})
}

func currentUser(c *gin.Context) (uint, string, string) {
	return c.GetUint("user_id"), c.GetString("username"), c.GetString("role")
}

func forbid(c *gin.Context, msg string) {
	c.JSON(http.StatusForbidden, gin.H{"error": msg})
	c.Abort()
}

// ---- POST /api/tickets ----

type CreateTicketReq struct {
	Title       string     `json:"title" binding:"required"`
	Description string     `json:"description"`
	Type        string     `json:"type" binding:"required"`
	Priority    string     `json:"priority" binding:"required"`
	HandlerID   *uint      `json:"handler_id"`
	DeptName    string     `json:"dept_name"`
	Remark      string     `json:"remark"`
	DeadlineAt  *time.Time `json:"deadline_at"`
}

func CreateTicket(c *gin.Context) {
	var req CreateTicketReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写必填字段"})
		return
	}
	if req.Type != "fault" && req.Type != "demand" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "工单类型必须为 fault 或 demand"})
		return
	}
	if req.Priority != "high" && req.Priority != "medium" && req.Priority != "low" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "优先级必须为 high/medium/low"})
		return
	}

	userID, username, _ := currentUser(c)

	deadline := req.DeadlineAt
	if deadline == nil {
		t := time.Now().Add(72 * time.Hour)
		deadline = &t
	}

	ticket := model.Ticket{
		Title:       req.Title,
		Description: req.Description,
		Type:        req.Type,
		Priority:    req.Priority,
		Status:      "draft",
		CreatorID:   userID,
		HandlerID:   req.HandlerID,
		DeptName:    req.DeptName,
		Remark:      req.Remark,
		DeadlineAt:  deadline,
	}

	if err := database.DB.Create(&ticket).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建工单失败"})
		return
	}

	ticket.TicketNo = fmt.Sprintf("OPS%s%05d", time.Now().Format("20060102"), ticket.ID)
	database.DB.Model(&ticket).Update("ticket_no", ticket.TicketNo)

	addLog(ticket.ID, userID, username, "create", "创建工单")
	c.JSON(http.StatusCreated, ticket)
}

// ---- GET /api/tickets ----

func ListTickets(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "10"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 10
	}

	query := database.DB.Model(&model.Ticket{})
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if t := c.Query("type"); t != "" {
		query = query.Where("type = ?", t)
	}

	var total int64
	query.Count(&total)

	var tickets []model.Ticket
	query.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&tickets)

	c.JSON(http.StatusOK, gin.H{
		"list":  tickets,
		"total": total,
		"page":  page,
		"size":  size,
	})
}

// ---- GET /api/tickets/:id ----

func GetTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}

	var logs []model.TicketLog
	database.DB.Where("ticket_id = ?", id).Order("id ASC").Find(&logs)

	c.JSON(http.StatusOK, gin.H{
		"ticket": ticket,
		"logs":   logs,
	})
}

// ---- PUT /api/tickets/:id ----

type UpdateTicketReq struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Type        *string `json:"type"`
	Priority    *string `json:"priority"`
	HandlerID   *uint   `json:"handler_id"`
	DeptName    *string `json:"dept_name"`
	Remark      *string `json:"remark"`
}

func UpdateTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, _ := currentUser(c)

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}
	if ticket.Status != "draft" && ticket.Status != "rejected" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅草稿或已驳回状态的工单可编辑"})
		return
	}

	var req UpdateTicketReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}

	updates := map[string]interface{}{}
	if req.Title != nil {
		updates["title"] = *req.Title
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Type != nil {
		if *req.Type != "fault" && *req.Type != "demand" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "工单类型必须为 fault 或 demand"})
			return
		}
		updates["type"] = *req.Type
	}
	if req.Priority != nil {
		if *req.Priority != "high" && *req.Priority != "medium" && *req.Priority != "low" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "优先级必须为 high/medium/low"})
			return
		}
		updates["priority"] = *req.Priority
	}
	if req.HandlerID != nil {
		updates["handler_id"] = *req.HandlerID
	}
	if req.DeptName != nil {
		updates["dept_name"] = *req.DeptName
	}
	if req.Remark != nil {
		updates["remark"] = *req.Remark
	}

	database.DB.Model(&ticket).Updates(updates)
	addLog(id, userID, username, "update", "编辑工单")

	database.DB.First(&ticket, id)
	c.JSON(http.StatusOK, ticket)
}

// ---- POST /api/tickets/:id/submit ----

func SubmitTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, _ := currentUser(c)

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}
	if !canTransit(ticket.Status, "approving") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前状态不可提交审批"})
		return
	}

	database.DB.Model(&ticket).Update("status", "approving")
	addLog(id, userID, username, "submit", "提交审批")
	c.JSON(http.StatusOK, gin.H{"message": "已提交审批"})
}

// ---- POST /api/tickets/:id/approve ----

func ApproveTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, role := currentUser(c)
	if role != "approver" && role != "admin" {
		forbid(c, "仅审批员可执行此操作")
		return
	}

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}
	if !canTransit(ticket.Status, "approved") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前状态不可审批通过"})
		return
	}

	database.DB.Model(&ticket).Update("status", "approved")
	addLog(id, userID, username, "approve", "审批通过")
	c.JSON(http.StatusOK, gin.H{"message": "审批通过"})
}

// ---- POST /api/tickets/:id/reject ----

type RejectReq struct {
	Comment string `json:"comment" binding:"required"`
}

func RejectTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, role := currentUser(c)
	if role != "approver" && role != "admin" {
		forbid(c, "仅审批员可执行此操作")
		return
	}

	var req RejectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写驳回原因"})
		return
	}

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}
	if !canTransit(ticket.Status, "rejected") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前状态不可驳回"})
		return
	}

	database.DB.Model(&ticket).Update("status", "rejected")
	addLog(id, userID, username, "reject", req.Comment)
	c.JSON(http.StatusOK, gin.H{"message": "已驳回"})
}

// ---- POST /api/tickets/:id/start ----

func StartTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, role := currentUser(c)
	if role != "operator" && role != "admin" {
		forbid(c, "仅运维员可执行此操作")
		return
	}

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}
	if !canTransit(ticket.Status, "in_progress") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前状态不可开始处理"})
		return
	}

	database.DB.Model(&ticket).Update("status", "in_progress")
	addLog(id, userID, username, "start", "开始处理")
	c.JSON(http.StatusOK, gin.H{"message": "已开始处理"})
}

// ---- POST /api/tickets/:id/resolve ----

type ResolveReq struct {
	Comment string `json:"comment" binding:"required"`
}

func ResolveTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, role := currentUser(c)
	if role != "operator" && role != "admin" {
		forbid(c, "仅运维员可执行此操作")
		return
	}

	var req ResolveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写回单说明"})
		return
	}

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}
	if !canTransit(ticket.Status, "resolved") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前状态不可完成回单"})
		return
	}

	database.DB.Model(&ticket).Update("status", "resolved")
	addLog(id, userID, username, "resolve", req.Comment)
	c.JSON(http.StatusOK, gin.H{"message": "已完成回单"})
}

// ---- POST /api/tickets/:id/close ----

func CloseTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, _ := currentUser(c)

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}
	if !canTransit(ticket.Status, "closed") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前状态不可关闭工单"})
		return
	}

	database.DB.Model(&ticket).Update("status", "closed")
	addLog(id, userID, username, "close", "关闭工单")
	c.JSON(http.StatusOK, gin.H{"message": "工单已关闭"})
}

// ---- GET /api/tickets/my-todo ----

func MyTodoTickets(c *gin.Context) {
	userID, _, _ := currentUser(c)

	var tickets []model.Ticket
	database.DB.Where("handler_id = ? AND status NOT IN ?", userID, []string{"closed", "rejected"}).
		Order("id DESC").Find(&tickets)

	c.JSON(http.StatusOK, gin.H{"list": tickets, "total": len(tickets)})
}

// ---- POST /api/tickets/:id/transfer ----

type TransferReq struct {
	ToUserID uint   `json:"to_user_id" binding:"required"`
	Reason   string `json:"reason" binding:"required"`
}

func TransferTicket(c *gin.Context) {
	id := getUintParam(c, "id")
	userID, username, _ := currentUser(c)

	var req TransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写转交目标和原因"})
		return
	}

	var ticket model.Ticket
	if err := database.DB.First(&ticket, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "工单不存在"})
		return
	}

	// Check target user exists
	var target model.User
	if err := database.DB.First(&target, req.ToUserID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目标用户不存在"})
		return
	}

	database.DB.Model(&ticket).Update("handler_id", req.ToUserID)
	addLog(id, userID, username, "transfer", fmt.Sprintf("转交给 %s：%s", target.RealName, req.Reason))
	c.JSON(http.StatusOK, gin.H{"message": "已转交"})
}

// ---- GET /api/tickets/timeout-warning ----

func TimeoutWarning(c *gin.Context) {
	var tickets []model.Ticket
	database.DB.Where("is_timeout = ? AND status NOT IN ?", true, []string{"resolved", "closed"}).
		Order("id DESC").Find(&tickets)

	c.JSON(http.StatusOK, gin.H{"list": tickets, "total": len(tickets)})
}
