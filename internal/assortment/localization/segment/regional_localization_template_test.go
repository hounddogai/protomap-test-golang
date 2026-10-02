package segment

import (
	"strings"
	"testing"
)

func TestRegionalLocalizationTemplateStartsInDraft(t *testing.T) {
	item := NewRegionalLocalizationTemplate("code-352", "name-351")
	if got, want := item.Status, RegionalLocalizationTemplateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalLocalizationTemplateMovesToActive(t *testing.T) {
	item := NewRegionalLocalizationTemplate("code-352", "name-351")
	if err := item.MoveTo(RegionalLocalizationTemplateStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalLocalizationTemplateStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalLocalizationTemplateRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalLocalizationTemplate("code-352", "name-351")
	item.Status = RegionalLocalizationTemplateStatusClosed
	if err := item.MoveTo(RegionalLocalizationTemplateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalLocalizationTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalLocalizationTemplateStore()
	item := NewRegionalLocalizationTemplate("code-352", "name-351")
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

func TestRegionalLocalizationTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalLocalizationTemplateEngine()
	item := NewRegionalLocalizationTemplate("code-352", "name-351")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalLocalizationTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalLocalizationTemplate("code-352", "name-351")
	view := ToRegionalLocalizationTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalLocalizationTemplateViews([]*RegionalLocalizationTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
