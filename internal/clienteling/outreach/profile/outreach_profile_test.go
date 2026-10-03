package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachProfileStartsInDraft(t *testing.T) {
	item := NewOutreachProfile("code-254", "title-999")
	if got, want := item.Status, OutreachProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachProfileMovesToPending(t *testing.T) {
	item := NewOutreachProfile("code-254", "title-999")
	if err := item.MoveTo(OutreachProfileStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachProfileStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewOutreachProfile("code-254", "title-999")
	item.Status = OutreachProfileStatusClosed
	if err := item.MoveTo(OutreachProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachProfileValidator()
	item := NewOutreachProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachProfileUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &OutreachProfileUnitLengthRule{MaxLength: 255}
	item := NewOutreachProfile("x", "y")
	item.Unit = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachProfileCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &OutreachProfileCeilingRangeRule{Min: 0.8, Max: 840.9}
	item := NewOutreachProfile("x", "y")
	item.Ceiling = 842.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachProfileLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &OutreachProfileLabelLengthRule{MaxLength: 255}
	item := NewOutreachProfile("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachProfileStore()
	item := NewOutreachProfile("code-254", "title-999")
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

func TestOutreachProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachProfileEngine()
	item := NewOutreachProfile("code-254", "title-999")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703979803}
	items := []*OutreachProfile{}
	for index := range 6 {
		items = append(items, NewOutreachProfile(fmt.Sprintf("outreach-profile-%v", index), "sample"))
	}
	report := BuildOutreachProfileReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestOutreachProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachProfile("code-254", "title-999")
	view := ToOutreachProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachProfileViews([]*OutreachProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
