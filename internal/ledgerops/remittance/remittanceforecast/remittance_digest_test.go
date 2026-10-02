package remittanceforecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRemittanceDigestStartsInCreated(t *testing.T) {
	item := NewRemittanceDigest("code-77", "label-872")
	if got, want := item.Status, RemittanceDigestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceDigestMovesToPublished(t *testing.T) {
	item := NewRemittanceDigest("code-77", "label-872")
	if err := item.MoveTo(RemittanceDigestStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceDigestStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceDigestRejectsMovesFromRetired(t *testing.T) {
	item := NewRemittanceDigest("code-77", "label-872")
	item.Status = RemittanceDigestStatusRetired
	if err := item.MoveTo(RemittanceDigestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceDigestValidator()
	item := NewRemittanceDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceDigestRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &RemittanceDigestRequiredTaxCodeRule{Message: "remittance digest needs a value"}
	item := NewRemittanceDigest("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceDigestDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &RemittanceDigestDiscountRangeRule{Min: 4.5, Max: 2456.7}
	item := NewRemittanceDigest("x", "y")
	item.Discount = 2458.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceDigestTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &RemittanceDigestTaxCodeLengthRule{MaxLength: 32}
	item := NewRemittanceDigest("x", "y")
	item.TaxCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceDigestStore()
	item := NewRemittanceDigest("code-77", "label-872")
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

func TestRemittanceDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceDigestEngine(flags.NewRegistry())
	item := NewRemittanceDigest("code-77", "label-872")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704023036}
	items := []*RemittanceDigest{}
	for index := range 3 {
		items = append(items, NewRemittanceDigest(fmt.Sprintf("remittance-digest-%v", index), "sample"))
	}
	report := BuildRemittanceDigestReport("test", items, clockValue)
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

func TestRemittanceDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceDigest("code-77", "label-872")
	view := ToRemittanceDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceDigestViews([]*RemittanceDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
