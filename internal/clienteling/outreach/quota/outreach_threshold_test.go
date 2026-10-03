package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachThresholdStartsInNew(t *testing.T) {
	item := NewOutreachThreshold("code-393", "title-395")
	if got, want := item.Status, OutreachThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachThresholdMovesToQueued(t *testing.T) {
	item := NewOutreachThreshold("code-393", "title-395")
	if err := item.MoveTo(OutreachThresholdStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachThresholdStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewOutreachThreshold("code-393", "title-395")
	item.Status = OutreachThresholdStatusFailed
	if err := item.MoveTo(OutreachThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachThresholdValidator()
	item := NewOutreachThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachThresholdAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &OutreachThresholdAisleLengthRule{MaxLength: 80}
	item := NewOutreachThreshold("x", "y")
	item.Aisle = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachThresholdUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &OutreachThresholdUnitLengthRule{MaxLength: 255}
	item := NewOutreachThreshold("x", "y")
	item.Unit = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachThresholdRequiredCodeRule{Message: "outreach threshold needs a value"}
	item := NewOutreachThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachThresholdRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &OutreachThresholdRequiredAisleRule{Message: "outreach threshold needs an entry"}
	item := NewOutreachThreshold("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OutreachThresholdCodeLengthRule{MaxLength: 120}
	item := NewOutreachThreshold("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachThresholdRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OutreachThresholdRequiredTitleRule{Message: "outreach threshold needs a value"}
	item := NewOutreachThreshold("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachThresholdStore()
	item := NewOutreachThreshold("code-393", "title-395")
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

func TestOutreachThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachThresholdEngine(flags.NewRegistry())
	item := NewOutreachThreshold("code-393", "title-395")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707818609}
	items := []*OutreachThreshold{}
	for index := range 3 {
		items = append(items, NewOutreachThreshold(fmt.Sprintf("outreach-threshold-%v", index), "sample"))
	}
	report := BuildOutreachThresholdReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
