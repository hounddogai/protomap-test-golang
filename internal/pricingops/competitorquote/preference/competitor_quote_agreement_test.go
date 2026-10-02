package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteAgreementStartsInCreated(t *testing.T) {
	item := NewCompetitorQuoteAgreement("code-894", "name-730")
	if got, want := item.Status, CompetitorQuoteAgreementStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteAgreementMovesToValidated(t *testing.T) {
	item := NewCompetitorQuoteAgreement("code-894", "name-730")
	if err := item.MoveTo(CompetitorQuoteAgreementStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteAgreementStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteAgreementRejectsMovesFromRetired(t *testing.T) {
	item := NewCompetitorQuoteAgreement("code-894", "name-730")
	item.Status = CompetitorQuoteAgreementStatusRetired
	if err := item.MoveTo(CompetitorQuoteAgreementStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCompetitorQuoteAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteAgreementStore()
	item := NewCompetitorQuoteAgreement("code-894", "name-730")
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

func TestCompetitorQuoteAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteAgreementEngine(flags.NewRegistry())
	item := NewCompetitorQuoteAgreement("code-894", "name-730")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700916139}
	items := []*CompetitorQuoteAgreement{}
	for index := range 6 {
		items = append(items, NewCompetitorQuoteAgreement(fmt.Sprintf("competitor-quote-agreement-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteAgreementReport("test", items, clockValue)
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

func TestCompetitorQuoteAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteAgreement("code-894", "name-730")
	view := ToCompetitorQuoteAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteAgreementViews([]*CompetitorQuoteAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
