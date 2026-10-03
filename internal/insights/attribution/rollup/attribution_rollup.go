// Package rollup holds the attribution rollup records of insights's attribution work, and the rules, stores,
// and calculations around them.
package rollup

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionRollupStatus where a attribution rollup is in its life cycle.
type AttributionRollupStatus string

const (
	AttributionRollupStatusRequested AttributionRollupStatus = "requested"
	AttributionRollupStatusGranted   AttributionRollupStatus = "granted"
	AttributionRollupStatusRevoked   AttributionRollupStatus = "revoked"
	AttributionRollupStatusExpired   AttributionRollupStatus = "expired"
)

// AttributionRollup is one attribution rollup, with what the planners need to act on it.
type AttributionRollup struct {
	Code         string
	Title        string
	Maximum      float64
	LeadTimeDays int
	ListPrice    float64
	StoreID      string
	UnitPrice    float64
	MarginRate   float64
	Status       AttributionRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionRollup) IsTerminal() bool {
	switch a.Status {
	case AttributionRollupStatusExpired:
		return true
	}
	return false
}

func (a *AttributionRollup) CanMoveTo(next AttributionRollupStatus) bool {
	switch a.Status {
	case AttributionRollupStatusRequested:
		switch next {
		case AttributionRollupStatusGranted, AttributionRollupStatusRevoked:
			return true
		}
		return false
	case AttributionRollupStatusGranted:
		return next == AttributionRollupStatusExpired
	case AttributionRollupStatusRevoked:
		return next == AttributionRollupStatusExpired
	}
	return false
}

func (a *AttributionRollup) MoveTo(next AttributionRollupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution rollup %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionRollup) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AttributionRollup) AdjustedExposure() float64 {
	return math.Round(a.MarginRate*a.Maximum*100) / 100
}

func (a *AttributionRollup) Copy() *AttributionRollup {
	return &AttributionRollup{
		Code:         a.Code,
		Title:        a.Title,
		Maximum:      a.Maximum,
		LeadTimeDays: a.LeadTimeDays,
		ListPrice:    a.ListPrice,
		StoreID:      a.StoreID,
		UnitPrice:    a.UnitPrice,
		MarginRate:   a.MarginRate,
		Status:       a.Status,
	}
}

func (a *AttributionRollup) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAttributionRollup starts a attribution rollup in status requested.
func NewAttributionRollup(code string, title string) *AttributionRollup {
	return &AttributionRollup{
		Code:         code,
		Title:        title,
		Maximum:      0.0,
		LeadTimeDays: 0,
		ListPrice:    0.0,
		StoreID:      "",
		UnitPrice:    0.0,
		MarginRate:   0.0,
		Status:       AttributionRollupStatusRequested,
	}
}

// AttributionRollupStep is one step of the attribution rollup calculation.
type AttributionRollupStep interface {
	Describe() string
	Adjust(item *AttributionRollup, value float64) float64
}

type TitleAttributionRollupAdjuster struct {
	Factors map[string]float64
}

var _ AttributionRollupStep = (*TitleAttributionRollupAdjuster)(nil)

func (tara *TitleAttributionRollupAdjuster) Describe() string {
	return "by title"
}

func (tara *TitleAttributionRollupAdjuster) Adjust(item *AttributionRollup, value float64) float64 {
	factor, ok := tara.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AttributionRollupMaximumOffsetAdjuster struct {
	Weight float64
}

var _ AttributionRollupStep = (*AttributionRollupMaximumOffsetAdjuster)(nil)

func (a *AttributionRollupMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", a.Weight)
}

func (a *AttributionRollupMaximumOffsetAdjuster) Adjust(item *AttributionRollup, value float64) float64 {
	return value + item.Maximum*a.Weight
}

type FlaggedAttributionRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionRollupStep = (*FlaggedAttributionRollupAdjuster)(nil)

func (f *FlaggedAttributionRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionRollupAdjuster) Adjust(item *AttributionRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AttributionRollupEngine runs the attribution rollup steps in order and keeps a trace of each.
type AttributionRollupEngine struct {
	Steps   []AttributionRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionRollupEngine) Compute(item *AttributionRollup) float64 {
	current := item.AdjustedExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionRollupEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionRollupEngine) EvaluateAll(items []*AttributionRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAttributionRollupEngine(flagsValue *flags.Registry) *AttributionRollupEngine {
	return &AttributionRollupEngine{
		Steps: []AttributionRollupStep{
			&TitleAttributionRollupAdjuster{
				Factors: map[string]float64{"central": 0.94, "west": 1.17, "retail": 1.31},
			},
			&AttributionRollupMaximumOffsetAdjuster{Weight: 1.92},
			&FlaggedAttributionRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-rollup-lenient",
				Percent: 1.8,
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 99521.7,
	}
}

func MergeAttributionRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// AttributionRollupBudgetFit counts how many amounts fit in a budget of 99977.0, in order.
func AttributionRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99977.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
