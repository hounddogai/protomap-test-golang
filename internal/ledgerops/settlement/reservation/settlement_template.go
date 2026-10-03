package reservation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementTemplateStatus where a settlement template is in its life cycle.
type SettlementTemplateStatus string

const (
	SettlementTemplateStatusProposed  SettlementTemplateStatus = "proposed"
	SettlementTemplateStatusApproved  SettlementTemplateStatus = "approved"
	SettlementTemplateStatusRejected  SettlementTemplateStatus = "rejected"
	SettlementTemplateStatusWithdrawn SettlementTemplateStatus = "withdrawn"
)

// SettlementTemplate is the record of a settlement template and its current status.
type SettlementTemplate struct {
	Code         string
	Label        string
	Rate         float64
	Notes        string
	MarginRate   float64
	DiscountRate float64
	Status       SettlementTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementTemplate) IsTerminal() bool {
	switch s.Status {
	case SettlementTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (s *SettlementTemplate) CanMoveTo(next SettlementTemplateStatus) bool {
	switch s.Status {
	case SettlementTemplateStatusProposed:
		return next == SettlementTemplateStatusApproved || next == SettlementTemplateStatusWithdrawn
	case SettlementTemplateStatusApproved:
		return next == SettlementTemplateStatusRejected || next == SettlementTemplateStatusWithdrawn
	case SettlementTemplateStatusRejected:
		switch next {
		case SettlementTemplateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementTemplate) MoveTo(next SettlementTemplateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement template %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SettlementTemplate) NetVolume() float64 {
	return math.Round((s.DiscountRate-s.MarginRate)*100) / 100
}

func (s *SettlementTemplate) Copy() *SettlementTemplate {
	return &SettlementTemplate{
		Code:         s.Code,
		Label:        s.Label,
		Rate:         s.Rate,
		Notes:        s.Notes,
		MarginRate:   s.MarginRate,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *SettlementTemplate) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementTemplate starts a settlement template in status proposed.
func NewSettlementTemplate(code string, label string) *SettlementTemplate {
	return &SettlementTemplate{
		Code:         code,
		Label:        label,
		Rate:         0.0,
		Notes:        "",
		MarginRate:   0.0,
		DiscountRate: 0.0,
		Status:       SettlementTemplateStatusProposed,
	}
}

// SettlementTemplateRule is a rule a settlement template must pass. Check returns its problems, or none.
type SettlementTemplateRule interface {
	Check(item *SettlementTemplate) []string
}

type SettlementTemplateCodeLengthRule struct {
	MaxLength int
}

var _ SettlementTemplateRule = (*SettlementTemplateCodeLengthRule)(nil)

func (s *SettlementTemplateCodeLengthRule) Check(item *SettlementTemplate) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementTemplateNotesLengthRule struct {
	MaxLength int
}

var _ SettlementTemplateRule = (*SettlementTemplateNotesLengthRule)(nil)

func (s *SettlementTemplateNotesLengthRule) Check(item *SettlementTemplate) []string {
	size := len(item.Notes)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementTemplateAllowedNotesRule struct {
	Allowed []string
}

var _ SettlementTemplateRule = (*SettlementTemplateAllowedNotesRule)(nil)

func (s *SettlementTemplateAllowedNotesRule) Check(item *SettlementTemplate) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is expired", item.Notes)}
	}
	return []string{}
}

type SettlementTemplateMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementTemplateRule = (*SettlementTemplateMarginRateRangeRule)(nil)

func (s *SettlementTemplateMarginRateRangeRule) Check(item *SettlementTemplate) []string {
	value := item.MarginRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementTemplateRequiredCodeRule struct {
	Message string
}

var _ SettlementTemplateRule = (*SettlementTemplateRequiredCodeRule)(nil)

func (s *SettlementTemplateRequiredCodeRule) Check(item *SettlementTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementTemplateValidator runs every rule of a settlement template.
type SettlementTemplateValidator struct {
	Rules []SettlementTemplateRule
}

func (s *SettlementTemplateValidator) Validate(item *SettlementTemplate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SettlementTemplateValidator) RequireValid(item *SettlementTemplate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementTemplateValidator) ValidateAll(items []*SettlementTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementTemplateValidator() *SettlementTemplateValidator {
	return &SettlementTemplateValidator{
		Rules: []SettlementTemplateRule{
			&SettlementTemplateCodeLengthRule{MaxLength: 255},
			&SettlementTemplateNotesLengthRule{MaxLength: 1000},
			&SettlementTemplateAllowedNotesRule{Allowed: []string{"rolling", "rolling"}},
			&SettlementTemplateMarginRateRangeRule{Min: 9.5, Max: 4907.4},
			&SettlementTemplateRequiredCodeRule{Message: "settlement template needs an entry"},
		},
	}
}

// NormalizeSettlementTemplateCode puts a settlement template code in its canonical ST- form.
func NormalizeSettlementTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ST-") {
		return clean
	}
	return fmt.Sprintf("ST-%v", strings.ReplaceAll(clean, " ", "-"))
}

// SettlementTemplateBudgetFit counts how many amounts fit in a budget of 81422.0, in order.
func SettlementTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81422.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SettlementTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
