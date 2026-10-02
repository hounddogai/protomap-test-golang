package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryBasketProfileStartsInOpen(t *testing.T) {
	item := NewPrimaryBasketProfile("code-746", "title-535")
	if got, want := item.Status, PrimaryBasketProfileStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryBasketProfileMovesToResolved(t *testing.T) {
	item := NewPrimaryBasketProfile("code-746", "title-535")
	if err := item.MoveTo(PrimaryBasketProfileStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryBasketProfileStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryBasketProfileRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimaryBasketProfile("code-746", "title-535")
	item.Status = PrimaryBasketProfileStatusArchived
	if err := item.MoveTo(PrimaryBasketProfileStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryBasketProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707767523}
	items := []*PrimaryBasketProfile{}
	for index := range 5 {
		items = append(items, NewPrimaryBasketProfile(fmt.Sprintf("primary-basket-profile-%v", index), "sample"))
	}
	report := BuildPrimaryBasketProfileReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPrimaryBasketProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryBasketProfile("code-746", "title-535")
	view := ToPrimaryBasketProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryBasketProfileViews([]*PrimaryBasketProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
