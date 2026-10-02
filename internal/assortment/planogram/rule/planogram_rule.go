// Package rule holds the planogram rule records of assortment's planogram work, and the rules, stores, and
// calculations around them.
package rule

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramRuleStatus where a planogram rule is in its life cycle.
type PlanogramRuleStatus string

const (
	PlanogramRuleStatusRequested PlanogramRuleStatus = "requested"
	PlanogramRuleStatusGranted   PlanogramRuleStatus = "granted"
	PlanogramRuleStatusRevoked   PlanogramRuleStatus = "revoked"
	PlanogramRuleStatusExpired   PlanogramRuleStatus = "expired"
)

// PlanogramRule is one planogram rule, with what the planners need to act on it.
type PlanogramRule struct {
	Code         string
	Title        string
	Notes        string
	DiscountRate float64
	Description  string
	Segment      string
	Aisle        string
	Reviewer     string
	EndsAt       int
	Source       string
	Summary      string
	Status       PlanogramRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramRule) IsTerminal() bool {
	switch p.Status {
	case PlanogramRuleStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramRule) CanMoveTo(next PlanogramRuleStatus) bool {
	switch p.Status {
	case PlanogramRuleStatusRequested:
		switch next {
		case PlanogramRuleStatusExpired:
			return true
		}
		return false
	case PlanogramRuleStatusGranted:
		return next == PlanogramRuleStatusRevoked || next == PlanogramRuleStatusExpired
	case PlanogramRuleStatusRevoked:
		return next == PlanogramRuleStatusExpired
	}
	return false
}

func (p *PlanogramRule) MoveTo(next PlanogramRuleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram rule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramRule) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PlanogramRule) AdjustedExposure() float64 {
	return math.Round((p.DiscountRate+float64(p.EndsAt))*100) / 100
}

func (p *PlanogramRule) Copy() *PlanogramRule {
	return &PlanogramRule{
		Code:         p.Code,
		Title:        p.Title,
		Notes:        p.Notes,
		DiscountRate: p.DiscountRate,
		Description:  p.Description,
		Segment:      p.Segment,
		Aisle:        p.Aisle,
		Reviewer:     p.Reviewer,
		EndsAt:       p.EndsAt,
		Source:       p.Source,
		Summary:      p.Summary,
		Status:       p.Status,
	}
}

func (p *PlanogramRule) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPlanogramRule starts a planogram rule in status requested.
func NewPlanogramRule(code string, title string) *PlanogramRule {
	return &PlanogramRule{
		Code:         code,
		Title:        title,
		Notes:        "",
		DiscountRate: 0.0,
		Description:  "",
		Segment:      "",
		Aisle:        "",
		Reviewer:     "",
		EndsAt:       0,
		Source:       "",
		Summary:      "",
		Status:       PlanogramRuleStatusRequested,
	}
}

// PlanogramRuleRule is a rule a planogram rule must pass. Check returns its problems, or none.
type PlanogramRuleRule interface {
	Check(item *PlanogramRule) []string
}

type PlanogramRuleRequiredNotesRule struct {
	Message string
}

var _ PlanogramRuleRule = (*PlanogramRuleRequiredNotesRule)(nil)

func (p *PlanogramRuleRequiredNotesRule) Check(item *PlanogramRule) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramRuleRequiredDescriptionRule struct {
	Message string
}

var _ PlanogramRuleRule = (*PlanogramRuleRequiredDescriptionRule)(nil)

func (p *PlanogramRuleRequiredDescriptionRule) Check(item *PlanogramRule) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramRuleNotesLengthRule struct {
	MaxLength int
}

var _ PlanogramRuleRule = (*PlanogramRuleNotesLengthRule)(nil)

func (p *PlanogramRuleNotesLengthRule) Check(item *PlanogramRule) []string {
	size := len(item.Notes)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PlanogramRuleValidator runs every rule of a planogram rule.
type PlanogramRuleValidator struct {
	Rules []PlanogramRuleRule
}

func (p *PlanogramRuleValidator) Validate(item *PlanogramRule) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (p *PlanogramRuleValidator) RequireValid(item *PlanogramRule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramRuleValidator) ValidateAll(items []*PlanogramRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramRuleValidator() *PlanogramRuleValidator {
	return &PlanogramRuleValidator{
		Rules: []PlanogramRuleRule{
			&PlanogramRuleRequiredNotesRule{Message: "planogram rule needs this field"},
			&PlanogramRuleRequiredDescriptionRule{Message: "planogram rule needs an entry"},
			&PlanogramRuleNotesLengthRule{MaxLength: 120},
		},
	}
}

func PlanogramRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// PlanogramRuleBudgetFit counts how many amounts fit in a budget of 61446.0, in order.
func PlanogramRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61446.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
