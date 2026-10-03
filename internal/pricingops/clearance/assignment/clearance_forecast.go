package assignment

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

// ClearanceForecastStatus where a clearance forecast is in its life cycle.
type ClearanceForecastStatus string

const (
	ClearanceForecastStatusCreated   ClearanceForecastStatus = "created"
	ClearanceForecastStatusValidated ClearanceForecastStatus = "validated"
	ClearanceForecastStatusPublished ClearanceForecastStatus = "published"
	ClearanceForecastStatusRetired   ClearanceForecastStatus = "retired"
)

// ClearanceForecast is the record of a clearance forecast and its current status.
type ClearanceForecast struct {
	Code       string
	Name       string
	Archived   bool
	Channel    string
	Sequence   int
	Minimum    float64
	Margin     float64
	Summary    string
	WindowDays int
	Status     ClearanceForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceForecast) IsTerminal() bool {
	switch c.Status {
	case ClearanceForecastStatusRetired:
		return true
	}
	return false
}

func (c *ClearanceForecast) CanMoveTo(next ClearanceForecastStatus) bool {
	switch c.Status {
	case ClearanceForecastStatusCreated:
		return next == ClearanceForecastStatusValidated || next == ClearanceForecastStatusPublished
	case ClearanceForecastStatusValidated:
		return next == ClearanceForecastStatusPublished
	case ClearanceForecastStatusPublished:
		switch next {
		case ClearanceForecastStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceForecast) MoveTo(next ClearanceForecastStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance forecast %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceForecast) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *ClearanceForecast) NetVolume() float64 {
	return math.Round((float64(c.Sequence)+c.Margin)*100) / 100
}

func (c *ClearanceForecast) Copy() *ClearanceForecast {
	return &ClearanceForecast{
		Code:       c.Code,
		Name:       c.Name,
		Archived:   c.Archived,
		Channel:    c.Channel,
		Sequence:   c.Sequence,
		Minimum:    c.Minimum,
		Margin:     c.Margin,
		Summary:    c.Summary,
		WindowDays: c.WindowDays,
		Status:     c.Status,
	}
}

func (c *ClearanceForecast) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewClearanceForecast starts a clearance forecast in status created.
func NewClearanceForecast(code string, name string) *ClearanceForecast {
	return &ClearanceForecast{
		Code:       code,
		Name:       name,
		Archived:   false,
		Channel:    "",
		Sequence:   0,
		Minimum:    0.0,
		Margin:     0.0,
		Summary:    "",
		WindowDays: 0,
		Status:     ClearanceForecastStatusCreated,
	}
}

// ClearanceForecastRule is a rule a clearance forecast must pass. Check returns its problems, or none.
type ClearanceForecastRule interface {
	Check(item *ClearanceForecast) []string
}

type ClearanceForecastChannelLengthRule struct {
	MaxLength int
}

var _ ClearanceForecastRule = (*ClearanceForecastChannelLengthRule)(nil)

func (c *ClearanceForecastChannelLengthRule) Check(item *ClearanceForecast) []string {
	size := len(item.Channel)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceForecastMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ClearanceForecastRule = (*ClearanceForecastMarginRangeRule)(nil)

func (c *ClearanceForecastMarginRangeRule) Check(item *ClearanceForecast) []string {
	value := item.Margin
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, c.Max))
	}
	return problems
}

type ClearanceForecastCodePrefixRule struct {
	Prefix string
}

var _ ClearanceForecastRule = (*ClearanceForecastCodePrefixRule)(nil)

