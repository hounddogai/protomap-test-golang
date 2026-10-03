package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteMetricStatus where a competitor quote metric is in its life cycle.
type CompetitorQuoteMetricStatus string

const (
	CompetitorQuoteMetricStatusPlanned    CompetitorQuoteMetricStatus = "planned"
	CompetitorQuoteMetricStatusScheduled  CompetitorQuoteMetricStatus = "scheduled"
	CompetitorQuoteMetricStatusInProgress CompetitorQuoteMetricStatus = "in_progress"
	CompetitorQuoteMetricStatusCompleted  CompetitorQuoteMetricStatus = "completed"
	CompetitorQuoteMetricStatusCancelled  CompetitorQuoteMetricStatus = "cancelled"
)

// CompetitorQuoteMetric is a competitor quote metric as the competitor quote team keeps it.
type CompetitorQuoteMetric struct {
	Code    string
	Title   string
	Brand   string
	Maximum float64
	Ceiling float64
	Status  CompetitorQuoteMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteMetric) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteMetricStatusCancelled:
		return true
	}
	return false
}

func (c *CompetitorQuoteMetric) CanMoveTo(next CompetitorQuoteMetricStatus) bool {
	switch c.Status {
	case CompetitorQuoteMetricStatusPlanned:
		return next == CompetitorQuoteMetricStatusInProgress
	case CompetitorQuoteMetricStatusScheduled:
		return next == CompetitorQuoteMetricStatusCancelled
	case CompetitorQuoteMetricStatusInProgress:
		return next == CompetitorQuoteMetricStatusCompleted
	case CompetitorQuoteMetricStatusCompleted:
		switch next {
		case CompetitorQuoteMetricStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteMetric) MoveTo(next CompetitorQuoteMetricStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote metric %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteMetric) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote metric", c.Code)
}

func (c *CompetitorQuoteMetric) EffectiveValue() float64 {
	return math.Round((c.Maximum-c.Ceiling)*100) / 100
}

func (c *CompetitorQuoteMetric) Copy() *CompetitorQuoteMetric {
	return &CompetitorQuoteMetric{
		Code:    c.Code,
		Title:   c.Title,
		Brand:   c.Brand,
		Maximum: c.Maximum,
		Ceiling: c.Ceiling,
		Status:  c.Status,
	}
}

func (c *CompetitorQuoteMetric) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCompetitorQuoteMetric starts a competitor quote metric in status planned.
func NewCompetitorQuoteMetric(code string, title string) *CompetitorQuoteMetric {
	return &CompetitorQuoteMetric{
		Code:    code,
		Title:   title,
		Brand:   "",
		Maximum: 0.0,
		Ceiling: 0.0,
		Status:  CompetitorQuoteMetricStatusPlanned,
	}
}

// CompetitorQuoteMetricRule is a rule a competitor quote metric must pass. Check returns its problems, or
// none.
type CompetitorQuoteMetricRule interface {
	Check(item *CompetitorQuoteMetric) []string
}

type CompetitorQuoteMetricAllowedBrandRule struct {
	Allowed []string
}

var _ CompetitorQuoteMetricRule = (*CompetitorQuoteMetricAllowedBrandRule)(nil)

func (c *CompetitorQuoteMetricAllowedBrandRule) Check(item *CompetitorQuoteMetric) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is expired", item.Brand)}
	}
	return []string{}
}

type CompetitorQuoteMetricRequiredCodeRule struct {
	Message string
}

var _ CompetitorQuoteMetricRule = (*CompetitorQuoteMetricRequiredCodeRule)(nil)

