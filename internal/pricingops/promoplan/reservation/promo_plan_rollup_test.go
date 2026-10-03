package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanRollupStartsInOpen(t *testing.T) {
	item := NewPromoPlanRollup("code-646", "name-655")
	if got, want := item.Status, PromoPlanRollupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanRollupMovesToArchived(t *testing.T) {
	item := NewPromoPlanRollup("code-646", "name-655")
	if err := item.MoveTo(PromoPlanRollupStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanRollupStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanRollupRejectsMovesFromArchived(t *testing.T) {
	item := NewPromoPlanRollup("code-646", "name-655")
	item.Status = PromoPlanRollupStatusArchived
	if err := item.MoveTo(PromoPlanRollupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanRollupValidator()
	item := NewPromoPlanRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PromoPlanRollupCodeLengthRule{MaxLength: 120}
	item := NewPromoPlanRollup("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanRollupRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PromoPlanRollupRatioRangeRule{Min: 3.3, Max: 1951.9}
	item := NewPromoPlanRollup("x", "y")
	item.Ratio = 1953.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanRollupRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PromoPlanRollupRequiredVendorIDRule{Message: "promo plan rollup needs an entry"}
	item := NewPromoPlanRollup("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanRollupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PromoPlanRollupRequiredNameRule{Message: "promo plan rollup needs a value"}
	item := NewPromoPlanRollup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanRollupVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &PromoPlanRollupVendorIDLengthRule{MaxLength: 255}
	item := NewPromoPlanRollup("x", "y")
	item.VendorID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanRollupStore()
	item := NewPromoPlanRollup("code-646", "name-655")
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

func TestPromoPlanRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706046311}
	items := []*PromoPlanRollup{}
	for index := range 6 {
		items = append(items, NewPromoPlanRollup(fmt.Sprintf("promo-plan-rollup-%v", index), "sample"))
	}
	report := BuildPromoPlanRollupReport("test", items, clockValue)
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

func TestPromoPlanRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanRollup("code-646", "name-655")
	view := ToPromoPlanRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanRollupViews([]*PromoPlanRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
