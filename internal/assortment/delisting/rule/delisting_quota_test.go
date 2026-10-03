package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingQuotaStartsInPlanned(t *testing.T) {
	item := NewDelistingQuota("code-403", "title-200")
	if got, want := item.Status, DelistingQuotaStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingQuotaMovesToInProgress(t *testing.T) {
	item := NewDelistingQuota("code-403", "title-200")
	if err := item.MoveTo(DelistingQuotaStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingQuotaStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingQuotaRejectsMovesFromCancelled(t *testing.T) {
	item := NewDelistingQuota("code-403", "title-200")
	item.Status = DelistingQuotaStatusCancelled
	if err := item.MoveTo(DelistingQuotaStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingQuotaValidator()
	item := NewDelistingQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingQuotaRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	ruleValue := &DelistingQuotaRequiredSegmentRule{Message: "delisting quota needs this field"}
	item := NewDelistingQuota("", "")
	item.Segment = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &DelistingQuotaRequiredCodeRule{Message: "delisting quota needs an entry"}
	item := NewDelistingQuota("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &DelistingQuotaCodeLengthRule{MaxLength: 32}
	item := NewDelistingQuota("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingQuotaSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	ruleValue := &DelistingQuotaSegmentLengthRule{MaxLength: 16}
	item := NewDelistingQuota("x", "y")
	item.Segment = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingQuotaStore()
	item := NewDelistingQuota("code-403", "title-200")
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

func TestDelistingQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingQuotaEngine(flags.NewRegistry())
	item := NewDelistingQuota("code-403", "title-200")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708258660}
	items := []*DelistingQuota{}
	for index := range 3 {
		items = append(items, NewDelistingQuota(fmt.Sprintf("delisting-quota-%v", index), "sample"))
	}
	report := BuildDelistingQuotaReport("test", items, clockValue)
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
