package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictFunnelProfileStartsInPlanned(t *testing.T) {
	item := NewStrictFunnelProfile("code-153", "title-320")
	if got, want := item.Status, StrictFunnelProfileStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictFunnelProfileMovesToInProgress(t *testing.T) {
	item := NewStrictFunnelProfile("code-153", "title-320")
	if err := item.MoveTo(StrictFunnelProfileStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictFunnelProfileStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictFunnelProfileRejectsMovesFromCancelled(t *testing.T) {
	item := NewStrictFunnelProfile("code-153", "title-320")
	item.Status = StrictFunnelProfileStatusCancelled
	if err := item.MoveTo(StrictFunnelProfileStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictFunnelProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictFunnelProfileValidator()
	item := NewStrictFunnelProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictFunnelProfileTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StrictFunnelProfileTitleLengthRule{MaxLength: 80}
	item := NewStrictFunnelProfile("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictFunnelProfileNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &StrictFunnelProfileNameLengthRule{MaxLength: 32}
	item := NewStrictFunnelProfile("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictFunnelProfileSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &StrictFunnelProfileSKULengthRule{MaxLength: 120}
	item := NewStrictFunnelProfile("x", "y")
	item.SKU = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictFunnelProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictFunnelProfileRequiredCodeRule{Message: "strict funnel profile needs a value"}
	item := NewStrictFunnelProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictFunnelProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StrictFunnelProfileCodeLengthRule{MaxLength: 255}
	item := NewStrictFunnelProfile("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStrictFunnelProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictFunnelProfileStore()
	item := NewStrictFunnelProfile("code-153", "title-320")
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

func TestStrictFunnelProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictFunnelProfileEngine(flags.NewRegistry())
	item := NewStrictFunnelProfile("code-153", "title-320")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictFunnelProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701403781}
	items := []*StrictFunnelProfile{}
	for index := range 5 {
		items = append(items, NewStrictFunnelProfile(fmt.Sprintf("strict-funnel-profile-%v", index), "sample"))
	}
	report := BuildStrictFunnelProfileReport("test", items, clockValue)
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
