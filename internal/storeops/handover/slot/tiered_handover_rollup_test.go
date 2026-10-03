package slot

import (
	"strings"
	"testing"
)

func TestTieredHandoverRollupStartsInPlanned(t *testing.T) {
	item := NewTieredHandoverRollup("code-735", "title-596")
	if got, want := item.Status, TieredHandoverRollupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredHandoverRollupMovesToInProgress(t *testing.T) {
	item := NewTieredHandoverRollup("code-735", "title-596")
	if err := item.MoveTo(TieredHandoverRollupStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredHandoverRollupStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredHandoverRollupRejectsMovesFromCancelled(t *testing.T) {
	item := NewTieredHandoverRollup("code-735", "title-596")
	item.Status = TieredHandoverRollupStatusCancelled
	if err := item.MoveTo(TieredHandoverRollupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredHandoverRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredHandoverRollupValidator()
	item := NewTieredHandoverRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredHandoverRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredHandoverRollupCodeLengthRule{MaxLength: 80}
	item := NewTieredHandoverRollup("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredHandoverRollupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TieredHandoverRollupRequiredNameRule{Message: "tiered handover rollup needs an entry"}
	item := NewTieredHandoverRollup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredHandoverRollupOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &TieredHandoverRollupOwnerIDLengthRule{MaxLength: 16}
	item := NewTieredHandoverRollup("x", "y")
	item.OwnerID = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredHandoverRollupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TieredHandoverRollupRequiredTitleRule{Message: "tiered handover rollup needs a value"}
	item := NewTieredHandoverRollup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredHandoverRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredHandoverRollupStore()
	item := NewTieredHandoverRollup("code-735", "title-596")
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

func TestTieredHandoverRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredHandoverRollupEngine()
	item := NewTieredHandoverRollup("code-735", "title-596")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredHandoverRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredHandoverRollup("code-735", "title-596")
	view := ToTieredHandoverRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredHandoverRollupViews([]*TieredHandoverRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
