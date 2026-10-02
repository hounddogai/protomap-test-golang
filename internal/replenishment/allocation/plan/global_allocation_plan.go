// Package plan holds the global allocation plan records of replenishment's allocation work, and the rules,
// stores, and calculations around them.
package plan

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalAllocationPlanStatus where a global allocation plan is in its life cycle.
type GlobalAllocationPlanStatus string

const (
	GlobalAllocationPlanStatusCreated   GlobalAllocationPlanStatus = "created"
	GlobalAllocationPlanStatusValidated GlobalAllocationPlanStatus = "validated"
	GlobalAllocationPlanStatusPublished GlobalAllocationPlanStatus = "published"
	GlobalAllocationPlanStatusRetired   GlobalAllocationPlanStatus = "retired"
)

// GlobalAllocationPlan is a global allocation plan. Its code is unique within a tenant.
type GlobalAllocationPlan struct {
	Code      string
	Title     string
	Budget    float64
	StartsAt  int
	PromoCode string
	Label     string
	Status    GlobalAllocationPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalAllocationPlan) IsTerminal() bool {
	switch g.Status {
	case GlobalAllocationPlanStatusRetired:
		return true
	}
	return false
}

func (g *GlobalAllocationPlan) CanMoveTo(next GlobalAllocationPlanStatus) bool {
	switch g.Status {
	case GlobalAllocationPlanStatusCreated:
		return next == GlobalAllocationPlanStatusValidated || next == GlobalAllocationPlanStatusPublished
	case GlobalAllocationPlanStatusValidated:
		return next == GlobalAllocationPlanStatusPublished || next == GlobalAllocationPlanStatusRetired
	case GlobalAllocationPlanStatusPublished:
		switch next {
		case GlobalAllocationPlanStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalAllocationPlan) MoveTo(next GlobalAllocationPlanStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global allocation plan %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.StartsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalAllocationPlan) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Title)
}

func (g *GlobalAllocationPlan) NetLoad() float64 {
	return math.Round((float64(g.StartsAt)-g.Budget)*100) / 100
}

func (g *GlobalAllocationPlan) Copy() *GlobalAllocationPlan {
	return &GlobalAllocationPlan{
		Code:      g.Code,
		Title:     g.Title,
		Budget:    g.Budget,
		StartsAt:  g.StartsAt,
		PromoCode: g.PromoCode,
		Label:     g.Label,
		Status:    g.Status,
	}
}

func (g *GlobalAllocationPlan) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalAllocationPlan starts a global allocation plan in status created.
func NewGlobalAllocationPlan(code string, title string) *GlobalAllocationPlan {
	return &GlobalAllocationPlan{
		Code:      code,
		Title:     title,
		Budget:    0.0,
		StartsAt:  0,
		PromoCode: "",
		Label:     "",
		Status:    GlobalAllocationPlanStatusCreated,
	}
}

// GlobalAllocationPlanRule is a rule a global allocation plan must pass. Check returns its problems, or none.
type GlobalAllocationPlanRule interface {
	Check(item *GlobalAllocationPlan) []string
}

type GlobalAllocationPlanLabelLengthRule struct {
	MaxLength int
}

var _ GlobalAllocationPlanRule = (*GlobalAllocationPlanLabelLengthRule)(nil)

func (g *GlobalAllocationPlanLabelLengthRule) Check(item *GlobalAllocationPlan) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalAllocationPlanStartsAtRangeRule struct {
	Min int
	Max int
}

var _ GlobalAllocationPlanRule = (*GlobalAllocationPlanStartsAtRangeRule)(nil)

