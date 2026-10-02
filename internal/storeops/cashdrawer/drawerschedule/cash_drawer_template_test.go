package drawerschedule

import (
	"testing"
)

func TestCashDrawerTemplateStartsInRequested(t *testing.T) {
	item := NewCashDrawerTemplate("code-178", "title-653")
	if got, want := item.Status, CashDrawerTemplateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerTemplateMovesToGranted(t *testing.T) {
	item := NewCashDrawerTemplate("code-178", "title-653")
	if err := item.MoveTo(CashDrawerTemplateStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerTemplateStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerTemplateRejectsMovesFromExpired(t *testing.T) {
	item := NewCashDrawerTemplate("code-178", "title-653")
	item.Status = CashDrawerTemplateStatusExpired
	if err := item.MoveTo(CashDrawerTemplateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCashDrawerTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerTemplateStore()
	item := NewCashDrawerTemplate("code-178", "title-653")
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
