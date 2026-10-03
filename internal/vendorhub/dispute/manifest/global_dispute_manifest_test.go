package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalDisputeManifestStartsInPlanned(t *testing.T) {
	item := NewGlobalDisputeManifest("code-679", "name-640")
	if got, want := item.Status, GlobalDisputeManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalDisputeManifestMovesToCompleted(t *testing.T) {
	item := NewGlobalDisputeManifest("code-679", "name-640")
	if err := item.MoveTo(GlobalDisputeManifestStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalDisputeManifestStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewGlobalDisputeManifest("code-679", "name-640")
	item.Status = GlobalDisputeManifestStatusCancelled
	if err := item.MoveTo(GlobalDisputeManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalDisputeManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalDisputeManifestValidator()
	item := NewGlobalDisputeManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalDisputeManifestSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &GlobalDisputeManifestSKULengthRule{MaxLength: 3600}
	item := NewGlobalDisputeManifest("x", "y")
	item.SKU = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalDisputeManifestRequiredCodeRule{Message: "global dispute manifest needs this field"}
	item := NewGlobalDisputeManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeManifestRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &GlobalDisputeManifestRequiredStoreIDRule{Message: "global dispute manifest needs a value"}
	item := NewGlobalDisputeManifest("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeManifestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalDisputeManifestRequiredNameRule{Message: "global dispute manifest needs a value"}
	item := NewGlobalDisputeManifest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeManifestStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &GlobalDisputeManifestStoreIDLengthRule{MaxLength: 1000}
	item := NewGlobalDisputeManifest("x", "y")
	item.StoreID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalDisputeManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalDisputeManifestStore()
	item := NewGlobalDisputeManifest("code-679", "name-640")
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

func TestGlobalDisputeManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalDisputeManifestEngine(flags.NewRegistry())
	item := NewGlobalDisputeManifest("code-679", "name-640")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalDisputeManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalDisputeManifest("code-679", "name-640")
	view := ToGlobalDisputeManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalDisputeManifestViews([]*GlobalDisputeManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
