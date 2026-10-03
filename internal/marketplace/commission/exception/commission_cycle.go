package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionCycleStatus where a commission cycle is in its life cycle.
type CommissionCycleStatus string

const (
	CommissionCycleStatusRequested CommissionCycleStatus = "requested"
	CommissionCycleStatusGranted   CommissionCycleStatus = "granted"
	CommissionCycleStatusRevoked   CommissionCycleStatus = "revoked"
	CommissionCycleStatusExpired   CommissionCycleStatus = "expired"
)

// CommissionCycle is a commission cycle. Its code is unique within a tenant.
type CommissionCycle struct {
	Code       string
	Title      string
	Sequence   int
	Region     string
	Version    int
	FloorValue float64
	ShelfCode  string
	Locale     string
	Tags       []string
	Capacity   int
	Threshold  float64
	Status     CommissionCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionCycle) IsTerminal() bool {
	switch c.Status {
	case CommissionCycleStatusExpired:
		return true
	}
	return false
}

func (c *CommissionCycle) CanMoveTo(next CommissionCycleStatus) bool {
	switch c.Status {
	case CommissionCycleStatusRequested:
		return next == CommissionCycleStatusGranted
	case CommissionCycleStatusGranted:
		return next == CommissionCycleStatusRevoked
	case CommissionCycleStatusRevoked:
		switch next {
		case CommissionCycleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionCycle) MoveTo(next CommissionCycleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission cycle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CommissionCycle) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CommissionCycle) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CommissionCycle) ProjectedExposure() float64 {
	return math.Round((c.Threshold+float64(c.Sequence))*100) / 100
}

func (c *CommissionCycle) Copy() *CommissionCycle {
	return &CommissionCycle{
		Code:       c.Code,
		Title:      c.Title,
		Sequence:   c.Sequence,
		Region:     c.Region,
		Version:    c.Version,
		FloorValue: c.FloorValue,
		ShelfCode:  c.ShelfCode,
		Locale:     c.Locale,
		Tags:       c.Tags,
		Capacity:   c.Capacity,
		Threshold:  c.Threshold,
		Status:     c.Status,
	}
}

func (c *CommissionCycle) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCommissionCycle starts a commission cycle in status requested.
func NewCommissionCycle(code string, title string) *CommissionCycle {
	return &CommissionCycle{
		Code:       code,
		Title:      title,
		Sequence:   0,
		Region:     "",
		Version:    0,
		FloorValue: 0.0,
		ShelfCode:  "",
		Locale:     "",
		Tags:       []string{},
		Capacity:   0,
		Threshold:  0.0,
		Status:     CommissionCycleStatusRequested,
	}
}

// CommissionCycleRule is a rule a commission cycle must pass. Check returns its problems, or none.
type CommissionCycleRule interface {
	Check(item *CommissionCycle) []string
}

type CommissionCycleAllowedCodeRule struct {
	Allowed []string
}

var _ CommissionCycleRule = (*CommissionCycleAllowedCodeRule)(nil)

func (c *CommissionCycleAllowedCodeRule) Check(item *CommissionCycle) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type CommissionCycleCapacityRangeRule struct {
	Min int
	Max int
}

var _ CommissionCycleRule = (*CommissionCycleCapacityRangeRule)(nil)

