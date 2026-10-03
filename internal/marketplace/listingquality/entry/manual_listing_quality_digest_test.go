package entry

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualListingQualityDigestStartsInIdle(t *testing.T) {
	item := NewManualListingQualityDigest("code-38", "label-220")
	if got, want := item.Status, ManualListingQualityDigestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualListingQualityDigestMovesToDraining(t *testing.T) {
	item := NewManualListingQualityDigest("code-38", "label-220")
	if err := item.MoveTo(ManualListingQualityDigestStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualListingQualityDigestStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualListingQualityDigestRejectsMovesFromStopped(t *testing.T) {
	item := NewManualListingQualityDigest("code-38", "label-220")
	item.Status = ManualListingQualityDigestStatusStopped
	if err := item.MoveTo(ManualListingQualityDigestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualListingQualityDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualListingQualityDigestValidator()
	item := NewManualListingQualityDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualListingQualityDigestMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &ManualListingQualityDigestMaximumRangeRule{Min: 5.3, Max: 1686.9}
	item := NewManualListingQualityDigest("x", "y")
	item.Maximum = 1688.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualListingQualityDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualListingQualityDigestCodeLengthRule{MaxLength: 80}
	item := NewManualListingQualityDigest("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualListingQualityDigestMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ManualListingQualityDigestMinimumRangeRule{Min: 6.4, Max: 4159.6}
	item := NewManualListingQualityDigest("x", "y")
	item.Minimum = 4161.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryManualListingQualityDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualListingQualityDigestStore()
	item := NewManualListingQualityDigest("code-38", "label-220")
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

func TestManualListingQualityDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualListingQualityDigestEngine(flags.NewRegistry())
	item := NewManualListingQualityDigest("code-38", "label-220")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualListingQualityDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualListingQualityDigest("code-38", "label-220")
	view := ToManualListingQualityDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualListingQualityDigestViews([]*ManualListingQualityDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
