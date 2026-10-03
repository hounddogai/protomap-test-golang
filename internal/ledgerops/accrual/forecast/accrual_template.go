package forecast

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

// AccrualTemplateStatus where a accrual template is in its life cycle.
type AccrualTemplateStatus string

const (
	AccrualTemplateStatusCreated   AccrualTemplateStatus = "created"
	AccrualTemplateStatusValidated AccrualTemplateStatus = "validated"
	AccrualTemplateStatusPublished AccrualTemplateStatus = "published"
	AccrualTemplateStatusRetired   AccrualTemplateStatus = "retired"
)

// AccrualTemplate is the record of a accrual template and its current status.
type AccrualTemplate struct {
	Code      string
	Label     string
	VendorID  string
	Notes     string
	PackSize  int
	BatchSize int
	Cost      float64
	Maximum   float64
	Locale    string
	Status    AccrualTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualTemplate) IsTerminal() bool {
	switch a.Status {
	case AccrualTemplateStatusRetired:
		return true
	}
	return false
}

func (a *AccrualTemplate) CanMoveTo(next AccrualTemplateStatus) bool {
	switch a.Status {
	case AccrualTemplateStatusCreated:
		return next == AccrualTemplateStatusPublished || next == AccrualTemplateStatusRetired
	case AccrualTemplateStatusValidated:
		switch next {
		case AccrualTemplateStatusRetired:
			return true
		}
		return false
	case AccrualTemplateStatusPublished:
		switch next {
		case AccrualTemplateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualTemplate) MoveTo(next AccrualTemplateStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual template %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual template", a.Code)
}

func (a *AccrualTemplate) EffectiveTotal() float64 {
	return math.Round(a.Maximum*float64(a.PackSize)*100) / 100
}

func (a *AccrualTemplate) Copy() *AccrualTemplate {
	return &AccrualTemplate{
		Code:      a.Code,
		Label:     a.Label,
		VendorID:  a.VendorID,
		Notes:     a.Notes,
		PackSize:  a.PackSize,
		BatchSize: a.BatchSize,
		Cost:      a.Cost,
		Maximum:   a.Maximum,
		Locale:    a.Locale,
		Status:    a.Status,
	}
}

func (a *AccrualTemplate) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAccrualTemplate starts a accrual template in status created.
func NewAccrualTemplate(code string, label string) *AccrualTemplate {
	return &AccrualTemplate{
		Code:      code,
		Label:     label,
		VendorID:  "",
		Notes:     "",
		PackSize:  0,
		BatchSize: 0,
		Cost:      0.0,
		Maximum:   0.0,
		Locale:    "",
		Status:    AccrualTemplateStatusCreated,
	}
}

// AccrualTemplateRule is a rule a accrual template must pass. Check returns its problems, or none.
type AccrualTemplateRule interface {
	Check(item *AccrualTemplate) []string
}

type AccrualTemplateRequiredLabelRule struct {
	Message string
}

var _ AccrualTemplateRule = (*AccrualTemplateRequiredLabelRule)(nil)

func (a *AccrualTemplateRequiredLabelRule) Check(item *AccrualTemplate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualTemplateBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ AccrualTemplateRule = (*AccrualTemplateBatchSizeRangeRule)(nil)

func (a *AccrualTemplateBatchSizeRangeRule) Check(item *AccrualTemplate) []string {
	value := item.BatchSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualTemplateCostRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualTemplateRule = (*AccrualTemplateCostRangeRule)(nil)

func (a *AccrualTemplateCostRangeRule) Check(item *AccrualTemplate) []string {
	value := item.Cost
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AccrualTemplateValidator runs every rule of a accrual template.
type AccrualTemplateValidator struct {
	Rules []AccrualTemplateRule
}

func (a *AccrualTemplateValidator) Validate(item *AccrualTemplate) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualTemplateValidator) RequireValid(item *AccrualTemplate) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualTemplateValidator) ValidateAll(items []*AccrualTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualTemplateValidator() *AccrualTemplateValidator {
	return &AccrualTemplateValidator{
		Rules: []AccrualTemplateRule{
			&AccrualTemplateRequiredLabelRule{Message: "accrual template needs a value"},
			&AccrualTemplateBatchSizeRangeRule{Min: 255, Max: 86400},
			&AccrualTemplateCostRangeRule{Min: 5.2, Max: 4026.5},
		},
	}
}

// AccrualTemplateStep is one step of the accrual template calculation.
type AccrualTemplateStep interface {
	Describe() string
	Adjust(item *AccrualTemplate, value float64) float64
}

type AccrualTemplateBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ AccrualTemplateStep = (*AccrualTemplateBatchSizeOffsetAdjuster)(nil)

func (a *AccrualTemplateBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", a.Weight)
}

func (a *AccrualTemplateBatchSizeOffsetAdjuster) Adjust(item *AccrualTemplate, value float64) float64 {
	return value + float64(item.BatchSize)*a.Weight
}

type PercentAccrualTemplateAdjuster struct {
	Percent float64
}

var _ AccrualTemplateStep = (*PercentAccrualTemplateAdjuster)(nil)

func (p *PercentAccrualTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualTemplateAdjuster) Adjust(item *AccrualTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAccrualTemplateAdjuster struct {
	Step float64
}

var _ AccrualTemplateStep = (*RoundingAccrualTemplateAdjuster)(nil)

func (r *RoundingAccrualTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualTemplateAdjuster) Adjust(item *AccrualTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AccrualTemplateEngine runs the accrual template steps in order and keeps a trace of each.
type AccrualTemplateEngine struct {
	Steps   []AccrualTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualTemplateEngine) Evaluate(item *AccrualTemplate) float64 {
	current := item.EffectiveTotal()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualTemplateEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualTemplateEngine) EvaluateAll(items []*AccrualTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualTemplateEngine() *AccrualTemplateEngine {
	return &AccrualTemplateEngine{
		Steps: []AccrualTemplateStep{
			&AccrualTemplateBatchSizeOffsetAdjuster{Weight: 1.92},
			&PercentAccrualTemplateAdjuster{Percent: -23.9},
			&RoundingAccrualTemplateAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 91391.4,
	}
}

// AccrualTemplateView how screens and exports show a accrual template.
type AccrualTemplateView struct {
	Code          string
	Label         string
	VendorIDText  string
	NotesText     string
	PackSize      string
	BatchSizeText string
	Cost          string
	Maximum       string
	Locale        string
	StatusLabel   string
}

func ToAccrualTemplateView(item *AccrualTemplate) *AccrualTemplateView {
	return &AccrualTemplateView{
		Code:          item.Code,
		Label:         item.Label,
		VendorIDText:  text.Truncate(item.VendorID, 120),
		NotesText:     item.Notes,
		PackSize:      strconv.Itoa(item.PackSize),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Locale:        text.Truncate(item.Locale, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualTemplateViews(items []*AccrualTemplate) []*AccrualTemplateView {
	views := []*AccrualTemplateView{}
	for _, item := range items {
		views = append(views, ToAccrualTemplateView(item))
	}
	return views
}

func SumAccrualTemplateView(view *AccrualTemplateView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedBatchSize) + parsedCost, nil
}

// AccrualTemplateReport totals of accrual templates by locale.
type AccrualTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualTemplateReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"locale", "count", "total", "share"})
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

func BuildAccrualTemplateReport(title string, items []*AccrualTemplate, clockValue clock.Clock) *AccrualTemplateReport {
	groups := collections.GroupBy(items, func(entry *AccrualTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualTemplate) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualTemplateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualTemplateBudgetFit counts how many amounts fit in a budget of 37619.0, in order.
func AccrualTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 37619.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AccrualTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 3.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AccrualTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeAccrualTemplateCode puts a accrual template code in its canonical AT- form.
func NormalizeAccrualTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AT-") {
		return clean
	}
	return fmt.Sprintf("AT-%v", strings.ReplaceAll(clean, " ", "-"))
}
