// Package model contains synthetic models shared by the generator tests.
package model

import (
	"database/sql"
	"time"

	"gorm.io/gorm"
)

type Status int16

type Details struct {
	Label string
	Limit uint8
}

type Record struct {
	ID        uint
	TenantID  int
	Revision  int64
	Active    bool
	Name      string
	Status    Status
	Notes     *string
	Price     float64
	StartsAt  time.Time
	EndsAt    *time.Time
	DeletedAt gorm.DeletedAt
	Payload   []byte
	Code      sql.NullString
	Details   Details `gorm:"embedded;embeddedPrefix:extra_"`
}

type Summary struct {
	ID     uint
	Status Status
	Notes  *string
}

type Item struct {
	ID       int
	RecordID uint
	Record   Record
	Attrs    []string `gorm:"serializer:json"`
}

type Hooked struct {
	ID    int
	Calls int `gorm:"-"`
}

func (h *Hooked) AfterFind(*gorm.DB) error {
	h.Calls++
	return nil
}

type Complex struct {
	ID        int
	Info      *Details `gorm:"embedded;embeddedPrefix:info_"`
	WriteOnly string   `gorm:"<-:create;->:false"`
	Field     string   `gorm:"column:custom_name"`
}
