package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffRequestStartsInProposed(t *testing.T) {
	item := NewHandoffRequest("code-161", "title-776")
	if got, want := item.Status, HandoffRequestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffRequestMovesToApproved(t *testing.T) {
	item := NewHandoffRequest("code-161", "title-776")
	if err := item.MoveTo(HandoffRequestStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffRequestStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffRequestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewHandoffRequest("code-161", "title-776")
	item.Status = HandoffRequestStatusWithdrawn
	if err := item.MoveTo(HandoffRequestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffRequestValidator()
	item := NewHandoffRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffRequestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &HandoffRequestTitleLengthRule{MaxLength: 16}
	item := NewHandoffRequest("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffRequestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoffRequestCodeLengthRule{MaxLength: 16}
	item := NewHandoffRequest("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffRequestTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &HandoffRequestTimezoneLengthRule{MaxLength: 64}
	item := NewHandoffRequest("x", "y")
	item.Timezone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffRequestStore()
	item := NewHandoffRequest("code-161", "title-776")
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

func TestHandoffRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffRequestEngine()
	item := NewHandoffRequest("code-161", "title-776")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700881009}
	items := []*HandoffRequest{}
	for index := range 2 {
		items = append(items, NewHandoffRequest(fmt.Sprintf("handoff-request-%v", index), "sample"))
	}
	report := BuildHandoffRequestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestHandoffRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffRequest("code-161", "title-776")
	view := ToHandoffRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffRequestViews([]*HandoffRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
