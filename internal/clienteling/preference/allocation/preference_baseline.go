package allocation

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceBaselineStatus where a preference baseline is in its life cycle.
type PreferenceBaselineStatus string

const (
	PreferenceBaselineStatusIdle     PreferenceBaselineStatus = "idle"
	PreferenceBaselineStatusWarming  PreferenceBaselineStatus = "warming"
	PreferenceBaselineStatusReady    PreferenceBaselineStatus = "ready"
	PreferenceBaselineStatusDraining PreferenceBaselineStatus = "draining"
	PreferenceBaselineStatusStopped  PreferenceBaselineStatus = "stopped"
)

// PreferenceBaseline is a preference baseline. Its code is unique within a tenant.
type PreferenceBaseline struct {
	Code            string
	Title           string
	ExpiresAt       int
	StoreID         string
	OwnerID         string
	Country         string
	Phone           string
	Category        string
	BasketSize      int
	DurationMinutes int
	Status          PreferenceBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceBaseline) IsTerminal() bool {
	switch p.Status {
	case PreferenceBaselineStatusStopped:
		return true
	}
	return false
}

func (p *PreferenceBaseline) CanMoveTo(next PreferenceBaselineStatus) bool {
	switch p.Status {
	case PreferenceBaselineStatusIdle:
		return next == PreferenceBaselineStatusDraining || next == PreferenceBaselineStatusStopped
	case PreferenceBaselineStatusWarming:
		return next == PreferenceBaselineStatusReady || next == PreferenceBaselineStatusDraining
	case PreferenceBaselineStatusReady:
		switch next {
		case PreferenceBaselineStatusDraining, PreferenceBaselineStatusStopped:
			return true
		}
		return false
	case PreferenceBaselineStatusDraining:
		switch next {
		case PreferenceBaselineStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceBaseline) MoveTo(next PreferenceBaselineStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference baseline %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PreferenceBaseline) Label() string {
	return fmt.Sprintf("%v %v", "preference baseline", p.Code)
}

func (p *PreferenceBaseline) EffectiveValue() float64 {
	return math.Round((float64(p.BasketSize)+float64(p.ExpiresAt))*100) / 100
}

func (p *PreferenceBaseline) Copy() *PreferenceBaseline {
	return &PreferenceBaseline{
		Code:            p.Code,
		Title:           p.Title,
		ExpiresAt:       p.ExpiresAt,
		StoreID:         p.StoreID,
		OwnerID:         p.OwnerID,
		Country:         p.Country,
		Phone:           p.Phone,
		Category:        p.Category,
		BasketSize:      p.BasketSize,
		DurationMinutes: p.DurationMinutes,
		Status:          p.Status,
	}
}

func (p *PreferenceBaseline) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPreferenceBaseline starts a preference baseline in status idle.
func NewPreferenceBaseline(code string, title string) *PreferenceBaseline {
	return &PreferenceBaseline{
		Code:            code,
		Title:           title,
		ExpiresAt:       0,
		StoreID:         "",
		OwnerID:         "",
		Country:         "",
		Phone:           "",
		Category:        "",
		BasketSize:      0,
		DurationMinutes: 0,
		Status:          PreferenceBaselineStatusIdle,
	}
}

// PreferenceBaselineRule is a rule a preference baseline must pass. Check returns its problems, or none.
type PreferenceBaselineRule interface {
	Check(item *PreferenceBaseline) []string
}

type PreferenceBaselineOwnerIDLengthRule struct {
	MaxLength int
}

var _ PreferenceBaselineRule = (*PreferenceBaselineOwnerIDLengthRule)(nil)

func (p *PreferenceBaselineOwnerIDLengthRule) Check(item *PreferenceBaseline) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceBaselineExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PreferenceBaselineRule = (*PreferenceBaselineExpiresAtRangeRule)(nil)

func (p *PreferenceBaselineExpiresAtRangeRule) Check(item *PreferenceBaseline) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, p.Max))
	}
	return problems
}

type PreferenceBaselineRequiredCodeRule struct {
	Message string
}

var _ PreferenceBaselineRule = (*PreferenceBaselineRequiredCodeRule)(nil)

