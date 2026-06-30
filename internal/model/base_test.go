package model

import (
	"testing"

	"github.com/google/uuid"
)

func TestBaseModelBeforeCreate(t *testing.T) {
	existingID := uuid.New()
	tests := []struct {
		name   string
		model  BaseModel
		wantID uuid.UUID
	}{
		{
			name:   "generates a missing ID",
			model:  BaseModel{},
			wantID: uuid.Nil,
		},
		{
			name:   "preserves an existing ID",
			model:  BaseModel{ID: existingID},
			wantID: existingID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.model.BeforeCreate(nil); err != nil {
				t.Fatalf("before create: %v", err)
			}

			if tt.wantID == uuid.Nil && tt.model.ID == uuid.Nil {
				t.Fatal("expected a generated UUID")
			}
			if tt.wantID != uuid.Nil && tt.model.ID != tt.wantID {
				t.Fatalf("expected ID %s, got %s", tt.wantID, tt.model.ID)
			}
		})
	}
}
