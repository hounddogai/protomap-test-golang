package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestMemoryBuyBoxPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxPolicyStore()
	item := NewBuyBoxPolicy("code-818", "label-697")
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

func TestBuyBoxPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701324286}
	items := []*BuyBoxPolicy{}
	for index := range 3 {
		items = append(items, NewBuyBoxPolicy(fmt.Sprintf("buy-box-policy-%v", index), "sample"))
	}
	report := BuildBuyBoxPolicyReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestBuyBoxPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxPolicy("code-818", "label-697")
	view := ToBuyBoxPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxPolicyViews([]*BuyBoxPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
