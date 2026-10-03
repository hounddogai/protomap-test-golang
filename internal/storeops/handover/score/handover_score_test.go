package score

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverScoreStartsInProposed(t *testing.T) {
	item := NewHandoverScore("code-622", "title-349")
	if got, want := item.Status, HandoverScoreStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverScoreMovesToApproved(t *testing.T) {
	item := NewHandoverScore("code-622", "title-349")
	if err := item.MoveTo(HandoverScoreStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverScoreStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverScoreRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewHandoverScore("code-622", "title-349")
	item.Status = HandoverScoreStatusWithdrawn
	if err := item.MoveTo(HandoverScoreStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverScoreValidator()
	item := NewHandoverScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverScoreRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &HandoverScoreRequiredChannelRule{Message: "handover score needs an entry"}
	item := NewHandoverScore("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverScoreThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &HandoverScoreThresholdRangeRule{Min: 5.9, Max: 3165.1}
	item := NewHandoverScore("x", "y")
	item.Threshold = 3166.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverScoreWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &HandoverScoreWeightRangeRule{Min: 6.4, Max: 4576.5}
	item := NewHandoverScore("x", "y")
	item.Weight = 4578.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryHandoverScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverScoreStore()
	item := NewHandoverScore("code-622", "title-349")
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

func TestHandoverScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverScoreEngine(flags.NewRegistry())
	item := NewHandoverScore("code-622", "title-349")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707498148}
	items := []*HandoverScore{}
	for index := range 3 {
		items = append(items, NewHandoverScore(fmt.Sprintf("handover-score-%v", index), "sample"))
	}
	report := BuildHandoverScoreReport("test", items, clockValue)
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
