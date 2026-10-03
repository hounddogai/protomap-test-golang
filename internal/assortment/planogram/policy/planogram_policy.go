package policy

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramPolicyRule is a rule a planogram policy must pass. Check returns its problems, or none.
type PlanogramPolicyRule interface {
	Check(item *PlanogramPolicy) []string
}

type PlanogramPolicyArchivedGuardRule struct {
	Limit float64
}

var _ PlanogramPolicyRule = (*PlanogramPolicyArchivedGuardRule)(nil)

func (p *PlanogramPolicyArchivedGuardRule) Check(item *PlanogramPolicy) []string {
	if item.Archived && item.UnitPrice > p.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while archived", item.UnitPrice, p.Limit)}
	}
	return []string{}
}

type PlanogramPolicyCodePrefixRule struct {
	Prefix string
}

var _ PlanogramPolicyRule = (*PlanogramPolicyCodePrefixRule)(nil)

func (p *PlanogramPolicyCodePrefixRule) Check(item *PlanogramPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramPolicyRequiredChecksumRule struct {
	Message string
}

var _ PlanogramPolicyRule = (*PlanogramPolicyRequiredChecksumRule)(nil)

func (p *PlanogramPolicyRequiredChecksumRule) Check(item *PlanogramPolicy) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramPolicyPackSizeRangeRule struct {
	Min int
	Max int
}

var _ PlanogramPolicyRule = (*PlanogramPolicyPackSizeRangeRule)(nil)

func (p *PlanogramPolicyPackSizeRangeRule) Check(item *PlanogramPolicy) []string {
	value := item.PackSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramPolicyAllowedTitleRule struct {
	Allowed []string
}

var _ PlanogramPolicyRule = (*PlanogramPolicyAllowedTitleRule)(nil)

func (p *PlanogramPolicyAllowedTitleRule) Check(item *PlanogramPolicy) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is stale", item.Title)}
	}
	return []string{}
}

type PlanogramPolicyRequiredTitleRule struct {
	Message string
}

var _ PlanogramPolicyRule = (*PlanogramPolicyRequiredTitleRule)(nil)

func (p *PlanogramPolicyRequiredTitleRule) Check(item *PlanogramPolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramPolicyValidator runs every rule of a planogram policy.
type PlanogramPolicyValidator struct {
	Rules []PlanogramPolicyRule
}

func (p *PlanogramPolicyValidator) Validate(item *PlanogramPolicy) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PlanogramPolicyValidator) RequireValid(item *PlanogramPolicy) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramPolicyValidator) ValidateAll(items []*PlanogramPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramPolicyValidator() *PlanogramPolicyValidator {
	return &PlanogramPolicyValidator{
		Rules: []PlanogramPolicyRule{
			&PlanogramPolicyArchivedGuardRule{Limit: 1.4},
			&PlanogramPolicyCodePrefixRule{Prefix: "Q"},
			&PlanogramPolicyRequiredChecksumRule{Message: "planogram policy needs an entry"},
			&PlanogramPolicyPackSizeRangeRule{Min: 80, Max: 86400},
			&PlanogramPolicyAllowedTitleRule{Allowed: []string{"pending", "primary"}},
			&PlanogramPolicyRequiredTitleRule{Message: "planogram policy needs an entry"},
		},
	}
}

func PlanogramPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func PlanogramPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyPlanogramPolicy names the band a planogram policy score falls in.
func ClassifyPlanogramPolicy(score float64) string {
	if score < 55.4 {
		return "elevated"
	}
	if score < 77.7 {
		return "critical"
	}
	return "minimal"
}
