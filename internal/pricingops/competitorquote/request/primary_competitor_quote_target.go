package request

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryCompetitorQuoteTargetStatus where a primary competitor quote target is in its life cycle.
type PrimaryCompetitorQuoteTargetStatus string

const (
	PrimaryCompetitorQuoteTargetStatusPlanned    PrimaryCompetitorQuoteTargetStatus = "planned"
	PrimaryCompetitorQuoteTargetStatusScheduled  PrimaryCompetitorQuoteTargetStatus = "scheduled"
	PrimaryCompetitorQuoteTargetStatusInProgress PrimaryCompetitorQuoteTargetStatus = "in_progress"
	PrimaryCompetitorQuoteTargetStatusCompleted  PrimaryCompetitorQuoteTargetStatus = "completed"
	PrimaryCompetitorQuoteTargetStatusCancelled  PrimaryCompetitorQuoteTargetStatus = "cancelled"
)

// PrimaryCompetitorQuoteTarget is a primary competitor quote target as the competitor quote team keeps it.
type PrimaryCompetitorQuoteTarget struct {
	Code      string
	Name      string
	Brand     string
	Maximum   float64
	Region    string
	PackSize  int
	BatchSize int
	Timezone  string
	Status    PrimaryCompetitorQuoteTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryCompetitorQuoteTarget) IsTerminal() bool {
	switch p.Status {
	case PrimaryCompetitorQuoteTargetStatusCancelled:
		return true
	}
	return false
}

func (p *PrimaryCompetitorQuoteTarget) CanMoveTo(next PrimaryCompetitorQuoteTargetStatus) bool {
	switch p.Status {
	case PrimaryCompetitorQuoteTargetStatusPlanned:
		switch next {
		case PrimaryCompetitorQuoteTargetStatusCancelled:
			return true
		}
		return false
	case PrimaryCompetitorQuoteTargetStatusScheduled:
		switch next {
		case PrimaryCompetitorQuoteTargetStatusInProgress, PrimaryCompetitorQuoteTargetStatusCancelled:
			return true
		}
		return false
	case PrimaryCompetitorQuoteTargetStatusInProgress:
		switch next {
		case PrimaryCompetitorQuoteTargetStatusCompleted, PrimaryCompetitorQuoteTargetStatusCancelled:
			return true
		}
		return false
	case PrimaryCompetitorQuoteTargetStatusCompleted:
		return next == PrimaryCompetitorQuoteTargetStatusCancelled
	}
	return false
}

func (p *PrimaryCompetitorQuoteTarget) MoveTo(next PrimaryCompetitorQuoteTargetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary competitor quote target %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryCompetitorQuoteTarget) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PrimaryCompetitorQuoteTarget) EffectiveTotal() float64 {
	return math.Round((p.Maximum+float64(p.PackSize))*100) / 100
}

func (p *PrimaryCompetitorQuoteTarget) Copy() *PrimaryCompetitorQuoteTarget {
	return &PrimaryCompetitorQuoteTarget{
		Code:      p.Code,
		Name:      p.Name,
		Brand:     p.Brand,
		Maximum:   p.Maximum,
		Region:    p.Region,
		PackSize:  p.PackSize,
		BatchSize: p.BatchSize,
		Timezone:  p.Timezone,
		Status:    p.Status,
	}
}

func (p *PrimaryCompetitorQuoteTarget) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPrimaryCompetitorQuoteTarget starts a primary competitor quote target in status planned.
func NewPrimaryCompetitorQuoteTarget(code string, name string) *PrimaryCompetitorQuoteTarget {
	return &PrimaryCompetitorQuoteTarget{
		Code:      code,
		Name:      name,
		Brand:     "",
		Maximum:   0.0,
		Region:    "",
		PackSize:  0,
		BatchSize: 0,
		Timezone:  "",
		Status:    PrimaryCompetitorQuoteTargetStatusPlanned,
	}
}

// PrimaryCompetitorQuoteTargetRule is a rule a primary competitor quote target must pass. Check returns its
// problems, or none.
type PrimaryCompetitorQuoteTargetRule interface {
	Check(item *PrimaryCompetitorQuoteTarget) []string
}

