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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerEstimateStatus where a cash drawer estimate is in its life cycle.
type CashDrawerEstimateStatus string

const (
	CashDrawerEstimateStatusCreated   CashDrawerEstimateStatus = "created"
	CashDrawerEstimateStatusValidated CashDrawerEstimateStatus = "validated"
	CashDrawerEstimateStatusPublished CashDrawerEstimateStatus = "published"
	CashDrawerEstimateStatusRetired   CashDrawerEstimateStatus = "retired"
)

// CashDrawerEstimate is a cash drawer estimate as the cash drawer team keeps it.
type CashDrawerEstimate struct {
	Code       string
	Title      string
	Reviewer   string
	Weight     float64
	Limit      int
	FloorValue float64
	Checksum   string
	OwnerID    string
	Status     CashDrawerEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerEstimate) IsTerminal() bool {
	switch c.Status {
	case CashDrawerEstimateStatusRetired:
		return true
	}
	return false
}

func (c *CashDrawerEstimate) CanMoveTo(next CashDrawerEstimateStatus) bool {
	switch c.Status {
	case CashDrawerEstimateStatusCreated:
		switch next {
		case CashDrawerEstimateStatusValidated, CashDrawerEstimateStatusRetired:
			return true
		}
		return false
	case CashDrawerEstimateStatusValidated:
		switch next {
		case CashDrawerEstimateStatusRetired:
			return true
		}
		return false
	case CashDrawerEstimateStatusPublished:
		switch next {
		case CashDrawerEstimateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerEstimate) MoveTo(next CashDrawerEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerEstimate) Label() string {
	return fmt.Sprintf("%v %v", "cash drawer estimate", c.Code)
}

func (c *CashDrawerEstimate) EffectiveValue() float64 {
	return math.Round((c.Weight-c.FloorValue)*100) / 100
}

func (c *CashDrawerEstimate) Copy() *CashDrawerEstimate {
	return &CashDrawerEstimate{
		Code:       c.Code,
		Title:      c.Title,
		Reviewer:   c.Reviewer,
		Weight:     c.Weight,
		Limit:      c.Limit,
		FloorValue: c.FloorValue,
		Checksum:   c.Checksum,
		OwnerID:    c.OwnerID,
		Status:     c.Status,
	}
}

func (c *CashDrawerEstimate) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCashDrawerEstimate starts a cash drawer estimate in status created.
func NewCashDrawerEstimate(code string, title string) *CashDrawerEstimate {
	return &CashDrawerEstimate{
		Code:       code,
		Title:      title,
		Reviewer:   "",
		Weight:     0.0,
		Limit:      0,
		FloorValue: 0.0,
		Checksum:   "",
		OwnerID:    "",
		Status:     CashDrawerEstimateStatusCreated,
	}
}

// CashDrawerEstimateRule is a rule a cash drawer estimate must pass. Check returns its problems, or none.
type CashDrawerEstimateRule interface {
	Check(item *CashDrawerEstimate) []string
}

type CashDrawerEstimateRequiredReviewerRule struct {
	Message string
}

var _ CashDrawerEstimateRule = (*CashDrawerEstimateRequiredReviewerRule)(nil)

func (c *CashDrawerEstimateRequiredReviewerRule) Check(item *CashDrawerEstimate) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerEstimateTitleLengthRule struct {
	MaxLength int
}

var _ CashDrawerEstimateRule = (*CashDrawerEstimateTitleLengthRule)(nil)

func (c *CashDrawerEstimateTitleLengthRule) Check(item *CashDrawerEstimate) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerEstimateFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerEstimateRule = (*CashDrawerEstimateFloorValueRangeRule)(nil)

func (c *CashDrawerEstimateFloorValueRangeRule) Check(item *CashDrawerEstimate) []string {
	value := item.FloorValue
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerEstimateRequiredTitleRule struct {
	Message string
}

var _ CashDrawerEstimateRule = (*CashDrawerEstimateRequiredTitleRule)(nil)

func (c *CashDrawerEstimateRequiredTitleRule) Check(item *CashDrawerEstimate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CashDrawerEstimateValidator runs every rule of a cash drawer estimate.
type CashDrawerEstimateValidator struct {
	Rules []CashDrawerEstimateRule
}

func (c *CashDrawerEstimateValidator) Validate(item *CashDrawerEstimate) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerEstimateValidator) RequireValid(item *CashDrawerEstimate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerEstimateValidator) ValidateAll(items []*CashDrawerEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerEstimateValidator() *CashDrawerEstimateValidator {
	return &CashDrawerEstimateValidator{
		Rules: []CashDrawerEstimateRule{
			&CashDrawerEstimateRequiredReviewerRule{Message: "cash drawer estimate needs this field"},
			&CashDrawerEstimateTitleLengthRule{MaxLength: 120},
			&CashDrawerEstimateFloorValueRangeRule{Min: 3.5, Max: 2951.5},
			&CashDrawerEstimateRequiredTitleRule{Message: "cash drawer estimate needs a value"},
		},
	}
}

// CashDrawerEstimateAdjuster is one step of the cash drawer estimate calculation.
type CashDrawerEstimateAdjuster interface {
	Describe() string
	Adjust(item *CashDrawerEstimate, value float64) float64
}

type FlaggedCashDrawerEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerEstimateAdjuster = (*FlaggedCashDrawerEstimateAdjuster)(nil)

func (f *FlaggedCashDrawerEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerEstimateAdjuster) Adjust(item *CashDrawerEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleCashDrawerEstimateAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerEstimateAdjuster = (*TitleCashDrawerEstimateAdjuster)(nil)

func (tcdea *TitleCashDrawerEstimateAdjuster) Describe() string {
	return "by title"
}

func (tcdea *TitleCashDrawerEstimateAdjuster) Adjust(item *CashDrawerEstimate, value float64) float64 {
	factor, ok := tcdea.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCashDrawerEstimateAdjuster struct {
	Cap float64
}

var _ CashDrawerEstimateAdjuster = (*CapCashDrawerEstimateAdjuster)(nil)

func (c *CapCashDrawerEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerEstimateAdjuster) Adjust(item *CashDrawerEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCashDrawerEstimateAdjuster struct {
	Minimum float64
}

var _ CashDrawerEstimateAdjuster = (*MinimumCashDrawerEstimateAdjuster)(nil)

func (m *MinimumCashDrawerEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerEstimateAdjuster) Adjust(item *CashDrawerEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCashDrawerEstimateAdjuster struct {
	Step float64
}

var _ CashDrawerEstimateAdjuster = (*RoundingCashDrawerEstimateAdjuster)(nil)

func (r *RoundingCashDrawerEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerEstimateAdjuster) Adjust(item *CashDrawerEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CashDrawerEstimateEngine runs the cash drawer estimate steps in order and keeps a trace of each.
type CashDrawerEstimateEngine struct {
	Steps   []CashDrawerEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerEstimateEngine) Price(item *CashDrawerEstimate) float64 {
	current := item.EffectiveValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CashDrawerEstimateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerEstimateEngine) EvaluateAll(items []*CashDrawerEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCashDrawerEstimateEngine(flagsValue *flags.Registry) *CashDrawerEstimateEngine {
	return &CashDrawerEstimateEngine{
		Steps: []CashDrawerEstimateAdjuster{
			&FlaggedCashDrawerEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "cash-drawer-estimate-pending",
				Percent: 6.4,
			},
			&TitleCashDrawerEstimateAdjuster{Factors: map[string]float64{"north": 1.34}},
			&CapCashDrawerEstimateAdjuster{Cap: 38763.0},
			&MinimumCashDrawerEstimateAdjuster{Minimum: 17.4},
			&RoundingCashDrawerEstimateAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 60631.1,
	}
}

// CashDrawerEstimateView how screens and exports show a cash drawer estimate.
type CashDrawerEstimateView struct {
	Code         string
	Title        string
	ReviewerText string
	WeightText   string
	Limit        string
	FloorValue   string
	ChecksumText string
	OwnerIDText  string
	StatusLabel  string
}

func ToCashDrawerEstimateView(item *CashDrawerEstimate) *CashDrawerEstimateView {
	return &CashDrawerEstimateView{
		Code:         text.Truncate(item.Code, 80),
		Title:        text.Truncate(item.Title, 40),
		ReviewerText: item.Reviewer,
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Limit:        strconv.Itoa(item.Limit),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ChecksumText: text.Truncate(item.Checksum, 80),
		OwnerIDText:  text.Truncate(item.OwnerID, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerEstimateViews(items []*CashDrawerEstimate) []*CashDrawerEstimateView {
	views := []*CashDrawerEstimateView{}
	for _, item := range items {
		views = append(views, ToCashDrawerEstimateView(item))
	}
	return views
}

func SumCashDrawerEstimateView(view *CashDrawerEstimateView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedWeight + float64(parsedLimit) + parsedFloorValue, nil
}

// CashDrawerEstimateReport totals of cash drawer estimates by title.
type CashDrawerEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerEstimateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCashDrawerEstimateReport(title string, items []*CashDrawerEstimate, clockValue clock.Clock) *CashDrawerEstimateReport {
	groups := collections.GroupBy(items, func(entry *CashDrawerEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CashDrawerEstimate) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CashDrawerEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CashDrawerEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func MergeCashDrawerEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CashDrawerEstimateBudgetFit counts how many amounts fit in a budget of 5118.0, in order.
func CashDrawerEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5118.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
