package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestDialogCancelled(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"wails", errors.New("cancelled by user"), true},
		{"wails-us", errors.New("Canceled by user"), true},
		{"wrapped", fmt.Errorf("dialog: %w", errors.New("cancelled by user")), true},
		{"context", context.Canceled, true},
		{"wrapped-context", fmt.Errorf("open: %w", context.Canceled), true},
		{"other", errors.New("permission denied"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dialogCancelled(tc.err); got != tc.want {
				t.Fatalf("dialogCancelled(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
