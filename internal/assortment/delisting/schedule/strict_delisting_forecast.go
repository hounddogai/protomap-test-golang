package schedule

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

// StrictDelistingForecastStatus where a strict delisting forecast is in its life cycle.
type StrictDelistingForecastStatus string

const (
	StrictDelistingForecastStatusProposed  StrictDelistingForecastStatus = "proposed"
	StrictDelistingForecastStatusApproved  StrictDelistingForecastStatus = "approved"
	StrictDelistingForecastStatusRejected  StrictDelistingForecastStatus = "rejected"
	StrictDelistingForecastStatusWithdrawn StrictDelistingForecastStatus = "withdrawn"
)

// StrictDelistingForecast is one strict delisting forecast, with what the planners need to act on it.
type StrictDelistingForecast struct {
	Code       string
	Title      string
	Active     bool
	MarginRate float64
	TaxCode    string
	WindowDays int
	Ratio      float64
	Status     StrictDelistingForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictDelistingForecast) IsTerminal() bool {
	switch s.Status {
	case StrictDelistingForecastStatusWithdrawn:
		return true
	}
	return false
}

func (s *StrictDelistingForecast) CanMoveTo(next StrictDelistingForecastStatus) bool {
	switch s.Status {
	case StrictDelistingForecastStatusProposed:
		switch next {
		case StrictDelistingForecastStatusApproved:
			return true
		}
		return false
	case StrictDelistingForecastStatusApproved:
		return next == StrictDelistingForecastStatusRejected
	case StrictDelistingForecastStatusRejected:
		switch next {
		case StrictDelistingForecastStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *StrictDelistingForecast) MoveTo(next StrictDelistingForecastStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict delisting forecast %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictDelistingForecast) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *StrictDelistingForecast) NetVolume() float64 {
	return math.Round((s.Ratio+float64(s.WindowDays))*100) / 100
}

func (s *StrictDelistingForecast) Copy() *StrictDelistingForecast {
	return &StrictDelistingForecast{
		Code:       s.Code,
		Title:      s.Title,
		Active:     s.Active,
		MarginRate: s.MarginRate,
		TaxCode:    s.TaxCode,
		WindowDays: s.WindowDays,
		Ratio:      s.Ratio,
		Status:     s.Status,
	}
}

func (s *StrictDelistingForecast) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictDelistingForecast starts a strict delisting forecast in status proposed.
func NewStrictDelistingForecast(code string, title string) *StrictDelistingForecast {
	return &StrictDelistingForecast{
		Code:       code,
		Title:      title,
		Active:     false,
		MarginRate: 0.0,
		TaxCode:    "",
		WindowDays: 0,
		Ratio:      0.0,
		Status:     StrictDelistingForecastStatusProposed,
	}
}

// StrictDelistingForecastRule is a rule a strict delisting forecast must pass. Check returns its problems, or
// none.
type StrictDelistingForecastRule interface {
	Check(item *StrictDelistingForecast) []string
}

type StrictDelistingForecastTitleLengthRule struct {
	MaxLength int
}

var _ StrictDelistingForecastRule = (*StrictDelistingForecastTitleLengthRule)(nil)

func (s *StrictDelistingForecastTitleLengthRule) Check(item *StrictDelistingForecast) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictDelistingForecastAllowedTitleRule struct {
	Allowed []string
}

var _ StrictDelistingForecastRule = (*StrictDelistingForecastAllowedTitleRule)(nil)

func (s *StrictDelistingForecastAllowedTitleRule) Check(item *StrictDelistingForecast) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is missing", item.Title)}
	}
	return []string{}
}

type StrictDelistingForecastMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ StrictDelistingForecastRule = (*StrictDelistingForecastMarginRateRangeRule)(nil)

func (s *StrictDelistingForecastMarginRateRangeRule) Check(item *StrictDelistingForecast) []string {
	value := item.MarginRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, s.Max))
	}
	return problems
}

type StrictDelistingForecastCodePrefixRule struct {
	Prefix string
}

var _ StrictDelistingForecastRule = (*StrictDelistingForecastCodePrefixRule)(nil)

func (s *StrictDelistingForecastCodePrefixRule) Check(item *StrictDelistingForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictDelistingForecastRequiredTitleRule struct {
	Message string
}

var _ StrictDelistingForecastRule = (*StrictDelistingForecastRequiredTitleRule)(nil)

func (s *StrictDelistingForecastRequiredTitleRule) Check(item *StrictDelistingForecast) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictDelistingForecastRatioRangeRule struct {
	Min float64
	Max float64
}

var _ StrictDelistingForecastRule = (*StrictDelistingForecastRatioRangeRule)(nil)

func (s *StrictDelistingForecastRatioRangeRule) Check(item *StrictDelistingForecast) []string {
	value := item.Ratio
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, s.Max))
	}
	return problems
}

// StrictDelistingForecastValidator runs every rule of a strict delisting forecast.
type StrictDelistingForecastValidator struct {
	Rules []StrictDelistingForecastRule
}

