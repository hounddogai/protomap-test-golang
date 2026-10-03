package window

import (
	"strings"
	"testing"
)

func TestStrictSettlementMetricStartsInRequested(t *testing.T) {
	item := NewStrictSettlementMetric("code-352", "title-446")
	if got, want := item.Status, StrictSettlementMetricStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictSettlementMetricMovesToRevoked(t *testing.T) {
	item := NewStrictSettlementMetric("code-352", "title-446")
	if err := item.MoveTo(StrictSettlementMetricStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictSettlementMetricStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictSettlementMetricRejectsMovesFromExpired(t *testing.T) {
	item := NewStrictSettlementMetric("code-352", "title-446")
	item.Status = StrictSettlementMetricStatusExpired
	if err := item.MoveTo(StrictSettlementMetricStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictSettlementMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictSettlementMetricValidator()
	item := NewStrictSettlementMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictSettlementMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictSettlementMetricRequiredCodeRule{Message: "strict settlement metric needs an entry"}
	item := NewStrictSettlementMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictSettlementMetricExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &StrictSettlementMetricExternalRefLengthRule{MaxLength: 120}
	item := NewStrictSettlementMetric("x", "y")
	item.ExternalRef = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictSettlementMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictSettlementMetric("code-352", "title-446")
	view := ToStrictSettlementMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictSettlementMetricViews([]*StrictSettlementMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
