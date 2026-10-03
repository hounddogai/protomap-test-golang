// Package slot holds the preference slot records of clienteling's preference work, and the rules, stores, and
// calculations around them.
package slot

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceSlotStatus where a preference slot is in its life cycle.
type PreferenceSlotStatus string

const (
	PreferenceSlotStatusNew     PreferenceSlotStatus = "new"
	PreferenceSlotStatusQueued  PreferenceSlotStatus = "queued"
	PreferenceSlotStatusRunning PreferenceSlotStatus = "running"
	PreferenceSlotStatusDone    PreferenceSlotStatus = "done"
	PreferenceSlotStatusFailed  PreferenceSlotStatus = "failed"
)

// PreferenceSlot is the record of a preference slot and its current status.
type PreferenceSlot struct {
	Code     string
	Name     string
	Archived bool
	Tags     []string
	Attempts int
	Status   PreferenceSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceSlot) IsTerminal() bool {
	switch p.Status {
	case PreferenceSlotStatusFailed:
		return true
	}
	return false
}

func (p *PreferenceSlot) CanMoveTo(next PreferenceSlotStatus) bool {
	switch p.Status {
	case PreferenceSlotStatusNew:
		return next == PreferenceSlotStatusQueued || next == PreferenceSlotStatusFailed
	case PreferenceSlotStatusQueued:
		return next == PreferenceSlotStatusDone || next == PreferenceSlotStatusFailed
	case PreferenceSlotStatusRunning:
		switch next {
		case PreferenceSlotStatusFailed:
			return true
		}
		return false
	case PreferenceSlotStatusDone:
		return next == PreferenceSlotStatusFailed
	}
	return false
}

func (p *PreferenceSlot) MoveTo(next PreferenceSlotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference slot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceSlot) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PreferenceSlot) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PreferenceSlot) MeasuredValue() float64 {
	return float64(p.Attempts)
}

func (p *PreferenceSlot) Copy() *PreferenceSlot {
	return &PreferenceSlot{
		Code:     p.Code,
		Name:     p.Name,
		Archived: p.Archived,
		Tags:     p.Tags,
		Attempts: p.Attempts,
		Status:   p.Status,
	}
}

func (p *PreferenceSlot) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPreferenceSlot starts a preference slot in status new.
func NewPreferenceSlot(code string, name string) *PreferenceSlot {
	return &PreferenceSlot{
		Code:     code,
		Name:     name,
		Archived: false,
		Tags:     []string{},
		Attempts: 0,
		Status:   PreferenceSlotStatusNew,
	}
}

// PreferenceSlotAdjuster is one step of the preference slot calculation.
type PreferenceSlotAdjuster interface {
	Describe() string
	Adjust(item *PreferenceSlot, value float64) float64
}

type RoundingPreferenceSlotAdjuster struct {
	Step float64
}

var _ PreferenceSlotAdjuster = (*RoundingPreferenceSlotAdjuster)(nil)

func (r *RoundingPreferenceSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceSlotAdjuster) Adjust(item *PreferenceSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPreferenceSlotAdjuster struct {
	Percent float64
}

var _ PreferenceSlotAdjuster = (*PercentPreferenceSlotAdjuster)(nil)

func (p *PercentPreferenceSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceSlotAdjuster) Adjust(item *PreferenceSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NamePreferenceSlotAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceSlotAdjuster = (*NamePreferenceSlotAdjuster)(nil)

func (n *NamePreferenceSlotAdjuster) Describe() string {
	return "by name"
}

func (n *NamePreferenceSlotAdjuster) Adjust(item *PreferenceSlot, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPreferenceSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceSlotAdjuster = (*FlaggedPreferenceSlotAdjuster)(nil)

func (f *FlaggedPreferenceSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceSlotAdjuster) Adjust(item *PreferenceSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPreferenceSlotAdjuster struct {
	Cap float64
}

var _ PreferenceSlotAdjuster = (*CapPreferenceSlotAdjuster)(nil)

func (c *CapPreferenceSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferenceSlotAdjuster) Adjust(item *PreferenceSlot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPreferenceSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferenceSlotAdjuster = (*TieredPreferenceSlotAdjuster)(nil)

func (tpsa *TieredPreferenceSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsa.Bounds))
}

func (tpsa *TieredPreferenceSlotAdjuster) Adjust(item *PreferenceSlot, value float64) float64 {
	for index := range len(tpsa.Bounds) {
		if value <= tpsa.Bounds[index] && index < len(tpsa.Rates) {
			return value * tpsa.Rates[index]
		}
	}
	return value
}

// PreferenceSlotEngine runs the preference slot steps in order and keeps a trace of each.
type PreferenceSlotEngine struct {
	Steps   []PreferenceSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceSlotEngine) Compute(item *PreferenceSlot) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PreferenceSlotEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceSlotEngine) EvaluateAll(items []*PreferenceSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPreferenceSlotEngine(flagsValue *flags.Registry) *PreferenceSlotEngine {
	return &PreferenceSlotEngine{
		Steps: []PreferenceSlotAdjuster{
			&RoundingPreferenceSlotAdjuster{Step: 0.25},
			&PercentPreferenceSlotAdjuster{Percent: -17.9},
			&NamePreferenceSlotAdjuster{Factors: map[string]float64{"central": 0.79, "north": 0.76}},
			&FlaggedPreferenceSlotAdjuster{Flags: flagsValue, Flag: "preference-slot-pending", Percent: 8.9},
			&CapPreferenceSlotAdjuster{Cap: 39272.0},
			&TieredPreferenceSlotAdjuster{
				Bounds: []float64{1812.0, 4886.0, 8752.0},
				Rates:  []float64{1.12, 0.9, 1.11},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 68710.5,
	}
}

// PreferenceSlotView how screens and exports show a preference slot.
type PreferenceSlotView struct {
	Code         string
	Name         string
	Archived     string
	AttemptsText string
	StatusLabel  string
}

func ToPreferenceSlotView(item *PreferenceSlot) *PreferenceSlotView {
	return &PreferenceSlotView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		Archived:     fmt.Sprintf("%v", item.Archived),
		AttemptsText: strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceSlotViews(items []*PreferenceSlot) []*PreferenceSlotView {
	views := []*PreferenceSlotView{}
	for _, item := range items {
		views = append(views, ToPreferenceSlotView(item))
	}
	return views
}

func SumPreferenceSlotView(view *PreferenceSlotView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedAttempts), nil
}

func MergePreferenceSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePreferenceSlot runs the default retry policy against a probe that succeeds late.
func ProbePreferenceSlot() int {
	policy := retry.DefaultPolicy("preference-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
