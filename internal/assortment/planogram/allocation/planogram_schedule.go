package allocation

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

// PlanogramScheduleStatus where a planogram schedule is in its life cycle.
type PlanogramScheduleStatus string

const (
	PlanogramScheduleStatusCreated   PlanogramScheduleStatus = "created"
	PlanogramScheduleStatusValidated PlanogramScheduleStatus = "validated"
	PlanogramScheduleStatusPublished PlanogramScheduleStatus = "published"
	PlanogramScheduleStatusRetired   PlanogramScheduleStatus = "retired"
)

// PlanogramSchedule is the record of a planogram schedule and its current status.
type PlanogramSchedule struct {
	Code      string
	Name      string
	Minimum   float64
	Unit      string
	Visible   bool
	Currency  string
	ListPrice float64
	Locale    string
	Amount    float64
	Status    PlanogramScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramSchedule) IsTerminal() bool {
	switch p.Status {
	case PlanogramScheduleStatusRetired:
		return true
	}
	return false
}

func (p *PlanogramSchedule) CanMoveTo(next PlanogramScheduleStatus) bool {
	switch p.Status {
	case PlanogramScheduleStatusCreated:
		return next == PlanogramScheduleStatusPublished || next == PlanogramScheduleStatusRetired
	case PlanogramScheduleStatusValidated:
		switch next {
		case PlanogramScheduleStatusRetired:
			return true
		}
		return false
	case PlanogramScheduleStatusPublished:
		return next == PlanogramScheduleStatusRetired
	}
	return false
}

func (p *PlanogramSchedule) MoveTo(next PlanogramScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramSchedule) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PlanogramSchedule) EffectiveLoad() float64 {
	return math.Round((p.Minimum-p.Amount)*100) / 100
}

func (p *PlanogramSchedule) Copy() *PlanogramSchedule {
	return &PlanogramSchedule{
		Code:      p.Code,
		Name:      p.Name,
		Minimum:   p.Minimum,
		Unit:      p.Unit,
		Visible:   p.Visible,
		Currency:  p.Currency,
		ListPrice: p.ListPrice,
		Locale:    p.Locale,
		Amount:    p.Amount,
		Status:    p.Status,
	}
}

func (p *PlanogramSchedule) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPlanogramSchedule starts a planogram schedule in status created.
func NewPlanogramSchedule(code string, name string) *PlanogramSchedule {
	return &PlanogramSchedule{
		Code:      code,
		Name:      name,
		Minimum:   0.0,
		Unit:      "",
		Visible:   false,
		Currency:  "",
		ListPrice: 0.0,
		Locale:    "",
		Amount:    0.0,
		Status:    PlanogramScheduleStatusCreated,
	}
}

// PlanogramScheduleRule is a rule a planogram schedule must pass. Check returns its problems, or none.
type PlanogramScheduleRule interface {
	Check(item *PlanogramSchedule) []string
}

type PlanogramScheduleVisibleGuardRule struct {
	Limit float64
}

var _ PlanogramScheduleRule = (*PlanogramScheduleVisibleGuardRule)(nil)

func (p *PlanogramScheduleVisibleGuardRule) Check(item *PlanogramSchedule) []string {
	if item.Visible && item.Minimum > p.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while visible", item.Minimum, p.Limit)}
	}
	return []string{}
}

type PlanogramScheduleAmountRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramScheduleRule = (*PlanogramScheduleAmountRangeRule)(nil)

func (p *PlanogramScheduleAmountRangeRule) Check(item *PlanogramSchedule) []string {
	value := item.Amount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramScheduleMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramScheduleRule = (*PlanogramScheduleMinimumRangeRule)(nil)

func (p *PlanogramScheduleMinimumRangeRule) Check(item *PlanogramSchedule) []string {
	value := item.Minimum
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramScheduleAllowedCurrencyRule struct {
	Allowed []string
}

var _ PlanogramScheduleRule = (*PlanogramScheduleAllowedCurrencyRule)(nil)

func (p *PlanogramScheduleAllowedCurrencyRule) Check(item *PlanogramSchedule) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is blocked", item.Currency)}
	}
	return []string{}
}

type PlanogramScheduleCurrencyLengthRule struct {
	MaxLength int
}

var _ PlanogramScheduleRule = (*PlanogramScheduleCurrencyLengthRule)(nil)

