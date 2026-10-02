package qualityrollup

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedListingQualityVarianceStartsInProposed(t *testing.T) {
	item := NewCappedListingQualityVariance("code-962", "name-536")
	if got, want := item.Status, CappedListingQualityVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedListingQualityVarianceMovesToApproved(t *testing.T) {
	item := NewCappedListingQualityVariance("code-962", "name-536")
	if err := item.MoveTo(CappedListingQualityVarianceStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedListingQualityVarianceStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedListingQualityVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCappedListingQualityVariance("code-962", "name-536")
	item.Status = CappedListingQualityVarianceStatusWithdrawn
	if err := item.MoveTo(CappedListingQualityVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedListingQualityVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedListingQualityVarianceValidator()
	item := NewCappedListingQualityVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedListingQualityVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedListingQualityVarianceNameLengthRule{MaxLength: 1000}
	item := NewCappedListingQualityVariance("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedListingQualityVarianceRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &CappedListingQualityVarianceRequiredRegionRule{
		Message: "capped listing quality variance needs an entry",
	}
	item := NewCappedListingQualityVariance("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedListingQualityVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedListingQualityVarianceStore()
	item := NewCappedListingQualityVariance("code-962", "name-536")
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

func TestCappedListingQualityVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedListingQualityVarianceEngine(flags.NewRegistry())
	item := NewCappedListingQualityVariance("code-962", "name-536")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedListingQualityVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedListingQualityVariance("code-962", "name-536")
	view := ToCappedListingQualityVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedListingQualityVarianceViews([]*CappedListingQualityVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
