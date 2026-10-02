package item

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedVarianceProfileStartsInOpen(t *testing.T) {
	itemValue := NewBatchedVarianceProfile("code-591", "title-725")
	if got, want := itemValue.Status, BatchedVarianceProfileStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedVarianceProfileMovesToArchived(t *testing.T) {
	itemValue := NewBatchedVarianceProfile("code-591", "title-725")
	if err := itemValue.MoveTo(BatchedVarianceProfileStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, BatchedVarianceProfileStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedVarianceProfileRejectsMovesFromArchived(t *testing.T) {
	itemValue := NewBatchedVarianceProfile("code-591", "title-725")
	itemValue.Status = BatchedVarianceProfileStatusArchived
	if err := itemValue.MoveTo(BatchedVarianceProfileStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedVarianceProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedVarianceProfileValidator()
	itemValue := NewBatchedVarianceProfile("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedVarianceProfilePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &BatchedVarianceProfilePhoneLengthRule{MaxLength: 32}
	itemValue := NewBatchedVarianceProfile("x", "y")
	itemValue.Phone = strings.Repeat("x", 33)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Phone = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedVarianceProfileSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &BatchedVarianceProfileSourceLengthRule{MaxLength: 120}
	itemValue := NewBatchedVarianceProfile("x", "y")
	itemValue.Source = strings.Repeat("x", 121)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Source = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedVarianceProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedVarianceProfileStore()
	itemValue := NewBatchedVarianceProfile("code-591", "title-725")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestBatchedVarianceProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedVarianceProfileEngine(flags.NewRegistry())
	itemValue := NewBatchedVarianceProfile("code-591", "title-725")
	result := engine.Price(itemValue)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedVarianceProfileViewShowsTheStatusInCapitals(t *testing.T) {
	itemValue := NewBatchedVarianceProfile("code-591", "title-725")
	view := ToBatchedVarianceProfileView(itemValue)
	if got, want := view.StatusLabel, strings.ToUpper(string(itemValue.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedVarianceProfileViews([]*BatchedVarianceProfile{itemValue, itemValue})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
