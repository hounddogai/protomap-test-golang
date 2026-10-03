package slot

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreWindowStatus where a ship from store window is in its life cycle.
type ShipFromStoreWindowStatus string

const (
	ShipFromStoreWindowStatusDraft     ShipFromStoreWindowStatus = "draft"
	ShipFromStoreWindowStatusPending   ShipFromStoreWindowStatus = "pending"
	ShipFromStoreWindowStatusActive    ShipFromStoreWindowStatus = "active"
	ShipFromStoreWindowStatusSuspended ShipFromStoreWindowStatus = "suspended"
	ShipFromStoreWindowStatusClosed    ShipFromStoreWindowStatus = "closed"
)

// ShipFromStoreWindow is the record of a ship from store window and its current status.
type ShipFromStoreWindow struct {
	Code         string
	Name         string
	StoreID      string
	Unit         string
	FloorValue   float64
	BasketSize   int
	ExternalRef  string
	ContactEmail string
	Status       ShipFromStoreWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreWindow) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreWindowStatusClosed:
		return true
	}
	return false
}

func (s *ShipFromStoreWindow) CanMoveTo(next ShipFromStoreWindowStatus) bool {
	switch s.Status {
	case ShipFromStoreWindowStatusDraft:
		switch next {
		case ShipFromStoreWindowStatusPending, ShipFromStoreWindowStatusClosed:
			return true
		}
		return false
	case ShipFromStoreWindowStatusPending:
		return next == ShipFromStoreWindowStatusActive || next == ShipFromStoreWindowStatusSuspended
	case ShipFromStoreWindowStatusActive:
		switch next {
		case ShipFromStoreWindowStatusClosed:
			return true
		}
		return false
	case ShipFromStoreWindowStatusSuspended:
		return next == ShipFromStoreWindowStatusClosed
	}
	return false
}

func (s *ShipFromStoreWindow) MoveTo(next ShipFromStoreWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreWindow) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ShipFromStoreWindow) ProjectedValue() float64 {
	return math.Round((s.FloorValue-float64(s.BasketSize))*100) / 100
}

func (s *ShipFromStoreWindow) Copy() *ShipFromStoreWindow {
	return &ShipFromStoreWindow{
		Code:         s.Code,
		Name:         s.Name,
		StoreID:      s.StoreID,
		Unit:         s.Unit,
		FloorValue:   s.FloorValue,
		BasketSize:   s.BasketSize,
		ExternalRef:  s.ExternalRef,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreWindow) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewShipFromStoreWindow starts a ship from store window in status draft.
func NewShipFromStoreWindow(code string, name string) *ShipFromStoreWindow {
	return &ShipFromStoreWindow{
		Code:         code,
		Name:         name,
		StoreID:      "",
		Unit:         "",
		FloorValue:   0.0,
		BasketSize:   0,
		ExternalRef:  "",
		ContactEmail: "",
		Status:       ShipFromStoreWindowStatusDraft,
	}
}

// ShipFromStoreWindowRule is a rule a ship from store window must pass. Check returns its problems, or none.
type ShipFromStoreWindowRule interface {
	Check(item *ShipFromStoreWindow) []string
}

type ShipFromStoreWindowNameLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreWindowRule = (*ShipFromStoreWindowNameLengthRule)(nil)

func (s *ShipFromStoreWindowNameLengthRule) Check(item *ShipFromStoreWindow) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreWindowRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreWindowRule = (*ShipFromStoreWindowRequiredCodeRule)(nil)

func (s *ShipFromStoreWindowRequiredCodeRule) Check(item *ShipFromStoreWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreWindowAllowedContactEmailRule struct {
	Allowed []string
}

var _ ShipFromStoreWindowRule = (*ShipFromStoreWindowAllowedContactEmailRule)(nil)

func (s *ShipFromStoreWindowAllowedContactEmailRule) Check(item *ShipFromStoreWindow) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is unknown", item.ContactEmail)}
	}
	return []string{}
}

type ShipFromStoreWindowCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreWindowRule = (*ShipFromStoreWindowCodeLengthRule)(nil)

func (s *ShipFromStoreWindowCodeLengthRule) Check(item *ShipFromStoreWindow) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreWindowFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreWindowRule = (*ShipFromStoreWindowFloorValueRangeRule)(nil)

func (s *ShipFromStoreWindowFloorValueRangeRule) Check(item *ShipFromStoreWindow) []string {
	value := item.FloorValue
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShipFromStoreWindowValidator runs every rule of a ship from store window.
type ShipFromStoreWindowValidator struct {
	Rules []ShipFromStoreWindowRule
}

func (s *ShipFromStoreWindowValidator) Validate(item *ShipFromStoreWindow) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreWindowValidator) RequireValid(item *ShipFromStoreWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreWindowValidator) ValidateAll(items []*ShipFromStoreWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreWindowValidator() *ShipFromStoreWindowValidator {
	return &ShipFromStoreWindowValidator{
		Rules: []ShipFromStoreWindowRule{
			&ShipFromStoreWindowNameLengthRule{MaxLength: 32},
			&ShipFromStoreWindowRequiredCodeRule{Message: "ship from store window needs an entry"},
			&ShipFromStoreWindowAllowedContactEmailRule{Allowed: []string{"default", "pending", "rolling"}},
			&ShipFromStoreWindowCodeLengthRule{MaxLength: 86400},
			&ShipFromStoreWindowFloorValueRangeRule{Min: 7.3, Max: 765.9},
		},
	}
}

// ShipFromStoreWindowAdjuster is one step of the ship from store window calculation.
type ShipFromStoreWindowAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStoreWindow, value float64) float64
}

type RoundingShipFromStoreWindowAdjuster struct {
	Step float64
}

var _ ShipFromStoreWindowAdjuster = (*RoundingShipFromStoreWindowAdjuster)(nil)

func (r *RoundingShipFromStoreWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreWindowAdjuster) Adjust(item *ShipFromStoreWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumShipFromStoreWindowAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreWindowAdjuster = (*MinimumShipFromStoreWindowAdjuster)(nil)

func (m *MinimumShipFromStoreWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreWindowAdjuster) Adjust(item *ShipFromStoreWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitShipFromStoreWindowAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreWindowAdjuster = (*UnitShipFromStoreWindowAdjuster)(nil)

func (u *UnitShipFromStoreWindowAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitShipFromStoreWindowAdjuster) Adjust(item *ShipFromStoreWindow, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShipFromStoreWindowEngine runs the ship from store window steps in order and keeps a trace of each.
type ShipFromStoreWindowEngine struct {
	Steps   []ShipFromStoreWindowAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreWindowEngine) Price(item *ShipFromStoreWindow) float64 {
	current := item.ProjectedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShipFromStoreWindowEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreWindowEngine) EvaluateAll(items []*ShipFromStoreWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShipFromStoreWindowEngine() *ShipFromStoreWindowEngine {
	return &ShipFromStoreWindowEngine{
		Steps: []ShipFromStoreWindowAdjuster{
			&RoundingShipFromStoreWindowAdjuster{Step: 0.1},
			&MinimumShipFromStoreWindowAdjuster{Minimum: 37.9},
			&UnitShipFromStoreWindowAdjuster{
				Factors: map[string]float64{"retail": 0.92, "north": 1.01, "central": 1.33},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 89513.3,
	}
}

func ShipFromStoreWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ShipFromStoreWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyShipFromStoreWindow names the band a ship from store window score falls in.
func ClassifyShipFromStoreWindow(score float64) string {
	if score < 29.8 {
		return "high"
	}
	if score < 31.9 {
		return "watch"
	}
	if score < 72.5 {
		return "critical"
	}
	return "elevated"
}

// ProbeShipFromStoreWindow runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreWindow() int {
	policy := retry.DefaultPolicy("ship-from-store-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
