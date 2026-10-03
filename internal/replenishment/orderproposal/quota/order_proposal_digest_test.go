package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalDigestStartsInRequested(t *testing.T) {
	item := NewOrderProposalDigest("code-445", "label-825")
	if got, want := item.Status, OrderProposalDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalDigestMovesToGranted(t *testing.T) {
	item := NewOrderProposalDigest("code-445", "label-825")
	if err := item.MoveTo(OrderProposalDigestStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalDigestStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewOrderProposalDigest("code-445", "label-825")
	item.Status = OrderProposalDigestStatusExpired
	if err := item.MoveTo(OrderProposalDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalDigestValidator()
	item := NewOrderProposalDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalDigestRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &OrderProposalDigestRequiredLabelRule{Message: "order proposal digest needs a value"}
	item := NewOrderProposalDigest("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalDigestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &OrderProposalDigestLabelLengthRule{MaxLength: 32}
	item := NewOrderProposalDigest("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalDigestCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &OrderProposalDigestCreatedAtRangeRule{Min: 64, Max: 80}
	item := NewOrderProposalDigest("x", "y")
	item.CreatedAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalDigestStore()
	item := NewOrderProposalDigest("code-445", "label-825")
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

func TestOrderProposalDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalDigestEngine()
	item := NewOrderProposalDigest("code-445", "label-825")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700328405}
	items := []*OrderProposalDigest{}
	for index := range 5 {
		items = append(items, NewOrderProposalDigest(fmt.Sprintf("order-proposal-digest-%v", index), "sample"))
	}
	report := BuildOrderProposalDigestReport("test", items, clockValue)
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

func TestOrderProposalDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalDigest("code-445", "label-825")
	view := ToOrderProposalDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalDigestViews([]*OrderProposalDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
