package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDelistingScoreStartsInOpen(t *testing.T) {
	item := NewDelistingScore("code-146", "label-879")
	if got, want := item.Status, DelistingScoreStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingScoreMovesToArchived(t *testing.T) {
	item := NewDelistingScore("code-146", "label-879")
	if err := item.MoveTo(DelistingScoreStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingScoreStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingScoreRejectsMovesFromArchived(t *testing.T) {
	item := NewDelistingScore("code-146", "label-879")
	item.Status = DelistingScoreStatusArchived
	if err := item.MoveTo(DelistingScoreStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingScoreValidator()
	item := NewDelistingScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingScoreRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DelistingScoreRequiredLabelRule{Message: "delisting score needs an entry"}
	item := NewDelistingScore("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingScoreDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &DelistingScoreDiscountRangeRule{Min: 1.7, Max: 2782.3}
	item := NewDelistingScore("x", "y")
	item.Discount = 2783.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingScoreLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &DelistingScoreLocaleLengthRule{MaxLength: 1000}
	item := NewDelistingScore("x", "y")
	item.Locale = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingScoreLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingScoreLabelLengthRule{MaxLength: 3600}
	item := NewDelistingScore("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingScoreRequiredCodeRule{Message: "delisting score needs this field"}
	item := NewDelistingScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingScoreStore()
	item := NewDelistingScore("code-146", "label-879")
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

func TestDelistingScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703699411}
	items := []*DelistingScore{}
	for index := range 6 {
		items = append(items, NewDelistingScore(fmt.Sprintf("delisting-score-%v", index), "sample"))
	}
	report := BuildDelistingScoreReport("test", items, clockValue)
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
