package batchedmarkdownwindow

import (
	"strings"
	"testing"
)

func TestCappedMarkdownExceptionStartsInRequested(t *testing.T) {
	item := NewCappedMarkdownException("code-127", "label-562")
	if got, want := item.Status, CappedMarkdownExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedMarkdownExceptionMovesToRevoked(t *testing.T) {
	item := NewCappedMarkdownException("code-127", "label-562")
	if err := item.MoveTo(CappedMarkdownExceptionStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedMarkdownExceptionStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedMarkdownException("code-127", "label-562")
	item.Status = CappedMarkdownExceptionStatusExpired
	if err := item.MoveTo(CappedMarkdownExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedMarkdownExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedMarkdownException("code-127", "label-562")
	view := ToCappedMarkdownExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedMarkdownExceptionViews([]*CappedMarkdownException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
