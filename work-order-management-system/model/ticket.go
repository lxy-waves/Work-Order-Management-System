package model

import "time"

type Ticket struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	TicketNo    string    `gorm:"uniqueIndex;size:32;not null" json:"ticket_no"`
	Title       string    `gorm:"size:256;not null" json:"title"`
	Description string    `gorm:"type:text" json:"description"`
	Type        string    `gorm:"size:16;not null" json:"type"`
	Priority    string    `gorm:"size:16;not null;default:medium" json:"priority"`
	Status      string    `gorm:"size:32;not null;default:draft" json:"status"`
	CreatorID   uint      `gorm:"not null" json:"creator_id"`
	HandlerID   *uint     `json:"handler_id"`
	DeptName    string    `gorm:"size:128" json:"dept_name"`
	Remark      string    `gorm:"type:text" json:"remark"`
	DeadlineAt  *time.Time `json:"deadline_at"`
	IsTimeout   bool      `gorm:"default:false" json:"is_timeout"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TicketLog struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	TicketID     uint      `gorm:"not null;index" json:"ticket_id"`
	OperatorID   uint      `gorm:"not null" json:"operator_id"`
	OperatorName string    `gorm:"size:64;not null" json:"operator_name"`
	Action       string    `gorm:"size:32;not null" json:"action"`
	Comment      string    `gorm:"type:text" json:"comment"`
	CreatedAt    time.Time `json:"created_at"`
}
