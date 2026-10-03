package threshold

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

// DisputeCheckpointStatus where a dispute checkpoint is in its life cycle.
type DisputeCheckpointStatus string

const (
	DisputeCheckpointStatusPlanned    DisputeCheckpointStatus = "planned"
	DisputeCheckpointStatusScheduled  DisputeCheckpointStatus = "scheduled"
	DisputeCheckpointStatusInProgress DisputeCheckpointStatus = "in_progress"
	DisputeCheckpointStatusCompleted  DisputeCheckpointStatus = "completed"
	DisputeCheckpointStatusCancelled  DisputeCheckpointStatus = "cancelled"
)

// DisputeCheckpoint is a dispute checkpoint as the dispute team keeps it.
type DisputeCheckpoint struct {
	Code         string
	Label        string
	Tags         []string
	ShelfCode    string
	FloorValue   float64
	Retries      int
	TaxCode      string
	Rate         float64
	LeadTimeDays int
	PackSize     int
	Threshold    float64
	Status       DisputeCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeCheckpoint) IsTerminal() bool {
	switch d.Status {
	case DisputeCheckpointStatusCancelled:
		return true
	}
	return false
}

func (d *DisputeCheckpoint) CanMoveTo(next DisputeCheckpointStatus) bool {
	switch d.Status {
	case DisputeCheckpointStatusPlanned:
		return next == DisputeCheckpointStatusScheduled
	case DisputeCheckpointStatusScheduled:
		return next == DisputeCheckpointStatusInProgress
	case DisputeCheckpointStatusInProgress:
		return next == DisputeCheckpointStatusCompleted
	case DisputeCheckpointStatusCompleted:
		return next == DisputeCheckpointStatusCancelled
	}
	return false
}

func (d *DisputeCheckpoint) MoveTo(next DisputeCheckpointStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute checkpoint %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DisputeCheckpoint) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DisputeCheckpoint) NetValue() float64 {
	return math.Round((float64(d.Retries)-float64(d.PackSize))*100) / 100
}

func (d *DisputeCheckpoint) Copy() *DisputeCheckpoint {
	return &DisputeCheckpoint{
		Code:         d.Code,
		Label:        d.Label,
		Tags:         d.Tags,
		ShelfCode:    d.ShelfCode,
		FloorValue:   d.FloorValue,
		Retries:      d.Retries,
		TaxCode:      d.TaxCode,
		Rate:         d.Rate,
		LeadTimeDays: d.LeadTimeDays,
		PackSize:     d.PackSize,
		Threshold:    d.Threshold,
		Status:       d.Status,
	}
}

func (d *DisputeCheckpoint) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDisputeCheckpoint starts a dispute checkpoint in status planned.
func NewDisputeCheckpoint(code string, label string) *DisputeCheckpoint {
	return &DisputeCheckpoint{
		Code:         code,
		Label:        label,
		Tags:         []string{},
		ShelfCode:    "",
		FloorValue:   0.0,
		Retries:      0,
		TaxCode:      "",
		Rate:         0.0,
		LeadTimeDays: 0,
		PackSize:     0,
		Threshold:    0.0,
		Status:       DisputeCheckpointStatusPlanned,
	}
}

// DisputeCheckpointAdjuster is one step of the dispute checkpoint calculation.
type DisputeCheckpointAdjuster interface {
	Describe() string
	Adjust(item *DisputeCheckpoint, value float64) float64
}

type DisputeCheckpointThresholdOffsetAdjuster struct {
	Weight float64
}

var _ DisputeCheckpointAdjuster = (*DisputeCheckpointThresholdOffsetAdjuster)(nil)

func (d *DisputeCheckpointThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", d.Weight)
}

func (d *DisputeCheckpointThresholdOffsetAdjuster) Adjust(item *DisputeCheckpoint, value float64) float64 {
	return value + item.Threshold*d.Weight
}

type PercentDisputeCheckpointAdjuster struct {
	Percent float64
}

