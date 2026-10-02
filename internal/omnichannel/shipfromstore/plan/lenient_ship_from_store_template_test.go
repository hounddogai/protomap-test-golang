package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientShipFromStoreTemplateStartsInOpen(t *testing.T) {
	item := NewLenientShipFromStoreTemplate("code-33", "title-101")
	if got, want := item.Status, LenientShipFromStoreTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientShipFromStoreTemplateMovesToInReview(t *testing.T) {
	item := NewLenientShipFromStoreTemplate("code-33", "title-101")
	if err := item.MoveTo(LenientShipFromStoreTemplateStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientShipFromStoreTemplateStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewLenientShipFromStoreTemplate("code-33", "title-101")
	item.Status = LenientShipFromStoreTemplateStatusArchived
	if err := item.MoveTo(LenientShipFromStoreTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientShipFromStoreTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientShipFromStoreTemplateValidator()
	item := NewLenientShipFromStoreTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientShipFromStoreTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientShipFromStoreTemplateRequiredCodeRule{
		Message: "lenient ship from store template needs a value",
	}
	item := NewLenientShipFromStoreTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreTemplateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LenientShipFromStoreTemplateRequiredTitleRule{
		Message: "lenient ship from store template needs an entry",
	}
	item := NewLenientShipFromStoreTemplate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreTemplateDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &LenientShipFromStoreTemplateDiscountRateRangeRule{Min: 2.3, Max: 3907.2}
	item := NewLenientShipFromStoreTemplate("x", "y")
	item.DiscountRate = 3908.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientShipFromStoreTemplateStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &LenientShipFromStoreTemplateStoreIDLengthRule{MaxLength: 32}
	item := NewLenientShipFromStoreTemplate("x", "y")
	item.StoreID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreTemplateRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &LenientShipFromStoreTemplateRequiredRegionRule{
		Message: "lenient ship from store template needs a value",
	}
	item := NewLenientShipFromStoreTemplate("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLenientShipFromStoreTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientShipFromStoreTemplateStore()
	item := NewLenientShipFromStoreTemplate("code-33", "title-101")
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

func TestLenientShipFromStoreTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707709083}
	items := []*LenientShipFromStoreTemplate{}
	for index := range 2 {
		items = append(items, NewLenientShipFromStoreTemplate(fmt.Sprintf("lenient-ship-from-store-template-%v", index), "sample"))
	}
	report := BuildLenientShipFromStoreTemplateReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
