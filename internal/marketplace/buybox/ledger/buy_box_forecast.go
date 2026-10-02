package ledger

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

// BuyBoxForecastStatus where a buy box forecast is in its life cycle.
type BuyBoxForecastStatus string

const (
	BuyBoxForecastStatusPlanned    BuyBoxForecastStatus = "planned"
	BuyBoxForecastStatusScheduled  BuyBoxForecastStatus = "scheduled"
	BuyBoxForecastStatusInProgress BuyBoxForecastStatus = "in_progress"
	BuyBoxForecastStatusCompleted  BuyBoxForecastStatus = "completed"
	BuyBoxForecastStatusCancelled  BuyBoxForecastStatus = "cancelled"
)

// BuyBoxForecast is one buy box forecast, with what the planners need to act on it.
type BuyBoxForecast struct {
	Code      string
	Title     string
	Ratio     float64
	Attempts  int
	Region    string
	Name      string
	StoreID   string
	Timezone  string
	ListPrice float64
	Status    BuyBoxForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxForecast) IsTerminal() bool {
	switch b.Status {
	case BuyBoxForecastStatusCancelled:
		return true
	}
	return false
}

func (b *BuyBoxForecast) CanMoveTo(next BuyBoxForecastStatus) bool {
	switch b.Status {
	case BuyBoxForecastStatusPlanned:
		switch next {
		case BuyBoxForecastStatusCompleted:
			return true
		}
		return false
	case BuyBoxForecastStatusScheduled:
		switch next {
		case BuyBoxForecastStatusInProgress:
			return true
		}
		return false
	case BuyBoxForecastStatusInProgress:
		switch next {
		case BuyBoxForecastStatusCompleted:
			return true
		}
		return false
	case BuyBoxForecastStatusCompleted:
		return next == BuyBoxForecastStatusCancelled
	}
	return false
}

func (b *BuyBoxForecast) MoveTo(next BuyBoxForecastStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box forecast %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxForecast) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BuyBoxForecast) ProjectedValue() float64 {
	return math.Round((float64(b.Attempts)-b.ListPrice)*100) / 100
}

func (b *BuyBoxForecast) Copy() *BuyBoxForecast {
	return &BuyBoxForecast{
		Code:      b.Code,
		Title:     b.Title,
		Ratio:     b.Ratio,
		Attempts:  b.Attempts,
		Region:    b.Region,
		Name:      b.Name,
		StoreID:   b.StoreID,
		Timezone:  b.Timezone,
		ListPrice: b.ListPrice,
		Status:    b.Status,
	}
}

func (b *BuyBoxForecast) GroupKey() string {
	return text.Normalize(b.Region)
}

// NewBuyBoxForecast starts a buy box forecast in status planned.
func NewBuyBoxForecast(code string, title string) *BuyBoxForecast {
	return &BuyBoxForecast{
		Code:      code,
		Title:     title,
		Ratio:     0.0,
		Attempts:  0,
		Region:    "",
		Name:      "",
		StoreID:   "",
		Timezone:  "",
		ListPrice: 0.0,
		Status:    BuyBoxForecastStatusPlanned,
	}
}

// BuyBoxForecastAdjuster is one step of the buy box forecast calculation.
type BuyBoxForecastAdjuster interface {
	Describe() string
	Adjust(item *BuyBoxForecast, value float64) float64
}

type BuyBoxForecastRatioOffsetAdjuster struct {
	Weight float64
}

var _ BuyBoxForecastAdjuster = (*BuyBoxForecastRatioOffsetAdjuster)(nil)

func (b *BuyBoxForecastRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", b.Weight)
}

func (b *BuyBoxForecastRatioOffsetAdjuster) Adjust(item *BuyBoxForecast, value float64) float64 {
	return value + item.Ratio*b.Weight
}

type MinimumBuyBoxForecastAdjuster struct {
	Minimum float64
}

var _ BuyBoxForecastAdjuster = (*MinimumBuyBoxForecastAdjuster)(nil)

func (m *MinimumBuyBoxForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxForecastAdjuster) Adjust(item *BuyBoxForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapBuyBoxForecastAdjuster struct {
	Cap float64
}

var _ BuyBoxForecastAdjuster = (*CapBuyBoxForecastAdjuster)(nil)

func (c *CapBuyBoxForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBuyBoxForecastAdjuster) Adjust(item *BuyBoxForecast, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedBuyBoxForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxForecastAdjuster = (*FlaggedBuyBoxForecastAdjuster)(nil)

func (f *FlaggedBuyBoxForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxForecastAdjuster) Adjust(item *BuyBoxForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// BuyBoxForecastEngine runs the buy box forecast steps in order and keeps a trace of each.
type BuyBoxForecastEngine struct {
	Steps   []BuyBoxForecastAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxForecastEngine) Price(item *BuyBoxForecast) float64 {
	current := item.ProjectedValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxForecastEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxForecastEngine) EvaluateAll(items []*BuyBoxForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBuyBoxForecastEngine(flagsValue *flags.Registry) *BuyBoxForecastEngine {
	return &BuyBoxForecastEngine{
		Steps: []BuyBoxForecastAdjuster{
			&BuyBoxForecastRatioOffsetAdjuster{Weight: 0.69},
			&MinimumBuyBoxForecastAdjuster{Minimum: 4.9},
			&CapBuyBoxForecastAdjuster{Cap: 1554.0},
			&FlaggedBuyBoxForecastAdjuster{Flags: flagsValue, Flag: "buy-box-forecast-weighted", Percent: -3.4},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 66877.0,
	}
}

// BuyBoxForecastView how screens and exports show a buy box forecast.
type BuyBoxForecastView struct {
	CodeText    string
	Title       string
	Ratio       string
	Attempts    string
	Region      string
	Name        string
	StoreID     string
	Timezone    string
	ListPrice   string
	StatusLabel string
}

func ToBuyBoxForecastView(item *BuyBoxForecast) *BuyBoxForecastView {
	return &BuyBoxForecastView{
		CodeText:    item.Code,
		Title:       text.Truncate(item.Title, 40),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		Region:      text.Truncate(item.Region, 80),
		Name:        item.Name,
		StoreID:     item.StoreID,
		Timezone:    item.Timezone,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxForecastViews(items []*BuyBoxForecast) []*BuyBoxForecastView {
	views := []*BuyBoxForecastView{}
	for _, item := range items {
		views = append(views, ToBuyBoxForecastView(item))
	}
	return views
}

func SumBuyBoxForecastView(view *BuyBoxForecastView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedRatio + float64(parsedAttempts) + parsedListPrice, nil
}

// BuyBoxForecastReport totals of buy box forecasts by region.
type BuyBoxForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxForecastReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxForecastReport(title string, items []*BuyBoxForecast, clockValue clock.Clock) *BuyBoxForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &BuyBoxForecastReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyBuyBoxForecast names the band a buy box forecast score falls in.
func ClassifyBuyBoxForecast(score float64) string {
	if score < 2.0 {
		return "critical"
	}
	if score < 4.9 {
		return "medium"
	}
	if score < 87.6 {
		return "ok"
	}
	return "high"
}

func MergeBuyBoxForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
