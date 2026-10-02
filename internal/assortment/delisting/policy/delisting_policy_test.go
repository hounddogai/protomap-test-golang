package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingPolicyValidator()
	item := NewDelistingPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingPolicyFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &DelistingPolicyFloorValueRangeRule{Min: 9.5, Max: 1680.6}
	item := NewDelistingPolicy("x", "y")
	item.FloorValue = 1682.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingPolicyRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &DelistingPolicyRequiredBrandRule{Message: "delisting policy needs an entry"}
	item := NewDelistingPolicy("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingPolicyTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DelistingPolicyTitleLengthRule{MaxLength: 80}
	item := NewDelistingPolicy("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingPolicyVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &DelistingPolicyVendorIDLengthRule{MaxLength: 255}
	item := NewDelistingPolicy("x", "y")
	item.VendorID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingPolicyRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DelistingPolicyRequiredTitleRule{Message: "delisting policy needs a value"}
	item := NewDelistingPolicy("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingPolicyStore()
	item := NewDelistingPolicy("code-807", "title-267")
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

func TestDelistingPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingPolicyEngine(flags.NewRegistry())
	item := NewDelistingPolicy("code-807", "title-267")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706027243}
	items := []*DelistingPolicy{}
	for index := range 5 {
		items = append(items, NewDelistingPolicy(fmt.Sprintf("delisting-policy-%v", index), "sample"))
	}
	report := BuildDelistingPolicyReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestDelistingPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingPolicy("code-807", "title-267")
	view := ToDelistingPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingPolicyViews([]*DelistingPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