func (g *GlobalAllocationPlanStartsAtRangeRule) Check(item *GlobalAllocationPlan) []string {
	value := item.StartsAt
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalAllocationPlanTitleLengthRule struct {
	MaxLength int
}

var _ GlobalAllocationPlanRule = (*GlobalAllocationPlanTitleLengthRule)(nil)

func (g *GlobalAllocationPlanTitleLengthRule) Check(item *GlobalAllocationPlan) []string {
	size := len(item.Title)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalAllocationPlanAllowedCodeRule struct {
	Allowed []string
}

var _ GlobalAllocationPlanRule = (*GlobalAllocationPlanAllowedCodeRule)(nil)

func (g *GlobalAllocationPlanAllowedCodeRule) Check(item *GlobalAllocationPlan) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type GlobalAllocationPlanCodePrefixRule struct {
	Prefix string
}

var _ GlobalAllocationPlanRule = (*GlobalAllocationPlanCodePrefixRule)(nil)

func (g *GlobalAllocationPlanCodePrefixRule) Check(item *GlobalAllocationPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

// GlobalAllocationPlanValidator runs every rule of a global allocation plan.
type GlobalAllocationPlanValidator struct {
	Rules []GlobalAllocationPlanRule
}

func (g *GlobalAllocationPlanValidator) Validate(item *GlobalAllocationPlan) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalAllocationPlanValidator) RequireValid(item *GlobalAllocationPlan) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalAllocationPlanValidator) ValidateAll(items []*GlobalAllocationPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalAllocationPlanValidator() *GlobalAllocationPlanValidator {
	return &GlobalAllocationPlanValidator{
		Rules: []GlobalAllocationPlanRule{
			&GlobalAllocationPlanLabelLengthRule{MaxLength: 64},
			&GlobalAllocationPlanStartsAtRangeRule{Min: 64, Max: 3600},
			&GlobalAllocationPlanTitleLengthRule{MaxLength: 86400},
			&GlobalAllocationPlanAllowedCodeRule{Allowed: []string{"batched", "rolling"}},
			&GlobalAllocationPlanCodePrefixRule{Prefix: "REF"},
		},
	}
}

// GlobalAllocationPlanStep is one step of the global allocation plan calculation.
type GlobalAllocationPlanStep interface {
	Describe() string
	Adjust(item *GlobalAllocationPlan, value float64) float64
}

type FlaggedGlobalAllocationPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalAllocationPlanStep = (*FlaggedGlobalAllocationPlanAdjuster)(nil)

func (f *FlaggedGlobalAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalAllocationPlanAdjuster) Adjust(item *GlobalAllocationPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredGlobalAllocationPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalAllocationPlanStep = (*TieredGlobalAllocationPlanAdjuster)(nil)

func (tgapa *TieredGlobalAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgapa.Bounds))
}

func (tgapa *TieredGlobalAllocationPlanAdjuster) Adjust(item *GlobalAllocationPlan, value float64) float64 {
	for index := range len(tgapa.Bounds) {
		if value <= tgapa.Bounds[index] && index < len(tgapa.Rates) {
			return value * tgapa.Rates[index]
		}
	}
	return value
}

type MinimumGlobalAllocationPlanAdjuster struct {
	Minimum float64
}

var _ GlobalAllocationPlanStep = (*MinimumGlobalAllocationPlanAdjuster)(nil)

func (m *MinimumGlobalAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalAllocationPlanAdjuster) Adjust(item *GlobalAllocationPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleGlobalAllocationPlanAdjuster struct {
	Factors map[string]float64
}

var _ GlobalAllocationPlanStep = (*TitleGlobalAllocationPlanAdjuster)(nil)

func (tgapa *TitleGlobalAllocationPlanAdjuster) Describe() string {
	return "by title"
}

func (tgapa *TitleGlobalAllocationPlanAdjuster) Adjust(item *GlobalAllocationPlan, value float64) float64 {
	factor, ok := tgapa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapGlobalAllocationPlanAdjuster struct {
	Cap float64
}

var _ GlobalAllocationPlanStep = (*CapGlobalAllocationPlanAdjuster)(nil)

func (c *CapGlobalAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalAllocationPlanAdjuster) Adjust(item *GlobalAllocationPlan, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingGlobalAllocationPlanAdjuster struct {
	Step float64
}

var _ GlobalAllocationPlanStep = (*RoundingGlobalAllocationPlanAdjuster)(nil)

func (r *RoundingGlobalAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalAllocationPlanAdjuster) Adjust(item *GlobalAllocationPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// GlobalAllocationPlanEngine runs the global allocation plan steps in order and keeps a trace of each.
type GlobalAllocationPlanEngine struct {
	Steps   []GlobalAllocationPlanStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalAllocationPlanEngine) Evaluate(item *GlobalAllocationPlan) float64 {
	current := item.NetLoad()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalAllocationPlanEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalAllocationPlanEngine) EvaluateAll(items []*GlobalAllocationPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalAllocationPlanEngine(flagsValue *flags.Registry) *GlobalAllocationPlanEngine {
	return &GlobalAllocationPlanEngine{
		Steps: []GlobalAllocationPlanStep{
			&FlaggedGlobalAllocationPlanAdjuster{
				Flags:   flagsValue,
				Flag:    "global-allocation-plan-lenient",
				Percent: 3.3,
			},
			&TieredGlobalAllocationPlanAdjuster{
				Bounds: []float64{944.0, 4562.0, 7554.0, 8801.0},
				Rates:  []float64{0.9, 0.81, 0.9, 1.06},
			},
			&MinimumGlobalAllocationPlanAdjuster{Minimum: 38.6},
			&TitleGlobalAllocationPlanAdjuster{Factors: map[string]float64{"west": 1.33}},
			&CapGlobalAllocationPlanAdjuster{Cap: 18291.0},
			&RoundingGlobalAllocationPlanAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 71601.7,
	}
}

// NormalizeGlobalAllocationPlanCode puts a global allocation plan code in its canonical GAP- form.
func NormalizeGlobalAllocationPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GAP-") {
		return clean
	}
	return fmt.Sprintf("GAP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeGlobalAllocationPlan runs the default retry policy against a probe that succeeds late.
func ProbeGlobalAllocationPlan() int {
	policy := retry.DefaultPolicy("global-allocation-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
