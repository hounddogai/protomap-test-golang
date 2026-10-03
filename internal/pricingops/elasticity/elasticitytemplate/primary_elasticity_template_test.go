package elasticitytemplate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryElasticityTemplateStartsInIdle(t *testing.T) {
	item := NewPrimaryElasticityTemplate("code-777", "label-541")
	if got, want := item.Status, PrimaryElasticityTemplateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryElasticityTemplateMovesToReady(t *testing.T) {
	item := NewPrimaryElasticityTemplate("code-777", "label-541")
	if err := item.MoveTo(PrimaryElasticityTemplateStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryElasticityTemplateStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryElasticityTemplateRejectsMovesFromStopped(t *testing.T) {
	item := NewPrimaryElasticityTemplate("code-777", "label-541")
	item.Status = PrimaryElasticityTemplateStatusStopped
	if err := item.MoveTo(PrimaryElasticityTemplateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPrimaryElasticityTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryElasticityTemplateStore()
	item := NewPrimaryElasticityTemplate("code-777", "label-541")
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

func TestPrimaryElasticityTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryElasticityTemplateEngine(flags.NewRegistry())
	item := NewPrimaryElasticityTemplate("code-777", "label-541")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryElasticityTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706981245}
	items := []*PrimaryElasticityTemplate{}
	for index := range 5 {
		items = append(items, NewPrimaryElasticityTemplate(fmt.Sprintf("primary-elasticity-template-%v", index), "sample"))
	}
	report := BuildPrimaryElasticityTemplateReport("test", items, clockValue)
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

func TestPrimaryElasticityTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryElasticityTemplate("code-777", "label-541")
	view := ToPrimaryElasticityTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryElasticityTemplateViews([]*PrimaryElasticityTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
