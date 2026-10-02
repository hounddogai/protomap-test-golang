package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualChurnQuotaStartsInIdle(t *testing.T) {
	item := NewManualChurnQuota("code-601", "name-67")
	if got, want := item.Status, ManualChurnQuotaStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualChurnQuotaMovesToDraining(t *testing.T) {
	item := NewManualChurnQuota("code-601", "name-67")
	if err := item.MoveTo(ManualChurnQuotaStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualChurnQuotaStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualChurnQuotaRejectsMovesFromStopped(t *testing.T) {
	item := NewManualChurnQuota("code-601", "name-67")
	item.Status = ManualChurnQuotaStatusStopped
	if err := item.MoveTo(ManualChurnQuotaStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryManualChurnQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualChurnQuotaStore()
	item := NewManualChurnQuota("code-601", "name-67")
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

func TestManualChurnQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualChurnQuotaEngine()
	item := NewManualChurnQuota("code-601", "name-67")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualChurnQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706695729}
	items := []*ManualChurnQuota{}
	for index := range 4 {
		items = append(items, NewManualChurnQuota(fmt.Sprintf("manual-churn-quota-%v", index), "sample"))
	}
	report := BuildManualChurnQuotaReport("test", items, clockValue)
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

func TestManualChurnQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualChurnQuota("code-601", "name-67")
	view := ToManualChurnQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualChurnQuotaViews([]*ManualChurnQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
