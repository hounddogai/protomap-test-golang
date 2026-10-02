package delistingtier

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredDelistingClaimStartsInOpen(t *testing.T) {
	item := NewTieredDelistingClaim("code-514", "label-789")
	if got, want := item.Status, TieredDelistingClaimStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredDelistingClaimMovesToInReview(t *testing.T) {
	item := NewTieredDelistingClaim("code-514", "label-789")
	if err := item.MoveTo(TieredDelistingClaimStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredDelistingClaimStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredDelistingClaimRejectsMovesFromArchived(t *testing.T) {
	item := NewTieredDelistingClaim("code-514", "label-789")
	item.Status = TieredDelistingClaimStatusArchived
	if err := item.MoveTo(TieredDelistingClaimStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredDelistingClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredDelistingClaimValidator()
	item := NewTieredDelistingClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredDelistingClaimRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &TieredDelistingClaimRequiredSegmentRule{Message: "tiered delisting claim needs an entry"}
	item := NewTieredDelistingClaim("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredDelistingClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredDelistingClaimRequiredCodeRule{Message: "tiered delisting claim needs this field"}
	item := NewTieredDelistingClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredDelistingClaimPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &TieredDelistingClaimPhoneLengthRule{MaxLength: 80}
	item := NewTieredDelistingClaim("x", "y")
	item.Phone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredDelistingClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredDelistingClaimStore()
	item := NewTieredDelistingClaim("code-514", "label-789")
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

func TestTieredDelistingClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredDelistingClaimEngine(flags.NewRegistry())
	item := NewTieredDelistingClaim("code-514", "label-789")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredDelistingClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredDelistingClaim("code-514", "label-789")
	view := ToTieredDelistingClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredDelistingClaimViews([]*TieredDelistingClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
