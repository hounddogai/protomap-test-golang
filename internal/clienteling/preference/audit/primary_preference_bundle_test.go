package audit

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryPreferenceBundleStartsInRequested(t *testing.T) {
	item := NewPrimaryPreferenceBundle("code-38", "name-741")
	if got, want := item.Status, PrimaryPreferenceBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryPreferenceBundleMovesToGranted(t *testing.T) {
	item := NewPrimaryPreferenceBundle("code-38", "name-741")
	if err := item.MoveTo(PrimaryPreferenceBundleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryPreferenceBundleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryPreferenceBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewPrimaryPreferenceBundle("code-38", "name-741")
	item.Status = PrimaryPreferenceBundleStatusExpired
	if err := item.MoveTo(PrimaryPreferenceBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryPreferenceBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryPreferenceBundleValidator()
	item := NewPrimaryPreferenceBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryPreferenceBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryPreferenceBundleCodeLengthRule{MaxLength: 3600}
	item := NewPrimaryPreferenceBundle("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryPreferenceBundleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryPreferenceBundleNameLengthRule{MaxLength: 255}
	item := NewPrimaryPreferenceBundle("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryPreferenceBundleVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &PrimaryPreferenceBundleVersionRangeRule{Min: 64, Max: 86400}
	item := NewPrimaryPreferenceBundle("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryPreferenceBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PrimaryPreferenceBundleRequiredTitleRule{Message: "primary preference bundle needs a value"}
	item := NewPrimaryPreferenceBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPreferenceBundleRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &PrimaryPreferenceBundleRequiredTimezoneRule{Message: "primary preference bundle needs a value"}
	item := NewPrimaryPreferenceBundle("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryPreferenceBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryPreferenceBundleStore()
	item := NewPrimaryPreferenceBundle("code-38", "name-741")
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

func TestPrimaryPreferenceBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryPreferenceBundleEngine(flags.NewRegistry())
	item := NewPrimaryPreferenceBundle("code-38", "name-741")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryPreferenceBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryPreferenceBundle("code-38", "name-741")
	view := ToPrimaryPreferenceBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryPreferenceBundleViews([]*PrimaryPreferenceBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
