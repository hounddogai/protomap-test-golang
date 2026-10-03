// Package budget holds the promo plan budget records of pricingops's promo plan work, and the rules, stores,
// and calculations around them.
package budget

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

// PromoPlanBudgetStatus where a promo plan budget is in its life cycle.
type PromoPlanBudgetStatus string

const (
	PromoPlanBudgetStatusOpen     PromoPlanBudgetStatus = "open"
	PromoPlanBudgetStatusInReview PromoPlanBudgetStatus = "in_review"
	PromoPlanBudgetStatusResolved PromoPlanBudgetStatus = "resolved"
	PromoPlanBudgetStatusReopened PromoPlanBudgetStatus = "reopened"
	PromoPlanBudgetStatusArchived PromoPlanBudgetStatus = "archived"
)

// PromoPlanBudget is one promo plan budget, with what the planners need to act on it.
type PromoPlanBudget struct {
	Code        string
	Title       string
	PromoCode   string
	Label       string
	PackSize    int
	ExternalRef string
	Threshold   float64
	Quantity    int
	Status      PromoPlanBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanBudget) IsTerminal() bool {
	switch p.Status {
	case PromoPlanBudgetStatusArchived:
		return true
	}
	return false
}

func (p *PromoPlanBudget) CanMoveTo(next PromoPlanBudgetStatus) bool {
	switch p.Status {
	case PromoPlanBudgetStatusOpen:
		switch next {
		case PromoPlanBudgetStatusResolved:
			return true
		}
		return false
	case PromoPlanBudgetStatusInReview:
		return next == PromoPlanBudgetStatusResolved || next == PromoPlanBudgetStatusArchived
	case PromoPlanBudgetStatusResolved:
		switch next {
		case PromoPlanBudgetStatusReopened, PromoPlanBudgetStatusArchived:
			return true
		}
		return false
	case PromoPlanBudgetStatusReopened:
		return next == PromoPlanBudgetStatusArchived
	}
	return false
}

func (p *PromoPlanBudget) MoveTo(next PromoPlanBudgetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan budget %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanBudget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "promo plan budget", p.Code)
}

func (p *PromoPlanBudget) ProjectedTotal() float64 {
	return math.Round((float64(p.PackSize)-p.Threshold)*100) / 100
}

func (p *PromoPlanBudget) Copy() *PromoPlanBudget {
	return &PromoPlanBudget{
		Code:        p.Code,
		Title:       p.Title,
		PromoCode:   p.PromoCode,
		Label:       p.Label,
		PackSize:    p.PackSize,
		ExternalRef: p.ExternalRef,
		Threshold:   p.Threshold,
		Quantity:    p.Quantity,
		Status:      p.Status,
	}
}

func (p *PromoPlanBudget) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPromoPlanBudget starts a promo plan budget in status open.
func NewPromoPlanBudget(code string, title string) *PromoPlanBudget {
	return &PromoPlanBudget{
		Code:        code,
		Title:       title,
		PromoCode:   "",
		Label:       "",
		PackSize:    0,
		ExternalRef: "",
		Threshold:   0.0,
		Quantity:    0,
		Status:      PromoPlanBudgetStatusOpen,
	}
}

// PromoPlanBudgetRule is a rule a promo plan budget must pass. Check returns its problems, or none.
type PromoPlanBudgetRule interface {
	Check(item *PromoPlanBudget) []string
}

type PromoPlanBudgetQuantityRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanBudgetRule = (*PromoPlanBudgetQuantityRangeRule)(nil)

func (p *PromoPlanBudgetQuantityRangeRule) Check(item *PromoPlanBudget) []string {
	value := item.Quantity
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanBudgetRequiredTitleRule struct {
	Message string
}

var _ PromoPlanBudgetRule = (*PromoPlanBudgetRequiredTitleRule)(nil)

func (p *PromoPlanBudgetRequiredTitleRule) Check(item *PromoPlanBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanBudgetPromoCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanBudgetRule = (*PromoPlanBudgetPromoCodeLengthRule)(nil)

func (p *PromoPlanBudgetPromoCodeLengthRule) Check(item *PromoPlanBudget) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanBudgetAllowedCodeRule struct {
	Allowed []string
}

var _ PromoPlanBudgetRule = (*PromoPlanBudgetAllowedCodeRule)(nil)

func (p *PromoPlanBudgetAllowedCodeRule) Check(item *PromoPlanBudget) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type PromoPlanBudgetPackSizeRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanBudgetRule = (*PromoPlanBudgetPackSizeRangeRule)(nil)

func (p *PromoPlanBudgetPackSizeRangeRule) Check(item *PromoPlanBudget) []string {
	value := item.PackSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, p.Max))
	}
	return problems
}

