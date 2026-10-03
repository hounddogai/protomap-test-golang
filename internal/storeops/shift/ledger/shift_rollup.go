package ledger

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftRollupStatus where a shift rollup is in its life cycle.
type ShiftRollupStatus string

const (
	ShiftRollupStatusProposed  ShiftRollupStatus = "proposed"
	ShiftRollupStatusApproved  ShiftRollupStatus = "approved"
	ShiftRollupStatusRejected  ShiftRollupStatus = "rejected"
	ShiftRollupStatusWithdrawn ShiftRollupStatus = "withdrawn"
)

// ShiftRollup is a shift rollup. Its code is unique within a tenant.
type ShiftRollup struct {
	Code      string
	Title     string
	Weight    float64
	CreatedAt int
	Retries   int
	PackSize  int
	Country   string
	Name      string
	Summary   string
	Tags      []string
	Status    ShiftRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftRollup) IsTerminal() bool {
	switch s.Status {
	case ShiftRollupStatusWithdrawn:
		return true
	}
	return false
}

func (s *ShiftRollup) CanMoveTo(next ShiftRollupStatus) bool {
	switch s.Status {
	case ShiftRollupStatusProposed:
		switch next {
		case ShiftRollupStatusApproved:
			return true
		}
		return false
	case ShiftRollupStatusApproved:
		switch next {
		case ShiftRollupStatusRejected, ShiftRollupStatusWithdrawn:
			return true
		}
		return false
	case ShiftRollupStatusRejected:
		return next == ShiftRollupStatusWithdrawn
	}
	return false
}

func (s *ShiftRollup) MoveTo(next ShiftRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftRollup) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ShiftRollup) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShiftRollup) NetTotal() float64 {
	return math.Round(float64(s.Retries)*float64(s.PackSize)*100) / 100
}

func (s *ShiftRollup) Copy() *ShiftRollup {
	return &ShiftRollup{
		Code:      s.Code,
		Title:     s.Title,
		Weight:    s.Weight,
		CreatedAt: s.CreatedAt,
		Retries:   s.Retries,
		PackSize:  s.PackSize,
		Country:   s.Country,
		Name:      s.Name,
		Summary:   s.Summary,
		Tags:      s.Tags,
		Status:    s.Status,
	}
}

func (s *ShiftRollup) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewShiftRollup starts a shift rollup in status proposed.
func NewShiftRollup(code string, title string) *ShiftRollup {
	return &ShiftRollup{
		Code:      code,
		Title:     title,
		Weight:    0.0,
		CreatedAt: 0,
		Retries:   0,
		PackSize:  0,
		Country:   "",
		Name:      "",
		Summary:   "",
		Tags:      []string{},
		Status:    ShiftRollupStatusProposed,
	}
}

// ShiftRollupRule is a rule a shift rollup must pass. Check returns its problems, or none.
type ShiftRollupRule interface {
	Check(item *ShiftRollup) []string
}

type ShiftRollupTitleLengthRule struct {
	MaxLength int
}

var _ ShiftRollupRule = (*ShiftRollupTitleLengthRule)(nil)

func (s *ShiftRollupTitleLengthRule) Check(item *ShiftRollup) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftRollupRequiredCodeRule struct {
	Message string
}

var _ ShiftRollupRule = (*ShiftRollupRequiredCodeRule)(nil)

func (s *ShiftRollupRequiredCodeRule) Check(item *ShiftRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftRollupNameLengthRule struct {
	MaxLength int
}

var _ ShiftRollupRule = (*ShiftRollupNameLengthRule)(nil)

func (s *ShiftRollupNameLengthRule) Check(item *ShiftRollup) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftRollupValidator runs every rule of a shift rollup.
type ShiftRollupValidator struct {
	Rules []ShiftRollupRule
}

func (s *ShiftRollupValidator) Validate(item *ShiftRollup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftRollupValidator) RequireValid(item *ShiftRollup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftRollupValidator) ValidateAll(items []*ShiftRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftRollupValidator() *ShiftRollupValidator {
	return &ShiftRollupValidator{
		Rules: []ShiftRollupRule{
			&ShiftRollupTitleLengthRule{MaxLength: 1000},
			&ShiftRollupRequiredCodeRule{Message: "shift rollup needs this field"},
			&ShiftRollupNameLengthRule{MaxLength: 32},
		},
	}
}

// ShiftRollupStep is one step of the shift rollup calculation.
type ShiftRollupStep interface {
	Describe() string
	Adjust(item *ShiftRollup, value float64) float64
}

type CapShiftRollupAdjuster struct {
	Cap float64
}

var _ ShiftRollupStep = (*CapShiftRollupAdjuster)(nil)

func (c *CapShiftRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftRollupAdjuster) Adjust(item *ShiftRollup, value float64) float64 {
	return min(value, c.Cap)
}

type ShiftRollupRetriesOffsetAdjuster struct {
	Weight float64
}

var _ ShiftRollupStep = (*ShiftRollupRetriesOffsetAdjuster)(nil)

func (s *ShiftRollupRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", s.Weight)
}

func (s *ShiftRollupRetriesOffsetAdjuster) Adjust(item *ShiftRollup, value float64) float64 {
	return value + float64(item.Retries)*s.Weight
}

type PercentShiftRollupAdjuster struct {
	Percent float64
}

var _ ShiftRollupStep = (*PercentShiftRollupAdjuster)(nil)

func (p *PercentShiftRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftRollupAdjuster) Adjust(item *ShiftRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedShiftRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftRollupStep = (*FlaggedShiftRollupAdjuster)(nil)

func (f *FlaggedShiftRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftRollupAdjuster) Adjust(item *ShiftRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountryShiftRollupAdjuster struct {
	Factors map[string]float64
}

var _ ShiftRollupStep = (*CountryShiftRollupAdjuster)(nil)

func (c *CountryShiftRollupAdjuster) Describe() string {
	return "by country"
}

func (c *CountryShiftRollupAdjuster) Adjust(item *ShiftRollup, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumShiftRollupAdjuster struct {
	Minimum float64
}

var _ ShiftRollupStep = (*MinimumShiftRollupAdjuster)(nil)

func (m *MinimumShiftRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftRollupAdjuster) Adjust(item *ShiftRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShiftRollupEngine runs the shift rollup steps in order and keeps a trace of each.
type ShiftRollupEngine struct {
	Steps   []ShiftRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftRollupEngine) Run(item *ShiftRollup) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftRollupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftRollupEngine) EvaluateAll(items []*ShiftRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShiftRollupEngine(flagsValue *flags.Registry) *ShiftRollupEngine {
	return &ShiftRollupEngine{
		Steps: []ShiftRollupStep{
			&CapShiftRollupAdjuster{Cap: 9390.0},
			&ShiftRollupRetriesOffsetAdjuster{Weight: 0.53},
			&PercentShiftRollupAdjuster{Percent: 1.2},
			&FlaggedShiftRollupAdjuster{Flags: flagsValue, Flag: "shift-rollup-default", Percent: -5.4},
			&CountryShiftRollupAdjuster{Factors: map[string]float64{"central": 1.32}},
			&MinimumShiftRollupAdjuster{Minimum: 6.3},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 11904.9,
	}
}

// ShiftRollupBudgetFit counts how many amounts fit in a budget of 77314.0, in order.
func ShiftRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77314.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ShiftRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
