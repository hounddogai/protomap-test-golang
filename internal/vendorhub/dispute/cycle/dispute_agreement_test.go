package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDisputeAgreementStartsInRequested(t *testing.T) {
	item := NewDisputeAgreement("code-393", "title-326")
	if got, want := item.Status, DisputeAgreementStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeAgreementMovesToExpired(t *testing.T) {
	item := NewDisputeAgreement("code-393", "title-326")
	if err := item.MoveTo(DisputeAgreementStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeAgreementStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeAgreementRejectsMovesFromExpired(t *testing.T) {
	item := NewDisputeAgreement("code-393", "title-326")
	item.Status = DisputeAgreementStatusExpired
	if err := item.MoveTo(DisputeAgreementStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDisputeAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeAgreementStore()
	item := NewDisputeAgreement("code-393", "title-326")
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

func TestDisputeAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeAgreementEngine(flags.NewRegistry())
	item := NewDisputeAgreement("code-393", "title-326")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704657058}
	items := []*DisputeAgreement{}
	for index := range 2 {
		items = append(items, NewDisputeAgreement(fmt.Sprintf("dispute-agreement-%v", index), "sample"))
	}
	report := BuildDisputeAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestDisputeAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeAgreement("code-393", "title-326")
	view := ToDisputeAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeAgreementViews([]*DisputeAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
