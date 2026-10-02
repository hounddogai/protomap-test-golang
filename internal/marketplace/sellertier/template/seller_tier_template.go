// Package template holds the seller tier template records of marketplace's seller tier work, and the rules,
// stores, and calculations around them.
package template

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierTemplateStatus where a seller tier template is in its life cycle.
type SellerTierTemplateStatus string

const (
	SellerTierTemplateStatusOpen     SellerTierTemplateStatus = "open"
	SellerTierTemplateStatusInReview SellerTierTemplateStatus = "in_review"
	SellerTierTemplateStatusResolved SellerTierTemplateStatus = "resolved"
	SellerTierTemplateStatusReopened SellerTierTemplateStatus = "reopened"
	SellerTierTemplateStatusArchived SellerTierTemplateStatus = "archived"
)

// SellerTierTemplate is the record of a seller tier template and its current status.
type SellerTierTemplate struct {
	Code         string
	Title        string
	Channel      string
	Minimum      float64
	ExpiresAt    int
	Margin       float64
	DiscountRate float64
	Brand        string
	Status       SellerTierTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierTemplate) IsTerminal() bool {
	switch s.Status {
	case SellerTierTemplateStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierTemplate) CanMoveTo(next SellerTierTemplateStatus) bool {
	switch s.Status {
	case SellerTierTemplateStatusOpen:
		switch next {
		case SellerTierTemplateStatusInReview:
			return true
		}
		return false
	case SellerTierTemplateStatusInReview:
		switch next {
		case SellerTierTemplateStatusArchived:
			return true
		}
		return false
	case SellerTierTemplateStatusResolved:
		return next == SellerTierTemplateStatusReopened || next == SellerTierTemplateStatusArchived
	case SellerTierTemplateStatusReopened:
		switch next {
		case SellerTierTemplateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierTemplate) MoveTo(next SellerTierTemplateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier template %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierTemplate) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SellerTierTemplate) WeightedVolume() float64 {
	return math.Round((s.Margin-float64(s.ExpiresAt))*100) / 100
}

func (s *SellerTierTemplate) Copy() *SellerTierTemplate {
	return &SellerTierTemplate{
		Code:         s.Code,
		Title:        s.Title,
		Channel:      s.Channel,
		Minimum:      s.Minimum,
		ExpiresAt:    s.ExpiresAt,
		Margin:       s.Margin,
		DiscountRate: s.DiscountRate,
		Brand:        s.Brand,
		Status:       s.Status,
	}
}

func (s *SellerTierTemplate) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewSellerTierTemplate starts a seller tier template in status open.
func NewSellerTierTemplate(code string, title string) *SellerTierTemplate {
	return &SellerTierTemplate{
		Code:         code,
		Title:        title,
		Channel:      "",
		Minimum:      0.0,
		ExpiresAt:    0,
		Margin:       0.0,
		DiscountRate: 0.0,
		Brand:        "",
		Status:       SellerTierTemplateStatusOpen,
	}
}

// SellerTierTemplateRule is a rule a seller tier template must pass. Check returns its problems, or none.
type SellerTierTemplateRule interface {
	Check(item *SellerTierTemplate) []string
}

type SellerTierTemplateTitleLengthRule struct {
	MaxLength int
}

var _ SellerTierTemplateRule = (*SellerTierTemplateTitleLengthRule)(nil)

func (s *SellerTierTemplateTitleLengthRule) Check(item *SellerTierTemplate) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierTemplateRequiredBrandRule struct {
	Message string
}

var _ SellerTierTemplateRule = (*SellerTierTemplateRequiredBrandRule)(nil)

func (s *SellerTierTemplateRequiredBrandRule) Check(item *SellerTierTemplate) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierTemplateRequiredCodeRule struct {
	Message string
}

var _ SellerTierTemplateRule = (*SellerTierTemplateRequiredCodeRule)(nil)

func (s *SellerTierTemplateRequiredCodeRule) Check(item *SellerTierTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierTemplateCodePrefixRule struct {
	Prefix string
}

var _ SellerTierTemplateRule = (*SellerTierTemplateCodePrefixRule)(nil)

func (s *SellerTierTemplateCodePrefixRule) Check(item *SellerTierTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SellerTierTemplateMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierTemplateRule = (*SellerTierTemplateMinimumRangeRule)(nil)

func (s *SellerTierTemplateMinimumRangeRule) Check(item *SellerTierTemplate) []string {
	value := item.Minimum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, s.Max))
	}
	return problems
}

// SellerTierTemplateValidator runs every rule of a seller tier template.
type SellerTierTemplateValidator struct {
	Rules []SellerTierTemplateRule
}

func (s *SellerTierTemplateValidator) Validate(item *SellerTierTemplate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierTemplateValidator) RequireValid(item *SellerTierTemplate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierTemplateValidator) ValidateAll(items []*SellerTierTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierTemplateValidator() *SellerTierTemplateValidator {
	return &SellerTierTemplateValidator{
		Rules: []SellerTierTemplateRule{
			&SellerTierTemplateTitleLengthRule{MaxLength: 255},
			&SellerTierTemplateRequiredBrandRule{Message: "seller tier template needs an entry"},
			&SellerTierTemplateRequiredCodeRule{Message: "seller tier template needs an entry"},
			&SellerTierTemplateCodePrefixRule{Prefix: "REF"},
			&SellerTierTemplateMinimumRangeRule{Min: 1.3, Max: 594.0},
		},
	}
}

// ProbeSellerTierTemplate runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierTemplate() int {
	policy := retry.DefaultPolicy("seller-tier-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SellerTierTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
