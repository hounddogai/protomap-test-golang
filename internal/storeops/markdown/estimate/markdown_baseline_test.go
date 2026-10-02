package estimate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestMarkdownBaselineStartsInNew(t *testing.T) {
	item := NewMarkdownBaseline("code-66", "name-941")
	if got, want := item.Status, MarkdownBaselineStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownBaselineMovesToQueued(t *testing.T) {
	item := NewMarkdownBaseline("code-66", "name-941")
	if err := item.MoveTo(MarkdownBaselineStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownBaselineStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownBaselineRejectsMovesFromFailed(t *testing.T) {
	item := NewMarkdownBaseline("code-66", "name-941")
	item.Status = MarkdownBaselineStatusFailed
	if err := item.MoveTo(MarkdownBaselineStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryMarkdownBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownBaselineStore()
	item := NewMarkdownBaseline("code-66", "name-941")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestMarkdownBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707730938}
	items := []*MarkdownBaseline{}
	for index := range 2 {
		items = append(items, NewMarkdownBaseline(fmt.Sprintf("markdown-baseline-%v", index), "sample"))
	}
	report := BuildMarkdownBaselineReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
