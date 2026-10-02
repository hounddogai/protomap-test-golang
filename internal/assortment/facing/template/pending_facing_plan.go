package template

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingFacingPlanStatus where a pending facing plan is in its life cycle.
type PendingFacingPlanStatus string

const (
	PendingFacingPlanStatusDraft     PendingFacingPlanStatus = "draft"
	PendingFacingPlanStatusPending   PendingFacingPlanStatus = "pending"
	PendingFacingPlanStatusActive    PendingFacingPlanStatus = "active"
	PendingFacingPlanStatusSuspended PendingFacingPlanStatus = "suspended"
	PendingFacingPlanStatusClosed    PendingFacingPlanStatus = "closed"
)

// PendingFacingPlan is a pending facing plan as the facing team keeps it.
type PendingFacingPlan struct {
	Code        string
	Name        string
	Description string
	Weight      float64
	Active      bool
	Amount      float64
	Capacity    int
	TaxCode     string
	Rate        float64
	FloorValue  float64
	WindowDays  int
	Status      PendingFacingPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingFacingPlan) IsTerminal() bool {
	switch p.Status {
	case PendingFacingPlanStatusClosed:
		return true
	}
	return false
}

func (p *PendingFacingPlan) CanMoveTo(next PendingFacingPlanStatus) bool {
	switch p.Status {
	case PendingFacingPlanStatusDraft:
		return next == PendingFacingPlanStatusPending
	case PendingFacingPlanStatusPending:
		switch next {
		case PendingFacingPlanStatusSuspended:
			return true
		}
		return false
	case PendingFacingPlanStatusActive:
		switch next {
		case PendingFacingPlanStatusSuspended, PendingFacingPlanStatusClosed:
			return true
		}
		return false
	case PendingFacingPlanStatusSuspended:
		switch next {
		case PendingFacingPlanStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingFacingPlan) MoveTo(next PendingFacingPlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending facing plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingFacingPlan) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PendingFacingPlan) WeightedValue() float64 {
	return math.Round((p.FloorValue-p.Amount)*100) / 100
}

func (p *PendingFacingPlan) Copy() *PendingFacingPlan {
	return &PendingFacingPlan{
		Code:        p.Code,
		Name:        p.Name,
		Description: p.Description,
		Weight:      p.Weight,
		Active:      p.Active,
		Amount:      p.Amount,
		Capacity:    p.Capacity,
		TaxCode:     p.TaxCode,
		Rate:        p.Rate,
		FloorValue:  p.FloorValue,
		WindowDays:  p.WindowDays,
		Status:      p.Status,
	}
}

func (p *PendingFacingPlan) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingFacingPlan starts a pending facing plan in status draft.
func NewPendingFacingPlan(code string, name string) *PendingFacingPlan {
	return &PendingFacingPlan{
		Code:        code,
		Name:        name,
		Description: "",
		Weight:      0.0,
		Active:      false,
		Amount:      0.0,
		Capacity:    0,
		TaxCode:     "",
		Rate:        0.0,
		FloorValue:  0.0,
		WindowDays:  0,
		Status:      PendingFacingPlanStatusDraft,
	}
}

// PendingFacingPlanRule is a rule a pending facing plan must pass. Check returns its problems, or none.
type PendingFacingPlanRule interface {
	Check(item *PendingFacingPlan) []string
}

type PendingFacingPlanDescriptionLengthRule struct {
	MaxLength int
}

var _ PendingFacingPlanRule = (*PendingFacingPlanDescriptionLengthRule)(nil)

func (p *PendingFacingPlanDescriptionLengthRule) Check(item *PendingFacingPlan) []string {
	size := len(item.Description)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingFacingPlanCodeLengthRule struct {
	MaxLength int
}

var _ PendingFacingPlanRule = (*PendingFacingPlanCodeLengthRule)(nil)

func (p *PendingFacingPlanCodeLengthRule) Check(item *PendingFacingPlan) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingFacingPlanRequiredTaxCodeRule struct {
	Message string
}

var _ PendingFacingPlanRule = (*PendingFacingPlanRequiredTaxCodeRule)(nil)

func (p *PendingFacingPlanRequiredTaxCodeRule) Check(item *PendingFacingPlan) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingFacingPlanCodePrefixRule struct {
	Prefix string
}

var _ PendingFacingPlanRule = (*PendingFacingPlanCodePrefixRule)(nil)

func (p *PendingFacingPlanCodePrefixRule) Check(item *PendingFacingPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingFacingPlanWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PendingFacingPlanRule = (*PendingFacingPlanWeightRangeRule)(nil)

func (p *PendingFacingPlanWeightRangeRule) Check(item *PendingFacingPlan) []string {
	value := item.Weight
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, p.Max))
	}
	return problems
}

// PendingFacingPlanValidator runs every rule of a pending facing plan.
type PendingFacingPlanValidator struct {
	Rules []PendingFacingPlanRule
}

func (p *PendingFacingPlanValidator) Validate(item *PendingFacingPlan) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingFacingPlanValidator) RequireValid(item *PendingFacingPlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingFacingPlanValidator) ValidateAll(items []*PendingFacingPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingFacingPlanValidator() *PendingFacingPlanValidator {
	return &PendingFacingPlanValidator{
		Rules: []PendingFacingPlanRule{
			&PendingFacingPlanDescriptionLengthRule{MaxLength: 80},
			&PendingFacingPlanCodeLengthRule{MaxLength: 3600},
			&PendingFacingPlanRequiredTaxCodeRule{Message: "pending facing plan needs a value"},
			&PendingFacingPlanCodePrefixRule{Prefix: "ACM"},
			&PendingFacingPlanWeightRangeRule{Min: 9.7, Max: 3501.3},
		},
	}
}

// PendingFacingPlanView how screens and exports show a pending facing plan.
type PendingFacingPlanView struct {
	Code            string
	Name            string
	DescriptionText string
	Weight          string
	Active          string
	Amount          string
	Capacity        string
	TaxCode         string
	RateText        string
	FloorValue      string
	WindowDays      string
	StatusLabel     string
}

func ToPendingFacingPlanView(item *PendingFacingPlan) *PendingFacingPlanView {
	return &PendingFacingPlanView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 120),
		DescriptionText: item.Description,
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Active:          fmt.Sprintf("%v", item.Active),
		Amount:          strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Capacity:        strconv.Itoa(item.Capacity),
		TaxCode:         item.TaxCode,
		RateText:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		FloorValue:      strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		WindowDays:      strconv.Itoa(item.WindowDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPendingFacingPlanViews(items []*PendingFacingPlan) []*PendingFacingPlanView {
	views := []*PendingFacingPlanView{}
	for _, item := range items {
		views = append(views, ToPendingFacingPlanView(item))
	}
	return views
}

func SumPendingFacingPlanView(view *PendingFacingPlanView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedWeight + parsedAmount + float64(parsedCapacity), nil
}

func MergePendingFacingPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPendingFacingPlan names the band a pending facing plan score falls in.
func ClassifyPendingFacingPlan(score float64) string {
	if score < 28.7 {
		return "high"
	}
	if score < 63.0 {
		return "watch"
	}
	return "medium"
}
