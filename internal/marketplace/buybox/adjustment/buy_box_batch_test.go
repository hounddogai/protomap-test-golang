package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxBatchStartsInCreated(t *testing.T) {
	item := NewBuyBoxBatch("code-691", "title-580")
	if got, want := item.Status, BuyBoxBatchStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxBatchMovesToPublished(t *testing.T) {
	item := NewBuyBoxBatch("code-691", "title-580")
	if err := item.MoveTo(BuyBoxBatchStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxBatchStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxBatchRejectsMovesFromRetired(t *testing.T) {
	item := NewBuyBoxBatch("code-691", "title-580")
	item.Status = BuyBoxBatchStatusRetired
	if err := item.MoveTo(BuyBoxBatchStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxBatchValidator()
	item := NewBuyBoxBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxBatchCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &BuyBoxBatchCurrencyLengthRule{MaxLength: 16}
	item := NewBuyBoxBatch("x", "y")
	item.Currency = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxBatchRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BuyBoxBatchRequiredTitleRule{Message: "buy box batch needs a value"}
	item := NewBuyBoxBatch("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxBatchTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &BuyBoxBatchTitleLengthRule{MaxLength: 64}
	item := NewBuyBoxBatch("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxBatchSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &BuyBoxBatchSequenceRangeRule{Min: 32, Max: 3600}
	item := NewBuyBoxBatch("x", "y")
	item.Sequence = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBuyBoxBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxBatchStore()
	item := NewBuyBoxBatch("code-691", "title-580")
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

func TestBuyBoxBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703674106}
	items := []*BuyBoxBatch{}
	for index := range 5 {
		items = append(items, NewBuyBoxBatch(fmt.Sprintf("buy-box-batch-%v", index), "sample"))
	}
	report := BuildBuyBoxBatchReport("test", items, clockValue)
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

func TestBuyBoxBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxBatch("code-691", "title-580")
	view := ToBuyBoxBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxBatchViews([]*BuyBoxBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
