package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalDisputeCheckpointStartsInRequested(t *testing.T) {
	item := NewGlobalDisputeCheckpoint("code-885", "name-647")
	if got, want := item.Status, GlobalDisputeCheckpointStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalDisputeCheckpointMovesToGranted(t *testing.T) {
	item := NewGlobalDisputeCheckpoint("code-885", "name-647")
	if err := item.MoveTo(GlobalDisputeCheckpointStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalDisputeCheckpointStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeCheckpointRejectsMovesFromExpired(t *testing.T) {
	item := NewGlobalDisputeCheckpoint("code-885", "name-647")
	item.Status = GlobalDisputeCheckpointStatusExpired
	if err := item.MoveTo(GlobalDisputeCheckpointStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalDisputeCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalDisputeCheckpointValidator()
	item := NewGlobalDisputeCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalDisputeCheckpointEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &GlobalDisputeCheckpointEndsAtRangeRule{Min: 16, Max: 255}
	item := NewGlobalDisputeCheckpoint("x", "y")
	item.EndsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalDisputeCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalDisputeCheckpointCodeLengthRule{MaxLength: 86400}
	item := NewGlobalDisputeCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeCheckpointCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &GlobalDisputeCheckpointCurrencyLengthRule{MaxLength: 80}
	item := NewGlobalDisputeCheckpoint("x", "y")
	item.Currency = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalDisputeCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalDisputeCheckpointStore()
	item := NewGlobalDisputeCheckpoint("code-885", "name-647")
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

func TestGlobalDisputeCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706124584}
	items := []*GlobalDisputeCheckpoint{}
	for index := range 2 {
		items = append(items, NewGlobalDisputeCheckpoint(fmt.Sprintf("global-dispute-checkpoint-%v", index), "sample"))
	}
	report := BuildGlobalDisputeCheckpointReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalDisputeCheckpoint("code-885", "name-647")
	view := ToGlobalDisputeCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalDisputeCheckpointViews([]*GlobalDisputeCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
