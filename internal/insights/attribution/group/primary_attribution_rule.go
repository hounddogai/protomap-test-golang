package group

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryAttributionRuleStatus where a primary attribution rule is in its life cycle.
type PrimaryAttributionRuleStatus string

const (
	PrimaryAttributionRuleStatusRequested PrimaryAttributionRuleStatus = "requested"
	PrimaryAttributionRuleStatusGranted   PrimaryAttributionRuleStatus = "granted"
	PrimaryAttributionRuleStatusRevoked   PrimaryAttributionRuleStatus = "revoked"
	PrimaryAttributionRuleStatusExpired   PrimaryAttributionRuleStatus = "expired"
)

// PrimaryAttributionRule is one primary attribution rule, with what the planners need to act on it.
type PrimaryAttributionRule struct {
	Code            string
	Label           string
	TaxCode         string
	Aisle           string
	UnitPrice       float64
	Summary         string
	Description     string
	DurationMinutes int
	Ceiling         float64
	Approved        bool
	Status          PrimaryAttributionRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryAttributionRule) IsTerminal() bool {
	switch p.Status {
	case PrimaryAttributionRuleStatusExpired:
		return true
	}
	return false
}

func (p *PrimaryAttributionRule) CanMoveTo(next PrimaryAttributionRuleStatus) bool {
	switch p.Status {
	case PrimaryAttributionRuleStatusRequested:
		return next == PrimaryAttributionRuleStatusExpired
	case PrimaryAttributionRuleStatusGranted:
		switch next {
		case PrimaryAttributionRuleStatusRevoked, PrimaryAttributionRuleStatusExpired:
			return true
		}
		return false
	case PrimaryAttributionRuleStatusRevoked:
		switch next {
		case PrimaryAttributionRuleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryAttributionRule) MoveTo(next PrimaryAttributionRuleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary attribution rule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryAttributionRule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PrimaryAttributionRule) WeightedValue() float64 {
	return math.Round((p.UnitPrice+float64(p.DurationMinutes))*100) / 100
}

func (p *PrimaryAttributionRule) Copy() *PrimaryAttributionRule {
	return &PrimaryAttributionRule{
		Code:            p.Code,
		Label:           p.Label,
		TaxCode:         p.TaxCode,
		Aisle:           p.Aisle,
		UnitPrice:       p.UnitPrice,
		Summary:         p.Summary,
		Description:     p.Description,
		DurationMinutes: p.DurationMinutes,
		Ceiling:         p.Ceiling,
		Approved:        p.Approved,
		Status:          p.Status,
	}
}

func (p *PrimaryAttributionRule) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryAttributionRule starts a primary attribution rule in status requested.
func NewPrimaryAttributionRule(code string, label string) *PrimaryAttributionRule {
	return &PrimaryAttributionRule{
		Code:            code,
		Label:           label,
		TaxCode:         "",
		Aisle:           "",
		UnitPrice:       0.0,
		Summary:         "",
		Description:     "",
		DurationMinutes: 0,
		Ceiling:         0.0,
		Approved:        false,
		Status:          PrimaryAttributionRuleStatusRequested,
	}
}

// PrimaryAttributionRuleRule is a rule a primary attribution rule must pass. Check returns its problems, or
// none.
type PrimaryAttributionRuleRule interface {
	Check(item *PrimaryAttributionRule) []string
}

type PrimaryAttributionRuleCodePrefixRule struct {
	Prefix string
}

var _ PrimaryAttributionRuleRule = (*PrimaryAttributionRuleCodePrefixRule)(nil)

func (p *PrimaryAttributionRuleCodePrefixRule) Check(item *PrimaryAttributionRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryAttributionRuleTaxCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryAttributionRuleRule = (*PrimaryAttributionRuleTaxCodeLengthRule)(nil)

func (p *PrimaryAttributionRuleTaxCodeLengthRule) Check(item *PrimaryAttributionRule) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryAttributionRuleRequiredTaxCodeRule struct {
	Message string
}

var _ PrimaryAttributionRuleRule = (*PrimaryAttributionRuleRequiredTaxCodeRule)(nil)

func (p *PrimaryAttributionRuleRequiredTaxCodeRule) Check(item *PrimaryAttributionRule) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryAttributionRuleAisleLengthRule struct {
	MaxLength int
}

var _ PrimaryAttributionRuleRule = (*PrimaryAttributionRuleAisleLengthRule)(nil)

func (p *PrimaryAttributionRuleAisleLengthRule) Check(item *PrimaryAttributionRule) []string {
	size := len(item.Aisle)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryAttributionRuleCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryAttributionRuleRule = (*PrimaryAttributionRuleCeilingRangeRule)(nil)

func (p *PrimaryAttributionRuleCeilingRangeRule) Check(item *PrimaryAttributionRule) []string {
	value := item.Ceiling
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryAttributionRuleAllowedSummaryRule struct {
	Allowed []string
}

var _ PrimaryAttributionRuleRule = (*PrimaryAttributionRuleAllowedSummaryRule)(nil)

func (p *PrimaryAttributionRuleAllowedSummaryRule) Check(item *PrimaryAttributionRule) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is unknown", item.Summary)}
	}
	return []string{}
}

// PrimaryAttributionRuleValidator runs every rule of a primary attribution rule.
type PrimaryAttributionRuleValidator struct {
	Rules []PrimaryAttributionRuleRule
}

func (p *PrimaryAttributionRuleValidator) Validate(item *PrimaryAttributionRule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryAttributionRuleValidator) RequireValid(item *PrimaryAttributionRule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryAttributionRuleValidator) ValidateAll(items []*PrimaryAttributionRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryAttributionRuleValidator() *PrimaryAttributionRuleValidator {
	return &PrimaryAttributionRuleValidator{
		Rules: []PrimaryAttributionRuleRule{
			&PrimaryAttributionRuleCodePrefixRule{Prefix: "REF"},
			&PrimaryAttributionRuleTaxCodeLengthRule{MaxLength: 80},
			&PrimaryAttributionRuleRequiredTaxCodeRule{Message: "primary attribution rule needs an entry"},
			&PrimaryAttributionRuleAisleLengthRule{MaxLength: 1000},
			&PrimaryAttributionRuleCeilingRangeRule{Min: 0.2, Max: 931.6},
			&PrimaryAttributionRuleAllowedSummaryRule{Allowed: []string{"manual", "manual", "seasonal"}},
		},
	}
}

// PrimaryAttributionRuleView how screens and exports show a primary attribution rule.
type PrimaryAttributionRuleView struct {
	Code                string
	Label               string
	TaxCode             string
	AisleText           string
	UnitPrice           string
	Summary             string
	DescriptionText     string
	DurationMinutesText string
	Ceiling             string
	ApprovedText        string
	StatusLabel         string
}

func ToPrimaryAttributionRuleView(item *PrimaryAttributionRule) *PrimaryAttributionRuleView {
	return &PrimaryAttributionRuleView{
		Code:                item.Code,
		Label:               item.Label,
		TaxCode:             text.Truncate(item.TaxCode, 80),
		AisleText:           item.Aisle,
		UnitPrice:           strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Summary:             text.Truncate(item.Summary, 120),
		DescriptionText:     text.Truncate(item.Description, 120),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Ceiling:             strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ApprovedText:        fmt.Sprintf("%v", item.Approved),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryAttributionRuleViews(items []*PrimaryAttributionRule) []*PrimaryAttributionRuleView {
	views := []*PrimaryAttributionRuleView{}
	for _, item := range items {
		views = append(views, ToPrimaryAttributionRuleView(item))
	}
	return views
}

func SumPrimaryAttributionRuleView(view *PrimaryAttributionRuleView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedUnitPrice + float64(parsedDurationMinutes) + parsedCeiling, nil
}

func PrimaryAttributionRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func PrimaryAttributionRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func PrimaryAttributionRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizePrimaryAttributionRuleCode puts a primary attribution rule code in its canonical PAR- form.
func NormalizePrimaryAttributionRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PAR-") {
		return clean
	}
	return fmt.Sprintf("PAR-%v", strings.ReplaceAll(clean, " ", "-"))
}
