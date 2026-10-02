// Package tier holds the delisting tier records of assortment's delisting work, and the rules, stores, and
// calculations around them.
package tier

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingTierStatus where a delisting tier is in its life cycle.
type DelistingTierStatus string

const (
	DelistingTierStatusNew     DelistingTierStatus = "new"
	DelistingTierStatusQueued  DelistingTierStatus = "queued"
	DelistingTierStatusRunning DelistingTierStatus = "running"
	DelistingTierStatusDone    DelistingTierStatus = "done"
	DelistingTierStatusFailed  DelistingTierStatus = "failed"
)

// DelistingTier is the record of a delisting tier and its current status.
type DelistingTier struct {
	Code      string
	Name      string
	Attempts  int
	ShelfCode string
	Archived  bool
	Cost      float64
	Status    DelistingTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingTier) IsTerminal() bool {
	switch d.Status {
	case DelistingTierStatusFailed:
		return true
	}
	return false
}

func (d *DelistingTier) CanMoveTo(next DelistingTierStatus) bool {
	switch d.Status {
	case DelistingTierStatusNew:
		return next == DelistingTierStatusRunning
	case DelistingTierStatusQueued:
		return next == DelistingTierStatusRunning || next == DelistingTierStatusDone
	case DelistingTierStatusRunning:
		return next == DelistingTierStatusDone || next == DelistingTierStatusFailed
	case DelistingTierStatusDone:
		return next == DelistingTierStatusFailed
	}
	return false
}

func (d *DelistingTier) MoveTo(next DelistingTierStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting tier %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingTier) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Name)
}

func (d *DelistingTier) ProjectedVolume() float64 {
	return math.Round((float64(d.Attempts)+d.Cost)*100) / 100
}

func (d *DelistingTier) Copy() *DelistingTier {
	return &DelistingTier{
		Code:      d.Code,
		Name:      d.Name,
		Attempts:  d.Attempts,
		ShelfCode: d.ShelfCode,
		Archived:  d.Archived,
		Cost:      d.Cost,
		Status:    d.Status,
	}
}

func (d *DelistingTier) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDelistingTier starts a delisting tier in status new.
func NewDelistingTier(code string, name string) *DelistingTier {
	return &DelistingTier{
		Code:      code,
		Name:      name,
		Attempts:  0,
		ShelfCode: "",
		Archived:  false,
		Cost:      0.0,
		Status:    DelistingTierStatusNew,
	}
}

// DelistingTierAdjuster is one step of the delisting tier calculation.
type DelistingTierAdjuster interface {
	Describe() string
	Adjust(item *DelistingTier, value float64) float64
}

type TieredDelistingTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingTierAdjuster = (*TieredDelistingTierAdjuster)(nil)

func (tdta *TieredDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdta.Bounds))
}

func (tdta *TieredDelistingTierAdjuster) Adjust(item *DelistingTier, value float64) float64 {
	for index := range len(tdta.Bounds) {
		if value <= tdta.Bounds[index] && index < len(tdta.Rates) {
			return value * tdta.Rates[index]
		}
	}
	return value
}

type MinimumDelistingTierAdjuster struct {
	Minimum float64
}

var _ DelistingTierAdjuster = (*MinimumDelistingTierAdjuster)(nil)

func (m *MinimumDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingTierAdjuster) Adjust(item *DelistingTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type DelistingTierAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ DelistingTierAdjuster = (*DelistingTierAttemptsOffsetAdjuster)(nil)

func (d *DelistingTierAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", d.Weight)
}

func (d *DelistingTierAttemptsOffsetAdjuster) Adjust(item *DelistingTier, value float64) float64 {
	return value + float64(item.Attempts)*d.Weight
}

type NameDelistingTierAdjuster struct {
	Factors map[string]float64
}

var _ DelistingTierAdjuster = (*NameDelistingTierAdjuster)(nil)

func (n *NameDelistingTierAdjuster) Describe() string {
	return "by name"
}

func (n *NameDelistingTierAdjuster) Adjust(item *DelistingTier, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedDelistingTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingTierAdjuster = (*FlaggedDelistingTierAdjuster)(nil)

func (f *FlaggedDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingTierAdjuster) Adjust(item *DelistingTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DelistingTierEngine runs the delisting tier steps in order and keeps a trace of each.
type DelistingTierEngine struct {
	Steps   []DelistingTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingTierEngine) Price(item *DelistingTier) float64 {
	current := item.ProjectedVolume()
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

func (d *DelistingTierEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingTierEngine) EvaluateAll(items []*DelistingTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDelistingTierEngine(flagsValue *flags.Registry) *DelistingTierEngine {
	return &DelistingTierEngine{
		Steps: []DelistingTierAdjuster{
			&TieredDelistingTierAdjuster{Bounds: []float64{23.0, 6546.0}, Rates: []float64{1.16, 0.8}},
			&MinimumDelistingTierAdjuster{Minimum: 29.3},
			&DelistingTierAttemptsOffsetAdjuster{Weight: 0.92},
			&NameDelistingTierAdjuster{
				Factors: map[string]float64{"central": 0.92, "west": 1.25, "online": 1.23},
			},
			&FlaggedDelistingTierAdjuster{Flags: flagsValue, Flag: "delisting-tier-global", Percent: 7.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 24402.4,
	}
}

// NormalizeDelistingTierCode puts a delisting tier code in its canonical DT- form.
func NormalizeDelistingTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DT-") {
		return clean
	}
	return fmt.Sprintf("DT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DelistingTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func DelistingTierBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeDelistingTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
