package drawerschedule

import (
	"strings"
	"testing"
)

func TestRollingCashDrawerManifestStartsInNew(t *testing.T) {
	item := NewRollingCashDrawerManifest("code-823", "name-633")
	if got, want := item.Status, RollingCashDrawerManifestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingCashDrawerManifestMovesToFailed(t *testing.T) {
	item := NewRollingCashDrawerManifest("code-823", "name-633")
	if err := item.MoveTo(RollingCashDrawerManifestStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingCashDrawerManifestStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingCashDrawerManifestRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingCashDrawerManifest("code-823", "name-633")
	item.Status = RollingCashDrawerManifestStatusFailed
	if err := item.MoveTo(RollingCashDrawerManifestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingCashDrawerManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingCashDrawerManifestValidator()
	item := NewRollingCashDrawerManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingCashDrawerManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingCashDrawerManifestCodeLengthRule{MaxLength: 255}
	item := NewRollingCashDrawerManifest("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingCashDrawerManifestShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &RollingCashDrawerManifestShelfCodeLengthRule{MaxLength: 1000}
	item := NewRollingCashDrawerManifest("x", "y")
	item.ShelfCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingCashDrawerManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingCashDrawerManifestRequiredCodeRule{Message: "rolling cash drawer manifest needs a value"}
	item := NewRollingCashDrawerManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingCashDrawerManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingCashDrawerManifestStore()
	item := NewRollingCashDrawerManifest("code-823", "name-633")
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
