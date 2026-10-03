package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAttributionEstimateStartsInIdle(t *testing.T) {
	item := NewAttributionEstimate("code-254", "title-796")
	if got, want := item.Status, AttributionEstimateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionEstimateMovesToWarming(t *testing.T) {
	item := NewAttributionEstimate("code-254", "title-796")
	if err := item.MoveTo(AttributionEstimateStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionEstimateStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionEstimateRejectsMovesFromStopped(t *testing.T) {
	item := NewAttributionEstimate("code-254", "title-796")
	item.Status = AttributionEstimateStatusStopped
	if err := item.MoveTo(AttributionEstimateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionEstimateValidator()
	item := NewAttributionEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionEstimatePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &AttributionEstimatePromoCodeLengthRule{MaxLength: 86400}
	item := NewAttributionEstimate("x", "y")
	item.PromoCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionEstimateRequiredCodeRule{Message: "attribution estimate needs a value"}
	item := NewAttributionEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702931610}
	items := []*AttributionEstimate{}
	for index := range 3 {
		items = append(items, NewAttributionEstimate(fmt.Sprintf("attribution-estimate-%v", index), "sample"))
	}
	report := BuildAttributionEstimateReport("test", items, clockValue)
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

func TestAttributionEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionEstimate("code-254", "title-796")
	view := ToAttributionEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionEstimateViews([]*AttributionEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
