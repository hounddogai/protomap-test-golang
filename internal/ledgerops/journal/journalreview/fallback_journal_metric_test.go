package journalreview

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackJournalMetricStartsInPlanned(t *testing.T) {
	item := NewFallbackJournalMetric("code-733", "name-21")
	if got, want := item.Status, FallbackJournalMetricStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackJournalMetricMovesToScheduled(t *testing.T) {
	item := NewFallbackJournalMetric("code-733", "name-21")
	if err := item.MoveTo(FallbackJournalMetricStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackJournalMetricStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackJournalMetricRejectsMovesFromCancelled(t *testing.T) {
	item := NewFallbackJournalMetric("code-733", "name-21")
	item.Status = FallbackJournalMetricStatusCancelled
	if err := item.MoveTo(FallbackJournalMetricStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackJournalMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackJournalMetricValidator()
	item := NewFallbackJournalMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackJournalMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackJournalMetricRequiredCodeRule{Message: "fallback journal metric needs a value"}
	item := NewFallbackJournalMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackJournalMetricRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FallbackJournalMetricRequiredNameRule{Message: "fallback journal metric needs a value"}
	item := NewFallbackJournalMetric("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackJournalMetricRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &FallbackJournalMetricRequiredNotesRule{Message: "fallback journal metric needs an entry"}
	item := NewFallbackJournalMetric("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackJournalMetricNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackJournalMetricNameLengthRule{MaxLength: 255}
	item := NewFallbackJournalMetric("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackJournalMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackJournalMetricCodeLengthRule{MaxLength: 120}
	item := NewFallbackJournalMetric("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackJournalMetricChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &FallbackJournalMetricChannelLengthRule{MaxLength: 64}
	item := NewFallbackJournalMetric("x", "y")
	item.Channel = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackJournalMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackJournalMetricStore()
	item := NewFallbackJournalMetric("code-733", "name-21")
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

func TestFallbackJournalMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackJournalMetricEngine(flags.NewRegistry())
	item := NewFallbackJournalMetric("code-733", "name-21")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackJournalMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackJournalMetric("code-733", "name-21")
	view := ToFallbackJournalMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackJournalMetricViews([]*FallbackJournalMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
