package plan

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceAgreementStatus where a variance agreement is in its life cycle.
type VarianceAgreementStatus string

const (
	VarianceAgreementStatusDraft     VarianceAgreementStatus = "draft"
	VarianceAgreementStatusPending   VarianceAgreementStatus = "pending"
	VarianceAgreementStatusActive    VarianceAgreementStatus = "active"
	VarianceAgreementStatusSuspended VarianceAgreementStatus = "suspended"
	VarianceAgreementStatusClosed    VarianceAgreementStatus = "closed"
)

// VarianceAgreement is the record of a variance agreement and its current status.
type VarianceAgreement struct {
	Code      string
	Label     string
	Cost      float64
	PromoCode string
	Minimum   float64
	Currency  string
	Checksum  string
	Status    VarianceAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceAgreement) IsTerminal() bool {
	switch v.Status {
	case VarianceAgreementStatusClosed:
		return true
	}
	return false
}

func (v *VarianceAgreement) CanMoveTo(next VarianceAgreementStatus) bool {
	switch v.Status {
	case VarianceAgreementStatusDraft:
		switch next {
		case VarianceAgreementStatusPending, VarianceAgreementStatusSuspended:
			return true
		}
		return false
	case VarianceAgreementStatusPending:
		return next == VarianceAgreementStatusActive || next == VarianceAgreementStatusClosed
	case VarianceAgreementStatusActive:
		switch next {
		case VarianceAgreementStatusClosed:
			return true
		}
		return false
	case VarianceAgreementStatusSuspended:
		switch next {
		case VarianceAgreementStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceAgreement) MoveTo(next VarianceAgreementStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance agreement %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", v.Code, v.Label)
}

func (v *VarianceAgreement) AdjustedExposure() float64 {
	return math.Round(v.Cost*v.Minimum*100) / 100
}

func (v *VarianceAgreement) Copy() *VarianceAgreement {
	return &VarianceAgreement{
		Code:      v.Code,
		Label:     v.Label,
		Cost:      v.Cost,
		PromoCode: v.PromoCode,
		Minimum:   v.Minimum,
		Currency:  v.Currency,
		Checksum:  v.Checksum,
		Status:    v.Status,
	}
}

func (v *VarianceAgreement) GroupKey() string {
	return text.Normalize(v.Label)
}

// NewVarianceAgreement starts a variance agreement in status draft.
func NewVarianceAgreement(code string, label string) *VarianceAgreement {
	return &VarianceAgreement{
		Code:      code,
		Label:     label,
		Cost:      0.0,
		PromoCode: "",
		Minimum:   0.0,
		Currency:  "",
		Checksum:  "",
		Status:    VarianceAgreementStatusDraft,
	}
}

// VarianceAgreementRule is a rule a variance agreement must pass. Check returns its problems, or none.
type VarianceAgreementRule interface {
	Check(item *VarianceAgreement) []string
}

type VarianceAgreementRequiredCurrencyRule struct {
	Message string
}

var _ VarianceAgreementRule = (*VarianceAgreementRequiredCurrencyRule)(nil)

func (v *VarianceAgreementRequiredCurrencyRule) Check(item *VarianceAgreement) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceAgreementPromoCodeLengthRule struct {
	MaxLength int
}

var _ VarianceAgreementRule = (*VarianceAgreementPromoCodeLengthRule)(nil)

func (v *VarianceAgreementPromoCodeLengthRule) Check(item *VarianceAgreement) []string {
	size := len(item.PromoCode)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceAgreementCostRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceAgreementRule = (*VarianceAgreementCostRangeRule)(nil)

func (v *VarianceAgreementCostRangeRule) Check(item *VarianceAgreement) []string {
	value := item.Cost
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceAgreementRequiredCodeRule struct {
	Message string
}

var _ VarianceAgreementRule = (*VarianceAgreementRequiredCodeRule)(nil)

func (v *VarianceAgreementRequiredCodeRule) Check(item *VarianceAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceAgreementRequiredLabelRule struct {
	Message string
}

var _ VarianceAgreementRule = (*VarianceAgreementRequiredLabelRule)(nil)

func (v *VarianceAgreementRequiredLabelRule) Check(item *VarianceAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceAgreementAllowedLabelRule struct {
	Allowed []string
}

var _ VarianceAgreementRule = (*VarianceAgreementAllowedLabelRule)(nil)

func (v *VarianceAgreementAllowedLabelRule) Check(item *VarianceAgreement) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is unknown", item.Label)}
	}
	return []string{}
}

// VarianceAgreementValidator runs every rule of a variance agreement.
type VarianceAgreementValidator struct {
	Rules []VarianceAgreementRule
}

func (v *VarianceAgreementValidator) Validate(item *VarianceAgreement) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceAgreementValidator) RequireValid(item *VarianceAgreement) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceAgreementValidator) ValidateAll(items []*VarianceAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceAgreementValidator() *VarianceAgreementValidator {
	return &VarianceAgreementValidator{
		Rules: []VarianceAgreementRule{
			&VarianceAgreementRequiredCurrencyRule{Message: "variance agreement needs a value"},
			&VarianceAgreementPromoCodeLengthRule{MaxLength: 1000},
			&VarianceAgreementCostRangeRule{Min: 0.3, Max: 3062.5},
			&VarianceAgreementRequiredCodeRule{Message: "variance agreement needs this field"},
			&VarianceAgreementRequiredLabelRule{Message: "variance agreement needs an entry"},
			&VarianceAgreementAllowedLabelRule{Allowed: []string{"manual"}},
		},
	}
}

// VarianceAgreementView how screens and exports show a variance agreement.
type VarianceAgreementView struct {
	Code        string
	LabelText   string
	CostText    string
	PromoCode   string
	Minimum     string
	Currency    string
	Checksum    string
	StatusLabel string
}

func ToVarianceAgreementView(item *VarianceAgreement) *VarianceAgreementView {
	return &VarianceAgreementView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 120),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		PromoCode:   item.PromoCode,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Currency:    item.Currency,
		Checksum:    item.Checksum,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceAgreementViews(items []*VarianceAgreement) []*VarianceAgreementView {
	views := []*VarianceAgreementView{}
	for _, item := range items {
		views = append(views, ToVarianceAgreementView(item))
	}
	return views
}

func SumVarianceAgreementView(view *VarianceAgreementView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedCost + parsedMinimum, nil
}

// ProbeVarianceAgreement runs the default retry policy against a probe that succeeds late.
func ProbeVarianceAgreement() int {
	policy := retry.DefaultPolicy("variance-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func VarianceAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeVarianceAgreementCode puts a variance agreement code in its canonical VA- form.
func NormalizeVarianceAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VA-") {
		return clean
	}
	return fmt.Sprintf("VA-%v", strings.ReplaceAll(clean, " ", "-"))
}
