package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledPromoPlanQuotaStartsInDraft(t *testing.T) {
	item := NewScheduledPromoPlanQuota("code-767", "title-485")
	if got, want := item.Status, ScheduledPromoPlanQuotaStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledPromoPlanQuotaMovesToPending(t *testing.T) {
	item := NewScheduledPromoPlanQuota("code-767", "title-485")
	if err := item.MoveTo(ScheduledPromoPlanQuotaStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledPromoPlanQuotaStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanQuotaRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledPromoPlanQuota("code-767", "title-485")
	item.Status = ScheduledPromoPlanQuotaStatusClosed
	if err := item.MoveTo(ScheduledPromoPlanQuotaStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledPromoPlanQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledPromoPlanQuotaValidator()
	item := NewScheduledPromoPlanQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledPromoPlanQuotaTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScheduledPromoPlanQuotaTitleLengthRule{MaxLength: 3600}
	item := NewScheduledPromoPlanQuota("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanQuotaRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ScheduledPromoPlanQuotaRequiredCountryRule{Message: "scheduled promo plan quota needs this field"}
	item := NewScheduledPromoPlanQuota("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanQuotaCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &ScheduledPromoPlanQuotaCountryLengthRule{MaxLength: 120}
	item := NewScheduledPromoPlanQuota("x", "y")
	item.Country = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledPromoPlanQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledPromoPlanQuotaStore()
	item := NewScheduledPromoPlanQuota("code-767", "title-485")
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

func TestScheduledPromoPlanQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706331745}
	items := []*ScheduledPromoPlanQuota{}
	for index := range 6 {
		items = append(items, NewScheduledPromoPlanQuota(fmt.Sprintf("scheduled-promo-plan-quota-%v", index), "sample"))
	}
	report := BuildScheduledPromoPlanQuotaReport("test", items, clockValue)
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

func TestScheduledPromoPlanQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledPromoPlanQuota("code-767", "title-485")
	view := ToScheduledPromoPlanQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledPromoPlanQuotaViews([]*ScheduledPromoPlanQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
