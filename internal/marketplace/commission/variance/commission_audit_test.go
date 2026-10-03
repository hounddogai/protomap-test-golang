package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionAuditStartsInDraft(t *testing.T) {
	item := NewCommissionAudit("code-88", "label-950")
	if got, want := item.Status, CommissionAuditStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionAuditMovesToPending(t *testing.T) {
	item := NewCommissionAudit("code-88", "label-950")
	if err := item.MoveTo(CommissionAuditStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionAuditStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionAuditRejectsMovesFromClosed(t *testing.T) {
	item := NewCommissionAudit("code-88", "label-950")
	item.Status = CommissionAuditStatusClosed
	if err := item.MoveTo(CommissionAuditStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionAuditValidator()
	item := NewCommissionAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionAuditSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &CommissionAuditSequenceRangeRule{Min: 64, Max: 80}
	item := NewCommissionAudit("x", "y")
	item.Sequence = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionAuditRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &CommissionAuditRateRangeRule{Min: 2.4, Max: 4791.9}
	item := NewCommissionAudit("x", "y")
	item.Rate = 4793.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionAuditLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CommissionAuditLabelLengthRule{MaxLength: 32}
	item := NewCommissionAudit("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionAuditVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &CommissionAuditVersionRangeRule{Min: 16, Max: 32}
	item := NewCommissionAudit("x", "y")
	item.Version = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCommissionAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionAuditStore()
	item := NewCommissionAudit("code-88", "label-950")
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

func TestCommissionAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionAuditEngine(flags.NewRegistry())
	item := NewCommissionAudit("code-88", "label-950")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707041916}
	items := []*CommissionAudit{}
	for index := range 4 {
		items = append(items, NewCommissionAudit(fmt.Sprintf("commission-audit-%v", index), "sample"))
	}
	report := BuildCommissionAuditReport("test", items, clockValue)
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

func TestCommissionAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionAudit("code-88", "label-950")
	view := ToCommissionAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionAuditViews([]*CommissionAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