func (c *CommissionCycleCapacityRangeRule) Check(item *CommissionCycle) []string {
	value := item.Capacity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionCycleRequiredShelfCodeRule struct {
	Message string
}

var _ CommissionCycleRule = (*CommissionCycleRequiredShelfCodeRule)(nil)

func (c *CommissionCycleRequiredShelfCodeRule) Check(item *CommissionCycle) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionCycleRequiredCodeRule struct {
	Message string
}

var _ CommissionCycleRule = (*CommissionCycleRequiredCodeRule)(nil)

func (c *CommissionCycleRequiredCodeRule) Check(item *CommissionCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionCycleTitleLengthRule struct {
	MaxLength int
}

var _ CommissionCycleRule = (*CommissionCycleTitleLengthRule)(nil)

func (c *CommissionCycleTitleLengthRule) Check(item *CommissionCycle) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionCycleValidator runs every rule of a commission cycle.
type CommissionCycleValidator struct {
	Rules []CommissionCycleRule
}

func (c *CommissionCycleValidator) Validate(item *CommissionCycle) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionCycleValidator) RequireValid(item *CommissionCycle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionCycleValidator) ValidateAll(items []*CommissionCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionCycleValidator() *CommissionCycleValidator {
	return &CommissionCycleValidator{
		Rules: []CommissionCycleRule{
			&CommissionCycleAllowedCodeRule{Allowed: []string{"lenient", "pending"}},
			&CommissionCycleCapacityRangeRule{Min: 16, Max: 86400},
			&CommissionCycleRequiredShelfCodeRule{Message: "commission cycle needs a value"},
			&CommissionCycleRequiredCodeRule{Message: "commission cycle needs an entry"},
			&CommissionCycleTitleLengthRule{MaxLength: 86400},
		},
	}
}

// CommissionCycleFactor is one step of the commission cycle calculation.
type CommissionCycleFactor interface {
	Describe() string
	Adjust(item *CommissionCycle, value float64) float64
}

type CommissionCycleSequenceOffsetAdjuster struct {
	Weight float64
}

var _ CommissionCycleFactor = (*CommissionCycleSequenceOffsetAdjuster)(nil)

func (c *CommissionCycleSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", c.Weight)
}

func (c *CommissionCycleSequenceOffsetAdjuster) Adjust(item *CommissionCycle, value float64) float64 {
	return value + float64(item.Sequence)*c.Weight
}

type PercentCommissionCycleAdjuster struct {
	Percent float64
}

var _ CommissionCycleFactor = (*PercentCommissionCycleAdjuster)(nil)

func (p *PercentCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionCycleAdjuster) Adjust(item *CommissionCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapCommissionCycleAdjuster struct {
	Cap float64
}

var _ CommissionCycleFactor = (*CapCommissionCycleAdjuster)(nil)

func (c *CapCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionCycleAdjuster) Adjust(item *CommissionCycle, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCommissionCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionCycleFactor = (*FlaggedCommissionCycleAdjuster)(nil)

func (f *FlaggedCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionCycleAdjuster) Adjust(item *CommissionCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCommissionCycleAdjuster struct {
	Minimum float64
}

var _ CommissionCycleFactor = (*MinimumCommissionCycleAdjuster)(nil)

func (m *MinimumCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionCycleAdjuster) Adjust(item *CommissionCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionCommissionCycleAdjuster struct {
	Factors map[string]float64
}

var _ CommissionCycleFactor = (*RegionCommissionCycleAdjuster)(nil)

func (r *RegionCommissionCycleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionCommissionCycleAdjuster) Adjust(item *CommissionCycle, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CommissionCycleEngine runs the commission cycle steps in order and keeps a trace of each.
type CommissionCycleEngine struct {
	Steps   []CommissionCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionCycleEngine) Run(item *CommissionCycle) float64 {
	current := item.ProjectedExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CommissionCycleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionCycleEngine) EvaluateAll(items []*CommissionCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCommissionCycleEngine(flagsValue *flags.Registry) *CommissionCycleEngine {
	return &CommissionCycleEngine{
		Steps: []CommissionCycleFactor{
			&CommissionCycleSequenceOffsetAdjuster{Weight: 0.99},
			&PercentCommissionCycleAdjuster{Percent: -19.7},
			&CapCommissionCycleAdjuster{Cap: 25082.0},
			&FlaggedCommissionCycleAdjuster{Flags: flagsValue, Flag: "commission-cycle-adaptive", Percent: 1.1},
			&MinimumCommissionCycleAdjuster{Minimum: 5.8},
			&RegionCommissionCycleAdjuster{Factors: map[string]float64{"north": 1.34, "south": 1.37}},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 26453.6,
	}
}

func CommissionCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// CommissionCycleBudgetFit counts how many amounts fit in a budget of 96735.0, in order.
func CommissionCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 96735.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCommissionCycle names the band a commission cycle score falls in.
func ClassifyCommissionCycle(score float64) string {
	if score < 1.9 {
		return "watch"
	}
	if score < 24.9 {
		return "elevated"
	}
	if score < 90.7 {
		return "high"
	}
	if score < 95.6 {
		return "medium"
	}
	return "minimal"
}
