package model

import "time"

type User struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Username  string    `gorm:"uniqueIndex;size:64;not null" json:"username"`
	RealName  string    `gorm:"size:64;not null" json:"real_name"`
	Password  string    `gorm:"size:256;not null" json:"-"`
	Role      string    `gorm:"size:32;not null;default:operator" json:"role"`
	DeptName  string    `gorm:"size:128" json:"dept_name"`
	CreatedAt time.Time `json:"created_at"`
}
