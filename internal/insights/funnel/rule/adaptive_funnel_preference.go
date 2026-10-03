package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveFunnelPreferenceStatus where a adaptive funnel preference is in its life cycle.
type AdaptiveFunnelPreferenceStatus string

const (
	AdaptiveFunnelPreferenceStatusRequested AdaptiveFunnelPreferenceStatus = "requested"
	AdaptiveFunnelPreferenceStatusGranted   AdaptiveFunnelPreferenceStatus = "granted"
	AdaptiveFunnelPreferenceStatusRevoked   AdaptiveFunnelPreferenceStatus = "revoked"
	AdaptiveFunnelPreferenceStatusExpired   AdaptiveFunnelPreferenceStatus = "expired"
)

// AdaptiveFunnelPreference is one adaptive funnel preference, with what the planners need to act on it.
type AdaptiveFunnelPreference struct {
	Code       string
	Name       string
	Source     string
	BasketSize int
	Unit       string
	Weight     float64
	Version    int
	Budget     float64
	Discount   float64
	Locale     string
	Timezone   string
	Status     AdaptiveFunnelPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveFunnelPreference) IsTerminal() bool {
	switch a.Status {
	case AdaptiveFunnelPreferenceStatusExpired:
		return true
	}
	return false
}

func (a *AdaptiveFunnelPreference) CanMoveTo(next AdaptiveFunnelPreferenceStatus) bool {
	switch a.Status {
	case AdaptiveFunnelPreferenceStatusRequested:
		switch next {
		case AdaptiveFunnelPreferenceStatusRevoked, AdaptiveFunnelPreferenceStatusExpired:
			return true
		}
		return false
	case AdaptiveFunnelPreferenceStatusGranted:
		return next == AdaptiveFunnelPreferenceStatusRevoked
	case AdaptiveFunnelPreferenceStatusRevoked:
		switch next {
		case AdaptiveFunnelPreferenceStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveFunnelPreference) MoveTo(next AdaptiveFunnelPreferenceStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive funnel preference %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AdaptiveFunnelPreference) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AdaptiveFunnelPreference) EffectiveLoad() float64 {
	return math.Round((float64(a.BasketSize)+a.Discount)*100) / 100
}

func (a *AdaptiveFunnelPreference) Copy() *AdaptiveFunnelPreference {
	return &AdaptiveFunnelPreference{
		Code:       a.Code,
		Name:       a.Name,
		Source:     a.Source,
		BasketSize: a.BasketSize,
		Unit:       a.Unit,
		Weight:     a.Weight,
		Version:    a.Version,
		Budget:     a.Budget,
		Discount:   a.Discount,
		Locale:     a.Locale,
		Timezone:   a.Timezone,
		Status:     a.Status,
	}
}

func (a *AdaptiveFunnelPreference) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAdaptiveFunnelPreference starts a adaptive funnel preference in status requested.
func NewAdaptiveFunnelPreference(code string, name string) *AdaptiveFunnelPreference {
	return &AdaptiveFunnelPreference{
		Code:       code,
		Name:       name,
		Source:     "",
		BasketSize: 0,
		Unit:       "",
		Weight:     0.0,
		Version:    0,
		Budget:     0.0,
		Discount:   0.0,
		Locale:     "",
		Timezone:   "",
		Status:     AdaptiveFunnelPreferenceStatusRequested,
	}
}

// AdaptiveFunnelPreferenceRule is a rule a adaptive funnel preference must pass. Check returns its problems,
// or none.
type AdaptiveFunnelPreferenceRule interface {
	Check(item *AdaptiveFunnelPreference) []string
}

type AdaptiveFunnelPreferenceBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveFunnelPreferenceRule = (*AdaptiveFunnelPreferenceBudgetRangeRule)(nil)

func (a *AdaptiveFunnelPreferenceBudgetRangeRule) Check(item *AdaptiveFunnelPreference) []string {
	value := item.Budget
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveFunnelPreferenceNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveFunnelPreferenceRule = (*AdaptiveFunnelPreferenceNameLengthRule)(nil)

func (a *AdaptiveFunnelPreferenceNameLengthRule) Check(item *AdaptiveFunnelPreference) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveFunnelPreferenceUnitLengthRule struct {
	MaxLength int
}

var _ AdaptiveFunnelPreferenceRule = (*AdaptiveFunnelPreferenceUnitLengthRule)(nil)

func (a *AdaptiveFunnelPreferenceUnitLengthRule) Check(item *AdaptiveFunnelPreference) []string {
	size := len(item.Unit)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveFunnelPreferenceRequiredUnitRule struct {
	Message string
}

var _ AdaptiveFunnelPreferenceRule = (*AdaptiveFunnelPreferenceRequiredUnitRule)(nil)

func (a *AdaptiveFunnelPreferenceRequiredUnitRule) Check(item *AdaptiveFunnelPreference) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveFunnelPreferenceCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveFunnelPreferenceRule = (*AdaptiveFunnelPreferenceCodePrefixRule)(nil)

func (a *AdaptiveFunnelPreferenceCodePrefixRule) Check(item *AdaptiveFunnelPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AdaptiveFunnelPreferenceValidator runs every rule of a adaptive funnel preference.
type AdaptiveFunnelPreferenceValidator struct {
	Rules []AdaptiveFunnelPreferenceRule
}

func (a *AdaptiveFunnelPreferenceValidator) Validate(item *AdaptiveFunnelPreference) []string {
	problems := []string{}
	for _, ruleValue := range a.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (a *AdaptiveFunnelPreferenceValidator) RequireValid(item *AdaptiveFunnelPreference) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveFunnelPreferenceValidator) ValidateAll(items []*AdaptiveFunnelPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveFunnelPreferenceValidator() *AdaptiveFunnelPreferenceValidator {
	return &AdaptiveFunnelPreferenceValidator{
		Rules: []AdaptiveFunnelPreferenceRule{
			&AdaptiveFunnelPreferenceBudgetRangeRule{Min: 2.3, Max: 3384.5},
			&AdaptiveFunnelPreferenceNameLengthRule{MaxLength: 16},
			&AdaptiveFunnelPreferenceUnitLengthRule{MaxLength: 32},
			&AdaptiveFunnelPreferenceRequiredUnitRule{Message: "adaptive funnel preference needs an entry"},
			&AdaptiveFunnelPreferenceCodePrefixRule{Prefix: "Q"},
		},
	}
}

// AdaptiveFunnelPreferenceAdjuster is one step of the adaptive funnel preference calculation.
type AdaptiveFunnelPreferenceAdjuster interface {
	Describe() string
	Adjust(item *AdaptiveFunnelPreference, value float64) float64
}

type SourceAdaptiveFunnelPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveFunnelPreferenceAdjuster = (*SourceAdaptiveFunnelPreferenceAdjuster)(nil)

func (s *SourceAdaptiveFunnelPreferenceAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAdaptiveFunnelPreferenceAdjuster) Adjust(item *AdaptiveFunnelPreference, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAdaptiveFunnelPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveFunnelPreferenceAdjuster = (*FlaggedAdaptiveFunnelPreferenceAdjuster)(nil)

func (f *FlaggedAdaptiveFunnelPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveFunnelPreferenceAdjuster) Adjust(item *AdaptiveFunnelPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapAdaptiveFunnelPreferenceAdjuster struct {
	Cap float64
}

var _ AdaptiveFunnelPreferenceAdjuster = (*CapAdaptiveFunnelPreferenceAdjuster)(nil)

func (c *CapAdaptiveFunnelPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveFunnelPreferenceAdjuster) Adjust(item *AdaptiveFunnelPreference, value float64) float64 {
	return min(value, c.Cap)
}

// AdaptiveFunnelPreferenceEngine runs the adaptive funnel preference steps in order and keeps a trace of
// each.
type AdaptiveFunnelPreferenceEngine struct {
	Steps   []AdaptiveFunnelPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveFunnelPreferenceEngine) Evaluate(item *AdaptiveFunnelPreference) float64 {
	current := item.EffectiveLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveFunnelPreferenceEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveFunnelPreferenceEngine) EvaluateAll(items []*AdaptiveFunnelPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptiveFunnelPreferenceEngine(flagsValue *flags.Registry) *AdaptiveFunnelPreferenceEngine {
	return &AdaptiveFunnelPreferenceEngine{
		Steps: []AdaptiveFunnelPreferenceAdjuster{
			&SourceAdaptiveFunnelPreferenceAdjuster{Factors: map[string]float64{"central": 1.09, "south": 0.94}},
			&FlaggedAdaptiveFunnelPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-funnel-preference-scheduled",
				Percent: 3.3,
			},
			&CapAdaptiveFunnelPreferenceAdjuster{Cap: 28521.0},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 27201.1,
	}
}

// NormalizeAdaptiveFunnelPreferenceCode puts a adaptive funnel preference code in its canonical AFP- form.
func NormalizeAdaptiveFunnelPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AFP-") {
		return clean
	}
	return fmt.Sprintf("AFP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAdaptiveFunnelPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeAdaptiveFunnelPreference runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveFunnelPreference() int {
	policy := retry.DefaultPolicy("adaptive-funnel-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AdaptiveFunnelPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
