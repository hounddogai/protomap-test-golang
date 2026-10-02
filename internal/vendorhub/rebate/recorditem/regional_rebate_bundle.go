package recorditem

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

// RegionalRebateBundleStatus where a regional rebate bundle is in its life cycle.
type RegionalRebateBundleStatus string

const (
	RegionalRebateBundleStatusCreated   RegionalRebateBundleStatus = "created"
	RegionalRebateBundleStatusValidated RegionalRebateBundleStatus = "validated"
	RegionalRebateBundleStatusPublished RegionalRebateBundleStatus = "published"
	RegionalRebateBundleStatusRetired   RegionalRebateBundleStatus = "retired"
)

// RegionalRebateBundle is the record of a regional rebate bundle and its current status.
type RegionalRebateBundle struct {
	Code       string
	Title      string
	Active     bool
	BatchSize  int
	MarginRate float64
	Status     RegionalRebateBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalRebateBundle) IsTerminal() bool {
	switch r.Status {
	case RegionalRebateBundleStatusRetired:
		return true
	}
	return false
}

func (r *RegionalRebateBundle) CanMoveTo(next RegionalRebateBundleStatus) bool {
	switch r.Status {
	case RegionalRebateBundleStatusCreated:
		switch next {
		case RegionalRebateBundleStatusValidated, RegionalRebateBundleStatusPublished:
			return true
		}
		return false
	case RegionalRebateBundleStatusValidated:
		switch next {
		case RegionalRebateBundleStatusPublished, RegionalRebateBundleStatusRetired:
			return true
		}
		return false
	case RegionalRebateBundleStatusPublished:
		switch next {
		case RegionalRebateBundleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalRebateBundle) MoveTo(next RegionalRebateBundleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional rebate bundle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalRebateBundle) Label() string {
	return fmt.Sprintf("%v %v", "regional rebate bundle", r.Code)
}

func (r *RegionalRebateBundle) NetLoad() float64 {
	return math.Round(r.MarginRate*float64(r.BatchSize)*100) / 100
}

func (r *RegionalRebateBundle) Copy() *RegionalRebateBundle {
	return &RegionalRebateBundle{
		Code:       r.Code,
		Title:      r.Title,
		Active:     r.Active,
		BatchSize:  r.BatchSize,
		MarginRate: r.MarginRate,
		Status:     r.Status,
	}
}

func (r *RegionalRebateBundle) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRegionalRebateBundle starts a regional rebate bundle in status created.
func NewRegionalRebateBundle(code string, title string) *RegionalRebateBundle {
	return &RegionalRebateBundle{
		Code:       code,
		Title:      title,
		Active:     false,
		BatchSize:  0,
		MarginRate: 0.0,
		Status:     RegionalRebateBundleStatusCreated,
	}
}

// RegionalRebateBundleRule is a rule a regional rebate bundle must pass. Check returns its problems, or none.
type RegionalRebateBundleRule interface {
	Check(item *RegionalRebateBundle) []string
}

type RegionalRebateBundleActiveGuardRule struct {
	Limit int
}

var _ RegionalRebateBundleRule = (*RegionalRebateBundleActiveGuardRule)(nil)

func (r *RegionalRebateBundleActiveGuardRule) Check(item *RegionalRebateBundle) []string {
	if item.Active && item.BatchSize > r.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while active", item.BatchSize, r.Limit)}
	}
	return []string{}
}

type RegionalRebateBundleCodeLengthRule struct {
	MaxLength int
}

var _ RegionalRebateBundleRule = (*RegionalRebateBundleCodeLengthRule)(nil)

func (r *RegionalRebateBundleCodeLengthRule) Check(item *RegionalRebateBundle) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalRebateBundleCodePrefixRule struct {
	Prefix string
}

var _ RegionalRebateBundleRule = (*RegionalRebateBundleCodePrefixRule)(nil)

func (r *RegionalRebateBundleCodePrefixRule) Check(item *RegionalRebateBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalRebateBundleRequiredTitleRule struct {
	Message string
}

var _ RegionalRebateBundleRule = (*RegionalRebateBundleRequiredTitleRule)(nil)

func (r *RegionalRebateBundleRequiredTitleRule) Check(item *RegionalRebateBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalRebateBundleBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ RegionalRebateBundleRule = (*RegionalRebateBundleBatchSizeRangeRule)(nil)

func (r *RegionalRebateBundleBatchSizeRangeRule) Check(item *RegionalRebateBundle) []string {
	value := item.BatchSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalRebateBundleValidator runs every rule of a regional rebate bundle.
type RegionalRebateBundleValidator struct {
	Rules []RegionalRebateBundleRule
}

func (r *RegionalRebateBundleValidator) Validate(item *RegionalRebateBundle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalRebateBundleValidator) RequireValid(item *RegionalRebateBundle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalRebateBundleValidator) ValidateAll(items []*RegionalRebateBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalRebateBundleValidator() *RegionalRebateBundleValidator {
	return &RegionalRebateBundleValidator{
		Rules: []RegionalRebateBundleRule{
			&RegionalRebateBundleActiveGuardRule{Limit: 64},
			&RegionalRebateBundleCodeLengthRule{MaxLength: 80},
			&RegionalRebateBundleCodePrefixRule{Prefix: "OPS"},
			&RegionalRebateBundleRequiredTitleRule{Message: "regional rebate bundle needs a value"},
			&RegionalRebateBundleBatchSizeRangeRule{Min: 16, Max: 16},
		},
	}
}

// RegionalRebateBundleStep is one step of the regional rebate bundle calculation.
type RegionalRebateBundleStep interface {
	Describe() string
	Adjust(item *RegionalRebateBundle, value float64) float64
}

type RoundingRegionalRebateBundleAdjuster struct {
	Step float64
}

var _ RegionalRebateBundleStep = (*RoundingRegionalRebateBundleAdjuster)(nil)

func (r *RoundingRegionalRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalRebateBundleAdjuster) Adjust(item *RegionalRebateBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRegionalRebateBundleAdjuster struct {
	Cap float64
}

var _ RegionalRebateBundleStep = (*CapRegionalRebateBundleAdjuster)(nil)

func (c *CapRegionalRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalRebateBundleAdjuster) Adjust(item *RegionalRebateBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRegionalRebateBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalRebateBundleStep = (*TieredRegionalRebateBundleAdjuster)(nil)

func (trrba *TieredRegionalRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrba.Bounds))
}

func (trrba *TieredRegionalRebateBundleAdjuster) Adjust(item *RegionalRebateBundle, value float64) float64 {
	for index := range len(trrba.Bounds) {
		if value <= trrba.Bounds[index] && index < len(trrba.Rates) {
			return value * trrba.Rates[index]
		}
	}
	return value
}

type RegionalRebateBundleMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ RegionalRebateBundleStep = (*RegionalRebateBundleMarginRateOffsetAdjuster)(nil)

func (r *RegionalRebateBundleMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", r.Weight)
}

func (r *RegionalRebateBundleMarginRateOffsetAdjuster) Adjust(item *RegionalRebateBundle, value float64) float64 {
	return value + item.MarginRate*r.Weight
}

type PercentRegionalRebateBundleAdjuster struct {
	Percent float64
}

var _ RegionalRebateBundleStep = (*PercentRegionalRebateBundleAdjuster)(nil)

func (p *PercentRegionalRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalRebateBundleAdjuster) Adjust(item *RegionalRebateBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRegionalRebateBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalRebateBundleStep = (*FlaggedRegionalRebateBundleAdjuster)(nil)

func (f *FlaggedRegionalRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalRebateBundleAdjuster) Adjust(item *RegionalRebateBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalRebateBundleEngine runs the regional rebate bundle steps in order and keeps a trace of each.
type RegionalRebateBundleEngine struct {
	Steps   []RegionalRebateBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalRebateBundleEngine) Evaluate(item *RegionalRebateBundle) float64 {
	current := item.NetLoad()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalRebateBundleEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalRebateBundleEngine) EvaluateAll(items []*RegionalRebateBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRegionalRebateBundleEngine(flagsValue *flags.Registry) *RegionalRebateBundleEngine {
	return &RegionalRebateBundleEngine{
		Steps: []RegionalRebateBundleStep{
			&RoundingRegionalRebateBundleAdjuster{Step: 0.05},
			&CapRegionalRebateBundleAdjuster{Cap: 46216.0},
			&TieredRegionalRebateBundleAdjuster{
				Bounds: []float64{1562.0, 2640.0, 7925.0},
				Rates:  []float64{1.16, 0.83, 1.18},
			},
			&RegionalRebateBundleMarginRateOffsetAdjuster{Weight: 0.7},
			&PercentRegionalRebateBundleAdjuster{Percent: -1.5},
			&FlaggedRegionalRebateBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-rebate-bundle-default",
				Percent: -8.3,
			},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 57000.2,
	}
}

// RegionalRebateBundleView how screens and exports show a regional rebate bundle.
type RegionalRebateBundleView struct {
	Code        string
	Title       string
	Active      string
	BatchSize   string
	MarginRate  string
	StatusLabel string
}

func ToRegionalRebateBundleView(item *RegionalRebateBundle) *RegionalRebateBundleView {
	return &RegionalRebateBundleView{
		Code:        item.Code,
		Title:       item.Title,
		Active:      fmt.Sprintf("%v", item.Active),
		BatchSize:   strconv.Itoa(item.BatchSize),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalRebateBundleViews(items []*RegionalRebateBundle) []*RegionalRebateBundleView {
	views := []*RegionalRebateBundleView{}
	for _, item := range items {
		views = append(views, ToRegionalRebateBundleView(item))
	}
	return views
}

func SumRegionalRebateBundleView(view *RegionalRebateBundleView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedBatchSize) + parsedMarginRate, nil
}

// RegionalRebateBundleReport totals of regional rebate bundles by title.
type RegionalRebateBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalRebateBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalRebateBundleReport) Render() string {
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

func BuildRegionalRebateBundleReport(title string, items []*RegionalRebateBundle, clockValue clock.Clock) *RegionalRebateBundleReport {
	groups := collections.GroupBy(items, func(entry *RegionalRebateBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalRebateBundle) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalRebateBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RegionalRebateBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// RegionalRebateBundleBudgetFit counts how many amounts fit in a budget of 33504.0, in order.
func RegionalRebateBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33504.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
