package model

import (
	"errors"
	"strings"
	"time"
)

var ErrNameRequired = errors.New("brewery name is required")

type Brewery struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Website     *string `json:"website,omitempty"`
	City        *string `json:"city,omitempty"`
	State       *string `json:"state,omitempty"`
	ImageURL    *string `json:"imageUrl,omitempty"`
	// IsActive marks a brewery inactive without deleting its record.
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// NormalizeName trims surrounding whitespace; PostgreSQL enforces uniqueness
// case-insensitively on the trimmed name.
func NormalizeName(name string) string {
	return strings.TrimSpace(name)
}

func (b Brewery) Validate() error {
	if NormalizeName(b.Name) == "" {
		return ErrNameRequired
	}
	return nil
}
