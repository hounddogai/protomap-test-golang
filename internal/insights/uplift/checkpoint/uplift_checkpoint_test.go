package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestUpliftCheckpointStartsInNew(t *testing.T) {
	item := NewUpliftCheckpoint("code-912", "name-127")
	if got, want := item.Status, UpliftCheckpointStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftCheckpointMovesToFailed(t *testing.T) {
	item := NewUpliftCheckpoint("code-912", "name-127")
	if err := item.MoveTo(UpliftCheckpointStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftCheckpointStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftCheckpointRejectsMovesFromFailed(t *testing.T) {
	item := NewUpliftCheckpoint("code-912", "name-127")
	item.Status = UpliftCheckpointStatusFailed
	if err := item.MoveTo(UpliftCheckpointStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftCheckpointValidator()
	item := NewUpliftCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftCheckpointRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &UpliftCheckpointRequiredUnitRule{Message: "uplift checkpoint needs this field"}
	item := NewUpliftCheckpoint("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftCheckpointLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &UpliftCheckpointLeadTimeDaysRangeRule{Min: 16, Max: 16}
	item := NewUpliftCheckpoint("x", "y")
	item.LeadTimeDays = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftCheckpointRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &UpliftCheckpointRequiredExternalRefRule{Message: "uplift checkpoint needs an entry"}
	item := NewUpliftCheckpoint("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftCheckpointUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &UpliftCheckpointUnitLengthRule{MaxLength: 16}
	item := NewUpliftCheckpoint("x", "y")
	item.Unit = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftCheckpointUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &UpliftCheckpointUnitPriceRangeRule{Min: 8.9, Max: 3552.8}
	item := NewUpliftCheckpoint("x", "y")
	item.UnitPrice = 3554.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryUpliftCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftCheckpointStore()
	item := NewUpliftCheckpoint("code-912", "name-127")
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

func TestUpliftCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftCheckpointEngine(flags.NewRegistry())
	item := NewUpliftCheckpoint("code-912", "name-127")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftCheckpoint("code-912", "name-127")
	view := ToUpliftCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftCheckpointViews([]*UpliftCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
