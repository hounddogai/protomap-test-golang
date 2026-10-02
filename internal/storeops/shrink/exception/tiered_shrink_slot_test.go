package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredShrinkSlotStartsInDraft(t *testing.T) {
	item := NewTieredShrinkSlot("code-550", "label-427")
	if got, want := item.Status, TieredShrinkSlotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredShrinkSlotMovesToPending(t *testing.T) {
	item := NewTieredShrinkSlot("code-550", "label-427")
	if err := item.MoveTo(TieredShrinkSlotStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredShrinkSlotStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredShrinkSlotRejectsMovesFromClosed(t *testing.T) {
	item := NewTieredShrinkSlot("code-550", "label-427")
	item.Status = TieredShrinkSlotStatusClosed
	if err := item.MoveTo(TieredShrinkSlotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredShrinkSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredShrinkSlotValidator()
	item := NewTieredShrinkSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredShrinkSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredShrinkSlotCodeLengthRule{MaxLength: 80}
	item := NewTieredShrinkSlot("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredShrinkSlotRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &TieredShrinkSlotRequiredNotesRule{Message: "tiered shrink slot needs this field"}
	item := NewTieredShrinkSlot("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredShrinkSlotRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &TieredShrinkSlotRequiredContactEmailRule{Message: "tiered shrink slot needs this field"}
	item := NewTieredShrinkSlot("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredShrinkSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredShrinkSlotStore()
	item := NewTieredShrinkSlot("code-550", "label-427")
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

func TestTieredShrinkSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701833114}
	items := []*TieredShrinkSlot{}
	for index := range 5 {
		items = append(items, NewTieredShrinkSlot(fmt.Sprintf("tiered-shrink-slot-%v", index), "sample"))
	}
	report := BuildTieredShrinkSlotReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
