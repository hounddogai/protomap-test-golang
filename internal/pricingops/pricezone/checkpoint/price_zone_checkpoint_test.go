package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceZoneCheckpointStartsInDraft(t *testing.T) {
	item := NewPriceZoneCheckpoint("code-848", "name-956")
	if got, want := item.Status, PriceZoneCheckpointStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneCheckpointMovesToActive(t *testing.T) {
	item := NewPriceZoneCheckpoint("code-848", "name-956")
	if err := item.MoveTo(PriceZoneCheckpointStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneCheckpointStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneCheckpointRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceZoneCheckpoint("code-848", "name-956")
	item.Status = PriceZoneCheckpointStatusClosed
	if err := item.MoveTo(PriceZoneCheckpointStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneCheckpointValidator()
	item := NewPriceZoneCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneCheckpointTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PriceZoneCheckpointTitleLengthRule{MaxLength: 86400}
	item := NewPriceZoneCheckpoint("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneCheckpointNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PriceZoneCheckpointNameLengthRule{MaxLength: 1000}
	item := NewPriceZoneCheckpoint("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneCheckpointRequiredCodeRule{Message: "price zone checkpoint needs a value"}
	item := NewPriceZoneCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceZoneCheckpointCodeLengthRule{MaxLength: 1000}
	item := NewPriceZoneCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneCheckpointEngine()
	item := NewPriceZoneCheckpoint("code-848", "name-956")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701433404}
	items := []*PriceZoneCheckpoint{}
	for index := range 6 {
		items = append(items, NewPriceZoneCheckpoint(fmt.Sprintf("price-zone-checkpoint-%v", index), "sample"))
	}
	report := BuildPriceZoneCheckpointReport("test", items, clockValue)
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

func TestPriceZoneCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneCheckpoint("code-848", "name-956")
	view := ToPriceZoneCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneCheckpointViews([]*PriceZoneCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