// PromoPlanBudgetValidator runs every rule of a promo plan budget.
type PromoPlanBudgetValidator struct {
	Rules []PromoPlanBudgetRule
}

func (p *PromoPlanBudgetValidator) Validate(item *PromoPlanBudget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PromoPlanBudgetValidator) RequireValid(item *PromoPlanBudget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanBudgetValidator) ValidateAll(items []*PromoPlanBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanBudgetValidator() *PromoPlanBudgetValidator {
	return &PromoPlanBudgetValidator{
		Rules: []PromoPlanBudgetRule{
			&PromoPlanBudgetQuantityRangeRule{Min: 64, Max: 3600},
			&PromoPlanBudgetRequiredTitleRule{Message: "promo plan budget needs an entry"},
			&PromoPlanBudgetPromoCodeLengthRule{MaxLength: 64},
			&PromoPlanBudgetAllowedCodeRule{Allowed: []string{"regional", "capped", "legacy"}},
			&PromoPlanBudgetPackSizeRangeRule{Min: 64, Max: 255},
		},
	}
}

// PromoPlanBudgetAdjuster is one step of the promo plan budget calculation.
type PromoPlanBudgetAdjuster interface {
	Describe() string
	Adjust(item *PromoPlanBudget, value float64) float64
}

type PercentPromoPlanBudgetAdjuster struct {
	Percent float64
}

var _ PromoPlanBudgetAdjuster = (*PercentPromoPlanBudgetAdjuster)(nil)

func (p *PercentPromoPlanBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanBudgetAdjuster) Adjust(item *PromoPlanBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPromoPlanBudgetAdjuster struct {
	Step float64
}

var _ PromoPlanBudgetAdjuster = (*RoundingPromoPlanBudgetAdjuster)(nil)

func (r *RoundingPromoPlanBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPromoPlanBudgetAdjuster) Adjust(item *PromoPlanBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitlePromoPlanBudgetAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanBudgetAdjuster = (*TitlePromoPlanBudgetAdjuster)(nil)

func (tppba *TitlePromoPlanBudgetAdjuster) Describe() string {
	return "by title"
}

func (tppba *TitlePromoPlanBudgetAdjuster) Adjust(item *PromoPlanBudget, value float64) float64 {
	factor, ok := tppba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPromoPlanBudgetAdjuster struct {
	Minimum float64
}

var _ PromoPlanBudgetAdjuster = (*MinimumPromoPlanBudgetAdjuster)(nil)

func (m *MinimumPromoPlanBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanBudgetAdjuster) Adjust(item *PromoPlanBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPromoPlanBudgetAdjuster struct {
	Cap float64
}

var _ PromoPlanBudgetAdjuster = (*CapPromoPlanBudgetAdjuster)(nil)

func (c *CapPromoPlanBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPromoPlanBudgetAdjuster) Adjust(item *PromoPlanBudget, value float64) float64 {
	return min(value, c.Cap)
}

// PromoPlanBudgetEngine runs the promo plan budget steps in order and keeps a trace of each.
type PromoPlanBudgetEngine struct {
	Steps   []PromoPlanBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanBudgetEngine) Run(item *PromoPlanBudget) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PromoPlanBudgetEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanBudgetEngine) EvaluateAll(items []*PromoPlanBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPromoPlanBudgetEngine() *PromoPlanBudgetEngine {
	return &PromoPlanBudgetEngine{
		Steps: []PromoPlanBudgetAdjuster{
			&PercentPromoPlanBudgetAdjuster{Percent: 12.0},
			&RoundingPromoPlanBudgetAdjuster{Step: 0.05},
			&TitlePromoPlanBudgetAdjuster{Factors: map[string]float64{"retail": 1.19, "online": 1.11}},
			&MinimumPromoPlanBudgetAdjuster{Minimum: 5.4},
			&CapPromoPlanBudgetAdjuster{Cap: 20815.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 34311.8,
	}
}

// PromoPlanBudgetReport totals of promo plan budgets by title.
type PromoPlanBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanBudgetReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanBudgetReport(title string, items []*PromoPlanBudget, clockValue clock.Clock) *PromoPlanBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &PromoPlanBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanBudgetBudgetFit counts how many amounts fit in a budget of 61625.0, in order.
func PromoPlanBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61625.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePromoPlanBudgetCode puts a promo plan budget code in its canonical PPB- form.
func NormalizePromoPlanBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPB-") {
		return clean
	}
	return fmt.Sprintf("PPB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PromoPlanBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PromoPlanBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