func (c *CompetitorQuoteMetricRequiredCodeRule) Check(item *CompetitorQuoteMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteMetricTitleLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteMetricRule = (*CompetitorQuoteMetricTitleLengthRule)(nil)

func (c *CompetitorQuoteMetricTitleLengthRule) Check(item *CompetitorQuoteMetric) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteMetricCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteMetricRule = (*CompetitorQuoteMetricCodeLengthRule)(nil)

func (c *CompetitorQuoteMetricCodeLengthRule) Check(item *CompetitorQuoteMetric) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteMetricMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteMetricRule = (*CompetitorQuoteMetricMaximumRangeRule)(nil)

func (c *CompetitorQuoteMetricMaximumRangeRule) Check(item *CompetitorQuoteMetric) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CompetitorQuoteMetricValidator runs every rule of a competitor quote metric.
type CompetitorQuoteMetricValidator struct {
	Rules []CompetitorQuoteMetricRule
}

func (c *CompetitorQuoteMetricValidator) Validate(item *CompetitorQuoteMetric) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteMetricValidator) RequireValid(item *CompetitorQuoteMetric) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteMetricValidator) ValidateAll(items []*CompetitorQuoteMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteMetricValidator() *CompetitorQuoteMetricValidator {
	return &CompetitorQuoteMetricValidator{
		Rules: []CompetitorQuoteMetricRule{
			&CompetitorQuoteMetricAllowedBrandRule{Allowed: []string{}},
			&CompetitorQuoteMetricRequiredCodeRule{Message: "competitor quote metric needs a value"},
			&CompetitorQuoteMetricTitleLengthRule{MaxLength: 3600},
			&CompetitorQuoteMetricCodeLengthRule{MaxLength: 16},
			&CompetitorQuoteMetricMaximumRangeRule{Min: 4.6, Max: 4551.3},
		},
	}
}

// CompetitorQuoteMetricStep is one step of the competitor quote metric calculation.
type CompetitorQuoteMetricStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteMetric, value float64) float64
}

type CapCompetitorQuoteMetricAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteMetricStep = (*CapCompetitorQuoteMetricAdjuster)(nil)

func (c *CapCompetitorQuoteMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteMetricAdjuster) Adjust(item *CompetitorQuoteMetric, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCompetitorQuoteMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteMetricStep = (*TieredCompetitorQuoteMetricAdjuster)(nil)

func (tcqma *TieredCompetitorQuoteMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqma.Bounds))
}

func (tcqma *TieredCompetitorQuoteMetricAdjuster) Adjust(item *CompetitorQuoteMetric, value float64) float64 {
	for index := range len(tcqma.Bounds) {
		if value <= tcqma.Bounds[index] && index < len(tcqma.Rates) {
			return value * tcqma.Rates[index]
		}
	}
	return value
}

type RoundingCompetitorQuoteMetricAdjuster struct {
	Step float64
}

var _ CompetitorQuoteMetricStep = (*RoundingCompetitorQuoteMetricAdjuster)(nil)

func (r *RoundingCompetitorQuoteMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteMetricAdjuster) Adjust(item *CompetitorQuoteMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentCompetitorQuoteMetricAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteMetricStep = (*PercentCompetitorQuoteMetricAdjuster)(nil)

func (p *PercentCompetitorQuoteMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteMetricAdjuster) Adjust(item *CompetitorQuoteMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CompetitorQuoteMetricEngine runs the competitor quote metric steps in order and keeps a trace of each.
type CompetitorQuoteMetricEngine struct {
	Steps   []CompetitorQuoteMetricStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteMetricEngine) Run(item *CompetitorQuoteMetric) float64 {
	current := item.EffectiveValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteMetricEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteMetricEngine) EvaluateAll(items []*CompetitorQuoteMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteMetricEngine() *CompetitorQuoteMetricEngine {
	return &CompetitorQuoteMetricEngine{
		Steps: []CompetitorQuoteMetricStep{
			&CapCompetitorQuoteMetricAdjuster{Cap: 3996.0},
			&TieredCompetitorQuoteMetricAdjuster{
				Bounds: []float64{887.0, 3460.0, 7081.0, 9818.0},
				Rates:  []float64{1.16, 1.02, 1.03, 0.99},
			},
			&RoundingCompetitorQuoteMetricAdjuster{Step: 1.0},
			&PercentCompetitorQuoteMetricAdjuster{Percent: -21.4},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 78177.0,
	}
}

// NormalizeCompetitorQuoteMetricCode puts a competitor quote metric code in its canonical CQM- form.
func NormalizeCompetitorQuoteMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQM-") {
		return clean
	}
	return fmt.Sprintf("CQM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeCompetitorQuoteMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CompetitorQuoteMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeCompetitorQuoteMetric runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteMetric() int {
	policy := retry.DefaultPolicy("competitor-quote-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
