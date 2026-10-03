package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunDraftStatus where a forecast run draft is in its life cycle.
type ForecastRunDraftStatus string

const (
	ForecastRunDraftStatusCreated   ForecastRunDraftStatus = "created"
	ForecastRunDraftStatusValidated ForecastRunDraftStatus = "validated"
	ForecastRunDraftStatusPublished ForecastRunDraftStatus = "published"
	ForecastRunDraftStatusRetired   ForecastRunDraftStatus = "retired"
)

// ForecastRunDraft is one forecast run draft, with what the planners need to act on it.
type ForecastRunDraft struct {
	Code      string
	Title     string
	Active    bool
	CreatedAt int
	Currency  string
	Status    ForecastRunDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunDraft) IsTerminal() bool {
	switch f.Status {
	case ForecastRunDraftStatusRetired:
		return true
	}
	return false
}

func (f *ForecastRunDraft) CanMoveTo(next ForecastRunDraftStatus) bool {
	switch f.Status {
	case ForecastRunDraftStatusCreated:
		return next == ForecastRunDraftStatusValidated
	case ForecastRunDraftStatusValidated:
		return next == ForecastRunDraftStatusRetired
	case ForecastRunDraftStatusPublished:
		return next == ForecastRunDraftStatusRetired
	}
	return false
}

func (f *ForecastRunDraft) MoveTo(next ForecastRunDraftStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run draft %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunDraft) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *ForecastRunDraft) MeasuredValue() float64 {
	return float64(f.CreatedAt)
}

func (f *ForecastRunDraft) Copy() *ForecastRunDraft {
	return &ForecastRunDraft{
		Code:      f.Code,
		Title:     f.Title,
		Active:    f.Active,
		CreatedAt: f.CreatedAt,
		Currency:  f.Currency,
		Status:    f.Status,
	}
}

func (f *ForecastRunDraft) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewForecastRunDraft starts a forecast run draft in status created.
func NewForecastRunDraft(code string, title string) *ForecastRunDraft {
	return &ForecastRunDraft{
		Code:      code,
		Title:     title,
		Active:    false,
		CreatedAt: 0,
		Currency:  "",
		Status:    ForecastRunDraftStatusCreated,
	}
}

// ForecastRunDraftRule is a rule a forecast run draft must pass. Check returns its problems, or none.
type ForecastRunDraftRule interface {
	Check(item *ForecastRunDraft) []string
}

type ForecastRunDraftTitleLengthRule struct {
	MaxLength int
}

var _ ForecastRunDraftRule = (*ForecastRunDraftTitleLengthRule)(nil)

func (f *ForecastRunDraftTitleLengthRule) Check(item *ForecastRunDraft) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunDraftCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunDraftRule = (*ForecastRunDraftCodeLengthRule)(nil)

func (f *ForecastRunDraftCodeLengthRule) Check(item *ForecastRunDraft) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunDraftCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunDraftRule = (*ForecastRunDraftCreatedAtRangeRule)(nil)

func (f *ForecastRunDraftCreatedAtRangeRule) Check(item *ForecastRunDraft) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, f.Max))
	}
	return problems
}

type ForecastRunDraftAllowedCodeRule struct {
	Allowed []string
}

var _ ForecastRunDraftRule = (*ForecastRunDraftAllowedCodeRule)(nil)

func (f *ForecastRunDraftAllowedCodeRule) Check(item *ForecastRunDraft) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type ForecastRunDraftCurrencyLengthRule struct {
	MaxLength int
}

var _ ForecastRunDraftRule = (*ForecastRunDraftCurrencyLengthRule)(nil)

