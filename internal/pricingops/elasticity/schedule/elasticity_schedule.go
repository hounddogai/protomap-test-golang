// Package schedule holds the elasticity schedule records of pricingops's elasticity work, and the rules,
// stores, and calculations around them.
package schedule

import (
	"fmt"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityScheduleStatus where a elasticity schedule is in its life cycle.
type ElasticityScheduleStatus string

const (
	ElasticityScheduleStatusIdle     ElasticityScheduleStatus = "idle"
	ElasticityScheduleStatusWarming  ElasticityScheduleStatus = "warming"
	ElasticityScheduleStatusReady    ElasticityScheduleStatus = "ready"
	ElasticityScheduleStatusDraining ElasticityScheduleStatus = "draining"
	ElasticityScheduleStatusStopped  ElasticityScheduleStatus = "stopped"
)

// ElasticitySchedule is a elasticity schedule. Its code is unique within a tenant.
type ElasticitySchedule struct {
	Code        string
	Name        string
	StartsAt    int
	Description string
	Channel     string
	Status      ElasticityScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticitySchedule) IsTerminal() bool {
	switch e.Status {
	case ElasticityScheduleStatusStopped:
		return true
	}
	return false
}

func (e *ElasticitySchedule) CanMoveTo(next ElasticityScheduleStatus) bool {
	switch e.Status {
	case ElasticityScheduleStatusIdle:
		return next == ElasticityScheduleStatusReady
	case ElasticityScheduleStatusWarming:
		switch next {
		case ElasticityScheduleStatusReady, ElasticityScheduleStatusStopped:
			return true
		}
		return false
	case ElasticityScheduleStatusReady:
		switch next {
		case ElasticityScheduleStatusStopped:
			return true
		}
		return false
	case ElasticityScheduleStatusDraining:
		switch next {
		case ElasticityScheduleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticitySchedule) MoveTo(next ElasticityScheduleStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity schedule %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.StartsAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticitySchedule) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Name)
}

func (e *ElasticitySchedule) MeasuredValue() float64 {
	return float64(e.StartsAt)
}

func (e *ElasticitySchedule) Copy() *ElasticitySchedule {
	return &ElasticitySchedule{
		Code:        e.Code,
		Name:        e.Name,
		StartsAt:    e.StartsAt,
		Description: e.Description,
		Channel:     e.Channel,
		Status:      e.Status,
	}
}

func (e *ElasticitySchedule) GroupKey() string {
	return text.Normalize(e.Channel)
}

// NewElasticitySchedule starts a elasticity schedule in status idle.
func NewElasticitySchedule(code string, name string) *ElasticitySchedule {
	return &ElasticitySchedule{
		Code:        code,
		Name:        name,
		StartsAt:    0,
		Description: "",
		Channel:     "",
		Status:      ElasticityScheduleStatusIdle,
	}
}

// ElasticityScheduleRule is a rule a elasticity schedule must pass. Check returns its problems, or none.
type ElasticityScheduleRule interface {
	Check(item *ElasticitySchedule) []string
}

type ElasticityScheduleRequiredNameRule struct {
	Message string
}

var _ ElasticityScheduleRule = (*ElasticityScheduleRequiredNameRule)(nil)

func (e *ElasticityScheduleRequiredNameRule) Check(item *ElasticitySchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityScheduleRequiredCodeRule struct {
	Message string
}

var _ ElasticityScheduleRule = (*ElasticityScheduleRequiredCodeRule)(nil)

func (e *ElasticityScheduleRequiredCodeRule) Check(item *ElasticitySchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityScheduleNameLengthRule struct {
	MaxLength int
}

var _ ElasticityScheduleRule = (*ElasticityScheduleNameLengthRule)(nil)

func (e *ElasticityScheduleNameLengthRule) Check(item *ElasticitySchedule) []string {
	size := len(item.Name)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityScheduleValidator runs every rule of a elasticity schedule.
type ElasticityScheduleValidator struct {
	Rules []ElasticityScheduleRule
}

func (e *ElasticityScheduleValidator) Validate(item *ElasticitySchedule) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityScheduleValidator) RequireValid(item *ElasticitySchedule) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityScheduleValidator) ValidateAll(items []*ElasticitySchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityScheduleValidator() *ElasticityScheduleValidator {
	return &ElasticityScheduleValidator{
		Rules: []ElasticityScheduleRule{
			&ElasticityScheduleRequiredNameRule{Message: "elasticity schedule needs a value"},
			&ElasticityScheduleRequiredCodeRule{Message: "elasticity schedule needs this field"},
			&ElasticityScheduleNameLengthRule{MaxLength: 120},
		},
	}
}

// ElasticityScheduleAdjuster is one step of the elasticity schedule calculation.
type ElasticityScheduleAdjuster interface {
	Describe() string
	Adjust(item *ElasticitySchedule, value float64) float64
}

type TieredElasticityScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityScheduleAdjuster = (*TieredElasticityScheduleAdjuster)(nil)

func (tesa *TieredElasticityScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tesa.Bounds))
}

func (tesa *TieredElasticityScheduleAdjuster) Adjust(item *ElasticitySchedule, value float64) float64 {
	for index := range len(tesa.Bounds) {
		if value <= tesa.Bounds[index] && index < len(tesa.Rates) {
			return value * tesa.Rates[index]
		}
	}
	return value
}

type MinimumElasticityScheduleAdjuster struct {
	Minimum float64
}

var _ ElasticityScheduleAdjuster = (*MinimumElasticityScheduleAdjuster)(nil)

func (m *MinimumElasticityScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityScheduleAdjuster) Adjust(item *ElasticitySchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapElasticityScheduleAdjuster struct {
	Cap float64
}

var _ ElasticityScheduleAdjuster = (*CapElasticityScheduleAdjuster)(nil)

func (c *CapElasticityScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityScheduleAdjuster) Adjust(item *ElasticitySchedule, value float64) float64 {
	return min(value, c.Cap)
}

// ElasticityScheduleEngine runs the elasticity schedule steps in order and keeps a trace of each.
type ElasticityScheduleEngine struct {
	Steps   []ElasticityScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityScheduleEngine) Evaluate(item *ElasticitySchedule) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityScheduleEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityScheduleEngine) EvaluateAll(items []*ElasticitySchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultElasticityScheduleEngine() *ElasticityScheduleEngine {
	return &ElasticityScheduleEngine{
		Steps: []ElasticityScheduleAdjuster{
			&TieredElasticityScheduleAdjuster{
				Bounds: []float64{247.0, 4120.0, 6180.0, 7629.0},
				Rates:  []float64{0.86, 1.04, 0.97, 0.88},
			},
			&MinimumElasticityScheduleAdjuster{Minimum: 41.3},
			&CapElasticityScheduleAdjuster{Cap: 10255.0},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 94521.3,
	}
}

func ElasticityScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ElasticityScheduleBudgetFit counts how many amounts fit in a budget of 45679.0, in order.
func ElasticityScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45679.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeElasticityScheduleCode puts a elasticity schedule code in its canonical ES- form.
func NormalizeElasticityScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ES-") {
		return clean
	}
	return fmt.Sprintf("ES-%v", strings.ReplaceAll(clean, " ", "-"))
}
