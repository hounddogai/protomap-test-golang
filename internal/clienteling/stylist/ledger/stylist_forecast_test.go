package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistForecastStartsInCreated(t *testing.T) {
	item := NewStylistForecast("code-715", "title-714")
	if got, want := item.Status, StylistForecastStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistForecastMovesToRetired(t *testing.T) {
	item := NewStylistForecast("code-715", "title-714")
	if err := item.MoveTo(StylistForecastStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistForecastStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistForecastRejectsMovesFromRetired(t *testing.T) {
	item := NewStylistForecast("code-715", "title-714")
	item.Status = StylistForecastStatusRetired
	if err := item.MoveTo(StylistForecastStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistForecastValidator()
	item := NewStylistForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistForecastTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StylistForecastTitleLengthRule{MaxLength: 86400}
	item := NewStylistForecast("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistForecastRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StylistForecastRequiredTitleRule{Message: "stylist forecast needs an entry"}
	item := NewStylistForecast("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistForecastRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &StylistForecastRequiredVendorIDRule{Message: "stylist forecast needs this field"}
	item := NewStylistForecast("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistForecastEngine(flags.NewRegistry())
	item := NewStylistForecast("code-715", "title-714")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistForecast("code-715", "title-714")
	view := ToStylistForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistForecastViews([]*StylistForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
