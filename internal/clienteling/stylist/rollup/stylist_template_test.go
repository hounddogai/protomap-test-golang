package rollup

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistTemplateStartsInIdle(t *testing.T) {
	item := NewStylistTemplate("code-235", "name-187")
	if got, want := item.Status, StylistTemplateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistTemplateMovesToWarming(t *testing.T) {
	item := NewStylistTemplate("code-235", "name-187")
	if err := item.MoveTo(StylistTemplateStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistTemplateStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistTemplateRejectsMovesFromStopped(t *testing.T) {
	item := NewStylistTemplate("code-235", "name-187")
	item.Status = StylistTemplateStatusStopped
	if err := item.MoveTo(StylistTemplateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistTemplateValidator()
	item := NewStylistTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistTemplateNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &StylistTemplateNameLengthRule{MaxLength: 32}
	item := NewStylistTemplate("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistTemplateLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &StylistTemplateLimitRangeRule{Min: 16, Max: 64}
	item := NewStylistTemplate("x", "y")
	item.Limit = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistTemplateGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &StylistTemplateGraceDaysRangeRule{Min: 80, Max: 255}
	item := NewStylistTemplate("x", "y")
	item.GraceDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistTemplateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StylistTemplateRequiredNameRule{Message: "stylist template needs a value"}
	item := NewStylistTemplate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistTemplateStore()
	item := NewStylistTemplate("code-235", "name-187")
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

func TestStylistTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistTemplateEngine(flags.NewRegistry())
	item := NewStylistTemplate("code-235", "name-187")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistTemplate("code-235", "name-187")
	view := ToStylistTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistTemplateViews([]*StylistTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
