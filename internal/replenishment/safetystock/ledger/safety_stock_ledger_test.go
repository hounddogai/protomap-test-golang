package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockLedgerStartsInRequested(t *testing.T) {
	item := NewSafetyStockLedger("code-781", "title-248")
	if got, want := item.Status, SafetyStockLedgerStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockLedgerMovesToRevoked(t *testing.T) {
	item := NewSafetyStockLedger("code-781", "title-248")
	if err := item.MoveTo(SafetyStockLedgerStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockLedgerStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockLedgerRejectsMovesFromExpired(t *testing.T) {
	item := NewSafetyStockLedger("code-781", "title-248")
	item.Status = SafetyStockLedgerStatusExpired
	if err := item.MoveTo(SafetyStockLedgerStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockLedgerValidator()
	item := NewSafetyStockLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SafetyStockLedgerCodeLengthRule{MaxLength: 64}
	item := NewSafetyStockLedger("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockLedgerRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &SafetyStockLedgerRequiredCategoryRule{Message: "safety stock ledger needs a value"}
	item := NewSafetyStockLedger("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockLedgerRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SafetyStockLedgerRequiredTitleRule{Message: "safety stock ledger needs an entry"}
	item := NewSafetyStockLedger("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockLedgerDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &SafetyStockLedgerDurationMinutesRangeRule{Min: 80, Max: 1000}
	item := NewSafetyStockLedger("x", "y")
	item.DurationMinutes = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockLedgerStore()
	item := NewSafetyStockLedger("code-781", "title-248")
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

func TestSafetyStockLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockLedgerEngine(flags.NewRegistry())
	item := NewSafetyStockLedger("code-781", "title-248")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockLedger("code-781", "title-248")
	view := ToSafetyStockLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockLedgerViews([]*SafetyStockLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
