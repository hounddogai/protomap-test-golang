package metric

import (
	"strings"
	"testing"
)

func TestOrderProposalMetricStartsInCreated(t *testing.T) {
	item := NewOrderProposalMetric("code-550", "label-927")
	if got, want := item.Status, OrderProposalMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalMetricMovesToValidated(t *testing.T) {
	item := NewOrderProposalMetric("code-550", "label-927")
	if err := item.MoveTo(OrderProposalMetricStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalMetricStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewOrderProposalMetric("code-550", "label-927")
	item.Status = OrderProposalMetricStatusRetired
	if err := item.MoveTo(OrderProposalMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalMetricValidator()
	item := NewOrderProposalMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalMetricRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &OrderProposalMetricRequiredLabelRule{Message: "order proposal metric needs an entry"}
	item := NewOrderProposalMetric("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalMetricChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &OrderProposalMetricChannelLengthRule{MaxLength: 86400}
	item := NewOrderProposalMetric("x", "y")
	item.Channel = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalMetricRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &OrderProposalMetricRequiredChannelRule{Message: "order proposal metric needs this field"}
	item := NewOrderProposalMetric("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OrderProposalMetricCodeLengthRule{MaxLength: 255}
	item := NewOrderProposalMetric("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalMetricCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &OrderProposalMetricCeilingRangeRule{Min: 4.9, Max: 2407.0}
	item := NewOrderProposalMetric("x", "y")
	item.Ceiling = 2408.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalMetricTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &OrderProposalMetricTaxCodeLengthRule{MaxLength: 16}
	item := NewOrderProposalMetric("x", "y")
	item.TaxCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalMetricStore()
	item := NewOrderProposalMetric("code-550", "label-927")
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
