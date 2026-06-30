package model

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BaseModel supplies an application-generated UUID primary key to each entity.
type BaseModel struct {
	ID uuid.UUID `gorm:"type:uuid;primaryKey"`
}

// BeforeCreate generates an ID when a new model was not given one explicitly.
func (m *BaseModel) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}

	return nil
}