func (p *PreferenceBaselineRequiredCodeRule) Check(item *PreferenceBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PreferenceBaselineValidator runs every rule of a preference baseline.
type PreferenceBaselineValidator struct {
	Rules []PreferenceBaselineRule
}

func (p *PreferenceBaselineValidator) Validate(item *PreferenceBaseline) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceBaselineValidator) RequireValid(item *PreferenceBaseline) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceBaselineValidator) ValidateAll(items []*PreferenceBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceBaselineValidator() *PreferenceBaselineValidator {
	return &PreferenceBaselineValidator{
		Rules: []PreferenceBaselineRule{
			&PreferenceBaselineOwnerIDLengthRule{MaxLength: 80},
			&PreferenceBaselineExpiresAtRangeRule{Min: 1000, Max: 86400},
			&PreferenceBaselineRequiredCodeRule{Message: "preference baseline needs a value"},
		},
	}
}

// PreferenceBaselineModifier is one step of the preference baseline calculation.
type PreferenceBaselineModifier interface {
	Describe() string
	Adjust(item *PreferenceBaseline, value float64) float64
}

type PercentPreferenceBaselineAdjuster struct {
	Percent float64
}

var _ PreferenceBaselineModifier = (*PercentPreferenceBaselineAdjuster)(nil)

func (p *PercentPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceBaselineAdjuster) Adjust(item *PreferenceBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPreferenceBaselineAdjuster struct {
	Step float64
}

var _ PreferenceBaselineModifier = (*RoundingPreferenceBaselineAdjuster)(nil)

func (r *RoundingPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceBaselineAdjuster) Adjust(item *PreferenceBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPreferenceBaselineAdjuster struct {
	Minimum float64
}

var _ PreferenceBaselineModifier = (*MinimumPreferenceBaselineAdjuster)(nil)

func (m *MinimumPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPreferenceBaselineAdjuster) Adjust(item *PreferenceBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPreferenceBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceBaselineModifier = (*FlaggedPreferenceBaselineAdjuster)(nil)

func (f *FlaggedPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceBaselineAdjuster) Adjust(item *PreferenceBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountryPreferenceBaselineAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceBaselineModifier = (*CountryPreferenceBaselineAdjuster)(nil)

func (c *CountryPreferenceBaselineAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPreferenceBaselineAdjuster) Adjust(item *PreferenceBaseline, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPreferenceBaselineAdjuster struct {
	Cap float64
}

var _ PreferenceBaselineModifier = (*CapPreferenceBaselineAdjuster)(nil)

func (c *CapPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferenceBaselineAdjuster) Adjust(item *PreferenceBaseline, value float64) float64 {
	return min(value, c.Cap)
}

// PreferenceBaselineEngine runs the preference baseline steps in order and keeps a trace of each.
type PreferenceBaselineEngine struct {
	Steps   []PreferenceBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceBaselineEngine) Run(item *PreferenceBaseline) float64 {
	current := item.EffectiveValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PreferenceBaselineEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceBaselineEngine) EvaluateAll(items []*PreferenceBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPreferenceBaselineEngine(flagsValue *flags.Registry) *PreferenceBaselineEngine {
	return &PreferenceBaselineEngine{
		Steps: []PreferenceBaselineModifier{
			&PercentPreferenceBaselineAdjuster{Percent: 6.7},
			&RoundingPreferenceBaselineAdjuster{Step: 0.5},
			&MinimumPreferenceBaselineAdjuster{Minimum: 38.0},
			&FlaggedPreferenceBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-baseline-global",
				Percent: 3.0,
			},
			&CountryPreferenceBaselineAdjuster{
				Factors: map[string]float64{"east": 0.78, "west": 1.25, "online": 1.27},
			},
			&CapPreferenceBaselineAdjuster{Cap: 13958.0},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 45553.7,
	}
}

// ProbePreferenceBaseline runs the default retry policy against a probe that succeeds late.
func ProbePreferenceBaseline() int {
	policy := retry.DefaultPolicy("preference-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePreferenceBaselineCode puts a preference baseline code in its canonical PB- form.
func NormalizePreferenceBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PB-") {
		return clean
	}
	return fmt.Sprintf("PB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PreferenceBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
