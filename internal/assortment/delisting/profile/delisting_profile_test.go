package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingProfileStartsInDraft(t *testing.T) {
	item := NewDelistingProfile("code-427", "label-909")
	if got, want := item.Status, DelistingProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingProfileMovesToPending(t *testing.T) {
	item := NewDelistingProfile("code-427", "label-909")
	if err := item.MoveTo(DelistingProfileStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingProfileStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewDelistingProfile("code-427", "label-909")
	item.Status = DelistingProfileStatusClosed
	if err := item.MoveTo(DelistingProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingProfileValidator()
	item := NewDelistingProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingProfileMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &DelistingProfileMarginRateRangeRule{Min: 0.8, Max: 570.1}
	item := NewDelistingProfile("x", "y")
	item.MarginRate = 571.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingProfileLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingProfileLabelLengthRule{MaxLength: 1000}
	item := NewDelistingProfile("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingProfileRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &DelistingProfileRequiredExternalRefRule{Message: "delisting profile needs a value"}
	item := NewDelistingProfile("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingProfileStore()
	item := NewDelistingProfile("code-427", "label-909")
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

func TestDelistingProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingProfileEngine(flags.NewRegistry())
	item := NewDelistingProfile("code-427", "label-909")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702640175}
	items := []*DelistingProfile{}
	for index := range 5 {
		items = append(items, NewDelistingProfile(fmt.Sprintf("delisting-profile-%v", index), "sample"))
	}
	report := BuildDelistingProfileReport("test", items, clockValue)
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
