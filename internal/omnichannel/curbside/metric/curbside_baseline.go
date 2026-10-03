package metric

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideBaselineStatus where a curbside baseline is in its life cycle.
type CurbsideBaselineStatus string

const (
	CurbsideBaselineStatusNew     CurbsideBaselineStatus = "new"
	CurbsideBaselineStatusQueued  CurbsideBaselineStatus = "queued"
	CurbsideBaselineStatusRunning CurbsideBaselineStatus = "running"
	CurbsideBaselineStatusDone    CurbsideBaselineStatus = "done"
	CurbsideBaselineStatusFailed  CurbsideBaselineStatus = "failed"
)

// CurbsideBaseline is one curbside baseline, with what the planners need to act on it.
type CurbsideBaseline struct {
	Code         string
	Title        string
	Label        string
	Minimum      float64
	StoreID      string
	Reviewer     string
	TaxCode      string
	ListPrice    float64
	Region       string
	ContactEmail string
	Status       CurbsideBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideBaseline) IsTerminal() bool {
	switch c.Status {
	case CurbsideBaselineStatusFailed:
		return true
	}
	return false
}

func (c *CurbsideBaseline) CanMoveTo(next CurbsideBaselineStatus) bool {
	switch c.Status {
	case CurbsideBaselineStatusNew:
		switch next {
		case CurbsideBaselineStatusDone, CurbsideBaselineStatusFailed:
			return true
		}
		return false
	case CurbsideBaselineStatusQueued:
		return next == CurbsideBaselineStatusFailed
	case CurbsideBaselineStatusRunning:
		switch next {
		case CurbsideBaselineStatusDone, CurbsideBaselineStatusFailed:
			return true
		}
		return false
	case CurbsideBaselineStatusDone:
		switch next {
		case CurbsideBaselineStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideBaseline) MoveTo(next CurbsideBaselineStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside baseline %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CurbsideBaseline) ProjectedExposure() float64 {
	return math.Round((c.Minimum-c.ListPrice)*100) / 100
}

func (c *CurbsideBaseline) Copy() *CurbsideBaseline {
	return &CurbsideBaseline{
		Code:         c.Code,
		Title:        c.Title,
		Label:        c.Label,
		Minimum:      c.Minimum,
		StoreID:      c.StoreID,
		Reviewer:     c.Reviewer,
		TaxCode:      c.TaxCode,
		ListPrice:    c.ListPrice,
		Region:       c.Region,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *CurbsideBaseline) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCurbsideBaseline starts a curbside baseline in status new.
func NewCurbsideBaseline(code string, title string) *CurbsideBaseline {
	return &CurbsideBaseline{
		Code:         code,
		Title:        title,
		Label:        "",
		Minimum:      0.0,
		StoreID:      "",
		Reviewer:     "",
		TaxCode:      "",
		ListPrice:    0.0,
		Region:       "",
		ContactEmail: "",
		Status:       CurbsideBaselineStatusNew,
	}
}

// CurbsideBaselineAdjuster is one step of the curbside baseline calculation.
type CurbsideBaselineAdjuster interface {
	Describe() string
	Adjust(item *CurbsideBaseline, value float64) float64
}

type MinimumCurbsideBaselineAdjuster struct {
	Minimum float64
}

var _ CurbsideBaselineAdjuster = (*MinimumCurbsideBaselineAdjuster)(nil)

func (m *MinimumCurbsideBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideBaselineAdjuster) Adjust(item *CurbsideBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapCurbsideBaselineAdjuster struct {
	Cap float64
}

var _ CurbsideBaselineAdjuster = (*CapCurbsideBaselineAdjuster)(nil)

func (c *CapCurbsideBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideBaselineAdjuster) Adjust(item *CurbsideBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type CurbsideBaselineMinimumOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideBaselineAdjuster = (*CurbsideBaselineMinimumOffsetAdjuster)(nil)

func (c *CurbsideBaselineMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", c.Weight)
}

func (c *CurbsideBaselineMinimumOffsetAdjuster) Adjust(item *CurbsideBaseline, value float64) float64 {
	return value + item.Minimum*c.Weight
}

type RoundingCurbsideBaselineAdjuster struct {
	Step float64
}

var _ CurbsideBaselineAdjuster = (*RoundingCurbsideBaselineAdjuster)(nil)

func (r *RoundingCurbsideBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCurbsideBaselineAdjuster) Adjust(item *CurbsideBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedCurbsideBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideBaselineAdjuster = (*FlaggedCurbsideBaselineAdjuster)(nil)

func (f *FlaggedCurbsideBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideBaselineAdjuster) Adjust(item *CurbsideBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CurbsideBaselineEngine runs the curbside baseline steps in order and keeps a trace of each.
type CurbsideBaselineEngine struct {
	Steps   []CurbsideBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideBaselineEngine) Evaluate(item *CurbsideBaseline) float64 {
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

func (c *CurbsideBaselineEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideBaselineEngine) EvaluateAll(items []*CurbsideBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCurbsideBaselineEngine(flagsValue *flags.Registry) *CurbsideBaselineEngine {
	return &CurbsideBaselineEngine{
		Steps: []CurbsideBaselineAdjuster{
			&MinimumCurbsideBaselineAdjuster{Minimum: 14.0},
			&CapCurbsideBaselineAdjuster{Cap: 38254.0},
			&CurbsideBaselineMinimumOffsetAdjuster{Weight: 0.35},
			&RoundingCurbsideBaselineAdjuster{Step: 1.0},
			&FlaggedCurbsideBaselineAdjuster{Flags: flagsValue, Flag: "curbside-baseline-default", Percent: 3.8},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 69757.6,
	}
}

// CurbsideBaselineReport totals of curbside baselines by region.
type CurbsideBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideBaselineReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCurbsideBaselineReport(title string, items []*CurbsideBaseline, clockValue clock.Clock) *CurbsideBaselineReport {
	groups := collections.GroupBy(items, func(entry *CurbsideBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CurbsideBaseline) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CurbsideBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func CurbsideBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CurbsideBaselineBudgetFit counts how many amounts fit in a budget of 61499.0, in order.
func CurbsideBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61499.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCurbsideBaseline names the band a curbside baseline score falls in.
func ClassifyCurbsideBaseline(score float64) string {
	if score < 28.3 {
		return "low"
	}
	if score < 42.9 {
		return "minimal"
	}
	if score < 95.3 {
		return "critical"
	}
	return "medium"
}
