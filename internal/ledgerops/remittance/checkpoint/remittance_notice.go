package checkpoint

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceNoticeStatus where a remittance notice is in its life cycle.
type RemittanceNoticeStatus string

const (
	RemittanceNoticeStatusIdle     RemittanceNoticeStatus = "idle"
	RemittanceNoticeStatusWarming  RemittanceNoticeStatus = "warming"
	RemittanceNoticeStatusReady    RemittanceNoticeStatus = "ready"
	RemittanceNoticeStatusDraining RemittanceNoticeStatus = "draining"
	RemittanceNoticeStatusStopped  RemittanceNoticeStatus = "stopped"
)

// RemittanceNotice is one remittance notice, with what the planners need to act on it.
type RemittanceNotice struct {
	Code      string
	Title     string
	Priority  int
	UnitPrice float64
	Summary   string
	BatchSize int
	CreatedAt int
	Status    RemittanceNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceNotice) IsTerminal() bool {
	switch r.Status {
	case RemittanceNoticeStatusStopped:
		return true
	}
	return false
}

func (r *RemittanceNotice) CanMoveTo(next RemittanceNoticeStatus) bool {
	switch r.Status {
	case RemittanceNoticeStatusIdle:
		switch next {
		case RemittanceNoticeStatusStopped:
			return true
		}
		return false
	case RemittanceNoticeStatusWarming:
		switch next {
		case RemittanceNoticeStatusDraining:
			return true
		}
		return false
	case RemittanceNoticeStatusReady:
		switch next {
		case RemittanceNoticeStatusDraining:
			return true
		}
		return false
	case RemittanceNoticeStatusDraining:
		switch next {
		case RemittanceNoticeStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceNotice) MoveTo(next RemittanceNoticeStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance notice %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RemittanceNotice) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RemittanceNotice) EffectiveExposure() float64 {
	return math.Round(r.UnitPrice*float64(r.Priority)*100) / 100
}

func (r *RemittanceNotice) Copy() *RemittanceNotice {
	return &RemittanceNotice{
		Code:      r.Code,
		Title:     r.Title,
		Priority:  r.Priority,
		UnitPrice: r.UnitPrice,
		Summary:   r.Summary,
		BatchSize: r.BatchSize,
		CreatedAt: r.CreatedAt,
		Status:    r.Status,
	}
}

func (r *RemittanceNotice) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRemittanceNotice starts a remittance notice in status idle.
func NewRemittanceNotice(code string, title string) *RemittanceNotice {
	return &RemittanceNotice{
		Code:      code,
		Title:     title,
		Priority:  0,
		UnitPrice: 0.0,
		Summary:   "",
		BatchSize: 0,
		CreatedAt: 0,
		Status:    RemittanceNoticeStatusIdle,
	}
}

// RemittanceNoticeRule is a rule a remittance notice must pass. Check returns its problems, or none.
type RemittanceNoticeRule interface {
	Check(item *RemittanceNotice) []string
}

type RemittanceNoticeCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ RemittanceNoticeRule = (*RemittanceNoticeCreatedAtRangeRule)(nil)

func (r *RemittanceNoticeCreatedAtRangeRule) Check(item *RemittanceNotice) []string {
	value := item.CreatedAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceNoticeUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceNoticeRule = (*RemittanceNoticeUnitPriceRangeRule)(nil)

func (r *RemittanceNoticeUnitPriceRangeRule) Check(item *RemittanceNotice) []string {
	value := item.UnitPrice
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceNoticeRequiredTitleRule struct {
	Message string
}

var _ RemittanceNoticeRule = (*RemittanceNoticeRequiredTitleRule)(nil)

func (r *RemittanceNoticeRequiredTitleRule) Check(item *RemittanceNotice) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceNoticeRequiredSummaryRule struct {
	Message string
}

var _ RemittanceNoticeRule = (*RemittanceNoticeRequiredSummaryRule)(nil)

func (r *RemittanceNoticeRequiredSummaryRule) Check(item *RemittanceNotice) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceNoticeValidator runs every rule of a remittance notice.
type RemittanceNoticeValidator struct {
	Rules []RemittanceNoticeRule
}

func (r *RemittanceNoticeValidator) Validate(item *RemittanceNotice) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceNoticeValidator) RequireValid(item *RemittanceNotice) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceNoticeValidator) ValidateAll(items []*RemittanceNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceNoticeValidator() *RemittanceNoticeValidator {
	return &RemittanceNoticeValidator{
		Rules: []RemittanceNoticeRule{
			&RemittanceNoticeCreatedAtRangeRule{Min: 64, Max: 3600},
			&RemittanceNoticeUnitPriceRangeRule{Min: 8.3, Max: 1638.5},
			&RemittanceNoticeRequiredTitleRule{Message: "remittance notice needs an entry"},
			&RemittanceNoticeRequiredSummaryRule{Message: "remittance notice needs an entry"},
		},
	}
}

// RemittanceNoticeFactor is one step of the remittance notice calculation.
type RemittanceNoticeFactor interface {
	Describe() string
	Adjust(item *RemittanceNotice, value float64) float64
}

type RoundingRemittanceNoticeAdjuster struct {
	Step float64
}

var _ RemittanceNoticeFactor = (*RoundingRemittanceNoticeAdjuster)(nil)

func (r *RoundingRemittanceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRemittanceNoticeAdjuster) Adjust(item *RemittanceNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleRemittanceNoticeAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceNoticeFactor = (*TitleRemittanceNoticeAdjuster)(nil)

func (trna *TitleRemittanceNoticeAdjuster) Describe() string {
	return "by title"
}

func (trna *TitleRemittanceNoticeAdjuster) Adjust(item *RemittanceNotice, value float64) float64 {
	factor, ok := trna.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RemittanceNoticeCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceNoticeFactor = (*RemittanceNoticeCreatedAtOffsetAdjuster)(nil)

func (r *RemittanceNoticeCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", r.Weight)
}

func (r *RemittanceNoticeCreatedAtOffsetAdjuster) Adjust(item *RemittanceNotice, value float64) float64 {
	return value + float64(item.CreatedAt)*r.Weight
}

type MinimumRemittanceNoticeAdjuster struct {
	Minimum float64
}

var _ RemittanceNoticeFactor = (*MinimumRemittanceNoticeAdjuster)(nil)

func (m *MinimumRemittanceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceNoticeAdjuster) Adjust(item *RemittanceNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentRemittanceNoticeAdjuster struct {
	Percent float64
}

var _ RemittanceNoticeFactor = (*PercentRemittanceNoticeAdjuster)(nil)

func (p *PercentRemittanceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceNoticeAdjuster) Adjust(item *RemittanceNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRemittanceNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceNoticeFactor = (*TieredRemittanceNoticeAdjuster)(nil)

func (trna *TieredRemittanceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trna.Bounds))
}

func (trna *TieredRemittanceNoticeAdjuster) Adjust(item *RemittanceNotice, value float64) float64 {
	for index := range len(trna.Bounds) {
		if value <= trna.Bounds[index] && index < len(trna.Rates) {
			return value * trna.Rates[index]
		}
	}
	return value
}

// RemittanceNoticeEngine runs the remittance notice steps in order and keeps a trace of each.
type RemittanceNoticeEngine struct {
	Steps   []RemittanceNoticeFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceNoticeEngine) Price(item *RemittanceNotice) float64 {
	current := item.EffectiveExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RemittanceNoticeEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceNoticeEngine) EvaluateAll(items []*RemittanceNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRemittanceNoticeEngine() *RemittanceNoticeEngine {
	return &RemittanceNoticeEngine{
		Steps: []RemittanceNoticeFactor{
			&RoundingRemittanceNoticeAdjuster{Step: 0.1},
			&TitleRemittanceNoticeAdjuster{Factors: map[string]float64{"central": 1.27, "east": 1.03}},
			&RemittanceNoticeCreatedAtOffsetAdjuster{Weight: 1.32},
			&MinimumRemittanceNoticeAdjuster{Minimum: 14.8},
			&PercentRemittanceNoticeAdjuster{Percent: 20.8},
			&TieredRemittanceNoticeAdjuster{Bounds: []float64{7251.0, 8421.0}, Rates: []float64{1.05, 0.96}},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 32378.3,
	}
}

// RemittanceNoticeView how screens and exports show a remittance notice.
type RemittanceNoticeView struct {
	Code         string
	TitleText    string
	PriorityText string
	UnitPrice    string
	Summary      string
	BatchSize    string
	CreatedAt    string
	StatusLabel  string
}

func ToRemittanceNoticeView(item *RemittanceNotice) *RemittanceNoticeView {
	return &RemittanceNoticeView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 64),
		PriorityText: strconv.Itoa(item.Priority),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Summary:      item.Summary,
		BatchSize:    strconv.Itoa(item.BatchSize),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceNoticeViews(items []*RemittanceNotice) []*RemittanceNoticeView {
	views := []*RemittanceNoticeView{}
	for _, item := range items {
		views = append(views, ToRemittanceNoticeView(item))
	}
	return views
}

func SumRemittanceNoticeView(view *RemittanceNoticeView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedPriority) + parsedUnitPrice + float64(parsedBatchSize), nil
}

// RemittanceNoticeReport totals of remittance notices by title.
type RemittanceNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceNoticeReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceNoticeReport(title string, items []*RemittanceNotice, clockValue clock.Clock) *RemittanceNoticeReport {
	groups := collections.GroupBy(items, func(entry *RemittanceNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceNotice) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeRemittanceNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRemittanceNotice runs the default retry policy against a probe that succeeds late.
func ProbeRemittanceNotice() int {
	policy := retry.DefaultPolicy("remittance-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RemittanceNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
