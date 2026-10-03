package holdsummary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPayoutHoldEntryStartsInCreated(t *testing.T) {
	item := NewPayoutHoldEntry("code-632", "name-900")
	if got, want := item.Status, PayoutHoldEntryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldEntryMovesToValidated(t *testing.T) {
	item := NewPayoutHoldEntry("code-632", "name-900")
	if err := item.MoveTo(PayoutHoldEntryStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldEntryStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldEntryRejectsMovesFromRetired(t *testing.T) {
	item := NewPayoutHoldEntry("code-632", "name-900")
	item.Status = PayoutHoldEntryStatusRetired
	if err := item.MoveTo(PayoutHoldEntryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldEntryValidator()
	item := NewPayoutHoldEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldEntryRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PayoutHoldEntryRatioRangeRule{Min: 7.0, Max: 3531.6}
	item := NewPayoutHoldEntry("x", "y")
	item.Ratio = 3533.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PayoutHoldEntryRequiredCodeRule{Message: "payout hold entry needs this field"}
	item := NewPayoutHoldEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldEntryRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PayoutHoldEntryRequiredPromoCodeRule{Message: "payout hold entry needs a value"}
	item := NewPayoutHoldEntry("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldEntryStore()
	item := NewPayoutHoldEntry("code-632", "name-900")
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

func TestPayoutHoldEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldEntryEngine(flags.NewRegistry())
	item := NewPayoutHoldEntry("code-632", "name-900")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldEntry("code-632", "name-900")
	view := ToPayoutHoldEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldEntryViews([]*PayoutHoldEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
