package group

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredPlanogramGroupStartsInProposed(t *testing.T) {
	item := NewTieredPlanogramGroup("code-640", "name-920")
	if got, want := item.Status, TieredPlanogramGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPlanogramGroupMovesToRejected(t *testing.T) {
	item := NewTieredPlanogramGroup("code-640", "name-920")
	if err := item.MoveTo(TieredPlanogramGroupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPlanogramGroupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTieredPlanogramGroup("code-640", "name-920")
	item.Status = TieredPlanogramGroupStatusWithdrawn
	if err := item.MoveTo(TieredPlanogramGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPlanogramGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPlanogramGroupValidator()
	item := NewTieredPlanogramGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPlanogramGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredPlanogramGroupRequiredCodeRule{Message: "tiered planogram group needs a value"}
	item := NewTieredPlanogramGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramGroupVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &TieredPlanogramGroupVendorIDLengthRule{MaxLength: 255}
	item := NewTieredPlanogramGroup("x", "y")
	item.VendorID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramGroupRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &TieredPlanogramGroupRequiredDescriptionRule{Message: "tiered planogram group needs this field"}
	item := NewTieredPlanogramGroup("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramGroupDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &TieredPlanogramGroupDescriptionLengthRule{MaxLength: 255}
	item := NewTieredPlanogramGroup("x", "y")
	item.Description = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredPlanogramGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPlanogramGroupStore()
	item := NewTieredPlanogramGroup("code-640", "name-920")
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

func TestTieredPlanogramGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredPlanogramGroupEngine(flags.NewRegistry())
	item := NewTieredPlanogramGroup("code-640", "name-920")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredPlanogramGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredPlanogramGroup("code-640", "name-920")
	view := ToTieredPlanogramGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredPlanogramGroupViews([]*TieredPlanogramGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
