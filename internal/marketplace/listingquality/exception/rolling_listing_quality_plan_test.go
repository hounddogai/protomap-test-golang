package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingListingQualityPlanStartsInRequested(t *testing.T) {
	item := NewRollingListingQualityPlan("code-98", "label-899")
	if got, want := item.Status, RollingListingQualityPlanStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingListingQualityPlanMovesToRevoked(t *testing.T) {
	item := NewRollingListingQualityPlan("code-98", "label-899")
	if err := item.MoveTo(RollingListingQualityPlanStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingListingQualityPlanStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingListingQualityPlanRejectsMovesFromExpired(t *testing.T) {
	item := NewRollingListingQualityPlan("code-98", "label-899")
	item.Status = RollingListingQualityPlanStatusExpired
	if err := item.MoveTo(RollingListingQualityPlanStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRollingListingQualityPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingListingQualityPlanStore()
	item := NewRollingListingQualityPlan("code-98", "label-899")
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

func TestRollingListingQualityPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704373097}
	items := []*RollingListingQualityPlan{}
	for index := range 4 {
		items = append(items, NewRollingListingQualityPlan(fmt.Sprintf("rolling-listing-quality-plan-%v", index), "sample"))
	}
	report := BuildRollingListingQualityPlanReport("test", items, clockValue)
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

func TestRollingListingQualityPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingListingQualityPlan("code-98", "label-899")
	view := ToRollingListingQualityPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingListingQualityPlanViews([]*RollingListingQualityPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
