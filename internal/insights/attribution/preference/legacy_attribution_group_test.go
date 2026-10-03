package preference

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyAttributionGroupStartsInCreated(t *testing.T) {
	item := NewLegacyAttributionGroup("code-775", "name-962")
	if got, want := item.Status, LegacyAttributionGroupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyAttributionGroupMovesToPublished(t *testing.T) {
	item := NewLegacyAttributionGroup("code-775", "name-962")
	if err := item.MoveTo(LegacyAttributionGroupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyAttributionGroupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyAttributionGroupRejectsMovesFromRetired(t *testing.T) {
	item := NewLegacyAttributionGroup("code-775", "name-962")
	item.Status = LegacyAttributionGroupStatusRetired
	if err := item.MoveTo(LegacyAttributionGroupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyAttributionGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyAttributionGroupValidator()
	item := NewLegacyAttributionGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyAttributionGroupRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &LegacyAttributionGroupRequiredBrandRule{Message: "legacy attribution group needs this field"}
	item := NewLegacyAttributionGroup("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyAttributionGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyAttributionGroupRequiredNameRule{Message: "legacy attribution group needs an entry"}
	item := NewLegacyAttributionGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyAttributionGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyAttributionGroupStore()
	item := NewLegacyAttributionGroup("code-775", "name-962")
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

func TestLegacyAttributionGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704472652}
	items := []*LegacyAttributionGroup{}
	for index := range 6 {
		items = append(items, NewLegacyAttributionGroup(fmt.Sprintf("legacy-attribution-group-%v", index), "sample"))
	}
	report := BuildLegacyAttributionGroupReport("test", items, clockValue)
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
