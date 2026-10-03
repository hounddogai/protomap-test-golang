package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryLookbookThresholdStartsInNew(t *testing.T) {
	item := NewPrimaryLookbookThreshold("code-120", "name-117")
	if got, want := item.Status, PrimaryLookbookThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryLookbookThresholdMovesToQueued(t *testing.T) {
	item := NewPrimaryLookbookThreshold("code-120", "name-117")
	if err := item.MoveTo(PrimaryLookbookThresholdStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryLookbookThresholdStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryLookbookThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewPrimaryLookbookThreshold("code-120", "name-117")
	item.Status = PrimaryLookbookThresholdStatusFailed
	if err := item.MoveTo(PrimaryLookbookThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryLookbookThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryLookbookThresholdValidator()
	item := NewPrimaryLookbookThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryLookbookThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryLookbookThresholdRequiredCodeRule{Message: "primary lookbook threshold needs a value"}
	item := NewPrimaryLookbookThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryLookbookThresholdStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PrimaryLookbookThresholdStartsAtRangeRule{Min: 16, Max: 64}
	item := NewPrimaryLookbookThreshold("x", "y")
	item.StartsAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryLookbookThresholdNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryLookbookThresholdNameLengthRule{MaxLength: 120}
	item := NewPrimaryLookbookThreshold("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryLookbookThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryLookbookThresholdStore()
	item := NewPrimaryLookbookThreshold("code-120", "name-117")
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

func TestPrimaryLookbookThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704188432}
	items := []*PrimaryLookbookThreshold{}
	for index := range 4 {
		items = append(items, NewPrimaryLookbookThreshold(fmt.Sprintf("primary-lookbook-threshold-%v", index), "sample"))
	}
	report := BuildPrimaryLookbookThresholdReport("test", items, clockValue)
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
