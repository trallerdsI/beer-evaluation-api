package model

import (
	"errors"
	"testing"
)

func TestBreweryValidateRequiresNonWhitespaceName(t *testing.T) {
	for _, name := range []string{"", " \t\n"} {
		if err := (Brewery{Name: name}).Validate(); !errors.Is(err, ErrNameRequired) {
			t.Errorf("Validate() with name %q = %v, want ErrNameRequired", name, err)
		}
	}
	if err := (Brewery{Name: "  Cervejaria  "}).Validate(); err != nil {
		t.Fatalf("Validate() with a non-empty name: %v", err)
	}
}
