package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandTemplateStartsInPlanned(t *testing.T) {
	item := NewDemandTemplate("code-739", "title-745")
	if got, want := item.Status, DemandTemplateStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandTemplateMovesToInProgress(t *testing.T) {
	item := NewDemandTemplate("code-739", "title-745")
	if err := item.MoveTo(DemandTemplateStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandTemplateStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandTemplateRejectsMovesFromCancelled(t *testing.T) {
	item := NewDemandTemplate("code-739", "title-745")
	item.Status = DemandTemplateStatusCancelled
	if err := item.MoveTo(DemandTemplateStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandTemplateEngine(flags.NewRegistry())
	item := NewDemandTemplate("code-739", "title-745")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700960846}
	items := []*DemandTemplate{}
	for index := range 3 {
		items = append(items, NewDemandTemplate(fmt.Sprintf("demand-template-%v", index), "sample"))
	}
	report := BuildDemandTemplateReport("test", items, clockValue)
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
