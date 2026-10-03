package exception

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

// AccrualRuleStatus where a accrual rule is in its life cycle.
type AccrualRuleStatus string

const (
	AccrualRuleStatusProposed  AccrualRuleStatus = "proposed"
	AccrualRuleStatusApproved  AccrualRuleStatus = "approved"
	AccrualRuleStatusRejected  AccrualRuleStatus = "rejected"
	AccrualRuleStatusWithdrawn AccrualRuleStatus = "withdrawn"
)

// AccrualRule is one accrual rule, with what the planners need to act on it.
type AccrualRule struct {
	Code         string
	Label        string
	Region       string
	ShelfCode    string
	ExpiresAt    int
	TaxCode      string
	Limit        int
	OwnerID      string
	SKU          string
	Budget       float64
	DiscountRate float64
	Status       AccrualRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualRule) IsTerminal() bool {
	switch a.Status {
	case AccrualRuleStatusWithdrawn:
		return true
	}
	return false
}

func (a *AccrualRule) CanMoveTo(next AccrualRuleStatus) bool {
	switch a.Status {
	case AccrualRuleStatusProposed:
		return next == AccrualRuleStatusRejected
	case AccrualRuleStatusApproved:
		switch next {
		case AccrualRuleStatusRejected, AccrualRuleStatusWithdrawn:
			return true
		}
		return false
	case AccrualRuleStatusRejected:
		switch next {
		case AccrualRuleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualRule) MoveTo(next AccrualRuleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual rule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualRule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AccrualRule) EffectiveTotal() float64 {
	return math.Round(float64(a.ExpiresAt)*a.Budget*100) / 100
}

func (a *AccrualRule) Copy() *AccrualRule {
	return &AccrualRule{
		Code:         a.Code,
		Label:        a.Label,
		Region:       a.Region,
		ShelfCode:    a.ShelfCode,
		ExpiresAt:    a.ExpiresAt,
		TaxCode:      a.TaxCode,
		Limit:        a.Limit,
		OwnerID:      a.OwnerID,
		SKU:          a.SKU,
		Budget:       a.Budget,
		DiscountRate: a.DiscountRate,
		Status:       a.Status,
	}
}

func (a *AccrualRule) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAccrualRule starts a accrual rule in status proposed.
func NewAccrualRule(code string, label string) *AccrualRule {
	return &AccrualRule{
		Code:         code,
		Label:        label,
		Region:       "",
		ShelfCode:    "",
		ExpiresAt:    0,
		TaxCode:      "",
		Limit:        0,
		OwnerID:      "",
		SKU:          "",
		Budget:       0.0,
		DiscountRate: 0.0,
		Status:       AccrualRuleStatusProposed,
	}
}

// AccrualRuleRule is a rule a accrual rule must pass. Check returns its problems, or none.
type AccrualRuleRule interface {
	Check(item *AccrualRule) []string
}

type AccrualRuleRegionLengthRule struct {
	MaxLength int
}

var _ AccrualRuleRule = (*AccrualRuleRegionLengthRule)(nil)

func (a *AccrualRuleRegionLengthRule) Check(item *AccrualRule) []string {
	size := len(item.Region)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualRuleRequiredCodeRule struct {
	Message string
}

var _ AccrualRuleRule = (*AccrualRuleRequiredCodeRule)(nil)

func (a *AccrualRuleRequiredCodeRule) Check(item *AccrualRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualRuleBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualRuleRule = (*AccrualRuleBudgetRangeRule)(nil)

func (a *AccrualRuleBudgetRangeRule) Check(item *AccrualRule) []string {
	value := item.Budget
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AccrualRuleValidator runs every rule of a accrual rule.
type AccrualRuleValidator struct {
	Rules []AccrualRuleRule
}

func (a *AccrualRuleValidator) Validate(item *AccrualRule) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualRuleValidator) RequireValid(item *AccrualRule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualRuleValidator) ValidateAll(items []*AccrualRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualRuleValidator() *AccrualRuleValidator {
	return &AccrualRuleValidator{
		Rules: []AccrualRuleRule{
			&AccrualRuleRegionLengthRule{MaxLength: 64},
			&AccrualRuleRequiredCodeRule{Message: "accrual rule needs an entry"},
			&AccrualRuleBudgetRangeRule{Min: 1.7, Max: 1634.8},
		},
	}
}

// AccrualRuleStep is one step of the accrual rule calculation.
type AccrualRuleStep interface {
	Describe() string
	Adjust(item *AccrualRule, value float64) float64
}

type CapAccrualRuleAdjuster struct {
	Cap float64
}

var _ AccrualRuleStep = (*CapAccrualRuleAdjuster)(nil)

func (c *CapAccrualRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualRuleAdjuster) Adjust(item *AccrualRule, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAccrualRuleAdjuster struct {
	Step float64
}

var _ AccrualRuleStep = (*RoundingAccrualRuleAdjuster)(nil)

func (r *RoundingAccrualRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualRuleAdjuster) Adjust(item *AccrualRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RegionAccrualRuleAdjuster struct {
	Factors map[string]float64
}

var _ AccrualRuleStep = (*RegionAccrualRuleAdjuster)(nil)

func (r *RegionAccrualRuleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionAccrualRuleAdjuster) Adjust(item *AccrualRule, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AccrualRuleEngine runs the accrual rule steps in order and keeps a trace of each.
type AccrualRuleEngine struct {
	Steps   []AccrualRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualRuleEngine) Evaluate(item *AccrualRule) float64 {
	current := item.EffectiveTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualRuleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualRuleEngine) EvaluateAll(items []*AccrualRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualRuleEngine() *AccrualRuleEngine {
	return &AccrualRuleEngine{
		Steps: []AccrualRuleStep{
			&CapAccrualRuleAdjuster{Cap: 36972.0},
			&RoundingAccrualRuleAdjuster{Step: 5.0},
			&RegionAccrualRuleAdjuster{Factors: map[string]float64{"central": 0.78, "south": 0.78}},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 27207.1,
	}
}

// AccrualRuleView how screens and exports show a accrual rule.
type AccrualRuleView struct {
	CodeText     string
	Label        string
	Region       string
	ShelfCode    string
	ExpiresAt    string
	TaxCode      string
	Limit        string
	OwnerID      string
	SKU          string
	BudgetText   string
	DiscountRate string
	StatusLabel  string
}

func ToAccrualRuleView(item *AccrualRule) *AccrualRuleView {
	return &AccrualRuleView{
		CodeText:     text.Truncate(item.Code, 40),
		Label:        item.Label,
		Region:       item.Region,
		ShelfCode:    item.ShelfCode,
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		TaxCode:      item.TaxCode,
		Limit:        strconv.Itoa(item.Limit),
		OwnerID:      text.Truncate(item.OwnerID, 40),
		SKU:          item.SKU,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualRuleViews(items []*AccrualRule) []*AccrualRuleView {
	views := []*AccrualRuleView{}
	for _, item := range items {
		views = append(views, ToAccrualRuleView(item))
	}
	return views
}

func SumAccrualRuleView(view *AccrualRuleView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedLimit) + parsedBudget, nil
}

// AccrualRuleReport totals of accrual rules by region.
type AccrualRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualRuleReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"region", "count", "total", "share"})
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

func BuildAccrualRuleReport(title string, items []*AccrualRule, clockValue clock.Clock) *AccrualRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &AccrualRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AccrualRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizeAccrualRuleCode puts a accrual rule code in its canonical AR- form.
func NormalizeAccrualRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AR-") {
		return clean
	}
	return fmt.Sprintf("AR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAccrualRule runs the default retry policy against a probe that succeeds late.
func ProbeAccrualRule() int {
	policy := retry.DefaultPolicy("accrual-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAccrualRule names the band a accrual rule score falls in.
func ClassifyAccrualRule(score float64) string {
	if score < 26.8 {
		return "minimal"
	}
	if score < 40.6 {
		return "critical"
	}
	if score < 49.6 {
		return "low"
	}
	if score < 61.0 {
		return "watch"
	}
	return "high"
}
