package outreachdigest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachAdjustmentStatus where a outreach adjustment is in its life cycle.
type OutreachAdjustmentStatus string

const (
	OutreachAdjustmentStatusNew     OutreachAdjustmentStatus = "new"
	OutreachAdjustmentStatusQueued  OutreachAdjustmentStatus = "queued"
	OutreachAdjustmentStatusRunning OutreachAdjustmentStatus = "running"
	OutreachAdjustmentStatusDone    OutreachAdjustmentStatus = "done"
	OutreachAdjustmentStatusFailed  OutreachAdjustmentStatus = "failed"
)

// OutreachAdjustment is a outreach adjustment as the outreach team keeps it.
type OutreachAdjustment struct {
	Code    string
	Name    string
	Version int
	Maximum float64
	Score   float64
	Status  OutreachAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachAdjustment) IsTerminal() bool {
	switch o.Status {
	case OutreachAdjustmentStatusFailed:
		return true
	}
	return false
}

func (o *OutreachAdjustment) CanMoveTo(next OutreachAdjustmentStatus) bool {
	switch o.Status {
	case OutreachAdjustmentStatusNew:
		return next == OutreachAdjustmentStatusQueued
	case OutreachAdjustmentStatusQueued:
		switch next {
		case OutreachAdjustmentStatusRunning, OutreachAdjustmentStatusDone:
			return true
		}
		return false
	case OutreachAdjustmentStatusRunning:
		return next == OutreachAdjustmentStatusDone || next == OutreachAdjustmentStatusFailed
	case OutreachAdjustmentStatusDone:
		switch next {
		case OutreachAdjustmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachAdjustment) MoveTo(next OutreachAdjustmentStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach adjustment %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Version += 1
	return nil
}

func (o *OutreachAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OutreachAdjustment) NetVolume() float64 {
	return math.Round((float64(o.Version)-o.Maximum)*100) / 100
}

func (o *OutreachAdjustment) Copy() *OutreachAdjustment {
	return &OutreachAdjustment{
		Code:    o.Code,
		Name:    o.Name,
		Version: o.Version,
		Maximum: o.Maximum,
		Score:   o.Score,
		Status:  o.Status,
	}
}

func (o *OutreachAdjustment) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOutreachAdjustment starts a outreach adjustment in status new.
func NewOutreachAdjustment(code string, name string) *OutreachAdjustment {
	return &OutreachAdjustment{
		Code:    code,
		Name:    name,
		Version: 0,
		Maximum: 0.0,
		Score:   0.0,
		Status:  OutreachAdjustmentStatusNew,
	}
}

// OutreachAdjustmentRule is a rule a outreach adjustment must pass. Check returns its problems, or none.
type OutreachAdjustmentRule interface {
	Check(item *OutreachAdjustment) []string
}

type OutreachAdjustmentRequiredCodeRule struct {
	Message string
}

var _ OutreachAdjustmentRule = (*OutreachAdjustmentRequiredCodeRule)(nil)

func (o *OutreachAdjustmentRequiredCodeRule) Check(item *OutreachAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachAdjustmentMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachAdjustmentRule = (*OutreachAdjustmentMaximumRangeRule)(nil)

func (o *OutreachAdjustmentMaximumRangeRule) Check(item *OutreachAdjustment) []string {
	value := item.Maximum
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ OutreachAdjustmentRule = (*OutreachAdjustmentNameLengthRule)(nil)

func (o *OutreachAdjustmentNameLengthRule) Check(item *OutreachAdjustment) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachAdjustmentAllowedNameRule struct {
	Allowed []string
}

var _ OutreachAdjustmentRule = (*OutreachAdjustmentAllowedNameRule)(nil)

func (o *OutreachAdjustmentAllowedNameRule) Check(item *OutreachAdjustment) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

// OutreachAdjustmentValidator runs every rule of a outreach adjustment.
type OutreachAdjustmentValidator struct {
	Rules []OutreachAdjustmentRule
}

func (o *OutreachAdjustmentValidator) Validate(item *OutreachAdjustment) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachAdjustmentValidator) RequireValid(item *OutreachAdjustment) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachAdjustmentValidator) ValidateAll(items []*OutreachAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachAdjustmentValidator() *OutreachAdjustmentValidator {
	return &OutreachAdjustmentValidator{
		Rules: []OutreachAdjustmentRule{
			&OutreachAdjustmentRequiredCodeRule{Message: "outreach adjustment needs this field"},
			&OutreachAdjustmentMaximumRangeRule{Min: 5.0, Max: 3341.5},
			&OutreachAdjustmentNameLengthRule{MaxLength: 80},
			&OutreachAdjustmentAllowedNameRule{Allowed: []string{"tiered", "capped"}},
		},
	}
}

// OutreachAdjustmentStep is one step of the outreach adjustment calculation.
type OutreachAdjustmentStep interface {
	Describe() string
	Adjust(item *OutreachAdjustment, value float64) float64
}

type TieredOutreachAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachAdjustmentStep = (*TieredOutreachAdjustmentAdjuster)(nil)

func (toaa *TieredOutreachAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toaa.Bounds))
}

func (toaa *TieredOutreachAdjustmentAdjuster) Adjust(item *OutreachAdjustment, value float64) float64 {
	for index := range len(toaa.Bounds) {
		if value <= toaa.Bounds[index] && index < len(toaa.Rates) {
			return value * toaa.Rates[index]
		}
	}
	return value
}

type MinimumOutreachAdjustmentAdjuster struct {
	Minimum float64
}

var _ OutreachAdjustmentStep = (*MinimumOutreachAdjustmentAdjuster)(nil)

func (m *MinimumOutreachAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachAdjustmentAdjuster) Adjust(item *OutreachAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OutreachAdjustmentVersionOffsetAdjuster struct {
	Weight float64
}

var _ OutreachAdjustmentStep = (*OutreachAdjustmentVersionOffsetAdjuster)(nil)

func (o *OutreachAdjustmentVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", o.Weight)
}

func (o *OutreachAdjustmentVersionOffsetAdjuster) Adjust(item *OutreachAdjustment, value float64) float64 {
	return value + float64(item.Version)*o.Weight
}

type CapOutreachAdjustmentAdjuster struct {
	Cap float64
}

var _ OutreachAdjustmentStep = (*CapOutreachAdjustmentAdjuster)(nil)

func (c *CapOutreachAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachAdjustmentAdjuster) Adjust(item *OutreachAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedOutreachAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachAdjustmentStep = (*FlaggedOutreachAdjustmentAdjuster)(nil)

func (f *FlaggedOutreachAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachAdjustmentAdjuster) Adjust(item *OutreachAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentOutreachAdjustmentAdjuster struct {
	Percent float64
}

var _ OutreachAdjustmentStep = (*PercentOutreachAdjustmentAdjuster)(nil)

func (p *PercentOutreachAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachAdjustmentAdjuster) Adjust(item *OutreachAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OutreachAdjustmentEngine runs the outreach adjustment steps in order and keeps a trace of each.
type OutreachAdjustmentEngine struct {
	Steps   []OutreachAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachAdjustmentEngine) Compute(item *OutreachAdjustment) float64 {
	current := item.NetVolume()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OutreachAdjustmentEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachAdjustmentEngine) EvaluateAll(items []*OutreachAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOutreachAdjustmentEngine(flagsValue *flags.Registry) *OutreachAdjustmentEngine {
	return &OutreachAdjustmentEngine{
		Steps: []OutreachAdjustmentStep{
			&TieredOutreachAdjustmentAdjuster{
				Bounds: []float64{1938.0, 7389.0, 8210.0, 8889.0},
				Rates:  []float64{1.11, 0.89, 0.88, 0.88},
			},
			&MinimumOutreachAdjustmentAdjuster{Minimum: 43.6},
			&OutreachAdjustmentVersionOffsetAdjuster{Weight: 0.33},
			&CapOutreachAdjustmentAdjuster{Cap: 42826.0},
			&FlaggedOutreachAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "outreach-adjustment-weighted",
				Percent: 2.8,
			},
			&PercentOutreachAdjustmentAdjuster{Percent: 1.3},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 9099.3,
	}
}

func MergeOutreachAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OutreachAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyOutreachAdjustment names the band a outreach adjustment score falls in.
func ClassifyOutreachAdjustment(score float64) string {
	if score < 11.8 {
		return "critical"
	}
	if score < 19.3 {
		return "low"
	}
	return "medium"
}
