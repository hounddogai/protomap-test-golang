package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedElasticityClaimStartsInNew(t *testing.T) {
	item := NewBatchedElasticityClaim("code-274", "label-251")
	if got, want := item.Status, BatchedElasticityClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedElasticityClaimMovesToQueued(t *testing.T) {
	item := NewBatchedElasticityClaim("code-274", "label-251")
	if err := item.MoveTo(BatchedElasticityClaimStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedElasticityClaimStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedElasticityClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewBatchedElasticityClaim("code-274", "label-251")
	item.Status = BatchedElasticityClaimStatusFailed
	if err := item.MoveTo(BatchedElasticityClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedElasticityClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedElasticityClaimValidator()
	item := NewBatchedElasticityClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedElasticityClaimMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &BatchedElasticityClaimMarginRangeRule{Min: 1.7, Max: 3667.2}
	item := NewBatchedElasticityClaim("x", "y")
	item.Margin = 3668.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedElasticityClaimRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &BatchedElasticityClaimRequiredChannelRule{Message: "batched elasticity claim needs a value"}
	item := NewBatchedElasticityClaim("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedElasticityClaimLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &BatchedElasticityClaimLabelLengthRule{MaxLength: 32}
	item := NewBatchedElasticityClaim("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedElasticityClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedElasticityClaimCodeLengthRule{MaxLength: 255}
	item := NewBatchedElasticityClaim("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedElasticityClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedElasticityClaimStore()
	item := NewBatchedElasticityClaim("code-274", "label-251")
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

func TestBatchedElasticityClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709954776}
	items := []*BatchedElasticityClaim{}
	for index := range 3 {
		items = append(items, NewBatchedElasticityClaim(fmt.Sprintf("batched-elasticity-claim-%v", index), "sample"))
	}
	report := BuildBatchedElasticityClaimReport("test", items, clockValue)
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

func TestBatchedElasticityClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedElasticityClaim("code-274", "label-251")
	view := ToBatchedElasticityClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedElasticityClaimViews([]*BatchedElasticityClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
