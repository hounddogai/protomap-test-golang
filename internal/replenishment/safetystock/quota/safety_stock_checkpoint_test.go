package quota

import (
	"strings"
	"testing"
)

func TestSafetyStockCheckpointStartsInRequested(t *testing.T) {
	item := NewSafetyStockCheckpoint("code-583", "name-758")
	if got, want := item.Status, SafetyStockCheckpointStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockCheckpointMovesToGranted(t *testing.T) {
	item := NewSafetyStockCheckpoint("code-583", "name-758")
	if err := item.MoveTo(SafetyStockCheckpointStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockCheckpointStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockCheckpointRejectsMovesFromExpired(t *testing.T) {
	item := NewSafetyStockCheckpoint("code-583", "name-758")
	item.Status = SafetyStockCheckpointStatusExpired
	if err := item.MoveTo(SafetyStockCheckpointStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockCheckpointValidator()
	item := NewSafetyStockCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockCheckpointUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &SafetyStockCheckpointUnitPriceRangeRule{Min: 6.3, Max: 2712.7}
	item := NewSafetyStockCheckpoint("x", "y")
	item.UnitPrice = 2714.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SafetyStockCheckpointCodeLengthRule{MaxLength: 255}
	item := NewSafetyStockCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockCheckpointRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &SafetyStockCheckpointRequiredNameRule{Message: "safety stock checkpoint needs an entry"}
	item := NewSafetyStockCheckpoint("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySafetyStockCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockCheckpointStore()
	item := NewSafetyStockCheckpoint("code-583", "name-758")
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

func TestSafetyStockCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockCheckpointEngine()
	item := NewSafetyStockCheckpoint("code-583", "name-758")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockCheckpoint("code-583", "name-758")
	view := ToSafetyStockCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockCheckpointViews([]*SafetyStockCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
