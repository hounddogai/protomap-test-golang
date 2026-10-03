package baseline

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationBudgetStatus where a localization budget is in its life cycle.
type LocalizationBudgetStatus string

const (
	LocalizationBudgetStatusOpen     LocalizationBudgetStatus = "open"
	LocalizationBudgetStatusInReview LocalizationBudgetStatus = "in_review"
	LocalizationBudgetStatusResolved LocalizationBudgetStatus = "resolved"
	LocalizationBudgetStatusReopened LocalizationBudgetStatus = "reopened"
	LocalizationBudgetStatusArchived LocalizationBudgetStatus = "archived"
)

// LocalizationBudget is one localization budget, with what the planners need to act on it.
type LocalizationBudget struct {
	Code      string
	Title     string
	Summary   string
	Revision  int
	Ceiling   float64
	StoreID   string
	Notes     string
	Country   string
	Attempts  int
	ExpiresAt int
	Discount  float64
	Status    LocalizationBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationBudget) IsTerminal() bool {
	switch l.Status {
	case LocalizationBudgetStatusArchived:
		return true
	}
	return false
}

func (l *LocalizationBudget) CanMoveTo(next LocalizationBudgetStatus) bool {
	switch l.Status {
	case LocalizationBudgetStatusOpen:
		switch next {
		case LocalizationBudgetStatusResolved:
			return true
		}
		return false
	case LocalizationBudgetStatusInReview:
		switch next {
		case LocalizationBudgetStatusResolved:
			return true
		}
		return false
	case LocalizationBudgetStatusResolved:
		switch next {
		case LocalizationBudgetStatusArchived:
			return true
		}
		return false
	case LocalizationBudgetStatusReopened:
		switch next {
		case LocalizationBudgetStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationBudget) MoveTo(next LocalizationBudgetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization budget %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	l.Revision += 1
	return nil
}

func (l *LocalizationBudget) Label() string {
	return fmt.Sprintf("%v %v", "localization budget", l.Code)
}

func (l *LocalizationBudget) NetExposure() float64 {
	return math.Round((l.Discount+float64(l.Revision))*100) / 100
}

func (l *LocalizationBudget) Copy() *LocalizationBudget {
	return &LocalizationBudget{
		Code:      l.Code,
		Title:     l.Title,
		Summary:   l.Summary,
		Revision:  l.Revision,
		Ceiling:   l.Ceiling,
		StoreID:   l.StoreID,
		Notes:     l.Notes,
		Country:   l.Country,
		Attempts:  l.Attempts,
		ExpiresAt: l.ExpiresAt,
		Discount:  l.Discount,
		Status:    l.Status,
	}
}

func (l *LocalizationBudget) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLocalizationBudget starts a localization budget in status open.
func NewLocalizationBudget(code string, title string) *LocalizationBudget {
	return &LocalizationBudget{
		Code:      code,
		Title:     title,
		Summary:   "",
		Revision:  0,
		Ceiling:   0.0,
		StoreID:   "",
		Notes:     "",
		Country:   "",
		Attempts:  0,
		ExpiresAt: 0,
		Discount:  0.0,
		Status:    LocalizationBudgetStatusOpen,
	}
}

// LocalizationBudgetRule is a rule a localization budget must pass. Check returns its problems, or none.
type LocalizationBudgetRule interface {
	Check(item *LocalizationBudget) []string
}

type LocalizationBudgetAttemptsRangeRule struct {
	Min int
	Max int
}

var _ LocalizationBudgetRule = (*LocalizationBudgetAttemptsRangeRule)(nil)

func (l *LocalizationBudgetAttemptsRangeRule) Check(item *LocalizationBudget) []string {
	value := item.Attempts
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationBudgetStoreIDLengthRule struct {
	MaxLength int
}

var _ LocalizationBudgetRule = (*LocalizationBudgetStoreIDLengthRule)(nil)

func (l *LocalizationBudgetStoreIDLengthRule) Check(item *LocalizationBudget) []string {
	size := len(item.StoreID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationBudgetCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationBudgetRule = (*LocalizationBudgetCeilingRangeRule)(nil)

func (l *LocalizationBudgetCeilingRangeRule) Check(item *LocalizationBudget) []string {
	value := item.Ceiling
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationBudgetRequiredStoreIDRule struct {
	Message string
}

var _ LocalizationBudgetRule = (*LocalizationBudgetRequiredStoreIDRule)(nil)

func (l *LocalizationBudgetRequiredStoreIDRule) Check(item *LocalizationBudget) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationBudgetRevisionRangeRule struct {
	Min int
	Max int
}

var _ LocalizationBudgetRule = (*LocalizationBudgetRevisionRangeRule)(nil)

func (l *LocalizationBudgetRevisionRangeRule) Check(item *LocalizationBudget) []string {
	value := item.Revision
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationBudgetTitleLengthRule struct {
	MaxLength int
}

var _ LocalizationBudgetRule = (*LocalizationBudgetTitleLengthRule)(nil)

func (l *LocalizationBudgetTitleLengthRule) Check(item *LocalizationBudget) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationBudgetValidator runs every rule of a localization budget.
type LocalizationBudgetValidator struct {
	Rules []LocalizationBudgetRule
}

func (l *LocalizationBudgetValidator) Validate(item *LocalizationBudget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationBudgetValidator) RequireValid(item *LocalizationBudget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationBudgetValidator) ValidateAll(items []*LocalizationBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationBudgetValidator() *LocalizationBudgetValidator {
	return &LocalizationBudgetValidator{
		Rules: []LocalizationBudgetRule{
			&LocalizationBudgetAttemptsRangeRule{Min: 16, Max: 86400},
			&LocalizationBudgetStoreIDLengthRule{MaxLength: 3600},
			&LocalizationBudgetCeilingRangeRule{Min: 5.8, Max: 3591.5},
			&LocalizationBudgetRequiredStoreIDRule{Message: "localization budget needs this field"},
			&LocalizationBudgetRevisionRangeRule{Min: 64, Max: 255},
			&LocalizationBudgetTitleLengthRule{MaxLength: 32},
		},
	}
}

// LocalizationBudgetModifier is one step of the localization budget calculation.
type LocalizationBudgetModifier interface {
	Describe() string
	Adjust(item *LocalizationBudget, value float64) float64
}

type FlaggedLocalizationBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationBudgetModifier = (*FlaggedLocalizationBudgetAdjuster)(nil)

func (f *FlaggedLocalizationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationBudgetAdjuster) Adjust(item *LocalizationBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumLocalizationBudgetAdjuster struct {
	Minimum float64
}

var _ LocalizationBudgetModifier = (*MinimumLocalizationBudgetAdjuster)(nil)

func (m *MinimumLocalizationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationBudgetAdjuster) Adjust(item *LocalizationBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LocalizationBudgetRevisionOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationBudgetModifier = (*LocalizationBudgetRevisionOffsetAdjuster)(nil)

func (l *LocalizationBudgetRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", l.Weight)
}

func (l *LocalizationBudgetRevisionOffsetAdjuster) Adjust(item *LocalizationBudget, value float64) float64 {
	return value + float64(item.Revision)*l.Weight
}

type CapLocalizationBudgetAdjuster struct {
	Cap float64
}

var _ LocalizationBudgetModifier = (*CapLocalizationBudgetAdjuster)(nil)

func (c *CapLocalizationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLocalizationBudgetAdjuster) Adjust(item *LocalizationBudget, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingLocalizationBudgetAdjuster struct {
	Step float64
}

var _ LocalizationBudgetModifier = (*RoundingLocalizationBudgetAdjuster)(nil)

func (r *RoundingLocalizationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLocalizationBudgetAdjuster) Adjust(item *LocalizationBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryLocalizationBudgetAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationBudgetModifier = (*CountryLocalizationBudgetAdjuster)(nil)

func (c *CountryLocalizationBudgetAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLocalizationBudgetAdjuster) Adjust(item *LocalizationBudget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LocalizationBudgetEngine runs the localization budget steps in order and keeps a trace of each.
type LocalizationBudgetEngine struct {
	Steps   []LocalizationBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationBudgetEngine) Compute(item *LocalizationBudget) float64 {
	current := item.NetExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationBudgetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationBudgetEngine) EvaluateAll(items []*LocalizationBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLocalizationBudgetEngine(flagsValue *flags.Registry) *LocalizationBudgetEngine {
	return &LocalizationBudgetEngine{
		Steps: []LocalizationBudgetModifier{
			&FlaggedLocalizationBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-budget-lenient",
				Percent: -8.6,
			},
			&MinimumLocalizationBudgetAdjuster{Minimum: 36.1},
			&LocalizationBudgetRevisionOffsetAdjuster{Weight: 0.1},
			&CapLocalizationBudgetAdjuster{Cap: 28384.0},
			&RoundingLocalizationBudgetAdjuster{Step: 0.5},
			&CountryLocalizationBudgetAdjuster{
				Factors: map[string]float64{"west": 1.19, "retail": 1.3, "central": 1.27},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 15437.4,
	}
}

// LocalizationBudgetView how screens and exports show a localization budget.
type LocalizationBudgetView struct {
	CodeText     string
	Title        string
	SummaryText  string
	RevisionText string
	CeilingText  string
	StoreID      string
	Notes        string
	Country      string
	Attempts     string
	ExpiresAt    string
	DiscountText string
	StatusLabel  string
}

func ToLocalizationBudgetView(item *LocalizationBudget) *LocalizationBudgetView {
	return &LocalizationBudgetView{
		CodeText:     item.Code,
		Title:        item.Title,
		SummaryText:  text.Truncate(item.Summary, 80),
		RevisionText: strconv.Itoa(item.Revision),
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StoreID:      text.Truncate(item.StoreID, 80),
		Notes:        item.Notes,
		Country:      item.Country,
		Attempts:     strconv.Itoa(item.Attempts),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationBudgetViews(items []*LocalizationBudget) []*LocalizationBudgetView {
	views := []*LocalizationBudgetView{}
	for _, item := range items {
		views = append(views, ToLocalizationBudgetView(item))
	}
	return views
}

func SumLocalizationBudgetView(view *LocalizationBudgetView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedRevision) + parsedCeiling + float64(parsedAttempts), nil
}

func LocalizationBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func LocalizationBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LocalizationBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// NormalizeLocalizationBudgetCode puts a localization budget code in its canonical LB- form.
func NormalizeLocalizationBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LB-") {
		return clean
	}
	return fmt.Sprintf("LB-%v", strings.ReplaceAll(clean, " ", "-"))
}
