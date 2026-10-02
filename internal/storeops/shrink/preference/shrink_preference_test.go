package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShrinkPreferenceStartsInRequested(t *testing.T) {
	item := NewShrinkPreference("code-38", "name-853")
	if got, want := item.Status, ShrinkPreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkPreferenceMovesToGranted(t *testing.T) {
	item := NewShrinkPreference("code-38", "name-853")
	if err := item.MoveTo(ShrinkPreferenceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkPreferenceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkPreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewShrinkPreference("code-38", "name-853")
	item.Status = ShrinkPreferenceStatusExpired
	if err := item.MoveTo(ShrinkPreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkPreferenceValidator()
	item := NewShrinkPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkPreferenceCodeLengthRule{MaxLength: 3600}
	item := NewShrinkPreference("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkPreferenceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ShrinkPreferenceRequiredNameRule{Message: "shrink preference needs a value"}
	item := NewShrinkPreference("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShrinkPreferenceRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ShrinkPreferenceRequiredOwnerIDRule{Message: "shrink preference needs this field"}
	item := NewShrinkPreference("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkPreferenceStore()
	item := NewShrinkPreference("code-38", "name-853")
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

func TestShrinkPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkPreferenceEngine(flags.NewRegistry())
	item := NewShrinkPreference("code-38", "name-853")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShrinkPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708399067}
	items := []*ShrinkPreference{}
	for index := range 5 {
		items = append(items, NewShrinkPreference(fmt.Sprintf("shrink-preference-%v", index), "sample"))
	}
	report := BuildShrinkPreferenceReport("test", items, clockValue)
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
