package rule

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedMarkdownTargetStatus where a weighted markdown target is in its life cycle.
type WeightedMarkdownTargetStatus string

const (
	WeightedMarkdownTargetStatusPlanned    WeightedMarkdownTargetStatus = "planned"
	WeightedMarkdownTargetStatusScheduled  WeightedMarkdownTargetStatus = "scheduled"
	WeightedMarkdownTargetStatusInProgress WeightedMarkdownTargetStatus = "in_progress"
	WeightedMarkdownTargetStatusCompleted  WeightedMarkdownTargetStatus = "completed"
	WeightedMarkdownTargetStatusCancelled  WeightedMarkdownTargetStatus = "cancelled"
)

// WeightedMarkdownTarget is a weighted markdown target. Its code is unique within a tenant.
type WeightedMarkdownTarget struct {
	Code         string
	Label        string
	ReorderPoint int
	Reviewer     string
	Weight       float64
	Version      int
	Margin       float64
	ListPrice    float64
	Status       WeightedMarkdownTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedMarkdownTarget) IsTerminal() bool {
	switch w.Status {
	case WeightedMarkdownTargetStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedMarkdownTarget) CanMoveTo(next WeightedMarkdownTargetStatus) bool {
	switch w.Status {
	case WeightedMarkdownTargetStatusPlanned:
		return next == WeightedMarkdownTargetStatusScheduled
	case WeightedMarkdownTargetStatusScheduled:
		return next == WeightedMarkdownTargetStatusCompleted
	case WeightedMarkdownTargetStatusInProgress:
		return next == WeightedMarkdownTargetStatusCompleted
	case WeightedMarkdownTargetStatusCompleted:
		switch next {
		case WeightedMarkdownTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedMarkdownTarget) MoveTo(next WeightedMarkdownTargetStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted markdown target %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Version += 1
	return nil
}

func (w *WeightedMarkdownTarget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Label)
}

func (w *WeightedMarkdownTarget) WeightedTotal() float64 {
	return math.Round((float64(w.ReorderPoint)-w.ListPrice)*100) / 100
}

func (w *WeightedMarkdownTarget) Copy() *WeightedMarkdownTarget {
	return &WeightedMarkdownTarget{
		Code:         w.Code,
		Label:        w.Label,
		ReorderPoint: w.ReorderPoint,
		Reviewer:     w.Reviewer,
		Weight:       w.Weight,
		Version:      w.Version,
		Margin:       w.Margin,
		ListPrice:    w.ListPrice,
		Status:       w.Status,
	}
}

func (w *WeightedMarkdownTarget) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWeightedMarkdownTarget starts a weighted markdown target in status planned.
func NewWeightedMarkdownTarget(code string, label string) *WeightedMarkdownTarget {
	return &WeightedMarkdownTarget{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		Reviewer:     "",
		Weight:       0.0,
		Version:      0,
		Margin:       0.0,
		ListPrice:    0.0,
		Status:       WeightedMarkdownTargetStatusPlanned,
	}
}

// WeightedMarkdownTargetAdjuster is one step of the weighted markdown target calculation.
type WeightedMarkdownTargetAdjuster interface {
	Describe() string
	Adjust(item *WeightedMarkdownTarget, value float64) float64
}

type WeightedMarkdownTargetMarginOffsetAdjuster struct {
	Weight float64
}

var _ WeightedMarkdownTargetAdjuster = (*WeightedMarkdownTargetMarginOffsetAdjuster)(nil)

func (w *WeightedMarkdownTargetMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", w.Weight)
}

func (w *WeightedMarkdownTargetMarginOffsetAdjuster) Adjust(item *WeightedMarkdownTarget, value float64) float64 {
	return value + item.Margin*w.Weight
}

type CapWeightedMarkdownTargetAdjuster struct {
	Cap float64
}

var _ WeightedMarkdownTargetAdjuster = (*CapWeightedMarkdownTargetAdjuster)(nil)

func (c *CapWeightedMarkdownTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedMarkdownTargetAdjuster) Adjust(item *WeightedMarkdownTarget, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumWeightedMarkdownTargetAdjuster struct {
	Minimum float64
}

var _ WeightedMarkdownTargetAdjuster = (*MinimumWeightedMarkdownTargetAdjuster)(nil)

func (m *MinimumWeightedMarkdownTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedMarkdownTargetAdjuster) Adjust(item *WeightedMarkdownTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentWeightedMarkdownTargetAdjuster struct {
	Percent float64
}

var _ WeightedMarkdownTargetAdjuster = (*PercentWeightedMarkdownTargetAdjuster)(nil)

func (p *PercentWeightedMarkdownTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedMarkdownTargetAdjuster) Adjust(item *WeightedMarkdownTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredWeightedMarkdownTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedMarkdownTargetAdjuster = (*TieredWeightedMarkdownTargetAdjuster)(nil)

func (twmta *TieredWeightedMarkdownTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twmta.Bounds))
}

func (twmta *TieredWeightedMarkdownTargetAdjuster) Adjust(item *WeightedMarkdownTarget, value float64) float64 {
	for index := range len(twmta.Bounds) {
		if value <= twmta.Bounds[index] && index < len(twmta.Rates) {
			return value * twmta.Rates[index]
		}
	}
	return value
}

// WeightedMarkdownTargetEngine runs the weighted markdown target steps in order and keeps a trace of each.
type WeightedMarkdownTargetEngine struct {
	Steps   []WeightedMarkdownTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedMarkdownTargetEngine) Price(item *WeightedMarkdownTarget) float64 {
	current := item.WeightedTotal()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedMarkdownTargetEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedMarkdownTargetEngine) EvaluateAll(items []*WeightedMarkdownTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedMarkdownTargetEngine() *WeightedMarkdownTargetEngine {
	return &WeightedMarkdownTargetEngine{
		Steps: []WeightedMarkdownTargetAdjuster{
			&WeightedMarkdownTargetMarginOffsetAdjuster{Weight: 0.68},
			&CapWeightedMarkdownTargetAdjuster{Cap: 14966.0},
			&MinimumWeightedMarkdownTargetAdjuster{Minimum: 42.2},
			&PercentWeightedMarkdownTargetAdjuster{Percent: 13.4},
			&TieredWeightedMarkdownTargetAdjuster{
				Bounds: []float64{3087.0, 3168.0},
				Rates:  []float64{0.9, 1.05},
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 54924.0,
	}
}

// WeightedMarkdownTargetView how screens and exports show a weighted markdown target.
type WeightedMarkdownTargetView struct {
	Code             string
	LabelText        string
	ReorderPointText string
	Reviewer         string
	WeightText       string
	Version          string
	Margin           string
	ListPrice        string
	StatusLabel      string
}

func ToWeightedMarkdownTargetView(item *WeightedMarkdownTarget) *WeightedMarkdownTargetView {
	return &WeightedMarkdownTargetView{
		Code:             item.Code,
		LabelText:        item.Label,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Reviewer:         item.Reviewer,
		WeightText:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Version:          strconv.Itoa(item.Version),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedMarkdownTargetViews(items []*WeightedMarkdownTarget) []*WeightedMarkdownTargetView {
	views := []*WeightedMarkdownTargetView{}
	for _, item := range items {
		views = append(views, ToWeightedMarkdownTargetView(item))
	}
	return views
}

func SumWeightedMarkdownTargetView(view *WeightedMarkdownTargetView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedReorderPoint) + parsedWeight + float64(parsedVersion), nil
}

// WeightedMarkdownTargetReport totals of weighted markdown targets by label.
type WeightedMarkdownTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedMarkdownTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedMarkdownTargetReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedMarkdownTargetReport(title string, items []*WeightedMarkdownTarget, clockValue clock.Clock) *WeightedMarkdownTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &WeightedMarkdownTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedMarkdownTargetCode puts a weighted markdown target code in its canonical WMT- form.
func NormalizeWeightedMarkdownTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WMT-") {
		return clean
	}
	return fmt.Sprintf("WMT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWeightedMarkdownTarget runs the default retry policy against a probe that succeeds late.
func ProbeWeightedMarkdownTarget() int {
	policy := retry.DefaultPolicy("weighted-markdown-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeWeightedMarkdownTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
