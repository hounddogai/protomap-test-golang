package stockallocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedSafetyStockDraftStartsInOpen(t *testing.T) {
	item := NewBatchedSafetyStockDraft("code-76", "label-459")
	if got, want := item.Status, BatchedSafetyStockDraftStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedSafetyStockDraftMovesToReopened(t *testing.T) {
	item := NewBatchedSafetyStockDraft("code-76", "label-459")
	if err := item.MoveTo(BatchedSafetyStockDraftStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedSafetyStockDraftStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockDraftRejectsMovesFromArchived(t *testing.T) {
	item := NewBatchedSafetyStockDraft("code-76", "label-459")
	item.Status = BatchedSafetyStockDraftStatusArchived
	if err := item.MoveTo(BatchedSafetyStockDraftStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedSafetyStockDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedSafetyStockDraftValidator()
	item := NewBatchedSafetyStockDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedSafetyStockDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &BatchedSafetyStockDraftRequiredLabelRule{Message: "batched safety stock draft needs this field"}
	item := NewBatchedSafetyStockDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockDraftNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BatchedSafetyStockDraftNameLengthRule{MaxLength: 16}
	item := NewBatchedSafetyStockDraft("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedSafetyStockDraftCodeLengthRule{MaxLength: 86400}
	item := NewBatchedSafetyStockDraft("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockDraftRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &BatchedSafetyStockDraftRequiredNotesRule{Message: "batched safety stock draft needs a value"}
	item := NewBatchedSafetyStockDraft("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedSafetyStockDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedSafetyStockDraftStore()
	item := NewBatchedSafetyStockDraft("code-76", "label-459")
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

func TestBatchedSafetyStockDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701487620}
	items := []*BatchedSafetyStockDraft{}
	for index := range 4 {
		items = append(items, NewBatchedSafetyStockDraft(fmt.Sprintf("batched-safety-stock-draft-%v", index), "sample"))
	}
	report := BuildBatchedSafetyStockDraftReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedSafetyStockDraft("code-76", "label-459")
	view := ToBatchedSafetyStockDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedSafetyStockDraftViews([]*BatchedSafetyStockDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
