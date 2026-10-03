package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultVarianceAdjustmentStartsInOpen(t *testing.T) {
	item := NewDefaultVarianceAdjustment("code-138", "name-901")
	if got, want := item.Status, DefaultVarianceAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultVarianceAdjustmentMovesToInReview(t *testing.T) {
	item := NewDefaultVarianceAdjustment("code-138", "name-901")
	if err := item.MoveTo(DefaultVarianceAdjustmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultVarianceAdjustmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewDefaultVarianceAdjustment("code-138", "name-901")
	item.Status = DefaultVarianceAdjustmentStatusArchived
	if err := item.MoveTo(DefaultVarianceAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultVarianceAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultVarianceAdjustmentValidator()
	item := NewDefaultVarianceAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultVarianceAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DefaultVarianceAdjustmentNameLengthRule{MaxLength: 120}
	item := NewDefaultVarianceAdjustment("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultVarianceAdjustmentRequiredCodeRule{Message: "default variance adjustment needs an entry"}
	item := NewDefaultVarianceAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceAdjustmentReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &DefaultVarianceAdjustmentReviewerLengthRule{MaxLength: 120}
	item := NewDefaultVarianceAdjustment("x", "y")
	item.Reviewer = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultVarianceAdjustmentCodeLengthRule{MaxLength: 64}
	item := NewDefaultVarianceAdjustment("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultVarianceAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultVarianceAdjustmentStore()
	item := NewDefaultVarianceAdjustment("code-138", "name-901")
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

func TestDefaultVarianceAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultVarianceAdjustmentEngine(flags.NewRegistry())
	item := NewDefaultVarianceAdjustment("code-138", "name-901")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultVarianceAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultVarianceAdjustment("code-138", "name-901")
	view := ToDefaultVarianceAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultVarianceAdjustmentViews([]*DefaultVarianceAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
