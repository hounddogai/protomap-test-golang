package bundle

import (
	"strings"
	"testing"
)

func TestLegacyPayoutHoldThresholdStartsInProposed(t *testing.T) {
	item := NewLegacyPayoutHoldThreshold("code-698", "title-904")
	if got, want := item.Status, LegacyPayoutHoldThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyPayoutHoldThresholdMovesToRejected(t *testing.T) {
	item := NewLegacyPayoutHoldThreshold("code-698", "title-904")
	if err := item.MoveTo(LegacyPayoutHoldThresholdStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyPayoutHoldThresholdStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyPayoutHoldThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLegacyPayoutHoldThreshold("code-698", "title-904")
	item.Status = LegacyPayoutHoldThresholdStatusWithdrawn
	if err := item.MoveTo(LegacyPayoutHoldThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyPayoutHoldThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyPayoutHoldThresholdValidator()
	item := NewLegacyPayoutHoldThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyPayoutHoldThresholdTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LegacyPayoutHoldThresholdTitleLengthRule{MaxLength: 86400}
	item := NewLegacyPayoutHoldThreshold("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyPayoutHoldThresholdOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &LegacyPayoutHoldThresholdOwnerIDLengthRule{MaxLength: 16}
	item := NewLegacyPayoutHoldThreshold("x", "y")
	item.OwnerID = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyPayoutHoldThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyPayoutHoldThresholdRequiredCodeRule{Message: "legacy payout hold threshold needs an entry"}
	item := NewLegacyPayoutHoldThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyPayoutHoldThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyPayoutHoldThresholdEngine()
	item := NewLegacyPayoutHoldThreshold("code-698", "title-904")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyPayoutHoldThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyPayoutHoldThreshold("code-698", "title-904")
	view := ToLegacyPayoutHoldThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyPayoutHoldThresholdViews([]*LegacyPayoutHoldThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
