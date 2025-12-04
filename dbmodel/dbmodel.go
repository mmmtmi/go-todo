package dbmodel

import "time"

type User struct {
	ID           string `gorm:"primaryKey;size:64"`
	Name         string `gorm:"size:255;not null"`
	Email        string `gorm:uniqueIndex`
	PasswordHash string `gorm:"not null"`
}

type Todo struct {
	ID        int       `gorm:"primaryKey;autoIncrement"`
	Text      string    `gorm:"size:255;not null"`
	Done      bool      `gorm:"not null;default:false"`
	UserID    string    `gorm:"index;not null"`
	User      User      `gorm:"foreignKey:UserID;references:ID"`
	UpdatedAt time.Time `gorm:"autoUpdateTime"`
}
