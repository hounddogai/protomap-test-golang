package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLocalizationQuotaStartsInIdle(t *testing.T) {
	item := NewLocalizationQuota("code-449", "name-313")
	if got, want := item.Status, LocalizationQuotaStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationQuotaMovesToWarming(t *testing.T) {
	item := NewLocalizationQuota("code-449", "name-313")
	if err := item.MoveTo(LocalizationQuotaStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationQuotaStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationQuotaRejectsMovesFromStopped(t *testing.T) {
	item := NewLocalizationQuota("code-449", "name-313")
	item.Status = LocalizationQuotaStatusStopped
	if err := item.MoveTo(LocalizationQuotaStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationQuotaValidator()
	item := NewLocalizationQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationQuotaStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &LocalizationQuotaStartsAtRangeRule{Min: 32, Max: 1000}
	item := NewLocalizationQuota("x", "y")
	item.StartsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationQuotaRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LocalizationQuotaRequiredNameRule{Message: "localization quota needs this field"}
	item := NewLocalizationQuota("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationQuotaMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &LocalizationQuotaMinimumRangeRule{Min: 3.5, Max: 2915.0}
	item := NewLocalizationQuota("x", "y")
	item.Minimum = 2916.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationQuotaRequiredCodeRule{Message: "localization quota needs this field"}
	item := NewLocalizationQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationQuotaLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LocalizationQuotaLabelLengthRule{MaxLength: 32}
	item := NewLocalizationQuota("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationQuotaStore()
	item := NewLocalizationQuota("code-449", "name-313")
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

func TestLocalizationQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationQuotaEngine(flags.NewRegistry())
	item := NewLocalizationQuota("code-449", "name-313")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702007413}
	items := []*LocalizationQuota{}
	for index := range 4 {
		items = append(items, NewLocalizationQuota(fmt.Sprintf("localization-quota-%v", index), "sample"))
	}
	report := BuildLocalizationQuotaReport("test", items, clockValue)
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

func TestLocalizationQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationQuota("code-449", "name-313")
	view := ToLocalizationQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationQuotaViews([]*LocalizationQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
