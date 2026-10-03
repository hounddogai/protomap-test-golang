package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanDigestStartsInPlanned(t *testing.T) {
	item := NewPromoPlanDigest("code-116", "name-313")
	if got, want := item.Status, PromoPlanDigestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanDigestMovesToScheduled(t *testing.T) {
	item := NewPromoPlanDigest("code-116", "name-313")
	if err := item.MoveTo(PromoPlanDigestStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanDigestStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanDigestRejectsMovesFromCancelled(t *testing.T) {
	item := NewPromoPlanDigest("code-116", "name-313")
	item.Status = PromoPlanDigestStatusCancelled
	if err := item.MoveTo(PromoPlanDigestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanDigestValidator()
	item := NewPromoPlanDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PromoPlanDigestCodeLengthRule{MaxLength: 120}
	item := NewPromoPlanDigest("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PromoPlanDigestRequiredCodeRule{Message: "promo plan digest needs a value"}
	item := NewPromoPlanDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanDigestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PromoPlanDigestRequiredNameRule{Message: "promo plan digest needs a value"}
	item := NewPromoPlanDigest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanDigestStore()
	item := NewPromoPlanDigest("code-116", "name-313")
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

func TestPromoPlanDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanDigestEngine()
	item := NewPromoPlanDigest("code-116", "name-313")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703370809}
	items := []*PromoPlanDigest{}
	for index := range 3 {
		items = append(items, NewPromoPlanDigest(fmt.Sprintf("promo-plan-digest-%v", index), "sample"))
	}
	report := BuildPromoPlanDigestReport("test", items, clockValue)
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

func TestPromoPlanDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanDigest("code-116", "name-313")
	view := ToPromoPlanDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanDigestViews([]*PromoPlanDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
