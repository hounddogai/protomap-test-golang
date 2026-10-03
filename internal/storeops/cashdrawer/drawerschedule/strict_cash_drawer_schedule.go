// Package drawerschedule holds the strict cash drawer schedule records of storeops's cash drawer work, and
// the rules, stores, and calculations around them.
package drawerschedule

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictCashDrawerScheduleStatus where a strict cash drawer schedule is in its life cycle.
type StrictCashDrawerScheduleStatus string

const (
	StrictCashDrawerScheduleStatusProposed  StrictCashDrawerScheduleStatus = "proposed"
	StrictCashDrawerScheduleStatusApproved  StrictCashDrawerScheduleStatus = "approved"
	StrictCashDrawerScheduleStatusRejected  StrictCashDrawerScheduleStatus = "rejected"
	StrictCashDrawerScheduleStatusWithdrawn StrictCashDrawerScheduleStatus = "withdrawn"
)

// StrictCashDrawerSchedule is the record of a strict cash drawer schedule and its current status.
type StrictCashDrawerSchedule struct {
	Code    string
	Label   string
	Minimum float64
	Unit    string
	Title   string
	Visible bool
	Status  StrictCashDrawerScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictCashDrawerSchedule) IsTerminal() bool {
	switch s.Status {
	case StrictCashDrawerScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (s *StrictCashDrawerSchedule) CanMoveTo(next StrictCashDrawerScheduleStatus) bool {
	switch s.Status {
	case StrictCashDrawerScheduleStatusProposed:
		return next == StrictCashDrawerScheduleStatusApproved
	case StrictCashDrawerScheduleStatusApproved:
		switch next {
		case StrictCashDrawerScheduleStatusRejected, StrictCashDrawerScheduleStatusWithdrawn:
			return true
		}
		return false
	case StrictCashDrawerScheduleStatusRejected:
		return next == StrictCashDrawerScheduleStatusWithdrawn
	}
	return false
}

func (s *StrictCashDrawerSchedule) MoveTo(next StrictCashDrawerScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict cash drawer schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictCashDrawerSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "strict cash drawer schedule", s.Code)
}

func (s *StrictCashDrawerSchedule) MeasuredValue() float64 {
	return s.Minimum
}

func (s *StrictCashDrawerSchedule) Copy() *StrictCashDrawerSchedule {
	return &StrictCashDrawerSchedule{
		Code:    s.Code,
		Label:   s.Label,
		Minimum: s.Minimum,
		Unit:    s.Unit,
		Title:   s.Title,
		Visible: s.Visible,
		Status:  s.Status,
	}
}

func (s *StrictCashDrawerSchedule) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewStrictCashDrawerSchedule starts a strict cash drawer schedule in status proposed.
func NewStrictCashDrawerSchedule(code string, label string) *StrictCashDrawerSchedule {
	return &StrictCashDrawerSchedule{
		Code:    code,
		Label:   label,
		Minimum: 0.0,
		Unit:    "",
		Title:   "",
		Visible: false,
		Status:  StrictCashDrawerScheduleStatusProposed,
	}
}

// StrictCashDrawerScheduleRule is a rule a strict cash drawer schedule must pass. Check returns its problems,
// or none.
type StrictCashDrawerScheduleRule interface {
	Check(item *StrictCashDrawerSchedule) []string
}

type StrictCashDrawerScheduleRequiredUnitRule struct {
	Message string
}

var _ StrictCashDrawerScheduleRule = (*StrictCashDrawerScheduleRequiredUnitRule)(nil)

func (s *StrictCashDrawerScheduleRequiredUnitRule) Check(item *StrictCashDrawerSchedule) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictCashDrawerScheduleTitleLengthRule struct {
	MaxLength int
}

var _ StrictCashDrawerScheduleRule = (*StrictCashDrawerScheduleTitleLengthRule)(nil)

func (s *StrictCashDrawerScheduleTitleLengthRule) Check(item *StrictCashDrawerSchedule) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictCashDrawerScheduleMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ StrictCashDrawerScheduleRule = (*StrictCashDrawerScheduleMinimumRangeRule)(nil)

func (s *StrictCashDrawerScheduleMinimumRangeRule) Check(item *StrictCashDrawerSchedule) []string {
	value := item.Minimum
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictCashDrawerScheduleLabelLengthRule struct {
	MaxLength int
}

var _ StrictCashDrawerScheduleRule = (*StrictCashDrawerScheduleLabelLengthRule)(nil)

func (s *StrictCashDrawerScheduleLabelLengthRule) Check(item *StrictCashDrawerSchedule) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictCashDrawerScheduleRequiredTitleRule struct {
	Message string
}

var _ StrictCashDrawerScheduleRule = (*StrictCashDrawerScheduleRequiredTitleRule)(nil)

func (s *StrictCashDrawerScheduleRequiredTitleRule) Check(item *StrictCashDrawerSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictCashDrawerScheduleRequiredLabelRule struct {
	Message string
}

var _ StrictCashDrawerScheduleRule = (*StrictCashDrawerScheduleRequiredLabelRule)(nil)

func (s *StrictCashDrawerScheduleRequiredLabelRule) Check(item *StrictCashDrawerSchedule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StrictCashDrawerScheduleValidator runs every rule of a strict cash drawer schedule.
type StrictCashDrawerScheduleValidator struct {
	Rules []StrictCashDrawerScheduleRule
}

func (s *StrictCashDrawerScheduleValidator) Validate(item *StrictCashDrawerSchedule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictCashDrawerScheduleValidator) RequireValid(item *StrictCashDrawerSchedule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictCashDrawerScheduleValidator) ValidateAll(items []*StrictCashDrawerSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictCashDrawerScheduleValidator() *StrictCashDrawerScheduleValidator {
	return &StrictCashDrawerScheduleValidator{
		Rules: []StrictCashDrawerScheduleRule{
			&StrictCashDrawerScheduleRequiredUnitRule{Message: "strict cash drawer schedule needs an entry"},
			&StrictCashDrawerScheduleTitleLengthRule{MaxLength: 80},
			&StrictCashDrawerScheduleMinimumRangeRule{Min: 7.8, Max: 3817.5},
			&StrictCashDrawerScheduleLabelLengthRule{MaxLength: 3600},
			&StrictCashDrawerScheduleRequiredTitleRule{Message: "strict cash drawer schedule needs a value"},
			&StrictCashDrawerScheduleRequiredLabelRule{Message: "strict cash drawer schedule needs this field"},
		},
	}
}

func StrictCashDrawerScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeStrictCashDrawerScheduleCode puts a strict cash drawer schedule code in its canonical SCDS- form.
func NormalizeStrictCashDrawerScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCDS-") {
		return clean
	}
	return fmt.Sprintf("SCDS-%v", strings.ReplaceAll(clean, " ", "-"))
}
