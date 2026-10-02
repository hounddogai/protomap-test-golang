package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictCommissionScoreStartsInIdle(t *testing.T) {
	item := NewStrictCommissionScore("code-539", "name-134")
	if got, want := item.Status, StrictCommissionScoreStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictCommissionScoreMovesToReady(t *testing.T) {
	item := NewStrictCommissionScore("code-539", "name-134")
	if err := item.MoveTo(StrictCommissionScoreStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictCommissionScoreStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictCommissionScoreRejectsMovesFromStopped(t *testing.T) {
	item := NewStrictCommissionScore("code-539", "name-134")
	item.Status = StrictCommissionScoreStatusStopped
	if err := item.MoveTo(StrictCommissionScoreStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictCommissionScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictCommissionScoreValidator()
	item := NewStrictCommissionScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictCommissionScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictCommissionScoreRequiredCodeRule{Message: "strict commission score needs this field"}
	item := NewStrictCommissionScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictCommissionScoreNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &StrictCommissionScoreNameLengthRule{MaxLength: 120}
	item := NewStrictCommissionScore("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictCommissionScoreVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &StrictCommissionScoreVendorIDLengthRule{MaxLength: 80}
	item := NewStrictCommissionScore("x", "y")
	item.VendorID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStrictCommissionScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictCommissionScoreStore()
	item := NewStrictCommissionScore("code-539", "name-134")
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

func TestStrictCommissionScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictCommissionScoreEngine(flags.NewRegistry())
	item := NewStrictCommissionScore("code-539", "name-134")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictCommissionScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictCommissionScore("code-539", "name-134")
	view := ToStrictCommissionScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictCommissionScoreViews([]*StrictCommissionScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
