package planprofile

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPromoPlanCheckpointStatus where a default promo plan checkpoint is in its life cycle.
type DefaultPromoPlanCheckpointStatus string

const (
	DefaultPromoPlanCheckpointStatusIdle     DefaultPromoPlanCheckpointStatus = "idle"
	DefaultPromoPlanCheckpointStatusWarming  DefaultPromoPlanCheckpointStatus = "warming"
	DefaultPromoPlanCheckpointStatusReady    DefaultPromoPlanCheckpointStatus = "ready"
	DefaultPromoPlanCheckpointStatusDraining DefaultPromoPlanCheckpointStatus = "draining"
	DefaultPromoPlanCheckpointStatusStopped  DefaultPromoPlanCheckpointStatus = "stopped"
)

// DefaultPromoPlanCheckpoint is one default promo plan checkpoint, with what the planners need to act on it.
type DefaultPromoPlanCheckpoint struct {
	Code        string
	Name        string
	Summary     string
	StartsAt    int
	Aisle       string
	StoreID     string
	Weight      float64
	Description string
	Threshold   float64
	UnitPrice   float64
	PackSize    int
	Status      DefaultPromoPlanCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPromoPlanCheckpoint) IsTerminal() bool {
	switch d.Status {
	case DefaultPromoPlanCheckpointStatusStopped:
		return true
	}
	return false
}

