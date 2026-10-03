package quota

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

// ChargebackMilestoneStatus where a chargeback milestone is in its life cycle.
type ChargebackMilestoneStatus string

const (
	ChargebackMilestoneStatusPlanned    ChargebackMilestoneStatus = "planned"
	ChargebackMilestoneStatusScheduled  ChargebackMilestoneStatus = "scheduled"
	ChargebackMilestoneStatusInProgress ChargebackMilestoneStatus = "in_progress"
	ChargebackMilestoneStatusCompleted  ChargebackMilestoneStatus = "completed"
	ChargebackMilestoneStatusCancelled  ChargebackMilestoneStatus = "cancelled"
)

// ChargebackMilestone is a chargeback milestone as the chargeback team keeps it.
type ChargebackMilestone struct {
	Code        string
	Title       string
	Active      bool
	ListPrice   float64
	Description string
	Status      ChargebackMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackMilestone) IsTerminal() bool {
	switch c.Status {
	case ChargebackMilestoneStatusCancelled:
		return true
	}
	return false
}

func (c *ChargebackMilestone) CanMoveTo(next ChargebackMilestoneStatus) bool {
	switch c.Status {
	case ChargebackMilestoneStatusPlanned:
		return next == ChargebackMilestoneStatusInProgress
	case ChargebackMilestoneStatusScheduled:
		return next == ChargebackMilestoneStatusCompleted || next == ChargebackMilestoneStatusCancelled
	case ChargebackMilestoneStatusInProgress:
		return next == ChargebackMilestoneStatusCompleted
	case ChargebackMilestoneStatusCompleted:
		switch next {
		case ChargebackMilestoneStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackMilestone) MoveTo(next ChargebackMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackMilestone) Label() string {
	return fmt.Sprintf("%v %v", "chargeback milestone", c.Code)
}

func (c *ChargebackMilestone) MeasuredValue() float64 {
	return c.ListPrice
}

func (c *ChargebackMilestone) Copy() *ChargebackMilestone {
	return &ChargebackMilestone{
		Code:        c.Code,
		Title:       c.Title,
		Active:      c.Active,
		ListPrice:   c.ListPrice,
		Description: c.Description,
		Status:      c.Status,
	}
}

func (c *ChargebackMilestone) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChargebackMilestone starts a chargeback milestone in status planned.
func NewChargebackMilestone(code string, title string) *ChargebackMilestone {
	return &ChargebackMilestone{
		Code:        code,
		Title:       title,
		Active:      false,
		ListPrice:   0.0,
		Description: "",
		Status:      ChargebackMilestoneStatusPlanned,
	}
}

// ChargebackMilestoneRule is a rule a chargeback milestone must pass. Check returns its problems, or none.
type ChargebackMilestoneRule interface {
	Check(item *ChargebackMilestone) []string
}

type ChargebackMilestoneRequiredTitleRule struct {
	Message string
}

var _ ChargebackMilestoneRule = (*ChargebackMilestoneRequiredTitleRule)(nil)

func (c *ChargebackMilestoneRequiredTitleRule) Check(item *ChargebackMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackMilestoneDescriptionLengthRule struct {
	MaxLength int
}

var _ ChargebackMilestoneRule = (*ChargebackMilestoneDescriptionLengthRule)(nil)

func (c *ChargebackMilestoneDescriptionLengthRule) Check(item *ChargebackMilestone) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackMilestoneListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackMilestoneRule = (*ChargebackMilestoneListPriceRangeRule)(nil)

func (c *ChargebackMilestoneListPriceRangeRule) Check(item *ChargebackMilestone) []string {
	value := item.ListPrice
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackMilestoneAllowedTitleRule struct {
	Allowed []string
}

var _ ChargebackMilestoneRule = (*ChargebackMilestoneAllowedTitleRule)(nil)

func (c *ChargebackMilestoneAllowedTitleRule) Check(item *ChargebackMilestone) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

// ChargebackMilestoneValidator runs every rule of a chargeback milestone.
type ChargebackMilestoneValidator struct {
	Rules []ChargebackMilestoneRule
}

func (c *ChargebackMilestoneValidator) Validate(item *ChargebackMilestone) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackMilestoneValidator) RequireValid(item *ChargebackMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackMilestoneValidator) ValidateAll(items []*ChargebackMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackMilestoneValidator() *ChargebackMilestoneValidator {
	return &ChargebackMilestoneValidator{
		Rules: []ChargebackMilestoneRule{
			&ChargebackMilestoneRequiredTitleRule{Message: "chargeback milestone needs a value"},
			&ChargebackMilestoneDescriptionLengthRule{MaxLength: 3600},
			&ChargebackMilestoneListPriceRangeRule{Min: 8.6, Max: 4425.9},
			&ChargebackMilestoneAllowedTitleRule{Allowed: []string{}},
		},
	}
}

// ChargebackMilestoneAdjuster is one step of the chargeback milestone calculation.
type ChargebackMilestoneAdjuster interface {
	Describe() string
	Adjust(item *ChargebackMilestone, value float64) float64
}

type CapChargebackMilestoneAdjuster struct {
	Cap float64
}

var _ ChargebackMilestoneAdjuster = (*CapChargebackMilestoneAdjuster)(nil)

func (c *CapChargebackMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackMilestoneAdjuster) Adjust(item *ChargebackMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type PercentChargebackMilestoneAdjuster struct {
	Percent float64
}

var _ ChargebackMilestoneAdjuster = (*PercentChargebackMilestoneAdjuster)(nil)

func (p *PercentChargebackMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackMilestoneAdjuster) Adjust(item *ChargebackMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredChargebackMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackMilestoneAdjuster = (*TieredChargebackMilestoneAdjuster)(nil)

func (tcma *TieredChargebackMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredChargebackMilestoneAdjuster) Adjust(item *ChargebackMilestone, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

type ChargebackMilestoneListPriceOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackMilestoneAdjuster = (*ChargebackMilestoneListPriceOffsetAdjuster)(nil)

func (c *ChargebackMilestoneListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", c.Weight)
}

func (c *ChargebackMilestoneListPriceOffsetAdjuster) Adjust(item *ChargebackMilestone, value float64) float64 {
	return value + item.ListPrice*c.Weight
}

type TitleChargebackMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackMilestoneAdjuster = (*TitleChargebackMilestoneAdjuster)(nil)

func (tcma *TitleChargebackMilestoneAdjuster) Describe() string {
	return "by title"
}

func (tcma *TitleChargebackMilestoneAdjuster) Adjust(item *ChargebackMilestone, value float64) float64 {
	factor, ok := tcma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumChargebackMilestoneAdjuster struct {
	Minimum float64
}

var _ ChargebackMilestoneAdjuster = (*MinimumChargebackMilestoneAdjuster)(nil)

func (m *MinimumChargebackMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackMilestoneAdjuster) Adjust(item *ChargebackMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ChargebackMilestoneEngine runs the chargeback milestone steps in order and keeps a trace of each.
type ChargebackMilestoneEngine struct {
	Steps   []ChargebackMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackMilestoneEngine) Price(item *ChargebackMilestone) float64 {
	current := item.MeasuredValue()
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

func (c *ChargebackMilestoneEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackMilestoneEngine) EvaluateAll(items []*ChargebackMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChargebackMilestoneEngine() *ChargebackMilestoneEngine {
	return &ChargebackMilestoneEngine{
		Steps: []ChargebackMilestoneAdjuster{
			&CapChargebackMilestoneAdjuster{Cap: 27581.0},
			&PercentChargebackMilestoneAdjuster{Percent: 22.6},
			&TieredChargebackMilestoneAdjuster{Bounds: []float64{213.0, 4784.0}, Rates: []float64{0.99, 0.85}},
			&ChargebackMilestoneListPriceOffsetAdjuster{Weight: 0.74},
			&TitleChargebackMilestoneAdjuster{Factors: map[string]float64{"north": 1.3, "west": 0.87}},
			&MinimumChargebackMilestoneAdjuster{Minimum: 37.6},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 45000.8,
	}
}

// ChargebackMilestoneView how screens and exports show a chargeback milestone.
type ChargebackMilestoneView struct {
	Code          string
	Title         string
	ActiveText    string
	ListPriceText string
	Description   string
	StatusLabel   string
}

func ToChargebackMilestoneView(item *ChargebackMilestone) *ChargebackMilestoneView {
	return &ChargebackMilestoneView{
		Code:          text.Truncate(item.Code, 120),
		Title:         item.Title,
		ActiveText:    fmt.Sprintf("%v", item.Active),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Description:   text.Truncate(item.Description, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackMilestoneViews(items []*ChargebackMilestone) []*ChargebackMilestoneView {
	views := []*ChargebackMilestoneView{}
	for _, item := range items {
		views = append(views, ToChargebackMilestoneView(item))
	}
	return views
}

func SumChargebackMilestoneView(view *ChargebackMilestoneView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// ChargebackMilestoneReport totals of chargeback milestones by title.
type ChargebackMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackMilestoneReport) Render() string {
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

func BuildChargebackMilestoneReport(title string, items []*ChargebackMilestone, clockValue clock.Clock) *ChargebackMilestoneReport {
	groups := collections.GroupBy(items, func(entry *ChargebackMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChargebackMilestone) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ChargebackMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ChargebackMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChargebackMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeChargebackMilestoneCode puts a chargeback milestone code in its canonical CM- form.
func NormalizeChargebackMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ChargebackMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
