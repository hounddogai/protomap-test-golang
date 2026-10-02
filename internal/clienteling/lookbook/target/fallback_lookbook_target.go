package target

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

// FallbackLookbookTargetStatus where a fallback lookbook target is in its life cycle.
type FallbackLookbookTargetStatus string

const (
	FallbackLookbookTargetStatusDraft     FallbackLookbookTargetStatus = "draft"
	FallbackLookbookTargetStatusPending   FallbackLookbookTargetStatus = "pending"
	FallbackLookbookTargetStatusActive    FallbackLookbookTargetStatus = "active"
	FallbackLookbookTargetStatusSuspended FallbackLookbookTargetStatus = "suspended"
	FallbackLookbookTargetStatusClosed    FallbackLookbookTargetStatus = "closed"
)

// FallbackLookbookTarget is one fallback lookbook target, with what the planners need to act on it.
type FallbackLookbookTarget struct {
	Code       string
	Name       string
	Label      string
	Revision   int
	Brand      string
	BasketSize int
	Active     bool
	Status     FallbackLookbookTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackLookbookTarget) IsTerminal() bool {
	switch f.Status {
	case FallbackLookbookTargetStatusClosed:
		return true
	}
	return false
}

func (f *FallbackLookbookTarget) CanMoveTo(next FallbackLookbookTargetStatus) bool {
	switch f.Status {
	case FallbackLookbookTargetStatusDraft:
		return next == FallbackLookbookTargetStatusPending || next == FallbackLookbookTargetStatusClosed
	case FallbackLookbookTargetStatusPending:
		switch next {
		case FallbackLookbookTargetStatusClosed:
			return true
		}
		return false
	case FallbackLookbookTargetStatusActive:
		switch next {
		case FallbackLookbookTargetStatusSuspended, FallbackLookbookTargetStatusClosed:
			return true
		}
		return false
	case FallbackLookbookTargetStatusSuspended:
		switch next {
		case FallbackLookbookTargetStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackLookbookTarget) MoveTo(next FallbackLookbookTargetStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback lookbook target %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FallbackLookbookTarget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FallbackLookbookTarget) ProjectedVolume() float64 {
	return math.Round((float64(f.BasketSize)+float64(f.Revision))*100) / 100
}

func (f *FallbackLookbookTarget) Copy() *FallbackLookbookTarget {
	return &FallbackLookbookTarget{
		Code:       f.Code,
		Name:       f.Name,
		Label:      f.Label,
		Revision:   f.Revision,
		Brand:      f.Brand,
		BasketSize: f.BasketSize,
		Active:     f.Active,
		Status:     f.Status,
	}
}

func (f *FallbackLookbookTarget) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackLookbookTarget starts a fallback lookbook target in status draft.
func NewFallbackLookbookTarget(code string, name string) *FallbackLookbookTarget {
	return &FallbackLookbookTarget{
		Code:       code,
		Name:       name,
		Label:      "",
		Revision:   0,
		Brand:      "",
		BasketSize: 0,
		Active:     false,
		Status:     FallbackLookbookTargetStatusDraft,
	}
}

// FallbackLookbookTargetStep is one step of the fallback lookbook target calculation.
type FallbackLookbookTargetStep interface {
	Describe() string
	Adjust(item *FallbackLookbookTarget, value float64) float64
}

type FallbackLookbookTargetBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ FallbackLookbookTargetStep = (*FallbackLookbookTargetBasketSizeOffsetAdjuster)(nil)

func (f *FallbackLookbookTargetBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", f.Weight)
}

func (f *FallbackLookbookTargetBasketSizeOffsetAdjuster) Adjust(item *FallbackLookbookTarget, value float64) float64 {
	return value + float64(item.BasketSize)*f.Weight
}

type NameFallbackLookbookTargetAdjuster struct {
	Factors map[string]float64
}

var _ FallbackLookbookTargetStep = (*NameFallbackLookbookTargetAdjuster)(nil)

func (n *NameFallbackLookbookTargetAdjuster) Describe() string {
	return "by name"
}

func (n *NameFallbackLookbookTargetAdjuster) Adjust(item *FallbackLookbookTarget, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFallbackLookbookTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackLookbookTargetStep = (*TieredFallbackLookbookTargetAdjuster)(nil)

func (tflta *TieredFallbackLookbookTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tflta.Bounds))
}

func (tflta *TieredFallbackLookbookTargetAdjuster) Adjust(item *FallbackLookbookTarget, value float64) float64 {
	for index := range len(tflta.Bounds) {
		if value <= tflta.Bounds[index] && index < len(tflta.Rates) {
			return value * tflta.Rates[index]
		}
	}
	return value
}

type MinimumFallbackLookbookTargetAdjuster struct {
	Minimum float64
}

var _ FallbackLookbookTargetStep = (*MinimumFallbackLookbookTargetAdjuster)(nil)

func (m *MinimumFallbackLookbookTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackLookbookTargetAdjuster) Adjust(item *FallbackLookbookTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedFallbackLookbookTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackLookbookTargetStep = (*FlaggedFallbackLookbookTargetAdjuster)(nil)

func (f *FlaggedFallbackLookbookTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackLookbookTargetAdjuster) Adjust(item *FallbackLookbookTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFallbackLookbookTargetAdjuster struct {
	Step float64
}

var _ FallbackLookbookTargetStep = (*RoundingFallbackLookbookTargetAdjuster)(nil)

func (r *RoundingFallbackLookbookTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackLookbookTargetAdjuster) Adjust(item *FallbackLookbookTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FallbackLookbookTargetEngine runs the fallback lookbook target steps in order and keeps a trace of each.
type FallbackLookbookTargetEngine struct {
	Steps   []FallbackLookbookTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackLookbookTargetEngine) Run(item *FallbackLookbookTarget) float64 {
	current := item.ProjectedVolume()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackLookbookTargetEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackLookbookTargetEngine) EvaluateAll(items []*FallbackLookbookTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackLookbookTargetEngine(flagsValue *flags.Registry) *FallbackLookbookTargetEngine {
	return &FallbackLookbookTargetEngine{
		Steps: []FallbackLookbookTargetStep{
			&FallbackLookbookTargetBasketSizeOffsetAdjuster{Weight: 0.41},
			&NameFallbackLookbookTargetAdjuster{Factors: map[string]float64{"west": 0.86, "online": 1.36}},
			&TieredFallbackLookbookTargetAdjuster{
				Bounds: []float64{5956.0, 7507.0, 7551.0, 9983.0},
				Rates:  []float64{0.91, 0.98, 1.09, 1.01},
			},
			&MinimumFallbackLookbookTargetAdjuster{Minimum: 40.8},
			&FlaggedFallbackLookbookTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-lookbook-target-lenient",
				Percent: -4.8,
			},
			&RoundingFallbackLookbookTargetAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 15354.8,
	}
}

// FallbackLookbookTargetView how screens and exports show a fallback lookbook target.
type FallbackLookbookTargetView struct {
	Code        string
	NameText    string
	Label       string
	Revision    string
	Brand       string
	BasketSize  string
	Active      string
	StatusLabel string
}

func ToFallbackLookbookTargetView(item *FallbackLookbookTarget) *FallbackLookbookTargetView {
	return &FallbackLookbookTargetView{
		Code:        item.Code,
		NameText:    item.Name,
		Label:       text.Truncate(item.Label, 64),
		Revision:    strconv.Itoa(item.Revision),
		Brand:       item.Brand,
		BasketSize:  strconv.Itoa(item.BasketSize),
		Active:      fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackLookbookTargetViews(items []*FallbackLookbookTarget) []*FallbackLookbookTargetView {
	views := []*FallbackLookbookTargetView{}
	for _, item := range items {
		views = append(views, ToFallbackLookbookTargetView(item))
	}
	return views
}

func SumFallbackLookbookTargetView(view *FallbackLookbookTargetView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedRevision) + float64(parsedBasketSize), nil
}

// FallbackLookbookTargetReport totals of fallback lookbook targets by name.
type FallbackLookbookTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackLookbookTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackLookbookTargetReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackLookbookTargetReport(title string, items []*FallbackLookbookTarget, clockValue clock.Clock) *FallbackLookbookTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &FallbackLookbookTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeFallbackLookbookTargetCode puts a fallback lookbook target code in its canonical FLT- form.
func NormalizeFallbackLookbookTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FLT-") {
		return clean
	}
	return fmt.Sprintf("FLT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyFallbackLookbookTarget names the band a fallback lookbook target score falls in.
func ClassifyFallbackLookbookTarget(score float64) string {
	if score < 25.0 {
		return "critical"
	}
	if score < 43.6 {
		return "high"
	}
	if score < 60.4 {
		return "ok"
	}
	if score < 76.5 {
		return "elevated"
	}
	return "low"
}

func FallbackLookbookTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FallbackLookbookTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
