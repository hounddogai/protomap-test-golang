package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotVarianceStatus where a pickup slot variance is in its life cycle.
type PickupSlotVarianceStatus string

const (
	PickupSlotVarianceStatusPlanned    PickupSlotVarianceStatus = "planned"
	PickupSlotVarianceStatusScheduled  PickupSlotVarianceStatus = "scheduled"
	PickupSlotVarianceStatusInProgress PickupSlotVarianceStatus = "in_progress"
	PickupSlotVarianceStatusCompleted  PickupSlotVarianceStatus = "completed"
	PickupSlotVarianceStatusCancelled  PickupSlotVarianceStatus = "cancelled"
)

// PickupSlotVariance is one pickup slot variance, with what the planners need to act on it.
type PickupSlotVariance struct {
	Code         string
	Title        string
	Country      string
	Budget       float64
	DiscountRate float64
	TaxCode      string
	Revision     int
	Brand        string
	Reviewer     string
	ExternalRef  string
	Status       PickupSlotVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotVariance) IsTerminal() bool {
	switch p.Status {
	case PickupSlotVarianceStatusCancelled:
		return true
	}
	return false
}

func (p *PickupSlotVariance) CanMoveTo(next PickupSlotVarianceStatus) bool {
	switch p.Status {
	case PickupSlotVarianceStatusPlanned:
		return next == PickupSlotVarianceStatusScheduled
	case PickupSlotVarianceStatusScheduled:
		switch next {
		case PickupSlotVarianceStatusCompleted:
			return true
		}
		return false
	case PickupSlotVarianceStatusInProgress:
		switch next {
		case PickupSlotVarianceStatusCompleted, PickupSlotVarianceStatusCancelled:
			return true
		}
		return false
	case PickupSlotVarianceStatusCompleted:
		return next == PickupSlotVarianceStatusCancelled
	}
	return false
}

func (p *PickupSlotVariance) MoveTo(next PickupSlotVarianceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot variance %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PickupSlotVariance) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PickupSlotVariance) EffectiveValue() float64 {
	return math.Round((p.Budget+float64(p.Revision))*100) / 100
}

func (p *PickupSlotVariance) Copy() *PickupSlotVariance {
	return &PickupSlotVariance{
		Code:         p.Code,
		Title:        p.Title,
		Country:      p.Country,
		Budget:       p.Budget,
		DiscountRate: p.DiscountRate,
		TaxCode:      p.TaxCode,
		Revision:     p.Revision,
		Brand:        p.Brand,
		Reviewer:     p.Reviewer,
		ExternalRef:  p.ExternalRef,
		Status:       p.Status,
	}
}

func (p *PickupSlotVariance) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPickupSlotVariance starts a pickup slot variance in status planned.
func NewPickupSlotVariance(code string, title string) *PickupSlotVariance {
	return &PickupSlotVariance{
		Code:         code,
		Title:        title,
		Country:      "",
		Budget:       0.0,
		DiscountRate: 0.0,
		TaxCode:      "",
		Revision:     0,
		Brand:        "",
		Reviewer:     "",
		ExternalRef:  "",
		Status:       PickupSlotVarianceStatusPlanned,
	}
}

// PickupSlotVarianceRule is a rule a pickup slot variance must pass. Check returns its problems, or none.
type PickupSlotVarianceRule interface {
	Check(item *PickupSlotVariance) []string
}

type PickupSlotVarianceRequiredCodeRule struct {
	Message string
}

var _ PickupSlotVarianceRule = (*PickupSlotVarianceRequiredCodeRule)(nil)

func (p *PickupSlotVarianceRequiredCodeRule) Check(item *PickupSlotVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotVarianceCountryLengthRule struct {
	MaxLength int
}

var _ PickupSlotVarianceRule = (*PickupSlotVarianceCountryLengthRule)(nil)

func (p *PickupSlotVarianceCountryLengthRule) Check(item *PickupSlotVariance) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotVarianceAllowedReviewerRule struct {
	Allowed []string
}

var _ PickupSlotVarianceRule = (*PickupSlotVarianceAllowedReviewerRule)(nil)

func (p *PickupSlotVarianceAllowedReviewerRule) Check(item *PickupSlotVariance) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is unknown", item.Reviewer)}
	}
	return []string{}
}

type PickupSlotVarianceDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotVarianceRule = (*PickupSlotVarianceDiscountRateRangeRule)(nil)

func (p *PickupSlotVarianceDiscountRateRangeRule) Check(item *PickupSlotVariance) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotVarianceTaxCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotVarianceRule = (*PickupSlotVarianceTaxCodeLengthRule)(nil)

func (p *PickupSlotVarianceTaxCodeLengthRule) Check(item *PickupSlotVariance) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotVarianceCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotVarianceRule = (*PickupSlotVarianceCodeLengthRule)(nil)

func (p *PickupSlotVarianceCodeLengthRule) Check(item *PickupSlotVariance) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotVarianceValidator runs every rule of a pickup slot variance.
type PickupSlotVarianceValidator struct {
	Rules []PickupSlotVarianceRule
}

func (p *PickupSlotVarianceValidator) Validate(item *PickupSlotVariance) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotVarianceValidator) RequireValid(item *PickupSlotVariance) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotVarianceValidator) ValidateAll(items []*PickupSlotVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotVarianceValidator() *PickupSlotVarianceValidator {
	return &PickupSlotVarianceValidator{
		Rules: []PickupSlotVarianceRule{
			&PickupSlotVarianceRequiredCodeRule{Message: "pickup slot variance needs a value"},
			&PickupSlotVarianceCountryLengthRule{MaxLength: 120},
			&PickupSlotVarianceAllowedReviewerRule{Allowed: []string{}},
			&PickupSlotVarianceDiscountRateRangeRule{Min: 1.1, Max: 121.4},
			&PickupSlotVarianceTaxCodeLengthRule{MaxLength: 3600},
			&PickupSlotVarianceCodeLengthRule{MaxLength: 64},
		},
	}
}

// PickupSlotVarianceView how screens and exports show a pickup slot variance.
type PickupSlotVarianceView struct {
	Code             string
	Title            string
	Country          string
	Budget           string
	DiscountRateText string
	TaxCode          string
	Revision         string
	Brand            string
	Reviewer         string
	ExternalRef      string
	StatusLabel      string
}

func ToPickupSlotVarianceView(item *PickupSlotVariance) *PickupSlotVarianceView {
	return &PickupSlotVarianceView{
		Code:             text.Truncate(item.Code, 64),
		Title:            text.Truncate(item.Title, 40),
		Country:          item.Country,
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		TaxCode:          item.TaxCode,
		Revision:         strconv.Itoa(item.Revision),
		Brand:            item.Brand,
		Reviewer:         item.Reviewer,
		ExternalRef:      text.Truncate(item.ExternalRef, 120),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotVarianceViews(items []*PickupSlotVariance) []*PickupSlotVarianceView {
	views := []*PickupSlotVarianceView{}
	for _, item := range items {
		views = append(views, ToPickupSlotVarianceView(item))
	}
	return views
}

func SumPickupSlotVarianceView(view *PickupSlotVarianceView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedBudget + parsedDiscountRate + float64(parsedRevision), nil
}

// ProbePickupSlotVariance runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotVariance() int {
	policy := retry.DefaultPolicy("pickup-slot-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePickupSlotVarianceCode puts a pickup slot variance code in its canonical PSV- form.
func NormalizePickupSlotVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSV-") {
		return clean
	}
	return fmt.Sprintf("PSV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePickupSlotVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
