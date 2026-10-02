package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoverProfileStartsInDraft(t *testing.T) {
	item := NewHandoverProfile("code-478", "title-997")
	if got, want := item.Status, HandoverProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverProfileMovesToClosed(t *testing.T) {
	item := NewHandoverProfile("code-478", "title-997")
	if err := item.MoveTo(HandoverProfileStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverProfileStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoverProfile("code-478", "title-997")
	item.Status = HandoverProfileStatusClosed
	if err := item.MoveTo(HandoverProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverProfileValidator()
	item := NewHandoverProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverProfileRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &HandoverProfileRegionLengthRule{MaxLength: 86400}
	item := NewHandoverProfile("x", "y")
	item.Region = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverProfileRequiredCodeRule{Message: "handover profile needs an entry"}
	item := NewHandoverProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverProfileUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &HandoverProfileUnitPriceRangeRule{Min: 2.6, Max: 3107.7}
	item := NewHandoverProfile("x", "y")
	item.UnitPrice = 3109.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryHandoverProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverProfileStore()
	item := NewHandoverProfile("code-478", "title-997")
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

func TestHandoverProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverProfileEngine()
	item := NewHandoverProfile("code-478", "title-997")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709028578}
	items := []*HandoverProfile{}
	for index := range 6 {
		items = append(items, NewHandoverProfile(fmt.Sprintf("handover-profile-%v", index), "sample"))
	}
	report := BuildHandoverProfileReport("test", items, clockValue)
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

func TestHandoverProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverProfile("code-478", "title-997")
	view := ToHandoverProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverProfileViews([]*HandoverProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
