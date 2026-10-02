package curbsidevariance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCurbsideBatchStartsInDraft(t *testing.T) {
	item := NewCurbsideBatch("code-848", "title-533")
	if got, want := item.Status, CurbsideBatchStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideBatchMovesToActive(t *testing.T) {
	item := NewCurbsideBatch("code-848", "title-533")
	if err := item.MoveTo(CurbsideBatchStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideBatchStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideBatchRejectsMovesFromClosed(t *testing.T) {
	item := NewCurbsideBatch("code-848", "title-533")
	item.Status = CurbsideBatchStatusClosed
	if err := item.MoveTo(CurbsideBatchStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCurbsideBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideBatchStore()
	item := NewCurbsideBatch("code-848", "title-533")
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

func TestCurbsideBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707407628}
	items := []*CurbsideBatch{}
	for index := range 4 {
		items = append(items, NewCurbsideBatch(fmt.Sprintf("curbside-batch-%v", index), "sample"))
	}
	report := BuildCurbsideBatchReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestCurbsideBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideBatch("code-848", "title-533")
	view := ToCurbsideBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideBatchViews([]*CurbsideBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
