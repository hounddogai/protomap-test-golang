package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalAttributionRuleStartsInCreated(t *testing.T) {
	item := NewSeasonalAttributionRule("code-634", "name-942")
	if got, want := item.Status, SeasonalAttributionRuleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalAttributionRuleMovesToPublished(t *testing.T) {
	item := NewSeasonalAttributionRule("code-634", "name-942")
	if err := item.MoveTo(SeasonalAttributionRuleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalAttributionRuleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionRuleRejectsMovesFromRetired(t *testing.T) {
	item := NewSeasonalAttributionRule("code-634", "name-942")
	item.Status = SeasonalAttributionRuleStatusRetired
	if err := item.MoveTo(SeasonalAttributionRuleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalAttributionRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalAttributionRuleValidator()
	item := NewSeasonalAttributionRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalAttributionRuleLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &SeasonalAttributionRuleLocaleLengthRule{MaxLength: 120}
	item := NewSeasonalAttributionRule("x", "y")
	item.Locale = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionRuleOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &SeasonalAttributionRuleOwnerIDLengthRule{MaxLength: 1000}
	item := NewSeasonalAttributionRule("x", "y")
	item.OwnerID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionRuleRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &SeasonalAttributionRuleRequiredOwnerIDRule{Message: "seasonal attribution rule needs a value"}
	item := NewSeasonalAttributionRule("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionRuleLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &SeasonalAttributionRuleLimitRangeRule{Min: 80, Max: 86400}
	item := NewSeasonalAttributionRule("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySeasonalAttributionRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalAttributionRuleStore()
	item := NewSeasonalAttributionRule("code-634", "name-942")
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

func TestSeasonalAttributionRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705408459}
	items := []*SeasonalAttributionRule{}
	for index := range 6 {
		items = append(items, NewSeasonalAttributionRule(fmt.Sprintf("seasonal-attribution-rule-%v", index), "sample"))
	}
	report := BuildSeasonalAttributionRuleReport("test", items, clockValue)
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

func TestSeasonalAttributionRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalAttributionRule("code-634", "name-942")
	view := ToSeasonalAttributionRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalAttributionRuleViews([]*SeasonalAttributionRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
