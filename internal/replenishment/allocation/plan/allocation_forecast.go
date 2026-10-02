package plan

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationForecastStatus where a allocation forecast is in its life cycle.
type AllocationForecastStatus string

const (
	AllocationForecastStatusIdle     AllocationForecastStatus = "idle"
	AllocationForecastStatusWarming  AllocationForecastStatus = "warming"
	AllocationForecastStatusReady    AllocationForecastStatus = "ready"
	AllocationForecastStatusDraining AllocationForecastStatus = "draining"
	AllocationForecastStatusStopped  AllocationForecastStatus = "stopped"
)

// AllocationForecast is the record of a allocation forecast and its current status.
type AllocationForecast struct {
	Code         string
	Label        string
	WindowDays   int
	Currency     string
	Pinned       bool
	Category     string
	ReorderPoint int
	Minimum      float64
	Timezone     string
	Sequence     int
	Status       AllocationForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationForecast) IsTerminal() bool {
	switch a.Status {
	case AllocationForecastStatusStopped:
		return true
	}
	return false
}

func (a *AllocationForecast) CanMoveTo(next AllocationForecastStatus) bool {
	switch a.Status {
	case AllocationForecastStatusIdle:
		switch next {
		case AllocationForecastStatusWarming, AllocationForecastStatusStopped:
			return true
		}
		return false
	case AllocationForecastStatusWarming:
		return next == AllocationForecastStatusDraining || next == AllocationForecastStatusStopped
	case AllocationForecastStatusReady:
		return next == AllocationForecastStatusDraining || next == AllocationForecastStatusStopped
	case AllocationForecastStatusDraining:
		return next == AllocationForecastStatusStopped
	}
	return false
}

func (a *AllocationForecast) MoveTo(next AllocationForecastStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation forecast %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "allocation forecast", a.Code)
}

func (a *AllocationForecast) EffectiveValue() float64 {
	return math.Round(float64(a.WindowDays)*float64(a.Sequence)*100) / 100
}

func (a *AllocationForecast) Copy() *AllocationForecast {
	return &AllocationForecast{
		Code:         a.Code,
		Label:        a.Label,
		WindowDays:   a.WindowDays,
		Currency:     a.Currency,
		Pinned:       a.Pinned,
		Category:     a.Category,
		ReorderPoint: a.ReorderPoint,
		Minimum:      a.Minimum,
		Timezone:     a.Timezone,
		Sequence:     a.Sequence,
		Status:       a.Status,
	}
}

func (a *AllocationForecast) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAllocationForecast starts a allocation forecast in status idle.
func NewAllocationForecast(code string, label string) *AllocationForecast {
	return &AllocationForecast{
		Code:         code,
		Label:        label,
		WindowDays:   0,
		Currency:     "",
		Pinned:       false,
		Category:     "",
		ReorderPoint: 0,
		Minimum:      0.0,
		Timezone:     "",
		Sequence:     0,
		Status:       AllocationForecastStatusIdle,
	}
}

// AllocationForecastRule is a rule a allocation forecast must pass. Check returns its problems, or none.
type AllocationForecastRule interface {
	Check(item *AllocationForecast) []string
}

type AllocationForecastPinnedGuardRule struct {
	Limit int
}

var _ AllocationForecastRule = (*AllocationForecastPinnedGuardRule)(nil)

func (a *AllocationForecastPinnedGuardRule) Check(item *AllocationForecast) []string {
	if item.Pinned && item.WindowDays > a.Limit {
		return []string{fmt.Sprintf("window days %v exceeds %v while pinned", item.WindowDays, a.Limit)}
	}
	return []string{}
}

type AllocationForecastRequiredCurrencyRule struct {
	Message string
}

var _ AllocationForecastRule = (*AllocationForecastRequiredCurrencyRule)(nil)

func (a *AllocationForecastRequiredCurrencyRule) Check(item *AllocationForecast) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationForecastCodeLengthRule struct {
	MaxLength int
}

var _ AllocationForecastRule = (*AllocationForecastCodeLengthRule)(nil)

func (a *AllocationForecastCodeLengthRule) Check(item *AllocationForecast) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationForecastRequiredLabelRule struct {
	Message string
}

var _ AllocationForecastRule = (*AllocationForecastRequiredLabelRule)(nil)

