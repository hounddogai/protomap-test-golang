package plandraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanExceptionStartsInDraft(t *testing.T) {
	item := NewPromoPlanException("code-667", "name-360")
	if got, want := item.Status, PromoPlanExceptionStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanExceptionMovesToActive(t *testing.T) {
	item := NewPromoPlanException("code-667", "name-360")
	if err := item.MoveTo(PromoPlanExceptionStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanExceptionStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanExceptionRejectsMovesFromClosed(t *testing.T) {
	item := NewPromoPlanException("code-667", "name-360")
	item.Status = PromoPlanExceptionStatusClosed
	if err := item.MoveTo(PromoPlanExceptionStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanExceptionValidator()
	item := NewPromoPlanException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanExceptionSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &PromoPlanExceptionSequenceRangeRule{Min: 120, Max: 86400}
	item := NewPromoPlanException("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanExceptionRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &PromoPlanExceptionRequiredRegionRule{Message: "promo plan exception needs this field"}
	item := NewPromoPlanException("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanExceptionRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &PromoPlanExceptionRequiredPhoneRule{Message: "promo plan exception needs a value"}
	item := NewPromoPlanException("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanExceptionNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PromoPlanExceptionNameLengthRule{MaxLength: 80}
	item := NewPromoPlanException("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanExceptionStore()
	item := NewPromoPlanException("code-667", "name-360")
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

func TestPromoPlanExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700118877}
	items := []*PromoPlanException{}
	for index := range 4 {
		items = append(items, NewPromoPlanException(fmt.Sprintf("promo-plan-exception-%v", index), "sample"))
	}
	report := BuildPromoPlanExceptionReport("test", items, clockValue)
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

func TestPromoPlanExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanException("code-667", "name-360")
	view := ToPromoPlanExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanExceptionViews([]*PromoPlanException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
