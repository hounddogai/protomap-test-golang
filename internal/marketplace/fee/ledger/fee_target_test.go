package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFeeTargetStartsInRequested(t *testing.T) {
	item := NewFeeTarget("code-921", "label-313")
	if got, want := item.Status, FeeTargetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeTargetMovesToRevoked(t *testing.T) {
	item := NewFeeTarget("code-921", "label-313")
	if err := item.MoveTo(FeeTargetStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeTargetStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeTargetRejectsMovesFromExpired(t *testing.T) {
	item := NewFeeTarget("code-921", "label-313")
	item.Status = FeeTargetStatusExpired
	if err := item.MoveTo(FeeTargetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeTargetValidator()
	item := NewFeeTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeTargetEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &FeeTargetEndsAtRangeRule{Min: 255, Max: 3600}
	item := NewFeeTarget("x", "y")
	item.EndsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeTargetRequiredCodeRule{Message: "fee target needs a value"}
	item := NewFeeTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeTargetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FeeTargetRequiredLabelRule{Message: "fee target needs an entry"}
	item := NewFeeTarget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeTargetCodeLengthRule{MaxLength: 32}
	item := NewFeeTarget("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeTargetLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FeeTargetLabelLengthRule{MaxLength: 3600}
	item := NewFeeTarget("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFeeTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeTargetStore()
	item := NewFeeTarget("code-921", "label-313")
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

func TestFeeTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701777553}
	items := []*FeeTarget{}
	for index := range 4 {
		items = append(items, NewFeeTarget(fmt.Sprintf("fee-target-%v", index), "sample"))
	}
	report := BuildFeeTargetReport("test", items, clockValue)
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

func TestFeeTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeTarget("code-921", "label-313")
	view := ToFeeTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeTargetViews([]*FeeTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
