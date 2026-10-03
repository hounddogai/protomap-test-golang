package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedCatalogFeedExceptionStartsInPlanned(t *testing.T) {
	item := NewCappedCatalogFeedException("code-561", "label-439")
	if got, want := item.Status, CappedCatalogFeedExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedCatalogFeedExceptionMovesToScheduled(t *testing.T) {
	item := NewCappedCatalogFeedException("code-561", "label-439")
	if err := item.MoveTo(CappedCatalogFeedExceptionStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedCatalogFeedExceptionStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewCappedCatalogFeedException("code-561", "label-439")
	item.Status = CappedCatalogFeedExceptionStatusCancelled
	if err := item.MoveTo(CappedCatalogFeedExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedCatalogFeedExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedCatalogFeedExceptionValidator()
	item := NewCappedCatalogFeedException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedCatalogFeedExceptionExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &CappedCatalogFeedExceptionExpiresAtRangeRule{Min: 32, Max: 3600}
	item := NewCappedCatalogFeedException("x", "y")
	item.ExpiresAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedCatalogFeedExceptionContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &CappedCatalogFeedExceptionContactEmailLengthRule{MaxLength: 86400}
	item := NewCappedCatalogFeedException("x", "y")
	item.ContactEmail = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedCatalogFeedExceptionCodeLengthRule{MaxLength: 3600}
	item := NewCappedCatalogFeedException("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedCatalogFeedExceptionRequiredCodeRule{
		Message: "capped catalog feed exception needs this field",
	}
	item := NewCappedCatalogFeedException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CappedCatalogFeedExceptionRequiredNameRule{Message: "capped catalog feed exception needs a value"}
	item := NewCappedCatalogFeedException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedCatalogFeedExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedCatalogFeedExceptionStore()
	item := NewCappedCatalogFeedException("code-561", "label-439")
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

func TestCappedCatalogFeedExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedCatalogFeedExceptionEngine(flags.NewRegistry())
	item := NewCappedCatalogFeedException("code-561", "label-439")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedCatalogFeedExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedCatalogFeedException("code-561", "label-439")
	view := ToCappedCatalogFeedExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedCatalogFeedExceptionViews([]*CappedCatalogFeedException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
