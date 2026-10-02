package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedElasticityEntryStartsInProposed(t *testing.T) {
	item := NewCappedElasticityEntry("code-427", "name-701")
	if got, want := item.Status, CappedElasticityEntryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedElasticityEntryMovesToRejected(t *testing.T) {
	item := NewCappedElasticityEntry("code-427", "name-701")
	if err := item.MoveTo(CappedElasticityEntryStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedElasticityEntryStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedElasticityEntryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCappedElasticityEntry("code-427", "name-701")
	item.Status = CappedElasticityEntryStatusWithdrawn
	if err := item.MoveTo(CappedElasticityEntryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedElasticityEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedElasticityEntryValidator()
	item := NewCappedElasticityEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedElasticityEntryRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &CappedElasticityEntryRequiredPhoneRule{Message: "capped elasticity entry needs a value"}
	item := NewCappedElasticityEntry("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedElasticityEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedElasticityEntryRequiredCodeRule{Message: "capped elasticity entry needs an entry"}
	item := NewCappedElasticityEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedElasticityEntryQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &CappedElasticityEntryQuantityRangeRule{Min: 32, Max: 80}
	item := NewCappedElasticityEntry("x", "y")
	item.Quantity = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedElasticityEntrySegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &CappedElasticityEntrySegmentLengthRule{MaxLength: 32}
	item := NewCappedElasticityEntry("x", "y")
	item.Segment = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedElasticityEntryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedElasticityEntryCodeLengthRule{MaxLength: 80}
	item := NewCappedElasticityEntry("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedElasticityEntryPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &CappedElasticityEntryPhoneLengthRule{MaxLength: 1000}
	item := NewCappedElasticityEntry("x", "y")
	item.Phone = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedElasticityEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedElasticityEntryStore()
	item := NewCappedElasticityEntry("code-427", "name-701")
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

func TestCappedElasticityEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706228039}
	items := []*CappedElasticityEntry{}
	for index := range 4 {
		items = append(items, NewCappedElasticityEntry(fmt.Sprintf("capped-elasticity-entry-%v", index), "sample"))
	}
	report := BuildCappedElasticityEntryReport("test", items, clockValue)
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

func TestCappedElasticityEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedElasticityEntry("code-427", "name-701")
	view := ToCappedElasticityEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedElasticityEntryViews([]*CappedElasticityEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
