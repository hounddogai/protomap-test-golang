package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockDigestStartsInCreated(t *testing.T) {
	item := NewSafetyStockDigest("code-223", "name-883")
	if got, want := item.Status, SafetyStockDigestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockDigestMovesToValidated(t *testing.T) {
	item := NewSafetyStockDigest("code-223", "name-883")
	if err := item.MoveTo(SafetyStockDigestStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockDigestStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockDigestRejectsMovesFromRetired(t *testing.T) {
	item := NewSafetyStockDigest("code-223", "name-883")
	item.Status = SafetyStockDigestStatusRetired
	if err := item.MoveTo(SafetyStockDigestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySafetyStockDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockDigestStore()
	item := NewSafetyStockDigest("code-223", "name-883")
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

func TestSafetyStockDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708112159}
	items := []*SafetyStockDigest{}
	for index := range 5 {
		items = append(items, NewSafetyStockDigest(fmt.Sprintf("safety-stock-digest-%v", index), "sample"))
	}
	report := BuildSafetyStockDigestReport("test", items, clockValue)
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

func TestSafetyStockDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockDigest("code-223", "name-883")
	view := ToSafetyStockDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockDigestViews([]*SafetyStockDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