func (a *AllocationForecastRequiredLabelRule) Check(item *AllocationForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationForecastCategoryLengthRule struct {
	MaxLength int
}

var _ AllocationForecastRule = (*AllocationForecastCategoryLengthRule)(nil)

func (a *AllocationForecastCategoryLengthRule) Check(item *AllocationForecast) []string {
	size := len(item.Category)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationForecastCurrencyLengthRule struct {
	MaxLength int
}

var _ AllocationForecastRule = (*AllocationForecastCurrencyLengthRule)(nil)

func (a *AllocationForecastCurrencyLengthRule) Check(item *AllocationForecast) []string {
	size := len(item.Currency)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationForecastValidator runs every rule of a allocation forecast.
type AllocationForecastValidator struct {
	Rules []AllocationForecastRule
}

func (a *AllocationForecastValidator) Validate(item *AllocationForecast) []string {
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

func (a *AllocationForecastValidator) RequireValid(item *AllocationForecast) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationForecastValidator) ValidateAll(items []*AllocationForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationForecastValidator() *AllocationForecastValidator {
	return &AllocationForecastValidator{
		Rules: []AllocationForecastRule{
			&AllocationForecastPinnedGuardRule{Limit: 16},
			&AllocationForecastRequiredCurrencyRule{Message: "allocation forecast needs a value"},
			&AllocationForecastCodeLengthRule{MaxLength: 80},
			&AllocationForecastRequiredLabelRule{Message: "allocation forecast needs a value"},
			&AllocationForecastCategoryLengthRule{MaxLength: 32},
			&AllocationForecastCurrencyLengthRule{MaxLength: 32},
		},
	}
}

// AllocationForecastModifier is one step of the allocation forecast calculation.
type AllocationForecastModifier interface {
	Describe() string
	Adjust(item *AllocationForecast, value float64) float64
}

type PercentAllocationForecastAdjuster struct {
	Percent float64
}

var _ AllocationForecastModifier = (*PercentAllocationForecastAdjuster)(nil)

func (p *PercentAllocationForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationForecastAdjuster) Adjust(item *AllocationForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedAllocationForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationForecastModifier = (*FlaggedAllocationForecastAdjuster)(nil)

func (f *FlaggedAllocationForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationForecastAdjuster) Adjust(item *AllocationForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CategoryAllocationForecastAdjuster struct {
	Factors map[string]float64
}

var _ AllocationForecastModifier = (*CategoryAllocationForecastAdjuster)(nil)

func (c *CategoryAllocationForecastAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryAllocationForecastAdjuster) Adjust(item *AllocationForecast, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AllocationForecastEngine runs the allocation forecast steps in order and keeps a trace of each.
type AllocationForecastEngine struct {
	Steps   []AllocationForecastModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationForecastEngine) Run(item *AllocationForecast) float64 {
	current := item.EffectiveValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationForecastEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationForecastEngine) EvaluateAll(items []*AllocationForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAllocationForecastEngine(flagsValue *flags.Registry) *AllocationForecastEngine {
	return &AllocationForecastEngine{
		Steps: []AllocationForecastModifier{
			&PercentAllocationForecastAdjuster{Percent: -13.3},
			&FlaggedAllocationForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-forecast-adaptive",
				Percent: -6.1,
			},
			&CategoryAllocationForecastAdjuster{Factors: map[string]float64{"central": 1.23, "west": 1.34}},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 93997.6,
	}
}

// AllocationForecastView how screens and exports show a allocation forecast.
type AllocationForecastView struct {
	Code         string
	LabelText    string
	WindowDays   string
	CurrencyText string
	PinnedText   string
	Category     string
	ReorderPoint string
	Minimum      string
	Timezone     string
	Sequence     string
	StatusLabel  string
}

func ToAllocationForecastView(item *AllocationForecast) *AllocationForecastView {
	return &AllocationForecastView{
		Code:         item.Code,
		LabelText:    item.Label,
		WindowDays:   strconv.Itoa(item.WindowDays),
		CurrencyText: item.Currency,
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		Category:     item.Category,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Timezone:     item.Timezone,
		Sequence:     strconv.Itoa(item.Sequence),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationForecastViews(items []*AllocationForecast) []*AllocationForecastView {
	views := []*AllocationForecastView{}
	for _, item := range items {
		views = append(views, ToAllocationForecastView(item))
	}
	return views
}

func SumAllocationForecastView(view *AllocationForecastView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedReorderPoint) + parsedMinimum, nil
}

func AllocationForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// NormalizeAllocationForecastCode puts a allocation forecast code in its canonical AF- form.
func NormalizeAllocationForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AF-") {
		return clean
	}
	return fmt.Sprintf("AF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AllocationForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// AllocationForecastBudgetFit counts how many amounts fit in a budget of 65147.0, in order.
func AllocationForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65147.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
