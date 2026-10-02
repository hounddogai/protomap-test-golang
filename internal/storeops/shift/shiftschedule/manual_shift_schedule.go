// Package shiftschedule holds the manual shift schedule records of storeops's shift work, and the rules,
// stores, and calculations around them.
package shiftschedule

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualShiftScheduleStatus where a manual shift schedule is in its life cycle.
type ManualShiftScheduleStatus string

const (
	ManualShiftScheduleStatusPlanned    ManualShiftScheduleStatus = "planned"
	ManualShiftScheduleStatusScheduled  ManualShiftScheduleStatus = "scheduled"
	ManualShiftScheduleStatusInProgress ManualShiftScheduleStatus = "in_progress"
	ManualShiftScheduleStatusCompleted  ManualShiftScheduleStatus = "completed"
	ManualShiftScheduleStatusCancelled  ManualShiftScheduleStatus = "cancelled"
)

// ManualShiftSchedule is a manual shift schedule as the shift team keeps it.
type ManualShiftSchedule struct {
	Code      string
	Name      string
	Approved  bool
	ExpiresAt int
	OwnerID   string
	Status    ManualShiftScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualShiftSchedule) IsTerminal() bool {
	switch m.Status {
	case ManualShiftScheduleStatusCancelled:
		return true
	}
	return false
}

func (m *ManualShiftSchedule) CanMoveTo(next ManualShiftScheduleStatus) bool {
	switch m.Status {
	case ManualShiftScheduleStatusPlanned:
		switch next {
		case ManualShiftScheduleStatusCompleted, ManualShiftScheduleStatusCancelled:
			return true
		}
		return false
	case ManualShiftScheduleStatusScheduled:
		return next == ManualShiftScheduleStatusInProgress || next == ManualShiftScheduleStatusCancelled
	case ManualShiftScheduleStatusInProgress:
		return next == ManualShiftScheduleStatusCancelled
	case ManualShiftScheduleStatusCompleted:
		return next == ManualShiftScheduleStatusCancelled
	}
	return false
}

func (m *ManualShiftSchedule) MoveTo(next ManualShiftScheduleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual shift schedule %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *ManualShiftSchedule) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Name)
}

func (m *ManualShiftSchedule) MeasuredValue() float64 {
	return float64(m.ExpiresAt)
}

func (m *ManualShiftSchedule) Copy() *ManualShiftSchedule {
	return &ManualShiftSchedule{
		Code:      m.Code,
		Name:      m.Name,
		Approved:  m.Approved,
		ExpiresAt: m.ExpiresAt,
		OwnerID:   m.OwnerID,
		Status:    m.Status,
	}
}

func (m *ManualShiftSchedule) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualShiftSchedule starts a manual shift schedule in status planned.
func NewManualShiftSchedule(code string, name string) *ManualShiftSchedule {
	return &ManualShiftSchedule{
		Code:      code,
		Name:      name,
		Approved:  false,
		ExpiresAt: 0,
		OwnerID:   "",
		Status:    ManualShiftScheduleStatusPlanned,
	}
}

// ManualShiftScheduleRule is a rule a manual shift schedule must pass. Check returns its problems, or none.
type ManualShiftScheduleRule interface {
	Check(item *ManualShiftSchedule) []string
}

type ManualShiftScheduleRequiredNameRule struct {
	Message string
}

var _ ManualShiftScheduleRule = (*ManualShiftScheduleRequiredNameRule)(nil)

func (m *ManualShiftScheduleRequiredNameRule) Check(item *ManualShiftSchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualShiftScheduleCodeLengthRule struct {
	MaxLength int
}

var _ ManualShiftScheduleRule = (*ManualShiftScheduleCodeLengthRule)(nil)

func (m *ManualShiftScheduleCodeLengthRule) Check(item *ManualShiftSchedule) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualShiftScheduleAllowedNameRule struct {
	Allowed []string
}

var _ ManualShiftScheduleRule = (*ManualShiftScheduleAllowedNameRule)(nil)

func (m *ManualShiftScheduleAllowedNameRule) Check(item *ManualShiftSchedule) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type ManualShiftScheduleCodePrefixRule struct {
	Prefix string
}

var _ ManualShiftScheduleRule = (*ManualShiftScheduleCodePrefixRule)(nil)

func (m *ManualShiftScheduleCodePrefixRule) Check(item *ManualShiftSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualShiftScheduleOwnerIDLengthRule struct {
	MaxLength int
}

var _ ManualShiftScheduleRule = (*ManualShiftScheduleOwnerIDLengthRule)(nil)

func (m *ManualShiftScheduleOwnerIDLengthRule) Check(item *ManualShiftSchedule) []string {
	size := len(item.OwnerID)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualShiftScheduleApprovedGuardRule struct {
	Limit int
}

var _ ManualShiftScheduleRule = (*ManualShiftScheduleApprovedGuardRule)(nil)

func (m *ManualShiftScheduleApprovedGuardRule) Check(item *ManualShiftSchedule) []string {
	if item.Approved && item.ExpiresAt > m.Limit {
		return []string{fmt.Sprintf("expires at %v exceeds %v while approved", item.ExpiresAt, m.Limit)}
	}
	return []string{}
}

// ManualShiftScheduleValidator runs every rule of a manual shift schedule.
type ManualShiftScheduleValidator struct {
	Rules []ManualShiftScheduleRule
}

func (m *ManualShiftScheduleValidator) Validate(item *ManualShiftSchedule) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualShiftScheduleValidator) RequireValid(item *ManualShiftSchedule) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualShiftScheduleValidator) ValidateAll(items []*ManualShiftSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualShiftScheduleValidator() *ManualShiftScheduleValidator {
	return &ManualShiftScheduleValidator{
		Rules: []ManualShiftScheduleRule{
			&ManualShiftScheduleRequiredNameRule{Message: "manual shift schedule needs this field"},
			&ManualShiftScheduleCodeLengthRule{MaxLength: 32},
			&ManualShiftScheduleAllowedNameRule{Allowed: []string{"strict"}},
			&ManualShiftScheduleCodePrefixRule{Prefix: "ACM"},
			&ManualShiftScheduleOwnerIDLengthRule{MaxLength: 86400},
			&ManualShiftScheduleApprovedGuardRule{Limit: 16},
		},
	}
}

// ProbeManualShiftSchedule runs the default retry policy against a probe that succeeds late.
func ProbeManualShiftSchedule() int {
	policy := retry.DefaultPolicy("manual-shift-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualShiftScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
