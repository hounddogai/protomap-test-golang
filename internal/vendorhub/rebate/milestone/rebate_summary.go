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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateSummaryStatus where a rebate summary is in its life cycle.
type RebateSummaryStatus string

const (
	RebateSummaryStatusOpen     RebateSummaryStatus = "open"
	RebateSummaryStatusInReview RebateSummaryStatus = "in_review"
	RebateSummaryStatusResolved RebateSummaryStatus = "resolved"
	RebateSummaryStatusReopened RebateSummaryStatus = "reopened"
	RebateSummaryStatusArchived RebateSummaryStatus = "archived"
)

// RebateSummary is the record of a rebate summary and its current status.
type RebateSummary struct {
	Code      string
	Title     string
	SKU       string
	UnitPrice float64
	Discount  float64
	GraceDays int
	Approved  bool
	Status    RebateSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateSummary) IsTerminal() bool {
	switch r.Status {
	case RebateSummaryStatusArchived:
		return true
	}
	return false
}

func (r *RebateSummary) CanMoveTo(next RebateSummaryStatus) bool {
	switch r.Status {
	case RebateSummaryStatusOpen:
		switch next {
		case RebateSummaryStatusResolved:
			return true
		}
		return false
	case RebateSummaryStatusInReview:
		switch next {
		case RebateSummaryStatusReopened, RebateSummaryStatusArchived:
			return true
		}
		return false
	case RebateSummaryStatusResolved:
		switch next {
		case RebateSummaryStatusReopened:
			return true
		}
		return false
	case RebateSummaryStatusReopened:
		switch next {
		case RebateSummaryStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RebateSummary) MoveTo(next RebateSummaryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate summary %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateSummary) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RebateSummary) WeightedLoad() float64 {
	return math.Round((r.Discount+r.UnitPrice)*100) / 100
}

func (r *RebateSummary) Copy() *RebateSummary {
	return &RebateSummary{
		Code:      r.Code,
		Title:     r.Title,
		SKU:       r.SKU,
		UnitPrice: r.UnitPrice,
		Discount:  r.Discount,
		GraceDays: r.GraceDays,
		Approved:  r.Approved,
		Status:    r.Status,
	}
}

func (r *RebateSummary) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateSummary starts a rebate summary in status open.
func NewRebateSummary(code string, title string) *RebateSummary {
	return &RebateSummary{
		Code:      code,
		Title:     title,
		SKU:       "",
		UnitPrice: 0.0,
		Discount:  0.0,
		GraceDays: 0,
		Approved:  false,
		Status:    RebateSummaryStatusOpen,
	}
}

// RebateSummaryRule is a rule a rebate summary must pass. Check returns its problems, or none.
type RebateSummaryRule interface {
	Check(item *RebateSummary) []string
}

type RebateSummaryCodeLengthRule struct {
	MaxLength int
}

var _ RebateSummaryRule = (*RebateSummaryCodeLengthRule)(nil)

func (r *RebateSummaryCodeLengthRule) Check(item *RebateSummary) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateSummaryTitleLengthRule struct {
	MaxLength int
}

var _ RebateSummaryRule = (*RebateSummaryTitleLengthRule)(nil)

func (r *RebateSummaryTitleLengthRule) Check(item *RebateSummary) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateSummaryApprovedGuardRule struct {
	Limit float64
}

var _ RebateSummaryRule = (*RebateSummaryApprovedGuardRule)(nil)

func (r *RebateSummaryApprovedGuardRule) Check(item *RebateSummary) []string {
	if item.Approved && item.UnitPrice > r.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while approved", item.UnitPrice, r.Limit)}
	}
	return []string{}
}

type RebateSummaryRequiredSKURule struct {
	Message string
}

var _ RebateSummaryRule = (*RebateSummaryRequiredSKURule)(nil)

func (r *RebateSummaryRequiredSKURule) Check(item *RebateSummary) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateSummaryRequiredTitleRule struct {
	Message string
}

var _ RebateSummaryRule = (*RebateSummaryRequiredTitleRule)(nil)