var _ DisputeCheckpointAdjuster = (*PercentDisputeCheckpointAdjuster)(nil)

func (p *PercentDisputeCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeCheckpointAdjuster) Adjust(item *DisputeCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDisputeCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeCheckpointAdjuster = (*FlaggedDisputeCheckpointAdjuster)(nil)

func (f *FlaggedDisputeCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeCheckpointAdjuster) Adjust(item *DisputeCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDisputeCheckpointAdjuster struct {
	Cap float64
}

var _ DisputeCheckpointAdjuster = (*CapDisputeCheckpointAdjuster)(nil)

func (c *CapDisputeCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeCheckpointAdjuster) Adjust(item *DisputeCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDisputeCheckpointAdjuster struct {
	Minimum float64
}

var _ DisputeCheckpointAdjuster = (*MinimumDisputeCheckpointAdjuster)(nil)

func (m *MinimumDisputeCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDisputeCheckpointAdjuster) Adjust(item *DisputeCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingDisputeCheckpointAdjuster struct {
	Step float64
}

var _ DisputeCheckpointAdjuster = (*RoundingDisputeCheckpointAdjuster)(nil)

func (r *RoundingDisputeCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeCheckpointAdjuster) Adjust(item *DisputeCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DisputeCheckpointEngine runs the dispute checkpoint steps in order and keeps a trace of each.
type DisputeCheckpointEngine struct {
	Steps   []DisputeCheckpointAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeCheckpointEngine) Compute(item *DisputeCheckpoint) float64 {
	current := item.NetValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeCheckpointEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeCheckpointEngine) EvaluateAll(items []*DisputeCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDisputeCheckpointEngine(flagsValue *flags.Registry) *DisputeCheckpointEngine {
	return &DisputeCheckpointEngine{
		Steps: []DisputeCheckpointAdjuster{
			&DisputeCheckpointThresholdOffsetAdjuster{Weight: 0.38},
			&PercentDisputeCheckpointAdjuster{Percent: -11.5},
			&FlaggedDisputeCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "dispute-checkpoint-fallback",
				Percent: -8.4,
			},
			&CapDisputeCheckpointAdjuster{Cap: 22733.0},
			&MinimumDisputeCheckpointAdjuster{Minimum: 39.4},
			&RoundingDisputeCheckpointAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 82081.5,
	}
}

// DisputeCheckpointView how screens and exports show a dispute checkpoint.
type DisputeCheckpointView struct {
	Code         string
	Label        string
	ShelfCode    string
	FloorValue   string
	Retries      string
	TaxCodeText  string
	Rate         string
	LeadTimeDays string
	PackSize     string
	Threshold    string
	StatusLabel  string
}

func ToDisputeCheckpointView(item *DisputeCheckpoint) *DisputeCheckpointView {
	return &DisputeCheckpointView{
		Code:         item.Code,
		Label:        item.Label,
		ShelfCode:    item.ShelfCode,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Retries:      strconv.Itoa(item.Retries),
		TaxCodeText:  item.TaxCode,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		PackSize:     strconv.Itoa(item.PackSize),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeCheckpointViews(items []*DisputeCheckpoint) []*DisputeCheckpointView {
	views := []*DisputeCheckpointView{}
	for _, item := range items {
		views = append(views, ToDisputeCheckpointView(item))
	}
	return views
}

func SumDisputeCheckpointView(view *DisputeCheckpointView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedFloorValue + float64(parsedRetries) + parsedRate, nil
}

// DisputeCheckpointReport totals of dispute checkpoints by label.
type DisputeCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeCheckpointReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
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

func BuildDisputeCheckpointReport(title string, items []*DisputeCheckpoint, clockValue clock.Clock) *DisputeCheckpointReport {
	groups := collections.GroupBy(items, func(entry *DisputeCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeCheckpoint) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DisputeCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.15
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DisputeCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeDisputeCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeDisputeCheckpoint() int {
	policy := retry.DefaultPolicy("dispute-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
