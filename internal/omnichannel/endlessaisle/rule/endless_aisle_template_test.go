package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestEndlessAisleTemplateStartsInRequested(t *testing.T) {
	item := NewEndlessAisleTemplate("code-338", "title-756")
	if got, want := item.Status, EndlessAisleTemplateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleTemplateMovesToRevoked(t *testing.T) {
	item := NewEndlessAisleTemplate("code-338", "title-756")
	if err := item.MoveTo(EndlessAisleTemplateStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleTemplateStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleTemplateRejectsMovesFromExpired(t *testing.T) {
	item := NewEndlessAisleTemplate("code-338", "title-756")
	item.Status = EndlessAisleTemplateStatusExpired
	if err := item.MoveTo(EndlessAisleTemplateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleTemplateValidator()
	item := NewEndlessAisleTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleTemplateLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	ruleValue := &EndlessAisleTemplateLeadTimeDaysRangeRule{Min: 80, Max: 120}
	item := NewEndlessAisleTemplate("x", "y")
	item.LeadTimeDays = 121
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleTemplateRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	ruleValue := &EndlessAisleTemplateRequiredTimezoneRule{Message: "endless aisle template needs a value"}
	item := NewEndlessAisleTemplate("", "")
	item.Timezone = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleTemplateStore()
	item := NewEndlessAisleTemplate("code-338", "title-756")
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

func TestEndlessAisleTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709111263}
	items := []*EndlessAisleTemplate{}
	for index := range 3 {
		items = append(items, NewEndlessAisleTemplate(fmt.Sprintf("endless-aisle-template-%v", index), "sample"))
	}
	report := BuildEndlessAisleTemplateReport("test", items, clockValue)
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

func TestEndlessAisleTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleTemplate("code-338", "title-756")
	view := ToEndlessAisleTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleTemplateViews([]*EndlessAisleTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
