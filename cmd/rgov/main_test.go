package main

import (
	"context"
	"testing"

	"github.com/thineshsubramani/repo-governance/internal/policy"
)

type writer int

func (w *writer) ReplaceTopics(context.Context, string, policy.Row) error { *w++; return nil }

func TestWriteGuard(t *testing.T) {
	var w writer
	cfg := policy.Config{MaxChanges: 1}
	change := policy.Row{Desired: []string{"go"}}
	rows := []policy.Row{change, change}
	if err := topics(t.Context(), &w, cfg, rows, false); err != nil || w != 0 {
		t.Fatal("plan wrote data")
	}
	if err := topics(t.Context(), &w, cfg, rows, true); err == nil || w != 0 {
		t.Fatal("limit failed")
	}
	if err := topics(t.Context(), &w, cfg, rows[:1], true); err != nil || w != 1 {
		t.Fatal("apply failed")
	}
}
