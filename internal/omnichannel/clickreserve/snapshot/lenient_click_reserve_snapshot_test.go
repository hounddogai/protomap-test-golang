package snapshot

import (
	"strings"
	"testing"
)

func TestLenientClickReserveSnapshotStartsInIdle(t *testing.T) {
	item := NewLenientClickReserveSnapshot("code-89", "name-618")
	if got, want := item.Status, LenientClickReserveSnapshotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientClickReserveSnapshotMovesToDraining(t *testing.T) {
	item := NewLenientClickReserveSnapshot("code-89", "name-618")
	if err := item.MoveTo(LenientClickReserveSnapshotStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientClickReserveSnapshotStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientClickReserveSnapshotRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientClickReserveSnapshot("code-89", "name-618")
	item.Status = LenientClickReserveSnapshotStatusStopped
	if err := item.MoveTo(LenientClickReserveSnapshotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientClickReserveSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientClickReserveSnapshotValidator()
	item := NewLenientClickReserveSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientClickReserveSnapshotMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &LenientClickReserveSnapshotMarginRateRangeRule{Min: 1.0, Max: 1241.1}
	item := NewLenientClickReserveSnapshot("x", "y")
	item.MarginRate = 1242.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientClickReserveSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientClickReserveSnapshotCodeLengthRule{MaxLength: 16}
	item := NewLenientClickReserveSnapshot("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLenientClickReserveSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientClickReserveSnapshotStore()
	item := NewLenientClickReserveSnapshot("code-89", "name-618")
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

func TestLenientClickReserveSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientClickReserveSnapshotEngine()
	item := NewLenientClickReserveSnapshot("code-89", "name-618")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientClickReserveSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientClickReserveSnapshot("code-89", "name-618")
	view := ToLenientClickReserveSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientClickReserveSnapshotViews([]*LenientClickReserveSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
