package domain

import "time"

// Problem 题目草稿（后续可扩展题面、测试数据、工作流状态等字段）。
type Problem struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Title     string    `gorm:"size:512;not null" json:"title"`
	Brief     string    `gorm:"type:text" json:"brief"`
	CreatedAt time.Time `json:"created_at"`
}

func (Problem) TableName() string {
	return "problems"
}
