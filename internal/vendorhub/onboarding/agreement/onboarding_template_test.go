package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingTemplateStartsInIdle(t *testing.T) {
	item := NewOnboardingTemplate("code-140", "label-648")
	if got, want := item.Status, OnboardingTemplateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingTemplateMovesToStopped(t *testing.T) {
	item := NewOnboardingTemplate("code-140", "label-648")
	if err := item.MoveTo(OnboardingTemplateStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingTemplateStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingTemplateRejectsMovesFromStopped(t *testing.T) {
	item := NewOnboardingTemplate("code-140", "label-648")
	item.Status = OnboardingTemplateStatusStopped
	if err := item.MoveTo(OnboardingTemplateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryOnboardingTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingTemplateStore()
	item := NewOnboardingTemplate("code-140", "label-648")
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

func TestOnboardingTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706658651}
	items := []*OnboardingTemplate{}
	for index := range 3 {
		items = append(items, NewOnboardingTemplate(fmt.Sprintf("onboarding-template-%v", index), "sample"))
	}
	report := BuildOnboardingTemplateReport("test", items, clockValue)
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

func TestOnboardingTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingTemplate("code-140", "label-648")
	view := ToOnboardingTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingTemplateViews([]*OnboardingTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
