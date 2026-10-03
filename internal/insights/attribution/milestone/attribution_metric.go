package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionMetricStatus where a attribution metric is in its life cycle.
type AttributionMetricStatus string

const (
	AttributionMetricStatusNew     AttributionMetricStatus = "new"
	AttributionMetricStatusQueued  AttributionMetricStatus = "queued"
	AttributionMetricStatusRunning AttributionMetricStatus = "running"
	AttributionMetricStatusDone    AttributionMetricStatus = "done"
	AttributionMetricStatusFailed  AttributionMetricStatus = "failed"
)

// AttributionMetric is the record of a attribution metric and its current status.
type AttributionMetric struct {
	Code       string
	Title      string
	ShelfCode  string
	MarginRate float64
	BasketSize int
	Segment    string
	Weight     float64
	Pinned     bool
	Status     AttributionMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionMetric) IsTerminal() bool {
	switch a.Status {
	case AttributionMetricStatusFailed:
		return true
	}
	return false
}

func (a *AttributionMetric) CanMoveTo(next AttributionMetricStatus) bool {
	switch a.Status {
	case AttributionMetricStatusNew:
		switch next {
		case AttributionMetricStatusDone, AttributionMetricStatusFailed:
			return true
		}
		return false
	case AttributionMetricStatusQueued:
		switch next {
		case AttributionMetricStatusDone, AttributionMetricStatusFailed:
			return true
		}
		return false
	case AttributionMetricStatusRunning:
		switch next {
		case AttributionMetricStatusDone, AttributionMetricStatusFailed:
			return true
		}
		return false
	case AttributionMetricStatusDone:
		return next == AttributionMetricStatusFailed
	}
	return false
}

func (a *AttributionMetric) MoveTo(next AttributionMetricStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution metric %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionMetric) Label() string {
	return fmt.Sprintf("%v %v", "attribution metric", a.Code)
}

func (a *AttributionMetric) NetLoad() float64 {
	return math.Round((a.MarginRate-a.Weight)*100) / 100
}

func (a *AttributionMetric) Copy() *AttributionMetric {
	return &AttributionMetric{
		Code:       a.Code,
		Title:      a.Title,
		ShelfCode:  a.ShelfCode,
		MarginRate: a.MarginRate,
		BasketSize: a.BasketSize,
		Segment:    a.Segment,
		Weight:     a.Weight,
		Pinned:     a.Pinned,
		Status:     a.Status,
	}
}

func (a *AttributionMetric) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAttributionMetric starts a attribution metric in status new.
func NewAttributionMetric(code string, title string) *AttributionMetric {
	return &AttributionMetric{
		Code:       code,
		Title:      title,
		ShelfCode:  "",
		MarginRate: 0.0,
		BasketSize: 0,
		Segment:    "",
		Weight:     0.0,
		Pinned:     false,
		Status:     AttributionMetricStatusNew,
	}
}

// AttributionMetricRule is a rule a attribution metric must pass. Check returns its problems, or none.
type AttributionMetricRule interface {
	Check(item *AttributionMetric) []string
}

type AttributionMetricTitleLengthRule struct {
	MaxLength int
}

var _ AttributionMetricRule = (*AttributionMetricTitleLengthRule)(nil)

func (a *AttributionMetricTitleLengthRule) Check(item *AttributionMetric) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionMetricCodePrefixRule struct {
	Prefix string
}

var _ AttributionMetricRule = (*AttributionMetricCodePrefixRule)(nil)

func (a *AttributionMetricCodePrefixRule) Check(item *AttributionMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AttributionMetricSegmentLengthRule struct {
	MaxLength int
}

var _ AttributionMetricRule = (*AttributionMetricSegmentLengthRule)(nil)

func (a *AttributionMetricSegmentLengthRule) Check(item *AttributionMetric) []string {
	size := len(item.Segment)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionMetricBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ AttributionMetricRule = (*AttributionMetricBasketSizeRangeRule)(nil)

func (a *AttributionMetricBasketSizeRangeRule) Check(item *AttributionMetric) []string {
	value := item.BasketSize
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionMetricAllowedSegmentRule struct {
	Allowed []string
}

var _ AttributionMetricRule = (*AttributionMetricAllowedSegmentRule)(nil)

func (a *AttributionMetricAllowedSegmentRule) Check(item *AttributionMetric) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is below minimum", item.Segment)}
	}
	return []string{}
}

// AttributionMetricValidator runs every rule of a attribution metric.
type AttributionMetricValidator struct {
	Rules []AttributionMetricRule
}

func (a *AttributionMetricValidator) Validate(item *AttributionMetric) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionMetricValidator) RequireValid(item *AttributionMetric) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionMetricValidator) ValidateAll(items []*AttributionMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionMetricValidator() *AttributionMetricValidator {
	return &AttributionMetricValidator{
		Rules: []AttributionMetricRule{
			&AttributionMetricTitleLengthRule{MaxLength: 80},
			&AttributionMetricCodePrefixRule{Prefix: "OPS"},
			&AttributionMetricSegmentLengthRule{MaxLength: 16},
			&AttributionMetricBasketSizeRangeRule{Min: 1000, Max: 3600},
			&AttributionMetricAllowedSegmentRule{Allowed: []string{"weighted"}},
		},
	}
}

// AttributionMetricView how screens and exports show a attribution metric.
type AttributionMetricView struct {
	Code        string
	Title       string
	ShelfCode   string
	MarginRate  string
	BasketSize  string
	SegmentText string
	Weight      string
	PinnedText  string
	StatusLabel string
}

func ToAttributionMetricView(item *AttributionMetric) *AttributionMetricView {
	return &AttributionMetricView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 40),
		ShelfCode:   item.ShelfCode,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		BasketSize:  strconv.Itoa(item.BasketSize),
		SegmentText: item.Segment,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionMetricViews(items []*AttributionMetric) []*AttributionMetricView {
	views := []*AttributionMetricView{}
	for _, item := range items {
		views = append(views, ToAttributionMetricView(item))
	}
	return views
}

func SumAttributionMetricView(view *AttributionMetricView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedMarginRate + float64(parsedBasketSize) + parsedWeight, nil
}

// AttributionMetricReport totals of attribution metrics by segment.
type AttributionMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionMetricReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAttributionMetricReport(title string, items []*AttributionMetric, clockValue clock.Clock) *AttributionMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &AttributionMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AttributionMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyAttributionMetric names the band a attribution metric score falls in.
func ClassifyAttributionMetric(score float64) string {
	if score < 58.3 {
		return "low"
	}
	if score < 80.3 {
		return "medium"
	}
	return "high"
}