func (r *RebateSummaryRequiredTitleRule) Check(item *RebateSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateSummaryCodePrefixRule struct {
	Prefix string
}

var _ RebateSummaryRule = (*RebateSummaryCodePrefixRule)(nil)

func (r *RebateSummaryCodePrefixRule) Check(item *RebateSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RebateSummaryValidator runs every rule of a rebate summary.
type RebateSummaryValidator struct {
	Rules []RebateSummaryRule
}

func (r *RebateSummaryValidator) Validate(item *RebateSummary) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateSummaryValidator) RequireValid(item *RebateSummary) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateSummaryValidator) ValidateAll(items []*RebateSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateSummaryValidator() *RebateSummaryValidator {
	return &RebateSummaryValidator{
		Rules: []RebateSummaryRule{
			&RebateSummaryCodeLengthRule{MaxLength: 1000},
			&RebateSummaryTitleLengthRule{MaxLength: 32},
			&RebateSummaryApprovedGuardRule{Limit: 0.2},
			&RebateSummaryRequiredSKURule{Message: "rebate summary needs an entry"},
			&RebateSummaryRequiredTitleRule{Message: "rebate summary needs an entry"},
			&RebateSummaryCodePrefixRule{Prefix: "REF"},
		},
	}
}

// RebateSummaryAdjuster is one step of the rebate summary calculation.
type RebateSummaryAdjuster interface {
	Describe() string
	Adjust(item *RebateSummary, value float64) float64
}

type TieredRebateSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateSummaryAdjuster = (*TieredRebateSummaryAdjuster)(nil)

func (trsa *TieredRebateSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trsa.Bounds))
}

func (trsa *TieredRebateSummaryAdjuster) Adjust(item *RebateSummary, value float64) float64 {
	for index := range len(trsa.Bounds) {
		if value <= trsa.Bounds[index] && index < len(trsa.Rates) {
			return value * trsa.Rates[index]
		}
	}
	return value
}

type RoundingRebateSummaryAdjuster struct {
	Step float64
}

var _ RebateSummaryAdjuster = (*RoundingRebateSummaryAdjuster)(nil)

func (r *RoundingRebateSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateSummaryAdjuster) Adjust(item *RebateSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleRebateSummaryAdjuster struct {
	Factors map[string]float64
}

var _ RebateSummaryAdjuster = (*TitleRebateSummaryAdjuster)(nil)

func (trsa *TitleRebateSummaryAdjuster) Describe() string {
	return "by title"
}

func (trsa *TitleRebateSummaryAdjuster) Adjust(item *RebateSummary, value float64) float64 {
	factor, ok := trsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRebateSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateSummaryAdjuster = (*FlaggedRebateSummaryAdjuster)(nil)

func (f *FlaggedRebateSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateSummaryAdjuster) Adjust(item *RebateSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RebateSummaryEngine runs the rebate summary steps in order and keeps a trace of each.
type RebateSummaryEngine struct {
	Steps   []RebateSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateSummaryEngine) Run(item *RebateSummary) float64 {
	current := item.WeightedLoad()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateSummaryEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateSummaryEngine) EvaluateAll(items []*RebateSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateSummaryEngine(flagsValue *flags.Registry) *RebateSummaryEngine {
	return &RebateSummaryEngine{
		Steps: []RebateSummaryAdjuster{
			&TieredRebateSummaryAdjuster{Bounds: []float64{180.0, 8186.0}, Rates: []float64{1.18, 1.13}},
			&RoundingRebateSummaryAdjuster{Step: 0.1},
			&TitleRebateSummaryAdjuster{Factors: map[string]float64{"west": 1.0, "north": 0.72, "online": 0.85}},
			&FlaggedRebateSummaryAdjuster{Flags: flagsValue, Flag: "rebate-summary-legacy", Percent: 3.9},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 57096.9,
	}
}

// RebateSummaryView how screens and exports show a rebate summary.
type RebateSummaryView struct {
	CodeText      string
	TitleText     string
	SKU           string
	UnitPrice     string
	Discount      string
	GraceDaysText string
	Approved      string
	StatusLabel   string
}

func ToRebateSummaryView(item *RebateSummary) *RebateSummaryView {
	return &RebateSummaryView{
		CodeText:      item.Code,
		TitleText:     item.Title,
		SKU:           item.SKU,
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Approved:      fmt.Sprintf("%v", item.Approved),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRebateSummaryViews(items []*RebateSummary) []*RebateSummaryView {
	views := []*RebateSummaryView{}
	for _, item := range items {
		views = append(views, ToRebateSummaryView(item))
	}
	return views
}

func SumRebateSummaryView(view *RebateSummaryView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedUnitPrice + parsedDiscount + float64(parsedGraceDays), nil
}

// RebateSummaryReport totals of rebate summaries by title.
type RebateSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateSummaryReport) Render() string {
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

func BuildRebateSummaryReport(title string, items []*RebateSummary, clockValue clock.Clock) *RebateSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &RebateSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeRebateSummary runs the default retry policy against a probe that succeeds late.
func ProbeRebateSummary() int {
	policy := retry.DefaultPolicy("rebate-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeRebateSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RebateSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// NormalizeRebateSummaryCode puts a rebate summary code in its canonical RS- form.
func NormalizeRebateSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RS-") {
		return clean
	}
	return fmt.Sprintf("RS-%v", strings.ReplaceAll(clean, " ", "-"))
}
