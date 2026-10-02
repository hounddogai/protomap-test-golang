// Package template holds the reconciliation template records of ledgerops's reconciliation work, and the
// rules, stores, and calculations around them.
package template

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationTemplateStatus where a reconciliation template is in its life cycle.
type ReconciliationTemplateStatus string

const (
	ReconciliationTemplateStatusRequested ReconciliationTemplateStatus = "requested"
	ReconciliationTemplateStatusGranted   ReconciliationTemplateStatus = "granted"
	ReconciliationTemplateStatusRevoked   ReconciliationTemplateStatus = "revoked"
	ReconciliationTemplateStatusExpired   ReconciliationTemplateStatus = "expired"
)

// ReconciliationTemplate is a reconciliation template. Its code is unique within a tenant.
type ReconciliationTemplate struct {
	Code     string
	Name     string
	Score    float64
	Discount float64
	Active   bool
	VendorID string
	Status   ReconciliationTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationTemplate) IsTerminal() bool {
	switch r.Status {
	case ReconciliationTemplateStatusExpired:
		return true
	}
	return false
}

func (r *ReconciliationTemplate) CanMoveTo(next ReconciliationTemplateStatus) bool {
	switch r.Status {
	case ReconciliationTemplateStatusRequested:
		switch next {
		case ReconciliationTemplateStatusRevoked:
			return true
		}
		return false
	case ReconciliationTemplateStatusGranted:
		switch next {
		case ReconciliationTemplateStatusRevoked:
			return true
		}
		return false
	case ReconciliationTemplateStatusRevoked:
		return next == ReconciliationTemplateStatusExpired
	}
	return false
}

func (r *ReconciliationTemplate) MoveTo(next ReconciliationTemplateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation template %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationTemplate) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *ReconciliationTemplate) ProjectedTotal() float64 {
	return math.Round((r.Discount+r.Score)*100) / 100
}

func (r *ReconciliationTemplate) Copy() *ReconciliationTemplate {
	return &ReconciliationTemplate{
		Code:     r.Code,
		Name:     r.Name,
		Score:    r.Score,
		Discount: r.Discount,
		Active:   r.Active,
		VendorID: r.VendorID,
		Status:   r.Status,
	}
}

func (r *ReconciliationTemplate) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationTemplate starts a reconciliation template in status requested.
func NewReconciliationTemplate(code string, name string) *ReconciliationTemplate {
	return &ReconciliationTemplate{
		Code:     code,
		Name:     name,
		Score:    0.0,
		Discount: 0.0,
		Active:   false,
		VendorID: "",
		Status:   ReconciliationTemplateStatusRequested,
	}
}

// ReconciliationTemplateRule is a rule a reconciliation template must pass. Check returns its problems, or
// none.
type ReconciliationTemplateRule interface {
	Check(item *ReconciliationTemplate) []string
}

type ReconciliationTemplateActiveGuardRule struct {
	Limit float64
}

var _ ReconciliationTemplateRule = (*ReconciliationTemplateActiveGuardRule)(nil)

func (r *ReconciliationTemplateActiveGuardRule) Check(item *ReconciliationTemplate) []string {
	if item.Active && item.Score > r.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while active", item.Score, r.Limit)}
	}
	return []string{}
}

type ReconciliationTemplateNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationTemplateRule = (*ReconciliationTemplateNameLengthRule)(nil)

func (r *ReconciliationTemplateNameLengthRule) Check(item *ReconciliationTemplate) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationTemplateDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationTemplateRule = (*ReconciliationTemplateDiscountRangeRule)(nil)

func (r *ReconciliationTemplateDiscountRangeRule) Check(item *ReconciliationTemplate) []string {
	value := item.Discount
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationTemplateScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationTemplateRule = (*ReconciliationTemplateScoreRangeRule)(nil)

func (r *ReconciliationTemplateScoreRangeRule) Check(item *ReconciliationTemplate) []string {
	value := item.Score
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, r.Max))
	}
	return problems
}

// ReconciliationTemplateValidator runs every rule of a reconciliation template.
type ReconciliationTemplateValidator struct {
	Rules []ReconciliationTemplateRule
}

func (r *ReconciliationTemplateValidator) Validate(item *ReconciliationTemplate) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationTemplateValidator) RequireValid(item *ReconciliationTemplate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationTemplateValidator) ValidateAll(items []*ReconciliationTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationTemplateValidator() *ReconciliationTemplateValidator {
	return &ReconciliationTemplateValidator{
		Rules: []ReconciliationTemplateRule{
			&ReconciliationTemplateActiveGuardRule{Limit: 3.9},
			&ReconciliationTemplateNameLengthRule{MaxLength: 1000},
			&ReconciliationTemplateDiscountRangeRule{Min: 4.1, Max: 2483.2},
			&ReconciliationTemplateScoreRangeRule{Min: 2.5, Max: 4078.9},
		},
	}
}

func ReconciliationTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeReconciliationTemplateCode puts a reconciliation template code in its canonical RT- form.
func NormalizeReconciliationTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RT-") {
		return clean
	}
	return fmt.Sprintf("RT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ReconciliationTemplateBudgetFit counts how many amounts fit in a budget of 4828.0, in order.
func ReconciliationTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4828.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeReconciliationTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
