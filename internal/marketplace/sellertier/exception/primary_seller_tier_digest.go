package exception

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimarySellerTierDigestStatus where a primary seller tier digest is in its life cycle.
type PrimarySellerTierDigestStatus string

const (
	PrimarySellerTierDigestStatusOpen     PrimarySellerTierDigestStatus = "open"
	PrimarySellerTierDigestStatusInReview PrimarySellerTierDigestStatus = "in_review"
	PrimarySellerTierDigestStatusResolved PrimarySellerTierDigestStatus = "resolved"
	PrimarySellerTierDigestStatusReopened PrimarySellerTierDigestStatus = "reopened"
	PrimarySellerTierDigestStatusArchived PrimarySellerTierDigestStatus = "archived"
)

// PrimarySellerTierDigest is a primary seller tier digest as the seller tier team keeps it.
type PrimarySellerTierDigest struct {
	Code       string
	Label      string
	Region     string
	Attributes map[string]string
	FloorValue float64
	Active     bool
	Status     PrimarySellerTierDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimarySellerTierDigest) IsTerminal() bool {
	switch p.Status {
	case PrimarySellerTierDigestStatusArchived:
		return true
	}
	return false
}

func (p *PrimarySellerTierDigest) CanMoveTo(next PrimarySellerTierDigestStatus) bool {
	switch p.Status {
	case PrimarySellerTierDigestStatusOpen:
		return next == PrimarySellerTierDigestStatusReopened
	case PrimarySellerTierDigestStatusInReview:
		switch next {
		case PrimarySellerTierDigestStatusResolved, PrimarySellerTierDigestStatusArchived:
			return true
		}
		return false
	case PrimarySellerTierDigestStatusResolved:
		return next == PrimarySellerTierDigestStatusReopened || next == PrimarySellerTierDigestStatusArchived
	case PrimarySellerTierDigestStatusReopened:
		switch next {
		case PrimarySellerTierDigestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PrimarySellerTierDigest) MoveTo(next PrimarySellerTierDigestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary seller tier digest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimarySellerTierDigest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary seller tier digest", p.Code)
}

func (p *PrimarySellerTierDigest) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PrimarySellerTierDigest) MeasuredValue() float64 {
	return p.FloorValue
}

func (p *PrimarySellerTierDigest) Copy() *PrimarySellerTierDigest {
	return &PrimarySellerTierDigest{
		Code:       p.Code,
		Label:      p.Label,
		Region:     p.Region,
		Attributes: p.Attributes,
		FloorValue: p.FloorValue,
		Active:     p.Active,
		Status:     p.Status,
	}
}

func (p *PrimarySellerTierDigest) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPrimarySellerTierDigest starts a primary seller tier digest in status open.
func NewPrimarySellerTierDigest(code string, label string) *PrimarySellerTierDigest {
	return &PrimarySellerTierDigest{
		Code:       code,
		Label:      label,
		Region:     "",
		Attributes: map[string]string{},
		FloorValue: 0.0,
		Active:     false,
		Status:     PrimarySellerTierDigestStatusOpen,
	}
}

// PrimarySellerTierDigestRule is a rule a primary seller tier digest must pass. Check returns its problems,
// or none.
type PrimarySellerTierDigestRule interface {
	Check(item *PrimarySellerTierDigest) []string
}

type PrimarySellerTierDigestActiveGuardRule struct {
	Limit float64
}

var _ PrimarySellerTierDigestRule = (*PrimarySellerTierDigestActiveGuardRule)(nil)

func (p *PrimarySellerTierDigestActiveGuardRule) Check(item *PrimarySellerTierDigest) []string {
	if item.Active && item.FloorValue > p.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while active", item.FloorValue, p.Limit)}
	}
	return []string{}
}

type PrimarySellerTierDigestLabelLengthRule struct {
	MaxLength int
}

var _ PrimarySellerTierDigestRule = (*PrimarySellerTierDigestLabelLengthRule)(nil)

func (p *PrimarySellerTierDigestLabelLengthRule) Check(item *PrimarySellerTierDigest) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimarySellerTierDigestRequiredCodeRule struct {
	Message string
}

var _ PrimarySellerTierDigestRule = (*PrimarySellerTierDigestRequiredCodeRule)(nil)

func (p *PrimarySellerTierDigestRequiredCodeRule) Check(item *PrimarySellerTierDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimarySellerTierDigestRequiredRegionRule struct {
	Message string
}

var _ PrimarySellerTierDigestRule = (*PrimarySellerTierDigestRequiredRegionRule)(nil)

func (p *PrimarySellerTierDigestRequiredRegionRule) Check(item *PrimarySellerTierDigest) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimarySellerTierDigestValidator runs every rule of a primary seller tier digest.
type PrimarySellerTierDigestValidator struct {
	Rules []PrimarySellerTierDigestRule
}

func (p *PrimarySellerTierDigestValidator) Validate(item *PrimarySellerTierDigest) []string {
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

func (p *PrimarySellerTierDigestValidator) RequireValid(item *PrimarySellerTierDigest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimarySellerTierDigestValidator) ValidateAll(items []*PrimarySellerTierDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimarySellerTierDigestValidator() *PrimarySellerTierDigestValidator {
	return &PrimarySellerTierDigestValidator{
		Rules: []PrimarySellerTierDigestRule{
			&PrimarySellerTierDigestActiveGuardRule{Limit: 8.4},
			&PrimarySellerTierDigestLabelLengthRule{MaxLength: 1000},
			&PrimarySellerTierDigestRequiredCodeRule{Message: "primary seller tier digest needs a value"},
			&PrimarySellerTierDigestRequiredRegionRule{Message: "primary seller tier digest needs a value"},
		},
	}
}

// NormalizePrimarySellerTierDigestCode puts a primary seller tier digest code in its canonical PSTD- form.
func NormalizePrimarySellerTierDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSTD-") {
		return clean
	}
	return fmt.Sprintf("PSTD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPrimarySellerTierDigest names the band a primary seller tier digest score falls in.
func ClassifyPrimarySellerTierDigest(score float64) string {
	if score < 20.7 {
		return "low"
	}
	if score < 21.5 {
		return "ok"
	}
	if score < 62.6 {
		return "high"
	}
	return "critical"
}

func PrimarySellerTierDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// PrimarySellerTierDigestBudgetFit counts how many amounts fit in a budget of 84466.0, in order.
func PrimarySellerTierDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84466.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
