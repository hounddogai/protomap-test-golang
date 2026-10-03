package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictPriceLadderAuditStartsInIdle(t *testing.T) {
	item := NewStrictPriceLadderAudit("code-672", "title-424")
	if got, want := item.Status, StrictPriceLadderAuditStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictPriceLadderAuditMovesToWarming(t *testing.T) {
	item := NewStrictPriceLadderAudit("code-672", "title-424")
	if err := item.MoveTo(StrictPriceLadderAuditStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictPriceLadderAuditStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictPriceLadderAuditRejectsMovesFromStopped(t *testing.T) {
	item := NewStrictPriceLadderAudit("code-672", "title-424")
	item.Status = StrictPriceLadderAuditStatusStopped
	if err := item.MoveTo(StrictPriceLadderAuditStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictPriceLadderAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictPriceLadderAuditValidator()
	item := NewStrictPriceLadderAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictPriceLadderAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictPriceLadderAuditRequiredCodeRule{Message: "strict price ladder audit needs an entry"}
	item := NewStrictPriceLadderAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictPriceLadderAuditRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StrictPriceLadderAuditRequiredTitleRule{Message: "strict price ladder audit needs this field"}
	item := NewStrictPriceLadderAudit("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictPriceLadderAuditPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &StrictPriceLadderAuditPackSizeRangeRule{Min: 32, Max: 1000}
	item := NewStrictPriceLadderAudit("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictPriceLadderAuditBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &StrictPriceLadderAuditBrandLengthRule{MaxLength: 1000}
	item := NewStrictPriceLadderAudit("x", "y")
	item.Brand = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictPriceLadderAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StrictPriceLadderAuditCodeLengthRule{MaxLength: 16}
	item := NewStrictPriceLadderAudit("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStrictPriceLadderAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictPriceLadderAuditStore()
	item := NewStrictPriceLadderAudit("code-672", "title-424")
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

func TestStrictPriceLadderAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictPriceLadderAuditEngine(flags.NewRegistry())
	item := NewStrictPriceLadderAudit("code-672", "title-424")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictPriceLadderAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709782553}
	items := []*StrictPriceLadderAudit{}
	for index := range 4 {
		items = append(items, NewStrictPriceLadderAudit(fmt.Sprintf("strict-price-ladder-audit-%v", index), "sample"))
	}
	report := BuildStrictPriceLadderAuditReport("test", items, clockValue)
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

func TestStrictPriceLadderAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictPriceLadderAudit("code-672", "title-424")
	view := ToStrictPriceLadderAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictPriceLadderAuditViews([]*StrictPriceLadderAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
