package reservation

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

// OnboardingPlanStatus where a onboarding plan is in its life cycle.
type OnboardingPlanStatus string

const (
	OnboardingPlanStatusPlanned    OnboardingPlanStatus = "planned"
	OnboardingPlanStatusScheduled  OnboardingPlanStatus = "scheduled"
	OnboardingPlanStatusInProgress OnboardingPlanStatus = "in_progress"
	OnboardingPlanStatusCompleted  OnboardingPlanStatus = "completed"
	OnboardingPlanStatusCancelled  OnboardingPlanStatus = "cancelled"
)

// OnboardingPlan is one onboarding plan, with what the planners need to act on it.
type OnboardingPlan struct {
	Code      string
	Title     string
	SKU       string
	BatchSize int
	PackSize  int
	Revision  int
	Capacity  int
	Priority  int
	Status    OnboardingPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingPlan) IsTerminal() bool {
	switch o.Status {
	case OnboardingPlanStatusCancelled:
		return true
	}
	return false
}

func (o *OnboardingPlan) CanMoveTo(next OnboardingPlanStatus) bool {
	switch o.Status {
	case OnboardingPlanStatusPlanned:
		return next == OnboardingPlanStatusCompleted || next == OnboardingPlanStatusCancelled
	case OnboardingPlanStatusScheduled:
		return next == OnboardingPlanStatusCompleted || next == OnboardingPlanStatusCancelled
	case OnboardingPlanStatusInProgress:
		return next == OnboardingPlanStatusCancelled
	case OnboardingPlanStatusCompleted:
		switch next {
		case OnboardingPlanStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingPlan) MoveTo(next OnboardingPlanStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding plan %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Revision += 1
	return nil
}

func (o *OnboardingPlan) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Title)
}

func (o *OnboardingPlan) WeightedVolume() float64 {
	return math.Round(float64(o.Capacity)*float64(o.Priority)*100) / 100
}

func (o *OnboardingPlan) Copy() *OnboardingPlan {
	return &OnboardingPlan{
		Code:      o.Code,
		Title:     o.Title,
		SKU:       o.SKU,
		BatchSize: o.BatchSize,
		PackSize:  o.PackSize,
		Revision:  o.Revision,
		Capacity:  o.Capacity,
		Priority:  o.Priority,
		Status:    o.Status,
	}
}

func (o *OnboardingPlan) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingPlan starts a onboarding plan in status planned.
func NewOnboardingPlan(code string, title string) *OnboardingPlan {
	return &OnboardingPlan{
		Code:      code,
		Title:     title,
		SKU:       "",
		BatchSize: 0,
		PackSize:  0,
		Revision:  0,
		Capacity:  0,
		Priority:  0,
		Status:    OnboardingPlanStatusPlanned,
	}
}

// OnboardingPlanRule is a rule a onboarding plan must pass. Check returns its problems, or none.
type OnboardingPlanRule interface {
	Check(item *OnboardingPlan) []string
}

type OnboardingPlanCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingPlanRule = (*OnboardingPlanCodeLengthRule)(nil)

func (o *OnboardingPlanCodeLengthRule) Check(item *OnboardingPlan) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingPlanRequiredCodeRule struct {
	Message string
}

var _ OnboardingPlanRule = (*OnboardingPlanRequiredCodeRule)(nil)

func (o *OnboardingPlanRequiredCodeRule) Check(item *OnboardingPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingPlanSKULengthRule struct {
	MaxLength int
}

var _ OnboardingPlanRule = (*OnboardingPlanSKULengthRule)(nil)

func (o *OnboardingPlanSKULengthRule) Check(item *OnboardingPlan) []string {
	size := len(item.SKU)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingPlanBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ OnboardingPlanRule = (*OnboardingPlanBatchSizeRangeRule)(nil)

func (o *OnboardingPlanBatchSizeRangeRule) Check(item *OnboardingPlan) []string {
	value := item.BatchSize
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, o.Max))
	}
	return problems
}

// OnboardingPlanValidator runs every rule of a onboarding plan.
type OnboardingPlanValidator struct {
	Rules []OnboardingPlanRule
}

func (o *OnboardingPlanValidator) Validate(item *OnboardingPlan) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingPlanValidator) RequireValid(item *OnboardingPlan) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingPlanValidator) ValidateAll(items []*OnboardingPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingPlanValidator() *OnboardingPlanValidator {
	return &OnboardingPlanValidator{
		Rules: []OnboardingPlanRule{
			&OnboardingPlanCodeLengthRule{MaxLength: 86400},
			&OnboardingPlanRequiredCodeRule{Message: "onboarding plan needs this field"},
			&OnboardingPlanSKULengthRule{MaxLength: 3600},
			&OnboardingPlanBatchSizeRangeRule{Min: 16, Max: 16},
		},
	}
}

// OnboardingPlanStep is one step of the onboarding plan calculation.
type OnboardingPlanStep interface {
	Describe() string
	Adjust(item *OnboardingPlan, value float64) float64
}

type RoundingOnboardingPlanAdjuster struct {
	Step float64
}

var _ OnboardingPlanStep = (*RoundingOnboardingPlanAdjuster)(nil)

func (r *RoundingOnboardingPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingPlanAdjuster) Adjust(item *OnboardingPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredOnboardingPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingPlanStep = (*TieredOnboardingPlanAdjuster)(nil)

func (topa *TieredOnboardingPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topa.Bounds))
}

