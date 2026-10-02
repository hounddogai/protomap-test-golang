// Package planogramtier holds the default planogram tier records of assortment's planogram work, and the
// rules, stores, and calculations around them.
package planogramtier

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPlanogramTierStatus where a default planogram tier is in its life cycle.
type DefaultPlanogramTierStatus string

const (
	DefaultPlanogramTierStatusNew     DefaultPlanogramTierStatus = "new"
	DefaultPlanogramTierStatusQueued  DefaultPlanogramTierStatus = "queued"
	DefaultPlanogramTierStatusRunning DefaultPlanogramTierStatus = "running"
	DefaultPlanogramTierStatusDone    DefaultPlanogramTierStatus = "done"
	DefaultPlanogramTierStatusFailed  DefaultPlanogramTierStatus = "failed"
)

// DefaultPlanogramTier is a default planogram tier as the planogram team keeps it.
type DefaultPlanogramTier struct {
	Code         string
	Label        string
	Amount       float64
	Capacity     int
	Version      int
	ReorderPoint int
	Budget       float64
	TaxCode      string
	Status       DefaultPlanogramTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPlanogramTier) IsTerminal() bool {
	switch d.Status {
	case DefaultPlanogramTierStatusFailed:
		return true
	}
	return false
}

func (d *DefaultPlanogramTier) CanMoveTo(next DefaultPlanogramTierStatus) bool {
	switch d.Status {
	case DefaultPlanogramTierStatusNew:
		return next == DefaultPlanogramTierStatusRunning || next == DefaultPlanogramTierStatusFailed
	case DefaultPlanogramTierStatusQueued:
		return next == DefaultPlanogramTierStatusDone || next == DefaultPlanogramTierStatusFailed
	case DefaultPlanogramTierStatusRunning:
		switch next {
		case DefaultPlanogramTierStatusDone, DefaultPlanogramTierStatusFailed:
			return true
		}
		return false
	case DefaultPlanogramTierStatusDone:
		return next == DefaultPlanogramTierStatusFailed
	}
	return false
}

func (d *DefaultPlanogramTier) MoveTo(next DefaultPlanogramTierStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default planogram tier %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DefaultPlanogramTier) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DefaultPlanogramTier) NetValue() float64 {
	return math.Round((float64(d.Capacity)-d.Budget)*100) / 100
}

func (d *DefaultPlanogramTier) Copy() *DefaultPlanogramTier {
	return &DefaultPlanogramTier{
		Code:         d.Code,
		Label:        d.Label,
		Amount:       d.Amount,
		Capacity:     d.Capacity,
		Version:      d.Version,
		ReorderPoint: d.ReorderPoint,
		Budget:       d.Budget,
		TaxCode:      d.TaxCode,
		Status:       d.Status,
	}
}

func (d *DefaultPlanogramTier) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultPlanogramTier starts a default planogram tier in status new.
func NewDefaultPlanogramTier(code string, label string) *DefaultPlanogramTier {
	return &DefaultPlanogramTier{
		Code:         code,
		Label:        label,
		Amount:       0.0,
		Capacity:     0,
		Version:      0,
		ReorderPoint: 0,
		Budget:       0.0,
		TaxCode:      "",
		Status:       DefaultPlanogramTierStatusNew,
	}
}

// DefaultPlanogramTierRule is a rule a default planogram tier must pass. Check returns its problems, or none.
type DefaultPlanogramTierRule interface {
	Check(item *DefaultPlanogramTier) []string
}

type DefaultPlanogramTierRequiredCodeRule struct {
	Message string
}

var _ DefaultPlanogramTierRule = (*DefaultPlanogramTierRequiredCodeRule)(nil)

func (d *DefaultPlanogramTierRequiredCodeRule) Check(item *DefaultPlanogramTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPlanogramTierCodePrefixRule struct {
	Prefix string
}

var _ DefaultPlanogramTierRule = (*DefaultPlanogramTierCodePrefixRule)(nil)

func (d *DefaultPlanogramTierCodePrefixRule) Check(item *DefaultPlanogramTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultPlanogramTierReorderPointRangeRule struct {
	Min int
	Max int
}

var _ DefaultPlanogramTierRule = (*DefaultPlanogramTierReorderPointRangeRule)(nil)

func (d *DefaultPlanogramTierReorderPointRangeRule) Check(item *DefaultPlanogramTier) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultPlanogramTierAllowedTaxCodeRule struct {
	Allowed []string
}

var _ DefaultPlanogramTierRule = (*DefaultPlanogramTierAllowedTaxCodeRule)(nil)

func (d *DefaultPlanogramTierAllowedTaxCodeRule) Check(item *DefaultPlanogramTier) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is unknown", item.TaxCode)}
	}
	return []string{}
}

// DefaultPlanogramTierValidator runs every rule of a default planogram tier.
type DefaultPlanogramTierValidator struct {
	Rules []DefaultPlanogramTierRule
}

