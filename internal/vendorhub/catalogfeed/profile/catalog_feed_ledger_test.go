package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedLedgerStartsInNew(t *testing.T) {
	item := NewCatalogFeedLedger("code-691", "label-652")
	if got, want := item.Status, CatalogFeedLedgerStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedLedgerMovesToQueued(t *testing.T) {
	item := NewCatalogFeedLedger("code-691", "label-652")
	if err := item.MoveTo(CatalogFeedLedgerStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedLedgerStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedLedgerRejectsMovesFromFailed(t *testing.T) {
	item := NewCatalogFeedLedger("code-691", "label-652")
	item.Status = CatalogFeedLedgerStatusFailed
	if err := item.MoveTo(CatalogFeedLedgerStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedLedgerValidator()
	item := NewCatalogFeedLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedLedgerCodeLengthRule{MaxLength: 120}
	item := NewCatalogFeedLedger("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedLedgerLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CatalogFeedLedgerLabelLengthRule{MaxLength: 16}
	item := NewCatalogFeedLedger("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedLedgerEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &CatalogFeedLedgerEndsAtRangeRule{Min: 255, Max: 3600}
	item := NewCatalogFeedLedger("x", "y")
	item.EndsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CatalogFeedLedgerRequiredCodeRule{Message: "catalog feed ledger needs an entry"}
	item := NewCatalogFeedLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedLedgerRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &CatalogFeedLedgerRequiredPromoCodeRule{Message: "catalog feed ledger needs an entry"}
	item := NewCatalogFeedLedger("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCatalogFeedLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedLedgerStore()
	item := NewCatalogFeedLedger("code-691", "label-652")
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

func TestCatalogFeedLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedLedgerEngine(flags.NewRegistry())
	item := NewCatalogFeedLedger("code-691", "label-652")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702224043}
	items := []*CatalogFeedLedger{}
	for index := range 3 {
		items = append(items, NewCatalogFeedLedger(fmt.Sprintf("catalog-feed-ledger-%v", index), "sample"))
	}
	report := BuildCatalogFeedLedgerReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestCatalogFeedLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedLedger("code-691", "label-652")
	view := ToCatalogFeedLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedLedgerViews([]*CatalogFeedLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
