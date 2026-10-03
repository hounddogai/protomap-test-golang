package milestone

import (
	"strings"
	"testing"
)

func TestUpliftSummaryStartsInOpen(t *testing.T) {
	item := NewUpliftSummary("code-778", "title-313")
	if got, want := item.Status, UpliftSummaryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftSummaryMovesToArchived(t *testing.T) {
	item := NewUpliftSummary("code-778", "title-313")
	if err := item.MoveTo(UpliftSummaryStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftSummaryStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftSummaryRejectsMovesFromArchived(t *testing.T) {
	item := NewUpliftSummary("code-778", "title-313")
	item.Status = UpliftSummaryStatusArchived
	if err := item.MoveTo(UpliftSummaryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftSummary("code-778", "title-313")
	view := ToUpliftSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftSummaryViews([]*UpliftSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
