package checkpoint

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultUpliftPolicyRule is a rule a default uplift policy must pass. Check returns its problems, or none.
type DefaultUpliftPolicyRule interface {
	Check(item *DefaultUpliftPolicy) []string
}

type DefaultUpliftPolicyRequiredCodeRule struct {
	Message string
}

var _ DefaultUpliftPolicyRule = (*DefaultUpliftPolicyRequiredCodeRule)(nil)

func (d *DefaultUpliftPolicyRequiredCodeRule) Check(item *DefaultUpliftPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultUpliftPolicyRequiredSKURule struct {
	Message string
}

var _ DefaultUpliftPolicyRule = (*DefaultUpliftPolicyRequiredSKURule)(nil)

func (d *DefaultUpliftPolicyRequiredSKURule) Check(item *DefaultUpliftPolicy) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultUpliftPolicyQuantityRangeRule struct {
	Min int
	Max int
}

var _ DefaultUpliftPolicyRule = (*DefaultUpliftPolicyQuantityRangeRule)(nil)

func (d *DefaultUpliftPolicyQuantityRangeRule) Check(item *DefaultUpliftPolicy) []string {
	value := item.Quantity
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultUpliftPolicyValidatorExtra runs every rule of a default uplift policy.
type DefaultUpliftPolicyValidatorExtra struct {
	Rules []DefaultUpliftPolicyRule
}

func (d *DefaultUpliftPolicyValidatorExtra) Validate(item *DefaultUpliftPolicy) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (d *DefaultUpliftPolicyValidatorExtra) RequireValid(item *DefaultUpliftPolicy) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultUpliftPolicyValidatorExtra) ValidateAll(items []*DefaultUpliftPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultUpliftPolicyValidator() *DefaultUpliftPolicyValidatorExtra {
	return &DefaultUpliftPolicyValidatorExtra{
		Rules: []DefaultUpliftPolicyRule{
			&DefaultUpliftPolicyRequiredCodeRule{Message: "default uplift policy needs a value"},
			&DefaultUpliftPolicyRequiredSKURule{Message: "default uplift policy needs this field"},
			&DefaultUpliftPolicyQuantityRangeRule{Min: 120, Max: 3600},
		},
	}
}

// DefaultUpliftPolicyView how screens and exports show a default uplift policy.
type DefaultUpliftPolicyView struct {
	Code        string
	LabelText   string
	Currency    string
	SKU         string
	Quantity    string
	StatusLabel string
}

func ToDefaultUpliftPolicyView(item *DefaultUpliftPolicy) *DefaultUpliftPolicyView {
	return &DefaultUpliftPolicyView{
		Code:        item.Code,
		LabelText:   item.Label,
		Currency:    item.Currency,
		SKU:         text.Truncate(item.SKU, 64),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultUpliftPolicyViews(items []*DefaultUpliftPolicy) []*DefaultUpliftPolicyView {
	views := []*DefaultUpliftPolicyView{}
	for _, item := range items {
		views = append(views, ToDefaultUpliftPolicyView(item))
	}
	return views
}

func SumDefaultUpliftPolicyView(view *DefaultUpliftPolicyView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// NormalizeDefaultUpliftPolicyCode puts a default uplift policy code in its canonical DUP- form.
func NormalizeDefaultUpliftPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DUP-") {
		return clean
	}
	return fmt.Sprintf("DUP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultUpliftPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
