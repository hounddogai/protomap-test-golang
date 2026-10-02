package adjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandTemplateStatus where a demand template is in its life cycle.
type DemandTemplateStatus string

const (
	DemandTemplateStatusPlanned    DemandTemplateStatus = "planned"
	DemandTemplateStatusScheduled  DemandTemplateStatus = "scheduled"
	DemandTemplateStatusInProgress DemandTemplateStatus = "in_progress"
	DemandTemplateStatusCompleted  DemandTemplateStatus = "completed"
	DemandTemplateStatusCancelled  DemandTemplateStatus = "cancelled"
)

// DemandTemplate is the record of a demand template and its current status.
type DemandTemplate struct {
	Code       string
	Title      string
	Summary    string
	Notes      string
	Attributes map[string]string
	StoreID    string
	Category   string
	Cost       float64
	Ceiling    float64
	Status     DemandTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandTemplate) IsTerminal() bool {
	switch d.Status {
	case DemandTemplateStatusCancelled:
		return true
	}
	return false
}

func (d *DemandTemplate) CanMoveTo(next DemandTemplateStatus) bool {
	switch d.Status {
	case DemandTemplateStatusPlanned:
		return next == DemandTemplateStatusInProgress || next == DemandTemplateStatusCancelled
	case DemandTemplateStatusScheduled:
		switch next {
		case DemandTemplateStatusCompleted, DemandTemplateStatusCancelled:
			return true
		}
		return false
	case DemandTemplateStatusInProgress:
		return next == DemandTemplateStatusCompleted
	case DemandTemplateStatusCompleted:
		switch next {
		case DemandTemplateStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DemandTemplate) MoveTo(next DemandTemplateStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand template %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandTemplate) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DemandTemplate) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DemandTemplate) AdjustedTotal() float64 {
	return math.Round(d.Cost*d.Ceiling*100) / 100
}

func (d *DemandTemplate) Copy() *DemandTemplate {
	return &DemandTemplate{
		Code:       d.Code,
		Title:      d.Title,
		Summary:    d.Summary,
		Notes:      d.Notes,
		Attributes: d.Attributes,
		StoreID:    d.StoreID,
		Category:   d.Category,
		Cost:       d.Cost,
		Ceiling:    d.Ceiling,
		Status:     d.Status,
	}
}

func (d *DemandTemplate) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDemandTemplate starts a demand template in status planned.
func NewDemandTemplate(code string, title string) *DemandTemplate {
	return &DemandTemplate{
		Code:       code,
		Title:      title,
		Summary:    "",
		Notes:      "",
		Attributes: map[string]string{},
		StoreID:    "",
		Category:   "",
		Cost:       0.0,
		Ceiling:    0.0,
		Status:     DemandTemplateStatusPlanned,
	}
}

// DemandTemplateModifier is one step of the demand template calculation.
type DemandTemplateModifier interface {
	Describe() string
	Adjust(item *DemandTemplate, value float64) float64
}

type RoundingDemandTemplateAdjuster struct {
	Step float64
}

var _ DemandTemplateModifier = (*RoundingDemandTemplateAdjuster)(nil)

func (r *RoundingDemandTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandTemplateAdjuster) Adjust(item *DemandTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapDemandTemplateAdjuster struct {
	Cap float64
}

var _ DemandTemplateModifier = (*CapDemandTemplateAdjuster)(nil)

func (c *CapDemandTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandTemplateAdjuster) Adjust(item *DemandTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedDemandTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandTemplateModifier = (*FlaggedDemandTemplateAdjuster)(nil)

func (f *FlaggedDemandTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandTemplateAdjuster) Adjust(item *DemandTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DemandTemplateEngine runs the demand template steps in order and keeps a trace of each.
type DemandTemplateEngine struct {
	Steps   []DemandTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandTemplateEngine) Price(item *DemandTemplate) float64 {
	current := item.AdjustedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandTemplateEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandTemplateEngine) EvaluateAll(items []*DemandTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandTemplateEngine(flagsValue *flags.Registry) *DemandTemplateEngine {
	return &DemandTemplateEngine{
		Steps: []DemandTemplateModifier{
			&RoundingDemandTemplateAdjuster{Step: 0.5},
			&CapDemandTemplateAdjuster{Cap: 40438.0},
			&FlaggedDemandTemplateAdjuster{Flags: flagsValue, Flag: "demand-template-seasonal", Percent: 7.6},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 74137.6,
	}
}

// DemandTemplateReport totals of demand templates by category.
type DemandTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandTemplateReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDemandTemplateReport(title string, items []*DemandTemplate, clockValue clock.Clock) *DemandTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &DemandTemplateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeDemandTemplate runs the default retry policy against a probe that succeeds late.
func ProbeDemandTemplate() int {
	policy := retry.DefaultPolicy("demand-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyDemandTemplate names the band a demand template score falls in.
func ClassifyDemandTemplate(score float64) string {
	if score < 8.9 {
		return "critical"
	}
	if score < 25.6 {
		return "low"
	}
	if score < 54.9 {
		return "elevated"
	}
	return "high"
}
