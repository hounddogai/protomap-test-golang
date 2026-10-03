package threshold

import (
	"strings"
	"testing"
)

func TestForecastRunRuleStartsInIdle(t *testing.T) {
	item := NewForecastRunRule("code-746", "title-576")
	if got, want := item.Status, ForecastRunRuleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunRuleMovesToReady(t *testing.T) {
	item := NewForecastRunRule("code-746", "title-576")
	if err := item.MoveTo(ForecastRunRuleStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunRuleStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunRuleRejectsMovesFromStopped(t *testing.T) {
	item := NewForecastRunRule("code-746", "title-576")
	item.Status = ForecastRunRuleStatusStopped
	if err := item.MoveTo(ForecastRunRuleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryForecastRunRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunRuleStore()
	item := NewForecastRunRule("code-746", "title-576")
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

func TestForecastRunRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunRule("code-746", "title-576")
	view := ToForecastRunRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunRuleViews([]*ForecastRunRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