func (f *ForecastRunDraftCurrencyLengthRule) Check(item *ForecastRunDraft) []string {
	size := len(item.Currency)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// ForecastRunDraftValidator runs every rule of a forecast run draft.
type ForecastRunDraftValidator struct {
	Rules []ForecastRunDraftRule
}

func (f *ForecastRunDraftValidator) Validate(item *ForecastRunDraft) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *ForecastRunDraftValidator) RequireValid(item *ForecastRunDraft) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunDraftValidator) ValidateAll(items []*ForecastRunDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunDraftValidator() *ForecastRunDraftValidator {
	return &ForecastRunDraftValidator{
		Rules: []ForecastRunDraftRule{
			&ForecastRunDraftTitleLengthRule{MaxLength: 86400},
			&ForecastRunDraftCodeLengthRule{MaxLength: 86400},
			&ForecastRunDraftCreatedAtRangeRule{Min: 16, Max: 3600},
			&ForecastRunDraftAllowedCodeRule{Allowed: []string{}},
			&ForecastRunDraftCurrencyLengthRule{MaxLength: 16},
		},
	}
}

// ForecastRunDraftModifier is one step of the forecast run draft calculation.
type ForecastRunDraftModifier interface {
	Describe() string
	Adjust(item *ForecastRunDraft, value float64) float64
}

type TieredForecastRunDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ForecastRunDraftModifier = (*TieredForecastRunDraftAdjuster)(nil)

func (tfrda *TieredForecastRunDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfrda.Bounds))
}

func (tfrda *TieredForecastRunDraftAdjuster) Adjust(item *ForecastRunDraft, value float64) float64 {
	for index := range len(tfrda.Bounds) {
		if value <= tfrda.Bounds[index] && index < len(tfrda.Rates) {
			return value * tfrda.Rates[index]
		}
	}
	return value
}

type ForecastRunDraftCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunDraftModifier = (*ForecastRunDraftCreatedAtOffsetAdjuster)(nil)

func (f *ForecastRunDraftCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", f.Weight)
}

func (f *ForecastRunDraftCreatedAtOffsetAdjuster) Adjust(item *ForecastRunDraft, value float64) float64 {
	return value + float64(item.CreatedAt)*f.Weight
}

type CapForecastRunDraftAdjuster struct {
	Cap float64
}

var _ ForecastRunDraftModifier = (*CapForecastRunDraftAdjuster)(nil)

func (c *CapForecastRunDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapForecastRunDraftAdjuster) Adjust(item *ForecastRunDraft, value float64) float64 {
	return min(value, c.Cap)
}

type TitleForecastRunDraftAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunDraftModifier = (*TitleForecastRunDraftAdjuster)(nil)

func (tfrda *TitleForecastRunDraftAdjuster) Describe() string {
	return "by title"
}

func (tfrda *TitleForecastRunDraftAdjuster) Adjust(item *ForecastRunDraft, value float64) float64 {
	factor, ok := tfrda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingForecastRunDraftAdjuster struct {
	Step float64
}

var _ ForecastRunDraftModifier = (*RoundingForecastRunDraftAdjuster)(nil)

func (r *RoundingForecastRunDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunDraftAdjuster) Adjust(item *ForecastRunDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedForecastRunDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunDraftModifier = (*FlaggedForecastRunDraftAdjuster)(nil)

func (f *FlaggedForecastRunDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunDraftAdjuster) Adjust(item *ForecastRunDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ForecastRunDraftEngine runs the forecast run draft steps in order and keeps a trace of each.
type ForecastRunDraftEngine struct {
	Steps   []ForecastRunDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunDraftEngine) Evaluate(item *ForecastRunDraft) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *ForecastRunDraftEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunDraftEngine) EvaluateAll(items []*ForecastRunDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultForecastRunDraftEngine(flagsValue *flags.Registry) *ForecastRunDraftEngine {
	return &ForecastRunDraftEngine{
		Steps: []ForecastRunDraftModifier{
			&TieredForecastRunDraftAdjuster{Bounds: []float64{1689.0, 2196.0}, Rates: []float64{0.84, 0.95}},
			&ForecastRunDraftCreatedAtOffsetAdjuster{Weight: 1.85},
			&CapForecastRunDraftAdjuster{Cap: 36483.0},
			&TitleForecastRunDraftAdjuster{Factors: map[string]float64{"retail": 1.25, "central": 0.87}},
			&RoundingForecastRunDraftAdjuster{Step: 0.1},
			&FlaggedForecastRunDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-draft-fallback",
				Percent: -1.0,
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 77836.1,
	}
}

// ForecastRunDraftBudgetFit counts how many amounts fit in a budget of 29271.0, in order.
func ForecastRunDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29271.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ForecastRunDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyForecastRunDraft names the band a forecast run draft score falls in.
func ClassifyForecastRunDraft(score float64) string {
	if score < 43.6 {
		return "elevated"
	}
	if score < 59.0 {
		return "watch"
	}
	return "high"
}

func MergeForecastRunDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
