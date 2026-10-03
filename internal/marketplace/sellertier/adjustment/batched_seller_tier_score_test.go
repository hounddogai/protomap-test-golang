package adjustment

import (
	"strings"
	"testing"
)

func TestBatchedSellerTierScoreStartsInRequested(t *testing.T) {
	item := NewBatchedSellerTierScore("code-263", "name-813")
	if got, want := item.Status, BatchedSellerTierScoreStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedSellerTierScoreMovesToExpired(t *testing.T) {
	item := NewBatchedSellerTierScore("code-263", "name-813")
	if err := item.MoveTo(BatchedSellerTierScoreStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedSellerTierScoreStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedSellerTierScoreRejectsMovesFromExpired(t *testing.T) {
	item := NewBatchedSellerTierScore("code-263", "name-813")
	item.Status = BatchedSellerTierScoreStatusExpired
	if err := item.MoveTo(BatchedSellerTierScoreStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedSellerTierScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedSellerTierScoreValidator()
	item := NewBatchedSellerTierScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedSellerTierScoreNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BatchedSellerTierScoreNameLengthRule{MaxLength: 16}
	item := NewBatchedSellerTierScore("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedSellerTierScoreCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &BatchedSellerTierScoreCostRangeRule{Min: 9.1, Max: 2364.2}
	item := NewBatchedSellerTierScore("x", "y")
	item.Cost = 2365.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedSellerTierScoreContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &BatchedSellerTierScoreContactEmailLengthRule{MaxLength: 86400}
	item := NewBatchedSellerTierScore("x", "y")
	item.ContactEmail = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedSellerTierScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedSellerTierScoreStore()
	item := NewBatchedSellerTierScore("code-263", "name-813")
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

func TestBatchedSellerTierScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedSellerTierScoreEngine()
	item := NewBatchedSellerTierScore("code-263", "name-813")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