func (topa *TieredOnboardingPlanAdjuster) Adjust(item *OnboardingPlan, value float64) float64 {
	for index := range len(topa.Bounds) {
		if value <= topa.Bounds[index] && index < len(topa.Rates) {
			return value * topa.Rates[index]
		}
	}
	return value
}

type CapOnboardingPlanAdjuster struct {
	Cap float64
}

var _ OnboardingPlanStep = (*CapOnboardingPlanAdjuster)(nil)

func (c *CapOnboardingPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingPlanAdjuster) Adjust(item *OnboardingPlan, value float64) float64 {
	return min(value, c.Cap)
}

type TitleOnboardingPlanAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingPlanStep = (*TitleOnboardingPlanAdjuster)(nil)

func (topa *TitleOnboardingPlanAdjuster) Describe() string {
	return "by title"
}

func (topa *TitleOnboardingPlanAdjuster) Adjust(item *OnboardingPlan, value float64) float64 {
	factor, ok := topa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type OnboardingPlanRevisionOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingPlanStep = (*OnboardingPlanRevisionOffsetAdjuster)(nil)

func (o *OnboardingPlanRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", o.Weight)
}

func (o *OnboardingPlanRevisionOffsetAdjuster) Adjust(item *OnboardingPlan, value float64) float64 {
	return value + float64(item.Revision)*o.Weight
}

type MinimumOnboardingPlanAdjuster struct {
	Minimum float64
}

var _ OnboardingPlanStep = (*MinimumOnboardingPlanAdjuster)(nil)

func (m *MinimumOnboardingPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingPlanAdjuster) Adjust(item *OnboardingPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// OnboardingPlanEngine runs the onboarding plan steps in order and keeps a trace of each.
type OnboardingPlanEngine struct {
	Steps   []OnboardingPlanStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingPlanEngine) Compute(item *OnboardingPlan) float64 {
	current := item.WeightedVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingPlanEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingPlanEngine) EvaluateAll(items []*OnboardingPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOnboardingPlanEngine() *OnboardingPlanEngine {
	return &OnboardingPlanEngine{
		Steps: []OnboardingPlanStep{
			&RoundingOnboardingPlanAdjuster{Step: 0.05},
			&TieredOnboardingPlanAdjuster{
				Bounds: []float64{1796.0, 3005.0, 8128.0},
				Rates:  []float64{0.98, 0.81, 0.91},
			},
			&CapOnboardingPlanAdjuster{Cap: 46222.0},
			&TitleOnboardingPlanAdjuster{Factors: map[string]float64{"east": 1.23, "north": 0.8, "west": 0.75}},
			&OnboardingPlanRevisionOffsetAdjuster{Weight: 1.92},
			&MinimumOnboardingPlanAdjuster{Minimum: 30.1},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 64184.0,
	}
}

// OnboardingPlanView how screens and exports show a onboarding plan.
type OnboardingPlanView struct {
	Code         string
	TitleText    string
	SKU          string
	BatchSize    string
	PackSize     string
	Revision     string
	CapacityText string
	Priority     string
	StatusLabel  string
}

func ToOnboardingPlanView(item *OnboardingPlan) *OnboardingPlanView {
	return &OnboardingPlanView{
		Code:         item.Code,
		TitleText:    item.Title,
		SKU:          item.SKU,
		BatchSize:    strconv.Itoa(item.BatchSize),
		PackSize:     strconv.Itoa(item.PackSize),
		Revision:     strconv.Itoa(item.Revision),
		CapacityText: strconv.Itoa(item.Capacity),
		Priority:     strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingPlanViews(items []*OnboardingPlan) []*OnboardingPlanView {
	views := []*OnboardingPlanView{}
	for _, item := range items {
		views = append(views, ToOnboardingPlanView(item))
	}
	return views
}

func SumOnboardingPlanView(view *OnboardingPlanView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedPackSize) + float64(parsedRevision), nil
}

// OnboardingPlanReport totals of onboarding plans by title.
type OnboardingPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingPlanReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingPlanReport(title string, items []*OnboardingPlan, clockValue clock.Clock) *OnboardingPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &OnboardingPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyOnboardingPlan names the band a onboarding plan score falls in.
func ClassifyOnboardingPlan(score float64) string {
	if score < 49.8 {
		return "low"
	}
	if score < 63.0 {
		return "watch"
	}
	return "high"
}

// NormalizeOnboardingPlanCode puts a onboarding plan code in its canonical OP- form.
func NormalizeOnboardingPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OP-") {
		return clean
	}
	return fmt.Sprintf("OP-%v", strings.ReplaceAll(clean, " ", "-"))
}
