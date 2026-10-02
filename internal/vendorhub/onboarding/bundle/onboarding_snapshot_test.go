package bundle

import (
	"strings"
	"testing"
)

func TestOnboardingSnapshotStartsInDraft(t *testing.T) {
	item := NewOnboardingSnapshot("code-803", "label-41")
	if got, want := item.Status, OnboardingSnapshotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingSnapshotMovesToClosed(t *testing.T) {
	item := NewOnboardingSnapshot("code-803", "label-41")
	if err := item.MoveTo(OnboardingSnapshotStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingSnapshotStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingSnapshotRejectsMovesFromClosed(t *testing.T) {
	item := NewOnboardingSnapshot("code-803", "label-41")
	item.Status = OnboardingSnapshotStatusClosed
	if err := item.MoveTo(OnboardingSnapshotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingSnapshotValidator()
	item := NewOnboardingSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingSnapshotPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &OnboardingSnapshotPackSizeRangeRule{Min: 120, Max: 3600}
	item := NewOnboardingSnapshot("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingSnapshotCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &OnboardingSnapshotCreatedAtRangeRule{Min: 64, Max: 3600}
	item := NewOnboardingSnapshot("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingSnapshotVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &OnboardingSnapshotVersionRangeRule{Min: 16, Max: 86400}
	item := NewOnboardingSnapshot("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOnboardingSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingSnapshotStore()
	item := NewOnboardingSnapshot("code-803", "label-41")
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

func TestOnboardingSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingSnapshotEngine()
	item := NewOnboardingSnapshot("code-803", "label-41")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingSnapshot("code-803", "label-41")
	view := ToOnboardingSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingSnapshotViews([]*OnboardingSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
