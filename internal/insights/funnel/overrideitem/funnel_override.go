// Package overrideitem holds the funnel override records of insights's funnel work, and the rules, stores,
// and calculations around them.
package overrideitem

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelOverrideStatus where a funnel override is in its life cycle.
type FunnelOverrideStatus string

const (
	FunnelOverrideStatusRequested FunnelOverrideStatus = "requested"
	FunnelOverrideStatusGranted   FunnelOverrideStatus = "granted"
	FunnelOverrideStatusRevoked   FunnelOverrideStatus = "revoked"
	FunnelOverrideStatusExpired   FunnelOverrideStatus = "expired"
)

// FunnelOverride is the record of a funnel override and its current status.
type FunnelOverride struct {
	Code      string
	Title     string
	TaxCode   string
	UnitPrice float64
	Revision  int
	Status    FunnelOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelOverride) IsTerminal() bool {
	switch f.Status {
	case FunnelOverrideStatusExpired:
		return true
	}
	return false
}

func (f *FunnelOverride) CanMoveTo(next FunnelOverrideStatus) bool {
	switch f.Status {
	case FunnelOverrideStatusRequested:
		switch next {
		case FunnelOverrideStatusGranted, FunnelOverrideStatusRevoked:
			return true
		}
		return false
	case FunnelOverrideStatusGranted:
		switch next {
		case FunnelOverrideStatusRevoked, FunnelOverrideStatusExpired:
			return true
		}
		return false
	case FunnelOverrideStatusRevoked:
		return next == FunnelOverrideStatusExpired
	}
	return false
}

func (f *FunnelOverride) MoveTo(next FunnelOverrideStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel override %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FunnelOverride) Label() string {
	return fmt.Sprintf("%v %v", "funnel override", f.Code)
}

func (f *FunnelOverride) ProjectedExposure() float64 {
	return math.Round((f.UnitPrice-float64(f.Revision))*100) / 100
}

func (f *FunnelOverride) Copy() *FunnelOverride {
	return &FunnelOverride{
		Code:      f.Code,
		Title:     f.Title,
		TaxCode:   f.TaxCode,
		UnitPrice: f.UnitPrice,
		Revision:  f.Revision,
		Status:    f.Status,
	}
}

func (f *FunnelOverride) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelOverride starts a funnel override in status requested.
func NewFunnelOverride(code string, title string) *FunnelOverride {
	return &FunnelOverride{
		Code:      code,
		Title:     title,
		TaxCode:   "",
		UnitPrice: 0.0,
		Revision:  0,
		Status:    FunnelOverrideStatusRequested,
	}
}

// FunnelOverrideAdjuster is one step of the funnel override calculation.
type FunnelOverrideAdjuster interface {
	Describe() string
	Adjust(item *FunnelOverride, value float64) float64
}

type TieredFunnelOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelOverrideAdjuster = (*TieredFunnelOverrideAdjuster)(nil)

func (tfoa *TieredFunnelOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfoa.Bounds))
}

func (tfoa *TieredFunnelOverrideAdjuster) Adjust(item *FunnelOverride, value float64) float64 {
	for index := range len(tfoa.Bounds) {
		if value <= tfoa.Bounds[index] && index < len(tfoa.Rates) {
			return value * tfoa.Rates[index]
		}
	}
	return value
}

type FlaggedFunnelOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FunnelOverrideAdjuster = (*FlaggedFunnelOverrideAdjuster)(nil)

func (f *FlaggedFunnelOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFunnelOverrideAdjuster) Adjust(item *FunnelOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FunnelOverrideUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ FunnelOverrideAdjuster = (*FunnelOverrideUnitPriceOffsetAdjuster)(nil)

func (f *FunnelOverrideUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", f.Weight)
}

func (f *FunnelOverrideUnitPriceOffsetAdjuster) Adjust(item *FunnelOverride, value float64) float64 {
	return value + item.UnitPrice*f.Weight
}

// FunnelOverrideEngine runs the funnel override steps in order and keeps a trace of each.
type FunnelOverrideEngine struct {
	Steps   []FunnelOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelOverrideEngine) Evaluate(item *FunnelOverride) float64 {
	current := item.ProjectedExposure()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FunnelOverrideEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelOverrideEngine) EvaluateAll(items []*FunnelOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFunnelOverrideEngine(flagsValue *flags.Registry) *FunnelOverrideEngine {
	return &FunnelOverrideEngine{
		Steps: []FunnelOverrideAdjuster{
			&TieredFunnelOverrideAdjuster{Bounds: []float64{560.0, 8595.0}, Rates: []float64{1.03, 1.2}},
			&FlaggedFunnelOverrideAdjuster{Flags: flagsValue, Flag: "funnel-override-scheduled", Percent: -2.8},
			&FunnelOverrideUnitPriceOffsetAdjuster{Weight: 0.81},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 64928.2,
	}
}

func FunnelOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FunnelOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
