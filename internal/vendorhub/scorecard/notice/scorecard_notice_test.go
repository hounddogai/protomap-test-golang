package notice

import (
	"strings"
	"testing"
)

func TestScorecardNoticeStartsInRequested(t *testing.T) {
	item := NewScorecardNotice("code-832", "label-586")
	if got, want := item.Status, ScorecardNoticeStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardNoticeMovesToRevoked(t *testing.T) {
	item := NewScorecardNotice("code-832", "label-586")
	if err := item.MoveTo(ScorecardNoticeStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardNoticeStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardNoticeRejectsMovesFromExpired(t *testing.T) {
	item := NewScorecardNotice("code-832", "label-586")
	item.Status = ScorecardNoticeStatusExpired
	if err := item.MoveTo(ScorecardNoticeStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardNoticeStore()
	item := NewScorecardNotice("code-832", "label-586")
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

func TestScorecardNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardNotice("code-832", "label-586")
	view := ToScorecardNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardNoticeViews([]*ScorecardNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