func (d *DefaultPromoPlanCheckpoint) CanMoveTo(next DefaultPromoPlanCheckpointStatus) bool {
	switch d.Status {
	case DefaultPromoPlanCheckpointStatusIdle:
		return next == DefaultPromoPlanCheckpointStatusDraining
	case DefaultPromoPlanCheckpointStatusWarming:
		switch next {
		case DefaultPromoPlanCheckpointStatusStopped:
			return true
		}
		return false
	case DefaultPromoPlanCheckpointStatusReady:
		return next == DefaultPromoPlanCheckpointStatusDraining || next == DefaultPromoPlanCheckpointStatusStopped
	case DefaultPromoPlanCheckpointStatusDraining:
		switch next {
		case DefaultPromoPlanCheckpointStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultPromoPlanCheckpoint) MoveTo(next DefaultPromoPlanCheckpointStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default promo plan checkpoint %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultPromoPlanCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Name)
}

func (d *DefaultPromoPlanCheckpoint) ProjectedExposure() float64 {
	return math.Round((d.Threshold+float64(d.PackSize))*100) / 100
}

func (d *DefaultPromoPlanCheckpoint) Copy() *DefaultPromoPlanCheckpoint {
	return &DefaultPromoPlanCheckpoint{
		Code:        d.Code,
		Name:        d.Name,
		Summary:     d.Summary,
		StartsAt:    d.StartsAt,
		Aisle:       d.Aisle,
		StoreID:     d.StoreID,
		Weight:      d.Weight,
		Description: d.Description,
		Threshold:   d.Threshold,
		UnitPrice:   d.UnitPrice,
		PackSize:    d.PackSize,
		Status:      d.Status,
	}
}

func (d *DefaultPromoPlanCheckpoint) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultPromoPlanCheckpoint starts a default promo plan checkpoint in status idle.
func NewDefaultPromoPlanCheckpoint(code string, name string) *DefaultPromoPlanCheckpoint {
	return &DefaultPromoPlanCheckpoint{
		Code:        code,
		Name:        name,
		Summary:     "",
		StartsAt:    0,
		Aisle:       "",
		StoreID:     "",
		Weight:      0.0,
		Description: "",
		Threshold:   0.0,
		UnitPrice:   0.0,
		PackSize:    0,
		Status:      DefaultPromoPlanCheckpointStatusIdle,
	}
}

// DefaultPromoPlanCheckpointRule is a rule a default promo plan checkpoint must pass. Check returns its
// problems, or none.
type DefaultPromoPlanCheckpointRule interface {
	Check(item *DefaultPromoPlanCheckpoint) []string
}

type DefaultPromoPlanCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ DefaultPromoPlanCheckpointRule = (*DefaultPromoPlanCheckpointCodeLengthRule)(nil)

func (d *DefaultPromoPlanCheckpointCodeLengthRule) Check(item *DefaultPromoPlanCheckpoint) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultPromoPlanCheckpointWeightRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultPromoPlanCheckpointRule = (*DefaultPromoPlanCheckpointWeightRangeRule)(nil)

func (d *DefaultPromoPlanCheckpointWeightRangeRule) Check(item *DefaultPromoPlanCheckpoint) []string {
	value := item.Weight
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultPromoPlanCheckpointStartsAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultPromoPlanCheckpointRule = (*DefaultPromoPlanCheckpointStartsAtRangeRule)(nil)

func (d *DefaultPromoPlanCheckpointStartsAtRangeRule) Check(item *DefaultPromoPlanCheckpoint) []string {
	value := item.StartsAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultPromoPlanCheckpointRequiredNameRule struct {
	Message string
}

var _ DefaultPromoPlanCheckpointRule = (*DefaultPromoPlanCheckpointRequiredNameRule)(nil)

func (d *DefaultPromoPlanCheckpointRequiredNameRule) Check(item *DefaultPromoPlanCheckpoint) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPromoPlanCheckpointNameLengthRule struct {
	MaxLength int
}

var _ DefaultPromoPlanCheckpointRule = (*DefaultPromoPlanCheckpointNameLengthRule)(nil)

func (d *DefaultPromoPlanCheckpointNameLengthRule) Check(item *DefaultPromoPlanCheckpoint) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultPromoPlanCheckpointValidator runs every rule of a default promo plan checkpoint.
type DefaultPromoPlanCheckpointValidator struct {
	Rules []DefaultPromoPlanCheckpointRule
}

func (d *DefaultPromoPlanCheckpointValidator) Validate(item *DefaultPromoPlanCheckpoint) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultPromoPlanCheckpointValidator) RequireValid(item *DefaultPromoPlanCheckpoint) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPromoPlanCheckpointValidator) ValidateAll(items []*DefaultPromoPlanCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPromoPlanCheckpointValidator() *DefaultPromoPlanCheckpointValidator {
	return &DefaultPromoPlanCheckpointValidator{
		Rules: []DefaultPromoPlanCheckpointRule{
			&DefaultPromoPlanCheckpointCodeLengthRule{MaxLength: 80},
			&DefaultPromoPlanCheckpointWeightRangeRule{Min: 7.0, Max: 3121.3},
			&DefaultPromoPlanCheckpointStartsAtRangeRule{Min: 32, Max: 1000},
			&DefaultPromoPlanCheckpointRequiredNameRule{
				Message: "default promo plan checkpoint needs this field",
			},
			&DefaultPromoPlanCheckpointNameLengthRule{MaxLength: 32},
		},
	}
}

// DefaultPromoPlanCheckpointAdjuster is one step of the default promo plan checkpoint calculation.
type DefaultPromoPlanCheckpointAdjuster interface {
	Describe() string
	Adjust(item *DefaultPromoPlanCheckpoint, value float64) float64
}

type RoundingDefaultPromoPlanCheckpointAdjuster struct {
	Step float64
}

var _ DefaultPromoPlanCheckpointAdjuster = (*RoundingDefaultPromoPlanCheckpointAdjuster)(nil)

func (r *RoundingDefaultPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultPromoPlanCheckpointAdjuster) Adjust(item *DefaultPromoPlanCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapDefaultPromoPlanCheckpointAdjuster struct {
	Cap float64
}

var _ DefaultPromoPlanCheckpointAdjuster = (*CapDefaultPromoPlanCheckpointAdjuster)(nil)

func (c *CapDefaultPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultPromoPlanCheckpointAdjuster) Adjust(item *DefaultPromoPlanCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type DefaultPromoPlanCheckpointStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ DefaultPromoPlanCheckpointAdjuster = (*DefaultPromoPlanCheckpointStartsAtOffsetAdjuster)(nil)

func (d *DefaultPromoPlanCheckpointStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", d.Weight)
}

func (d *DefaultPromoPlanCheckpointStartsAtOffsetAdjuster) Adjust(item *DefaultPromoPlanCheckpoint, value float64) float64 {
	return value + float64(item.StartsAt)*d.Weight
}

type FlaggedDefaultPromoPlanCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultPromoPlanCheckpointAdjuster = (*FlaggedDefaultPromoPlanCheckpointAdjuster)(nil)

func (f *FlaggedDefaultPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultPromoPlanCheckpointAdjuster) Adjust(item *DefaultPromoPlanCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDefaultPromoPlanCheckpointAdjuster struct {
	Percent float64
}

var _ DefaultPromoPlanCheckpointAdjuster = (*PercentDefaultPromoPlanCheckpointAdjuster)(nil)

func (p *PercentDefaultPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultPromoPlanCheckpointAdjuster) Adjust(item *DefaultPromoPlanCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultPromoPlanCheckpointEngine runs the default promo plan checkpoint steps in order and keeps a trace of
// each.
type DefaultPromoPlanCheckpointEngine struct {
	Steps   []DefaultPromoPlanCheckpointAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPromoPlanCheckpointEngine) Compute(item *DefaultPromoPlanCheckpoint) float64 {
	current := item.ProjectedExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultPromoPlanCheckpointEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPromoPlanCheckpointEngine) EvaluateAll(items []*DefaultPromoPlanCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultPromoPlanCheckpointEngine(flagsValue *flags.Registry) *DefaultPromoPlanCheckpointEngine {
	return &DefaultPromoPlanCheckpointEngine{
		Steps: []DefaultPromoPlanCheckpointAdjuster{
			&RoundingDefaultPromoPlanCheckpointAdjuster{Step: 0.5},
			&CapDefaultPromoPlanCheckpointAdjuster{Cap: 40152.0},
			&DefaultPromoPlanCheckpointStartsAtOffsetAdjuster{Weight: 2.0},
			&FlaggedDefaultPromoPlanCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "default-promo-plan-checkpoint-fallback",
				Percent: 1.6,
			},
			&PercentDefaultPromoPlanCheckpointAdjuster{Percent: 1.3},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 40938.7,
	}
}

// ClassifyDefaultPromoPlanCheckpoint names the band a default promo plan checkpoint score falls in.
func ClassifyDefaultPromoPlanCheckpoint(score float64) string {
	if score < 22.5 {
		return "elevated"
	}
	if score < 56.6 {
		return "minimal"
	}
	return "low"
}

func DefaultPromoPlanCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ProbeDefaultPromoPlanCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeDefaultPromoPlanCheckpoint() int {
	policy := retry.DefaultPolicy("default-promo-plan-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