func (p *PlanogramScheduleCurrencyLengthRule) Check(item *PlanogramSchedule) []string {
	size := len(item.Currency)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PlanogramScheduleValidator runs every rule of a planogram schedule.
type PlanogramScheduleValidator struct {
	Rules []PlanogramScheduleRule
}

func (p *PlanogramScheduleValidator) Validate(item *PlanogramSchedule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramScheduleValidator) RequireValid(item *PlanogramSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramScheduleValidator) ValidateAll(items []*PlanogramSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramScheduleValidator() *PlanogramScheduleValidator {
	return &PlanogramScheduleValidator{
		Rules: []PlanogramScheduleRule{
			&PlanogramScheduleVisibleGuardRule{Limit: 4.0},
			&PlanogramScheduleAmountRangeRule{Min: 8.5, Max: 375.9},
			&PlanogramScheduleMinimumRangeRule{Min: 3.4, Max: 1959.3},
			&PlanogramScheduleAllowedCurrencyRule{Allowed: []string{"rolling", "default", "seasonal"}},
			&PlanogramScheduleCurrencyLengthRule{MaxLength: 255},
		},
	}
}

// PlanogramScheduleAdjuster is one step of the planogram schedule calculation.
type PlanogramScheduleAdjuster interface {
	Describe() string
	Adjust(item *PlanogramSchedule, value float64) float64
}

type MinimumPlanogramScheduleAdjuster struct {
	Minimum float64
}

var _ PlanogramScheduleAdjuster = (*MinimumPlanogramScheduleAdjuster)(nil)

func (m *MinimumPlanogramScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramScheduleAdjuster) Adjust(item *PlanogramSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPlanogramScheduleAdjuster struct {
	Step float64
}

var _ PlanogramScheduleAdjuster = (*RoundingPlanogramScheduleAdjuster)(nil)

func (r *RoundingPlanogramScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramScheduleAdjuster) Adjust(item *PlanogramSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PlanogramScheduleMinimumOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramScheduleAdjuster = (*PlanogramScheduleMinimumOffsetAdjuster)(nil)

func (p *PlanogramScheduleMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", p.Weight)
}

func (p *PlanogramScheduleMinimumOffsetAdjuster) Adjust(item *PlanogramSchedule, value float64) float64 {
	return value + item.Minimum*p.Weight
}

type CapPlanogramScheduleAdjuster struct {
	Cap float64
}

var _ PlanogramScheduleAdjuster = (*CapPlanogramScheduleAdjuster)(nil)

func (c *CapPlanogramScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPlanogramScheduleAdjuster) Adjust(item *PlanogramSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPlanogramScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramScheduleAdjuster = (*TieredPlanogramScheduleAdjuster)(nil)

func (tpsa *TieredPlanogramScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsa.Bounds))
}

func (tpsa *TieredPlanogramScheduleAdjuster) Adjust(item *PlanogramSchedule, value float64) float64 {
	for index := range len(tpsa.Bounds) {
		if value <= tpsa.Bounds[index] && index < len(tpsa.Rates) {
			return value * tpsa.Rates[index]
		}
	}
	return value
}

// PlanogramScheduleEngine runs the planogram schedule steps in order and keeps a trace of each.
type PlanogramScheduleEngine struct {
	Steps   []PlanogramScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramScheduleEngine) Compute(item *PlanogramSchedule) float64 {
	current := item.EffectiveLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramScheduleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramScheduleEngine) EvaluateAll(items []*PlanogramSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPlanogramScheduleEngine() *PlanogramScheduleEngine {
	return &PlanogramScheduleEngine{
		Steps: []PlanogramScheduleAdjuster{
			&MinimumPlanogramScheduleAdjuster{Minimum: 25.1},
			&RoundingPlanogramScheduleAdjuster{Step: 0.05},
			&PlanogramScheduleMinimumOffsetAdjuster{Weight: 1.29},
			&CapPlanogramScheduleAdjuster{Cap: 14908.0},
			&TieredPlanogramScheduleAdjuster{Bounds: []float64{3816.0, 4240.0}, Rates: []float64{0.82, 0.83}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 20134.9,
	}
}

// PlanogramScheduleReport totals of planogram schedules by unit.
type PlanogramScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramScheduleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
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

func BuildPlanogramScheduleReport(title string, items []*PlanogramSchedule, clockValue clock.Clock) *PlanogramScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &PlanogramScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PlanogramScheduleBudgetFit counts how many amounts fit in a budget of 51793.0, in order.
func PlanogramScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51793.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePlanogramScheduleCode puts a planogram schedule code in its canonical PS- form.
func NormalizePlanogramScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PS-") {
		return clean
	}
	return fmt.Sprintf("PS-%v", strings.ReplaceAll(clean, " ", "-"))
}