func (s *StrictDelistingForecastValidator) Validate(item *StrictDelistingForecast) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (s *StrictDelistingForecastValidator) RequireValid(item *StrictDelistingForecast) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictDelistingForecastValidator) ValidateAll(items []*StrictDelistingForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictDelistingForecastValidator() *StrictDelistingForecastValidator {
	return &StrictDelistingForecastValidator{
		Rules: []StrictDelistingForecastRule{
			&StrictDelistingForecastTitleLengthRule{MaxLength: 3600},
			&StrictDelistingForecastAllowedTitleRule{Allowed: []string{}},
			&StrictDelistingForecastMarginRateRangeRule{Min: 4.0, Max: 3042.9},
			&StrictDelistingForecastCodePrefixRule{Prefix: "X"},
			&StrictDelistingForecastRequiredTitleRule{Message: "strict delisting forecast needs an entry"},
			&StrictDelistingForecastRatioRangeRule{Min: 8.9, Max: 547.7},
		},
	}
}

// StrictDelistingForecastFactor is one step of the strict delisting forecast calculation.
type StrictDelistingForecastFactor interface {
	Describe() string
	Adjust(item *StrictDelistingForecast, value float64) float64
}

type CapStrictDelistingForecastAdjuster struct {
	Cap float64
}

var _ StrictDelistingForecastFactor = (*CapStrictDelistingForecastAdjuster)(nil)

func (c *CapStrictDelistingForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictDelistingForecastAdjuster) Adjust(item *StrictDelistingForecast, value float64) float64 {
	return min(value, c.Cap)
}

type TitleStrictDelistingForecastAdjuster struct {
	Factors map[string]float64
}

var _ StrictDelistingForecastFactor = (*TitleStrictDelistingForecastAdjuster)(nil)

func (tsdfa *TitleStrictDelistingForecastAdjuster) Describe() string {
	return "by title"
}

func (tsdfa *TitleStrictDelistingForecastAdjuster) Adjust(item *StrictDelistingForecast, value float64) float64 {
	factor, ok := tsdfa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentStrictDelistingForecastAdjuster struct {
	Percent float64
}

var _ StrictDelistingForecastFactor = (*PercentStrictDelistingForecastAdjuster)(nil)

func (p *PercentStrictDelistingForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictDelistingForecastAdjuster) Adjust(item *StrictDelistingForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumStrictDelistingForecastAdjuster struct {
	Minimum float64
}

var _ StrictDelistingForecastFactor = (*MinimumStrictDelistingForecastAdjuster)(nil)

func (m *MinimumStrictDelistingForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictDelistingForecastAdjuster) Adjust(item *StrictDelistingForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// StrictDelistingForecastEngine runs the strict delisting forecast steps in order and keeps a trace of each.
type StrictDelistingForecastEngine struct {
	Steps   []StrictDelistingForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictDelistingForecastEngine) Compute(item *StrictDelistingForecast) float64 {
	current := item.NetVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictDelistingForecastEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictDelistingForecastEngine) EvaluateAll(items []*StrictDelistingForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictDelistingForecastEngine() *StrictDelistingForecastEngine {
	return &StrictDelistingForecastEngine{
		Steps: []StrictDelistingForecastFactor{
			&CapStrictDelistingForecastAdjuster{Cap: 12805.0},
			&TitleStrictDelistingForecastAdjuster{Factors: map[string]float64{"north": 0.73, "west": 1.31}},
			&PercentStrictDelistingForecastAdjuster{Percent: -17.2},
			&MinimumStrictDelistingForecastAdjuster{Minimum: 13.8},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 17683.6,
	}
}

// StrictDelistingForecastView how screens and exports show a strict delisting forecast.
type StrictDelistingForecastView struct {
	Code           string
	TitleText      string
	Active         string
	MarginRateText string
	TaxCode        string
	WindowDays     string
	Ratio          string
	StatusLabel    string
}

func ToStrictDelistingForecastView(item *StrictDelistingForecast) *StrictDelistingForecastView {
	return &StrictDelistingForecastView{
		Code:           item.Code,
		TitleText:      item.Title,
		Active:         fmt.Sprintf("%v", item.Active),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		TaxCode:        item.TaxCode,
		WindowDays:     strconv.Itoa(item.WindowDays),
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToStrictDelistingForecastViews(items []*StrictDelistingForecast) []*StrictDelistingForecastView {
	views := []*StrictDelistingForecastView{}
	for _, item := range items {
		views = append(views, ToStrictDelistingForecastView(item))
	}
	return views
}

func SumStrictDelistingForecastView(view *StrictDelistingForecastView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedMarginRate + float64(parsedWindowDays) + parsedRatio, nil
}

// StrictDelistingForecastReport totals of strict delisting forecasts by title.
type StrictDelistingForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictDelistingForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictDelistingForecastReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStrictDelistingForecastReport(title string, items []*StrictDelistingForecast, clockValue clock.Clock) *StrictDelistingForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &StrictDelistingForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictDelistingForecastBudgetFit counts how many amounts fit in a budget of 656.0, in order.
func StrictDelistingForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 656.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeStrictDelistingForecastCode puts a strict delisting forecast code in its canonical SDF- form.
func NormalizeStrictDelistingForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SDF-") {
		return clean
	}
	return fmt.Sprintf("SDF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyStrictDelistingForecast names the band a strict delisting forecast score falls in.
func ClassifyStrictDelistingForecast(score float64) string {
	if score < 65.2 {
		return "medium"
	}
	if score < 67.2 {
		return "ok"
	}
	return "watch"
}
