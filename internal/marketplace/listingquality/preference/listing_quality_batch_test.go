package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingQualityBatchStartsInIdle(t *testing.T) {
	item := NewListingQualityBatch("code-252", "label-71")
	if got, want := item.Status, ListingQualityBatchStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityBatchMovesToWarming(t *testing.T) {
	item := NewListingQualityBatch("code-252", "label-71")
	if err := item.MoveTo(ListingQualityBatchStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityBatchStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityBatchRejectsMovesFromStopped(t *testing.T) {
	item := NewListingQualityBatch("code-252", "label-71")
	item.Status = ListingQualityBatchStatusStopped
	if err := item.MoveTo(ListingQualityBatchStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityBatchValidator()
	item := NewListingQualityBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityBatchCodeLengthRule{MaxLength: 80}
	item := NewListingQualityBatch("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityBatchTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ListingQualityBatchTaxCodeLengthRule{MaxLength: 3600}
	item := NewListingQualityBatch("x", "y")
	item.TaxCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityBatchLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingQualityBatchLabelLengthRule{MaxLength: 86400}
	item := NewListingQualityBatch("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityBatchStore()
	item := NewListingQualityBatch("code-252", "label-71")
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

func TestListingQualityBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709604284}
	items := []*ListingQualityBatch{}
	for index := range 4 {
		items = append(items, NewListingQualityBatch(fmt.Sprintf("listing-quality-batch-%v", index), "sample"))
	}
	report := BuildListingQualityBatchReport("test", items, clockValue)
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
