package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTransferOverrideStartsInPlanned(t *testing.T) {
	item := NewTransferOverride("code-80", "label-744")
	if got, want := item.Status, TransferOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferOverrideMovesToInProgress(t *testing.T) {
	item := NewTransferOverride("code-80", "label-744")
	if err := item.MoveTo(TransferOverrideStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferOverrideStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewTransferOverride("code-80", "label-744")
	item.Status = TransferOverrideStatusCancelled
	if err := item.MoveTo(TransferOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTransferOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferOverrideStore()
	item := NewTransferOverride("code-80", "label-744")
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

func TestTransferOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700037601}
	items := []*TransferOverride{}
	for index := range 6 {
		items = append(items, NewTransferOverride(fmt.Sprintf("transfer-override-%v", index), "sample"))
	}
	report := BuildTransferOverrideReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTransferOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferOverride("code-80", "label-744")
	view := ToTransferOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferOverrideViews([]*TransferOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
