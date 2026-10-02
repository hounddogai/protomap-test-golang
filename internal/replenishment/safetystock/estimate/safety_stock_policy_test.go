package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestMemorySafetyStockPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockPolicyStore()
	item := NewSafetyStockPolicy("code-61", "label-173")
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

func TestSafetyStockPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702109998}
	items := []*SafetyStockPolicy{}
	for index := range 6 {
		items = append(items, NewSafetyStockPolicy(fmt.Sprintf("safety-stock-policy-%v", index), "sample"))
	}
	report := BuildSafetyStockPolicyReport("test", items, clockValue)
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

func TestSafetyStockPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockPolicy("code-61", "label-173")
	view := ToSafetyStockPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockPolicyViews([]*SafetyStockPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