func (d *DefaultPlanogramTierValidator) Validate(item *DefaultPlanogramTier) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultPlanogramTierValidator) RequireValid(item *DefaultPlanogramTier) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPlanogramTierValidator) ValidateAll(items []*DefaultPlanogramTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPlanogramTierValidator() *DefaultPlanogramTierValidator {
	return &DefaultPlanogramTierValidator{
		Rules: []DefaultPlanogramTierRule{
			&DefaultPlanogramTierRequiredCodeRule{Message: "default planogram tier needs a value"},
			&DefaultPlanogramTierCodePrefixRule{Prefix: "OPS"},
			&DefaultPlanogramTierReorderPointRangeRule{Min: 255, Max: 255},
			&DefaultPlanogramTierAllowedTaxCodeRule{Allowed: []string{"adaptive"}},
		},
	}
}

// DefaultPlanogramTierFactor is one step of the default planogram tier calculation.
type DefaultPlanogramTierFactor interface {
	Describe() string
	Adjust(item *DefaultPlanogramTier, value float64) float64
}

type RoundingDefaultPlanogramTierAdjuster struct {
	Step float64
}

var _ DefaultPlanogramTierFactor = (*RoundingDefaultPlanogramTierAdjuster)(nil)

func (r *RoundingDefaultPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultPlanogramTierAdjuster) Adjust(item *DefaultPlanogramTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumDefaultPlanogramTierAdjuster struct {
	Minimum float64
}

var _ DefaultPlanogramTierFactor = (*MinimumDefaultPlanogramTierAdjuster)(nil)

func (m *MinimumDefaultPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultPlanogramTierAdjuster) Adjust(item *DefaultPlanogramTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDefaultPlanogramTierAdjuster struct {
	Percent float64
}

var _ DefaultPlanogramTierFactor = (*PercentDefaultPlanogramTierAdjuster)(nil)

func (p *PercentDefaultPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultPlanogramTierAdjuster) Adjust(item *DefaultPlanogramTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDefaultPlanogramTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultPlanogramTierFactor = (*TieredDefaultPlanogramTierAdjuster)(nil)

func (tdpta *TieredDefaultPlanogramTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdpta.Bounds))
}

func (tdpta *TieredDefaultPlanogramTierAdjuster) Adjust(item *DefaultPlanogramTier, value float64) float64 {
	for index := range len(tdpta.Bounds) {
		if value <= tdpta.Bounds[index] && index < len(tdpta.Rates) {
			return value * tdpta.Rates[index]
		}
	}
	return value
}

type LabelDefaultPlanogramTierAdjuster struct {
	Factors map[string]float64
}

var _ DefaultPlanogramTierFactor = (*LabelDefaultPlanogramTierAdjuster)(nil)

func (l *LabelDefaultPlanogramTierAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDefaultPlanogramTierAdjuster) Adjust(item *DefaultPlanogramTier, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DefaultPlanogramTierEngine runs the default planogram tier steps in order and keeps a trace of each.
type DefaultPlanogramTierEngine struct {
	Steps   []DefaultPlanogramTierFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPlanogramTierEngine) Run(item *DefaultPlanogramTier) float64 {
	current := item.NetValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultPlanogramTierEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPlanogramTierEngine) EvaluateAll(items []*DefaultPlanogramTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultPlanogramTierEngine() *DefaultPlanogramTierEngine {
	return &DefaultPlanogramTierEngine{
		Steps: []DefaultPlanogramTierFactor{
			&RoundingDefaultPlanogramTierAdjuster{Step: 5.0},
			&MinimumDefaultPlanogramTierAdjuster{Minimum: 16.4},
			&PercentDefaultPlanogramTierAdjuster{Percent: -12.0},
			&TieredDefaultPlanogramTierAdjuster{
				Bounds: []float64{1668.0, 5364.0, 6235.0, 6887.0},
				Rates:  []float64{1.05, 0.82, 1.16, 1.11},
			},
			&LabelDefaultPlanogramTierAdjuster{Factors: map[string]float64{"central": 1.01, "east": 0.74}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 32101.7,
	}
}

// DefaultPlanogramTierView how screens and exports show a default planogram tier.
type DefaultPlanogramTierView struct {
	Code         string
	LabelText    string
	Amount       string
	CapacityText string
	Version      string
	ReorderPoint string
	Budget       string
	TaxCodeText  string
	StatusLabel  string
}

func ToDefaultPlanogramTierView(item *DefaultPlanogramTier) *DefaultPlanogramTierView {
	return &DefaultPlanogramTierView{
		Code:         item.Code,
		LabelText:    item.Label,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CapacityText: strconv.Itoa(item.Capacity),
		Version:      strconv.Itoa(item.Version),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		TaxCodeText:  item.TaxCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultPlanogramTierViews(items []*DefaultPlanogramTier) []*DefaultPlanogramTierView {
	views := []*DefaultPlanogramTierView{}
	for _, item := range items {
		views = append(views, ToDefaultPlanogramTierView(item))
	}
	return views
}

func SumDefaultPlanogramTierView(view *DefaultPlanogramTierView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedAmount + float64(parsedCapacity) + float64(parsedVersion), nil
}

// ClassifyDefaultPlanogramTier names the band a default planogram tier score falls in.
func ClassifyDefaultPlanogramTier(score float64) string {
	if score < 40.8 {
		return "high"
	}
	if score < 42.3 {
		return "watch"
	}
	return "low"
}

func DefaultPlanogramTierBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeDefaultPlanogramTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
