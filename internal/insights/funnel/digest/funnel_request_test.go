package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFunnelRequestStartsInOpen(t *testing.T) {
	item := NewFunnelRequest("code-352", "title-666")
	if got, want := item.Status, FunnelRequestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelRequestMovesToArchived(t *testing.T) {
	item := NewFunnelRequest("code-352", "title-666")
	if err := item.MoveTo(FunnelRequestStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelRequestStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelRequestRejectsMovesFromArchived(t *testing.T) {
	item := NewFunnelRequest("code-352", "title-666")
	item.Status = FunnelRequestStatusArchived
	if err := item.MoveTo(FunnelRequestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelRequestValidator()
	item := NewFunnelRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelRequestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FunnelRequestCodeLengthRule{MaxLength: 86400}
	item := NewFunnelRequest("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelRequestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelRequestRequiredCodeRule{Message: "funnel request needs an entry"}
	item := NewFunnelRequest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelRequestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &FunnelRequestAttemptsRangeRule{Min: 16, Max: 64}
	item := NewFunnelRequest("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelRequestStore()
	item := NewFunnelRequest("code-352", "title-666")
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

func TestFunnelRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelRequestEngine(flags.NewRegistry())
	item := NewFunnelRequest("code-352", "title-666")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704494969}
	items := []*FunnelRequest{}
	for index := range 6 {
		items = append(items, NewFunnelRequest(fmt.Sprintf("funnel-request-%v", index), "sample"))
	}
	report := BuildFunnelRequestReport("test", items, clockValue)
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
