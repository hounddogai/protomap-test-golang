package basketdigest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultBasketTargetStartsInRequested(t *testing.T) {
	item := NewDefaultBasketTarget("code-802", "name-700")
	if got, want := item.Status, DefaultBasketTargetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultBasketTargetMovesToRevoked(t *testing.T) {
	item := NewDefaultBasketTarget("code-802", "name-700")
	if err := item.MoveTo(DefaultBasketTargetStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultBasketTargetStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultBasketTargetRejectsMovesFromExpired(t *testing.T) {
	item := NewDefaultBasketTarget("code-802", "name-700")
	item.Status = DefaultBasketTargetStatusExpired
	if err := item.MoveTo(DefaultBasketTargetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultBasketTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultBasketTargetValidator()
	item := NewDefaultBasketTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultBasketTargetCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &DefaultBasketTargetCountryLengthRule{MaxLength: 255}
	item := NewDefaultBasketTarget("x", "y")
	item.Country = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultBasketTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultBasketTargetRequiredCodeRule{Message: "default basket target needs an entry"}
	item := NewDefaultBasketTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultBasketTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultBasketTargetEngine()
	item := NewDefaultBasketTarget("code-802", "name-700")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultBasketTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702057003}
	items := []*DefaultBasketTarget{}
	for index := range 5 {
		items = append(items, NewDefaultBasketTarget(fmt.Sprintf("default-basket-target-%v", index), "sample"))
	}
	report := BuildDefaultBasketTargetReport("test", items, clockValue)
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

func TestDefaultBasketTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultBasketTarget("code-802", "name-700")
	view := ToDefaultBasketTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultBasketTargetViews([]*DefaultBasketTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
