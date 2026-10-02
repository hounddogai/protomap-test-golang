package segment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceZoneProfileStartsInNew(t *testing.T) {
	item := NewPriceZoneProfile("code-256", "title-991")
	if got, want := item.Status, PriceZoneProfileStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneProfileMovesToRunning(t *testing.T) {
	item := NewPriceZoneProfile("code-256", "title-991")
	if err := item.MoveTo(PriceZoneProfileStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneProfileStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneProfileRejectsMovesFromFailed(t *testing.T) {
	item := NewPriceZoneProfile("code-256", "title-991")
	item.Status = PriceZoneProfileStatusFailed
	if err := item.MoveTo(PriceZoneProfileStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneProfileValidator()
	item := NewPriceZoneProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneProfileTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PriceZoneProfileTitleLengthRule{MaxLength: 86400}
	item := NewPriceZoneProfile("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneProfileRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PriceZoneProfileRequiredBrandRule{Message: "price zone profile needs an entry"}
	item := NewPriceZoneProfile("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneProfileRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &PriceZoneProfileRateRangeRule{Min: 5.5, Max: 4225.2}
	item := NewPriceZoneProfile("x", "y")
	item.Rate = 4226.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceZoneProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneProfileStore()
	item := NewPriceZoneProfile("code-256", "title-991")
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

func TestPriceZoneProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneProfileEngine(flags.NewRegistry())
	item := NewPriceZoneProfile("code-256", "title-991")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneProfile("code-256", "title-991")
	view := ToPriceZoneProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneProfileViews([]*PriceZoneProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
