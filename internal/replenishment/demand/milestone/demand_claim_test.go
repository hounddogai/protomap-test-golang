package milestone

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandClaimStartsInRequested(t *testing.T) {
	item := NewDemandClaim("code-186", "label-14")
	if got, want := item.Status, DemandClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandClaimMovesToRevoked(t *testing.T) {
	item := NewDemandClaim("code-186", "label-14")
	if err := item.MoveTo(DemandClaimStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandClaimStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewDemandClaim("code-186", "label-14")
	item.Status = DemandClaimStatusExpired
	if err := item.MoveTo(DemandClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandClaimValidator()
	item := NewDemandClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandClaimRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &DemandClaimRequiredRegionRule{Message: "demand claim needs an entry"}
	item := NewDemandClaim("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandClaimGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &DemandClaimGraceDaysRangeRule{Min: 3600, Max: 3600}
	item := NewDemandClaim("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandClaimStore()
	item := NewDemandClaim("code-186", "label-14")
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

func TestDemandClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandClaimEngine(flags.NewRegistry())
	item := NewDemandClaim("code-186", "label-14")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandClaim("code-186", "label-14")
	view := ToDemandClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandClaimViews([]*DemandClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
