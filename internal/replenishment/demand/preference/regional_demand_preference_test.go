package preference

import (
	"testing"
)

func TestRegionalDemandPreferenceStartsInCreated(t *testing.T) {
	item := NewRegionalDemandPreference("code-129", "label-308")
	if got, want := item.Status, RegionalDemandPreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalDemandPreferenceMovesToRetired(t *testing.T) {
	item := NewRegionalDemandPreference("code-129", "label-308")
	if err := item.MoveTo(RegionalDemandPreferenceStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalDemandPreferenceStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalDemandPreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewRegionalDemandPreference("code-129", "label-308")
	item.Status = RegionalDemandPreferenceStatusRetired
	if err := item.MoveTo(RegionalDemandPreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalDemandPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalDemandPreferenceStore()
	item := NewRegionalDemandPreference("code-129", "label-308")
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

func TestRegionalDemandPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalDemandPreferenceEngine()
	item := NewRegionalDemandPreference("code-129", "label-308")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