func (c *ClearanceForecastCodePrefixRule) Check(item *ClearanceForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClearanceForecastValidator runs every rule of a clearance forecast.
type ClearanceForecastValidator struct {
	Rules []ClearanceForecastRule
}

func (c *ClearanceForecastValidator) Validate(item *ClearanceForecast) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceForecastValidator) RequireValid(item *ClearanceForecast) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceForecastValidator) ValidateAll(items []*ClearanceForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceForecastValidator() *ClearanceForecastValidator {
	return &ClearanceForecastValidator{
		Rules: []ClearanceForecastRule{
			&ClearanceForecastChannelLengthRule{MaxLength: 64},
			&ClearanceForecastMarginRangeRule{Min: 0.1, Max: 3853.6},
			&ClearanceForecastCodePrefixRule{Prefix: "X"},
		},
	}
}

// ClearanceForecastStep is one step of the clearance forecast calculation.
type ClearanceForecastStep interface {
	Describe() string
	Adjust(item *ClearanceForecast, value float64) float64
}

type ClearanceForecastMinimumOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceForecastStep = (*ClearanceForecastMinimumOffsetAdjuster)(nil)

func (c *ClearanceForecastMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", c.Weight)
}

func (c *ClearanceForecastMinimumOffsetAdjuster) Adjust(item *ClearanceForecast, value float64) float64 {
	return value + item.Minimum*c.Weight
}

type CapClearanceForecastAdjuster struct {
	Cap float64
}

var _ ClearanceForecastStep = (*CapClearanceForecastAdjuster)(nil)

func (c *CapClearanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceForecastAdjuster) Adjust(item *ClearanceForecast, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumClearanceForecastAdjuster struct {
	Minimum float64
}

var _ ClearanceForecastStep = (*MinimumClearanceForecastAdjuster)(nil)

func (m *MinimumClearanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearanceForecastAdjuster) Adjust(item *ClearanceForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedClearanceForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceForecastStep = (*FlaggedClearanceForecastAdjuster)(nil)

func (f *FlaggedClearanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceForecastAdjuster) Adjust(item *ClearanceForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ClearanceForecastEngine runs the clearance forecast steps in order and keeps a trace of each.
type ClearanceForecastEngine struct {
	Steps   []ClearanceForecastStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceForecastEngine) Price(item *ClearanceForecast) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceForecastEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceForecastEngine) EvaluateAll(items []*ClearanceForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClearanceForecastEngine(flagsValue *flags.Registry) *ClearanceForecastEngine {
	return &ClearanceForecastEngine{
		Steps: []ClearanceForecastStep{
			&ClearanceForecastMinimumOffsetAdjuster{Weight: 1.31},
			&CapClearanceForecastAdjuster{Cap: 8121.0},
			&MinimumClearanceForecastAdjuster{Minimum: 4.3},
			&FlaggedClearanceForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-forecast-rolling",
				Percent: 2.7,
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 12837.8,
	}
}

// ClearanceForecastView how screens and exports show a clearance forecast.
type ClearanceForecastView struct {
	Code         string
	Name         string
	ArchivedText string
	ChannelText  string
	Sequence     string
	Minimum      string
	Margin       string
	Summary      string
	WindowDays   string
	StatusLabel  string
}

func ToClearanceForecastView(item *ClearanceForecast) *ClearanceForecastView {
	return &ClearanceForecastView{
		Code:         item.Code,
		Name:         item.Name,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		ChannelText:  text.Truncate(item.Channel, 80),
		Sequence:     strconv.Itoa(item.Sequence),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Summary:      item.Summary,
		WindowDays:   strconv.Itoa(item.WindowDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceForecastViews(items []*ClearanceForecast) []*ClearanceForecastView {
	views := []*ClearanceForecastView{}
	for _, item := range items {
		views = append(views, ToClearanceForecastView(item))
	}
	return views
}

func SumClearanceForecastView(view *ClearanceForecastView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedSequence) + parsedMinimum + parsedMargin, nil
}

// ClearanceForecastReport totals of clearance forecasts by channel.
type ClearanceForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceForecastReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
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

func BuildClearanceForecastReport(title string, items []*ClearanceForecast, clockValue clock.Clock) *ClearanceForecastReport {
	groups := collections.GroupBy(items, func(entry *ClearanceForecast) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceForecast) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ClearanceForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ClearanceForecastBudgetFit counts how many amounts fit in a budget of 44520.0, in order.
func ClearanceForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44520.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyClearanceForecast names the band a clearance forecast score falls in.
func ClassifyClearanceForecast(score float64) string {
	if score < 1.7 {
		return "watch"
	}
	if score < 52.2 {
		return "elevated"
	}
	if score < 69.6 {
		return "medium"
	}
	if score < 80.9 {
		return "ok"
	}
	return "critical"
}

func ClearanceForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
