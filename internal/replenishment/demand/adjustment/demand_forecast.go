package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandForecastStatus where a demand forecast is in its life cycle.
type DemandForecastStatus string

const (
	DemandForecastStatusOpen     DemandForecastStatus = "open"
	DemandForecastStatusInReview DemandForecastStatus = "in_review"
	DemandForecastStatusResolved DemandForecastStatus = "resolved"
	DemandForecastStatusReopened DemandForecastStatus = "reopened"
	DemandForecastStatusArchived DemandForecastStatus = "archived"
)

// DemandForecast is a demand forecast. Its code is unique within a tenant.
type DemandForecast struct {
	Code       string
	Name       string
	Attributes map[string]string
	Pinned     bool
	Score      float64
	Segment    string
	Summary    string
	CreatedAt  int
	ListPrice  float64
	EndsAt     int
	Active     bool
	Status     DemandForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandForecast) IsTerminal() bool {
	switch d.Status {
	case DemandForecastStatusArchived:
		return true
	}
	return false
}

func (d *DemandForecast) CanMoveTo(next DemandForecastStatus) bool {
	switch d.Status {
	case DemandForecastStatusOpen:
		return next == DemandForecastStatusResolved || next == DemandForecastStatusArchived
	case DemandForecastStatusInReview:
		return next == DemandForecastStatusReopened
	case DemandForecastStatusResolved:
		return next == DemandForecastStatusReopened || next == DemandForecastStatusArchived
	case DemandForecastStatusReopened:
		switch next {
		case DemandForecastStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DemandForecast) MoveTo(next DemandForecastStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand forecast %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DemandForecast) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DemandForecast) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DemandForecast) EffectiveLoad() float64 {
	return math.Round((float64(d.EndsAt)+d.Score)*100) / 100
}

func (d *DemandForecast) Copy() *DemandForecast {
	return &DemandForecast{
		Code:       d.Code,
		Name:       d.Name,
		Attributes: d.Attributes,
		Pinned:     d.Pinned,
		Score:      d.Score,
		Segment:    d.Segment,
		Summary:    d.Summary,
		CreatedAt:  d.CreatedAt,
		ListPrice:  d.ListPrice,
		EndsAt:     d.EndsAt,
		Active:     d.Active,
		Status:     d.Status,
	}
}

func (d *DemandForecast) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDemandForecast starts a demand forecast in status open.
func NewDemandForecast(code string, name string) *DemandForecast {
	return &DemandForecast{
		Code:       code,
		Name:       name,
		Attributes: map[string]string{},
		Pinned:     false,
		Score:      0.0,
		Segment:    "",
		Summary:    "",
		CreatedAt:  0,
		ListPrice:  0.0,
		EndsAt:     0,
		Active:     false,
		Status:     DemandForecastStatusOpen,
	}
}

// DemandForecastRule is a rule a demand forecast must pass. Check returns its problems, or none.
type DemandForecastRule interface {
	Check(item *DemandForecast) []string
}

type DemandForecastSegmentLengthRule struct {
	MaxLength int
}

var _ DemandForecastRule = (*DemandForecastSegmentLengthRule)(nil)

func (d *DemandForecastSegmentLengthRule) Check(item *DemandForecast) []string {
	size := len(item.Segment)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandForecastRequiredSummaryRule struct {
	Message string
}

var _ DemandForecastRule = (*DemandForecastRequiredSummaryRule)(nil)

func (d *DemandForecastRequiredSummaryRule) Check(item *DemandForecast) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandForecastRequiredNameRule struct {
	Message string
}

var _ DemandForecastRule = (*DemandForecastRequiredNameRule)(nil)

func (d *DemandForecastRequiredNameRule) Check(item *DemandForecast) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandForecastCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ DemandForecastRule = (*DemandForecastCreatedAtRangeRule)(nil)

func (d *DemandForecastCreatedAtRangeRule) Check(item *DemandForecast) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, d.Max))
	}
	return problems
}

// DemandForecastValidator runs every rule of a demand forecast.
type DemandForecastValidator struct {
	Rules []DemandForecastRule
}

func (d *DemandForecastValidator) Validate(item *DemandForecast) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandForecastValidator) RequireValid(item *DemandForecast) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandForecastValidator) ValidateAll(items []*DemandForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandForecastValidator() *DemandForecastValidator {
	return &DemandForecastValidator{
		Rules: []DemandForecastRule{
			&DemandForecastSegmentLengthRule{MaxLength: 120},
			&DemandForecastRequiredSummaryRule{Message: "demand forecast needs a value"},
			&DemandForecastRequiredNameRule{Message: "demand forecast needs a value"},
			&DemandForecastCreatedAtRangeRule{Min: 120, Max: 1000},
		},
	}
}

// DemandForecastModifier is one step of the demand forecast calculation.
type DemandForecastModifier interface {
	Describe() string
	Adjust(item *DemandForecast, value float64) float64
}

type CapDemandForecastAdjuster struct {
	Cap float64
}

var _ DemandForecastModifier = (*CapDemandForecastAdjuster)(nil)

func (c *CapDemandForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandForecastAdjuster) Adjust(item *DemandForecast, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDemandForecastAdjuster struct {
	Step float64
}

var _ DemandForecastModifier = (*RoundingDemandForecastAdjuster)(nil)

func (r *RoundingDemandForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandForecastAdjuster) Adjust(item *DemandForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDemandForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandForecastModifier = (*FlaggedDemandForecastAdjuster)(nil)

func (f *FlaggedDemandForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandForecastAdjuster) Adjust(item *DemandForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentDemandForecastAdjuster struct {
	Factors map[string]float64
}

var _ DemandForecastModifier = (*SegmentDemandForecastAdjuster)(nil)

func (s *SegmentDemandForecastAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDemandForecastAdjuster) Adjust(item *DemandForecast, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumDemandForecastAdjuster struct {
	Minimum float64
}

var _ DemandForecastModifier = (*MinimumDemandForecastAdjuster)(nil)

func (m *MinimumDemandForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandForecastAdjuster) Adjust(item *DemandForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDemandForecastAdjuster struct {
	Percent float64
}

var _ DemandForecastModifier = (*PercentDemandForecastAdjuster)(nil)

func (p *PercentDemandForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandForecastAdjuster) Adjust(item *DemandForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DemandForecastEngine runs the demand forecast steps in order and keeps a trace of each.
type DemandForecastEngine struct {
	Steps   []DemandForecastModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandForecastEngine) Evaluate(item *DemandForecast) float64 {
	current := item.EffectiveLoad()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DemandForecastEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandForecastEngine) EvaluateAll(items []*DemandForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandForecastEngine(flagsValue *flags.Registry) *DemandForecastEngine {
	return &DemandForecastEngine{
		Steps: []DemandForecastModifier{
			&CapDemandForecastAdjuster{Cap: 45398.0},
			&RoundingDemandForecastAdjuster{Step: 0.5},
			&FlaggedDemandForecastAdjuster{Flags: flagsValue, Flag: "demand-forecast-fallback", Percent: 9.3},
			&SegmentDemandForecastAdjuster{Factors: map[string]float64{"online": 1.16}},
			&MinimumDemandForecastAdjuster{Minimum: 18.0},
			&PercentDemandForecastAdjuster{Percent: -12.1},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 21898.1,
	}
}

func MergeDemandForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DemandForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DemandForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeDemandForecastCode puts a demand forecast code in its canonical DF- form.
func NormalizeDemandForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DF-") {
		return clean
	}
	return fmt.Sprintf("DF-%v", strings.ReplaceAll(clean, " ", "-"))
}
