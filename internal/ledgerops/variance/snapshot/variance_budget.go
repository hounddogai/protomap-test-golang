package snapshot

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

// VarianceBudgetStatus where a variance budget is in its life cycle.
type VarianceBudgetStatus string

const (
	VarianceBudgetStatusCreated   VarianceBudgetStatus = "created"
	VarianceBudgetStatusValidated VarianceBudgetStatus = "validated"
	VarianceBudgetStatusPublished VarianceBudgetStatus = "published"
	VarianceBudgetStatusRetired   VarianceBudgetStatus = "retired"
)

// VarianceBudget is the record of a variance budget and its current status.
type VarianceBudget struct {
	Code       string
	Name       string
	Sequence   int
	Country    string
	Visible    bool
	PromoCode  string
	Attributes map[string]string
	BatchSize  int
	Status     VarianceBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceBudget) IsTerminal() bool {
	switch v.Status {
	case VarianceBudgetStatusRetired:
		return true
	}
	return false
}

func (v *VarianceBudget) CanMoveTo(next VarianceBudgetStatus) bool {
	switch v.Status {
	case VarianceBudgetStatusCreated:
		return next == VarianceBudgetStatusValidated || next == VarianceBudgetStatusRetired
	case VarianceBudgetStatusValidated:
		switch next {
		case VarianceBudgetStatusRetired:
			return true
		}
		return false
	case VarianceBudgetStatusPublished:
		switch next {
		case VarianceBudgetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceBudget) MoveTo(next VarianceBudgetStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance budget %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceBudget) Label() string {
	return fmt.Sprintf("%v %v", "variance budget", v.Code)
}

func (v *VarianceBudget) Attribute(key string, fallback string) string {
	found, ok := v.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (v *VarianceBudget) EffectiveValue() float64 {
	return math.Round(float64(v.BatchSize)*float64(v.Sequence)*100) / 100
}

func (v *VarianceBudget) Copy() *VarianceBudget {
	return &VarianceBudget{
		Code:       v.Code,
		Name:       v.Name,
		Sequence:   v.Sequence,
		Country:    v.Country,
		Visible:    v.Visible,
		PromoCode:  v.PromoCode,
		Attributes: v.Attributes,
		BatchSize:  v.BatchSize,
		Status:     v.Status,
	}
}

func (v *VarianceBudget) GroupKey() string {
	return text.Normalize(v.Country)
}

// NewVarianceBudget starts a variance budget in status created.
func NewVarianceBudget(code string, name string) *VarianceBudget {
	return &VarianceBudget{
		Code:       code,
		Name:       name,
		Sequence:   0,
		Country:    "",
		Visible:    false,
		PromoCode:  "",
		Attributes: map[string]string{},
		BatchSize:  0,
		Status:     VarianceBudgetStatusCreated,
	}
}

// VarianceBudgetRule is a rule a variance budget must pass. Check returns its problems, or none.
type VarianceBudgetRule interface {
	Check(item *VarianceBudget) []string
}

type VarianceBudgetRequiredCodeRule struct {
	Message string
}

var _ VarianceBudgetRule = (*VarianceBudgetRequiredCodeRule)(nil)

func (v *VarianceBudgetRequiredCodeRule) Check(item *VarianceBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceBudgetSequenceRangeRule struct {
	Min int
	Max int
}

var _ VarianceBudgetRule = (*VarianceBudgetSequenceRangeRule)(nil)

func (v *VarianceBudgetSequenceRangeRule) Check(item *VarianceBudget) []string {
	value := item.Sequence
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceBudgetCountryLengthRule struct {
	MaxLength int
}

var _ VarianceBudgetRule = (*VarianceBudgetCountryLengthRule)(nil)

func (v *VarianceBudgetCountryLengthRule) Check(item *VarianceBudget) []string {
	size := len(item.Country)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceBudgetAllowedPromoCodeRule struct {
	Allowed []string
}

var _ VarianceBudgetRule = (*VarianceBudgetAllowedPromoCodeRule)(nil)

func (v *VarianceBudgetAllowedPromoCodeRule) Check(item *VarianceBudget) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is not allowed", item.PromoCode)}
	}
	return []string{}
}

type VarianceBudgetNameLengthRule struct {
	MaxLength int
}

var _ VarianceBudgetRule = (*VarianceBudgetNameLengthRule)(nil)

func (v *VarianceBudgetNameLengthRule) Check(item *VarianceBudget) []string {
	size := len(item.Name)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceBudgetValidator runs every rule of a variance budget.
type VarianceBudgetValidator struct {
	Rules []VarianceBudgetRule
}

func (v *VarianceBudgetValidator) Validate(item *VarianceBudget) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceBudgetValidator) RequireValid(item *VarianceBudget) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceBudgetValidator) ValidateAll(items []*VarianceBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceBudgetValidator() *VarianceBudgetValidator {
	return &VarianceBudgetValidator{
		Rules: []VarianceBudgetRule{
			&VarianceBudgetRequiredCodeRule{Message: "variance budget needs a value"},
			&VarianceBudgetSequenceRangeRule{Min: 255, Max: 1000},
			&VarianceBudgetCountryLengthRule{MaxLength: 64},
			&VarianceBudgetAllowedPromoCodeRule{Allowed: []string{"primary", "batched", "regional"}},
			&VarianceBudgetNameLengthRule{MaxLength: 64},
		},
	}
}

// VarianceBudgetModifier is one step of the variance budget calculation.
type VarianceBudgetModifier interface {
	Describe() string
	Adjust(item *VarianceBudget, value float64) float64
}

type CapVarianceBudgetAdjuster struct {
	Cap float64
}

var _ VarianceBudgetModifier = (*CapVarianceBudgetAdjuster)(nil)

func (c *CapVarianceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceBudgetAdjuster) Adjust(item *VarianceBudget, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumVarianceBudgetAdjuster struct {
	Minimum float64
}

var _ VarianceBudgetModifier = (*MinimumVarianceBudgetAdjuster)(nil)

func (m *MinimumVarianceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumVarianceBudgetAdjuster) Adjust(item *VarianceBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentVarianceBudgetAdjuster struct {
	Percent float64
}

var _ VarianceBudgetModifier = (*PercentVarianceBudgetAdjuster)(nil)

func (p *PercentVarianceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceBudgetAdjuster) Adjust(item *VarianceBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// VarianceBudgetEngine runs the variance budget steps in order and keeps a trace of each.
type VarianceBudgetEngine struct {
	Steps   []VarianceBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceBudgetEngine) Evaluate(item *VarianceBudget) float64 {
	current := item.EffectiveValue()
	v.Trace = []string{}
	for index := range len(v.Steps) {
		step := v.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			v.Trace = append(v.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < v.Floor {
		return v.Floor
	}
	if current > v.Ceiling {
		return v.Ceiling
	}
	return current
}

func (v *VarianceBudgetEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceBudgetEngine) EvaluateAll(items []*VarianceBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Evaluate(item)
	}
	return results
}

func DefaultVarianceBudgetEngine() *VarianceBudgetEngine {
	return &VarianceBudgetEngine{
		Steps: []VarianceBudgetModifier{
			&CapVarianceBudgetAdjuster{Cap: 30251.0},
			&MinimumVarianceBudgetAdjuster{Minimum: 30.7},
			&PercentVarianceBudgetAdjuster{Percent: -11.1},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 68332.7,
	}
}

// VarianceBudgetReport totals of variance budgets by country.
type VarianceBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceBudgetReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceBudgetReport(title string, items []*VarianceBudget, clockValue clock.Clock) *VarianceBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &VarianceBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func VarianceBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func VarianceBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeVarianceBudgetCode puts a variance budget code in its canonical VB- form.
func NormalizeVarianceBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VB-") {
		return clean
	}
	return fmt.Sprintf("VB-%v", strings.ReplaceAll(clean, " ", "-"))
}
