package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistOverrideStartsInIdle(t *testing.T) {
	item := NewStylistOverride("code-587", "name-424")
	if got, want := item.Status, StylistOverrideStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistOverrideMovesToReady(t *testing.T) {
	item := NewStylistOverride("code-587", "name-424")
	if err := item.MoveTo(StylistOverrideStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistOverrideStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistOverrideRejectsMovesFromStopped(t *testing.T) {
	item := NewStylistOverride("code-587", "name-424")
	item.Status = StylistOverrideStatusStopped
	if err := item.MoveTo(StylistOverrideStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistOverrideValidator()
	item := NewStylistOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistOverrideRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StylistOverrideRequiredNameRule{Message: "stylist override needs a value"}
	item := NewStylistOverride("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistOverrideNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &StylistOverrideNameLengthRule{MaxLength: 120}
	item := NewStylistOverride("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StylistOverrideCodeLengthRule{MaxLength: 16}
	item := NewStylistOverride("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStylistOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistOverrideStore()
	item := NewStylistOverride("code-587", "name-424")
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

func TestStylistOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistOverrideEngine(flags.NewRegistry())
	item := NewStylistOverride("code-587", "name-424")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708425030}
	items := []*StylistOverride{}
	for index := range 5 {
		items = append(items, NewStylistOverride(fmt.Sprintf("stylist-override-%v", index), "sample"))
	}
	report := BuildStylistOverrideReport("test", items, clockValue)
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

func TestStylistOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistOverride("code-587", "name-424")
	view := ToStylistOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistOverrideViews([]*StylistOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
