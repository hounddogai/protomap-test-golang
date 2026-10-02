package schedule

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentRollupStatus where a appointment rollup is in its life cycle.
type AppointmentRollupStatus string

const (
	AppointmentRollupStatusPlanned    AppointmentRollupStatus = "planned"
	AppointmentRollupStatusScheduled  AppointmentRollupStatus = "scheduled"
	AppointmentRollupStatusInProgress AppointmentRollupStatus = "in_progress"
	AppointmentRollupStatusCompleted  AppointmentRollupStatus = "completed"
	AppointmentRollupStatusCancelled  AppointmentRollupStatus = "cancelled"
)

// AppointmentRollup is one appointment rollup, with what the planners need to act on it.
type AppointmentRollup struct {
	Code            string
	Label           string
	Attempts        int
	BatchSize       int
	StoreID         string
	Visible         bool
	DurationMinutes int
	Revision        int
	SKU             string
	Status          AppointmentRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentRollup) IsTerminal() bool {
	switch a.Status {
	case AppointmentRollupStatusCancelled:
		return true
	}
	return false
}

func (a *AppointmentRollup) CanMoveTo(next AppointmentRollupStatus) bool {
	switch a.Status {
	case AppointmentRollupStatusPlanned:
		switch next {
		case AppointmentRollupStatusInProgress, AppointmentRollupStatusCancelled:
			return true
		}
		return false
	case AppointmentRollupStatusScheduled:
		return next == AppointmentRollupStatusCompleted
	case AppointmentRollupStatusInProgress:
		return next == AppointmentRollupStatusCompleted || next == AppointmentRollupStatusCancelled
	case AppointmentRollupStatusCompleted:
		return next == AppointmentRollupStatusCancelled
	}
	return false
}

func (a *AppointmentRollup) MoveTo(next AppointmentRollupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment rollup %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Revision += 1
	return nil
}

func (a *AppointmentRollup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AppointmentRollup) WeightedValue() float64 {
	return math.Round((float64(a.Revision)+float64(a.BatchSize))*100) / 100
}

func (a *AppointmentRollup) Copy() *AppointmentRollup {
	return &AppointmentRollup{
		Code:            a.Code,
		Label:           a.Label,
		Attempts:        a.Attempts,
		BatchSize:       a.BatchSize,
		StoreID:         a.StoreID,
		Visible:         a.Visible,
		DurationMinutes: a.DurationMinutes,
		Revision:        a.Revision,
		SKU:             a.SKU,
		Status:          a.Status,
	}
}

func (a *AppointmentRollup) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAppointmentRollup starts a appointment rollup in status planned.
func NewAppointmentRollup(code string, label string) *AppointmentRollup {
	return &AppointmentRollup{
		Code:            code,
		Label:           label,
		Attempts:        0,
		BatchSize:       0,
		StoreID:         "",
		Visible:         false,
		DurationMinutes: 0,
		Revision:        0,
		SKU:             "",
		Status:          AppointmentRollupStatusPlanned,
	}
}

// AppointmentRollupRule is a rule a appointment rollup must pass. Check returns its problems, or none.
type AppointmentRollupRule interface {
	Check(item *AppointmentRollup) []string
}

type AppointmentRollupCodeLengthRule struct {
	MaxLength int
}

var _ AppointmentRollupRule = (*AppointmentRollupCodeLengthRule)(nil)

func (a *AppointmentRollupCodeLengthRule) Check(item *AppointmentRollup) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentRollupCodePrefixRule struct {
	Prefix string
}

var _ AppointmentRollupRule = (*AppointmentRollupCodePrefixRule)(nil)

func (a *AppointmentRollupCodePrefixRule) Check(item *AppointmentRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AppointmentRollupRequiredLabelRule struct {
	Message string
}

var _ AppointmentRollupRule = (*AppointmentRollupRequiredLabelRule)(nil)

func (a *AppointmentRollupRequiredLabelRule) Check(item *AppointmentRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentRollupStoreIDLengthRule struct {
	MaxLength int
}

var _ AppointmentRollupRule = (*AppointmentRollupStoreIDLengthRule)(nil)

func (a *AppointmentRollupStoreIDLengthRule) Check(item *AppointmentRollup) []string {
	size := len(item.StoreID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentRollupValidator runs every rule of a appointment rollup.
type AppointmentRollupValidator struct {
	Rules []AppointmentRollupRule
}

func (a *AppointmentRollupValidator) Validate(item *AppointmentRollup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentRollupValidator) RequireValid(item *AppointmentRollup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentRollupValidator) ValidateAll(items []*AppointmentRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentRollupValidator() *AppointmentRollupValidator {
	return &AppointmentRollupValidator{
		Rules: []AppointmentRollupRule{
			&AppointmentRollupCodeLengthRule{MaxLength: 16},
			&AppointmentRollupCodePrefixRule{Prefix: "OPS"},
			&AppointmentRollupRequiredLabelRule{Message: "appointment rollup needs a value"},
			&AppointmentRollupStoreIDLengthRule{MaxLength: 80},
		},
	}
}

func AppointmentRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// AppointmentRollupBudgetFit counts how many amounts fit in a budget of 68673.0, in order.
func AppointmentRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68673.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AppointmentRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