type PrimaryCompetitorQuoteTargetAllowedCodeRule struct {
	Allowed []string
}

var _ PrimaryCompetitorQuoteTargetRule = (*PrimaryCompetitorQuoteTargetAllowedCodeRule)(nil)

func (p *PrimaryCompetitorQuoteTargetAllowedCodeRule) Check(item *PrimaryCompetitorQuoteTarget) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type PrimaryCompetitorQuoteTargetCodePrefixRule struct {
	Prefix string
}

var _ PrimaryCompetitorQuoteTargetRule = (*PrimaryCompetitorQuoteTargetCodePrefixRule)(nil)

func (p *PrimaryCompetitorQuoteTargetCodePrefixRule) Check(item *PrimaryCompetitorQuoteTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryCompetitorQuoteTargetMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryCompetitorQuoteTargetRule = (*PrimaryCompetitorQuoteTargetMaximumRangeRule)(nil)

func (p *PrimaryCompetitorQuoteTargetMaximumRangeRule) Check(item *PrimaryCompetitorQuoteTarget) []string {
	value := item.Maximum
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryCompetitorQuoteTargetRequiredNameRule struct {
	Message string
}

var _ PrimaryCompetitorQuoteTargetRule = (*PrimaryCompetitorQuoteTargetRequiredNameRule)(nil)

func (p *PrimaryCompetitorQuoteTargetRequiredNameRule) Check(item *PrimaryCompetitorQuoteTarget) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryCompetitorQuoteTargetValidator runs every rule of a primary competitor quote target.
type PrimaryCompetitorQuoteTargetValidator struct {
	Rules []PrimaryCompetitorQuoteTargetRule
}

func (p *PrimaryCompetitorQuoteTargetValidator) Validate(item *PrimaryCompetitorQuoteTarget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryCompetitorQuoteTargetValidator) RequireValid(item *PrimaryCompetitorQuoteTarget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryCompetitorQuoteTargetValidator) ValidateAll(items []*PrimaryCompetitorQuoteTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryCompetitorQuoteTargetValidator() *PrimaryCompetitorQuoteTargetValidator {
	return &PrimaryCompetitorQuoteTargetValidator{
		Rules: []PrimaryCompetitorQuoteTargetRule{
			&PrimaryCompetitorQuoteTargetAllowedCodeRule{Allowed: []string{"scheduled", "pending"}},
			&PrimaryCompetitorQuoteTargetCodePrefixRule{Prefix: "ACM"},
			&PrimaryCompetitorQuoteTargetMaximumRangeRule{Min: 6.8, Max: 4773.0},
			&PrimaryCompetitorQuoteTargetRequiredNameRule{
				Message: "primary competitor quote target needs a value",
			},
		},
	}
}

// PrimaryCompetitorQuoteTargetStep is one step of the primary competitor quote target calculation.
type PrimaryCompetitorQuoteTargetStep interface {
	Describe() string
	Adjust(item *PrimaryCompetitorQuoteTarget, value float64) float64
}

type RegionPrimaryCompetitorQuoteTargetAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryCompetitorQuoteTargetStep = (*RegionPrimaryCompetitorQuoteTargetAdjuster)(nil)

func (r *RegionPrimaryCompetitorQuoteTargetAdjuster) Describe() string {
	return "by region"
}

func (r *RegionPrimaryCompetitorQuoteTargetAdjuster) Adjust(item *PrimaryCompetitorQuoteTarget, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPrimaryCompetitorQuoteTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryCompetitorQuoteTargetStep = (*FlaggedPrimaryCompetitorQuoteTargetAdjuster)(nil)

func (f *FlaggedPrimaryCompetitorQuoteTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryCompetitorQuoteTargetAdjuster) Adjust(item *PrimaryCompetitorQuoteTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPrimaryCompetitorQuoteTargetAdjuster struct {
	Cap float64
}

var _ PrimaryCompetitorQuoteTargetStep = (*CapPrimaryCompetitorQuoteTargetAdjuster)(nil)

func (c *CapPrimaryCompetitorQuoteTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryCompetitorQuoteTargetAdjuster) Adjust(item *PrimaryCompetitorQuoteTarget, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPrimaryCompetitorQuoteTargetAdjuster struct {
	Step float64
}

var _ PrimaryCompetitorQuoteTargetStep = (*RoundingPrimaryCompetitorQuoteTargetAdjuster)(nil)

func (r *RoundingPrimaryCompetitorQuoteTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryCompetitorQuoteTargetAdjuster) Adjust(item *PrimaryCompetitorQuoteTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPrimaryCompetitorQuoteTargetAdjuster struct {
	Minimum float64
}

var _ PrimaryCompetitorQuoteTargetStep = (*MinimumPrimaryCompetitorQuoteTargetAdjuster)(nil)

func (m *MinimumPrimaryCompetitorQuoteTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryCompetitorQuoteTargetAdjuster) Adjust(item *PrimaryCompetitorQuoteTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPrimaryCompetitorQuoteTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryCompetitorQuoteTargetStep = (*TieredPrimaryCompetitorQuoteTargetAdjuster)(nil)

func (tpcqta *TieredPrimaryCompetitorQuoteTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpcqta.Bounds))
}

func (tpcqta *TieredPrimaryCompetitorQuoteTargetAdjuster) Adjust(item *PrimaryCompetitorQuoteTarget, value float64) float64 {
	for index := range len(tpcqta.Bounds) {
		if value <= tpcqta.Bounds[index] && index < len(tpcqta.Rates) {
			return value * tpcqta.Rates[index]
		}
	}
	return value
}

// PrimaryCompetitorQuoteTargetEngine runs the primary competitor quote target steps in order and keeps a
// trace of each.
type PrimaryCompetitorQuoteTargetEngine struct {
	Steps   []PrimaryCompetitorQuoteTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryCompetitorQuoteTargetEngine) Price(item *PrimaryCompetitorQuoteTarget) float64 {
	current := item.EffectiveTotal()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryCompetitorQuoteTargetEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryCompetitorQuoteTargetEngine) EvaluateAll(items []*PrimaryCompetitorQuoteTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryCompetitorQuoteTargetEngine(flagsValue *flags.Registry) *PrimaryCompetitorQuoteTargetEngine {
	return &PrimaryCompetitorQuoteTargetEngine{
		Steps: []PrimaryCompetitorQuoteTargetStep{
			&RegionPrimaryCompetitorQuoteTargetAdjuster{
				Factors: map[string]float64{"central": 1.38, "retail": 0.78, "east": 0.9},
			},
			&FlaggedPrimaryCompetitorQuoteTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-competitor-quote-target-scheduled",
				Percent: 6.0,
			},
			&CapPrimaryCompetitorQuoteTargetAdjuster{Cap: 36668.0},
			&RoundingPrimaryCompetitorQuoteTargetAdjuster{Step: 0.5},
			&MinimumPrimaryCompetitorQuoteTargetAdjuster{Minimum: 40.6},
			&TieredPrimaryCompetitorQuoteTargetAdjuster{
				Bounds: []float64{1752.0, 5767.0},
				Rates:  []float64{0.91, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 61118.4,
	}
}

// PrimaryCompetitorQuoteTargetBudgetFit counts how many amounts fit in a budget of 66262.0, in order.
func PrimaryCompetitorQuoteTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66262.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryCompetitorQuoteTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ClassifyPrimaryCompetitorQuoteTarget names the band a primary competitor quote target score falls in.
func ClassifyPrimaryCompetitorQuoteTarget(score float64) string {
	if score < 12.0 {
		return "watch"
	}
	if score < 22.3 {
		return "high"
	}
	if score < 33.9 {
		return "minimal"
	}
	if score < 96.2 {
		return "low"
	}
	return "ok"
}

// NormalizePrimaryCompetitorQuoteTargetCode puts a primary competitor quote target code in its canonical
// PCQT- form.
func NormalizePrimaryCompetitorQuoteTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PCQT-") {
		return clean
	}
	return fmt.Sprintf("PCQT-%v", strings.ReplaceAll(clean, " ", "-"))
}
