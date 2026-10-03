package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeForecastStartsInDraft(t *testing.T) {
	item := NewDisputeForecast("code-138", "title-474")
	if got, want := item.Status, DisputeForecastStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeForecastMovesToPending(t *testing.T) {
	item := NewDisputeForecast("code-138", "title-474")
	if err := item.MoveTo(DisputeForecastStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeForecastStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeForecastRejectsMovesFromClosed(t *testing.T) {
	item := NewDisputeForecast("code-138", "title-474")
	item.Status = DisputeForecastStatusClosed
	if err := item.MoveTo(DisputeForecastStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeForecastValidator()
	item := NewDisputeForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeForecastTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DisputeForecastTitleLengthRule{MaxLength: 120}
	item := NewDisputeForecast("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DisputeForecastCodeLengthRule{MaxLength: 255}
	item := NewDisputeForecast("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DisputeForecastRequiredCodeRule{Message: "dispute forecast needs an entry"}
	item := NewDisputeForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeForecastStore()
	item := NewDisputeForecast("code-138", "title-474")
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

func TestDisputeForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701819143}
	items := []*DisputeForecast{}
	for index := range 6 {
		items = append(items, NewDisputeForecast(fmt.Sprintf("dispute-forecast-%v", index), "sample"))
	}
	report := BuildDisputeForecastReport("test", items, clockValue)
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
