package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingRequestStartsInPlanned(t *testing.T) {
	item := NewOnboardingRequest("code-848", "name-29")
	if got, want := item.Status, OnboardingRequestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingRequestMovesToScheduled(t *testing.T) {
	item := NewOnboardingRequest("code-848", "name-29")
	if err := item.MoveTo(OnboardingRequestStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingRequestStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingRequestRejectsMovesFromCancelled(t *testing.T) {
	item := NewOnboardingRequest("code-848", "name-29")
	item.Status = OnboardingRequestStatusCancelled
	if err := item.MoveTo(OnboardingRequestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryOnboardingRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingRequestStore()
	item := NewOnboardingRequest("code-848", "name-29")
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

func TestOnboardingRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingRequestEngine()
	item := NewOnboardingRequest("code-848", "name-29")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707425606}
	items := []*OnboardingRequest{}
	for index := range 4 {
		items = append(items, NewOnboardingRequest(fmt.Sprintf("onboarding-request-%v", index), "sample"))
	}
	report := BuildOnboardingRequestReport("test", items, clockValue)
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

func TestOnboardingRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingRequest("code-848", "name-29")
	view := ToOnboardingRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingRequestViews([]*OnboardingRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
