package mapping

import (
	"strings"
	"testing"
)

func TestLocalizationBatchStartsInRequested(t *testing.T) {
	item := NewLocalizationBatch("code-953", "label-36")
	if got, want := item.Status, LocalizationBatchStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationBatchMovesToRevoked(t *testing.T) {
	item := NewLocalizationBatch("code-953", "label-36")
	if err := item.MoveTo(LocalizationBatchStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationBatchStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationBatchRejectsMovesFromExpired(t *testing.T) {
	item := NewLocalizationBatch("code-953", "label-36")
	item.Status = LocalizationBatchStatusExpired
	if err := item.MoveTo(LocalizationBatchStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLocalizationBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationBatchStore()
	item := NewLocalizationBatch("code-953", "label-36")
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

func TestLocalizationBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationBatch("code-953", "label-36")
	view := ToLocalizationBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationBatchViews([]*LocalizationBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
