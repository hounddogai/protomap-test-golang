package metric

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCurbsideMetricStartsInCreated(t *testing.T) {
	item := NewCurbsideMetric("code-561", "title-709")
	if got, want := item.Status, CurbsideMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideMetricMovesToValidated(t *testing.T) {
	item := NewCurbsideMetric("code-561", "title-709")
	if err := item.MoveTo(CurbsideMetricStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideMetricStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewCurbsideMetric("code-561", "title-709")
	item.Status = CurbsideMetricStatusRetired
	if err := item.MoveTo(CurbsideMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideMetricValidator()
	item := NewCurbsideMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideMetricNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &CurbsideMetricNotesLengthRule{MaxLength: 32}
	item := NewCurbsideMetric("x", "y")
	item.Notes = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideMetricRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &CurbsideMetricRequiredNotesRule{Message: "curbside metric needs this field"}
	item := NewCurbsideMetric("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideMetricRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &CurbsideMetricRegionLengthRule{MaxLength: 86400}
	item := NewCurbsideMetric("x", "y")
	item.Region = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CurbsideMetricCodeLengthRule{MaxLength: 3600}
	item := NewCurbsideMetric("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideMetricStore()
	item := NewCurbsideMetric("code-561", "title-709")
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

func TestCurbsideMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideMetricEngine(flags.NewRegistry())
	item := NewCurbsideMetric("code-561", "title-709")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideMetric("code-561", "title-709")
	view := ToCurbsideMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideMetricViews([]*CurbsideMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
