// Package target holds the price ladder target records of pricingops's price ladder work, and the rules,
// stores, and calculations around them.
package target

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderTargetStatus where a price ladder target is in its life cycle.
type PriceLadderTargetStatus string

const (
	PriceLadderTargetStatusRequested PriceLadderTargetStatus = "requested"
	PriceLadderTargetStatusGranted   PriceLadderTargetStatus = "granted"
	PriceLadderTargetStatusRevoked   PriceLadderTargetStatus = "revoked"
	PriceLadderTargetStatusExpired   PriceLadderTargetStatus = "expired"
)

// PriceLadderTarget is a price ladder target as the price ladder team keeps it.
type PriceLadderTarget struct {
	Code            string
	Title           string
	GraceDays       int
	DurationMinutes int
	Source          string
	Name            string
	Checksum        string
	Capacity        int
	Status          PriceLadderTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderTarget) IsTerminal() bool {
	switch p.Status {
	case PriceLadderTargetStatusExpired:
		return true
	}
	return false
}

func (p *PriceLadderTarget) CanMoveTo(next PriceLadderTargetStatus) bool {
	switch p.Status {
	case PriceLadderTargetStatusRequested:
		return next == PriceLadderTargetStatusGranted
	case PriceLadderTargetStatusGranted:
		return next == PriceLadderTargetStatusRevoked
	case PriceLadderTargetStatusRevoked:
		switch next {
		case PriceLadderTargetStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderTarget) MoveTo(next PriceLadderTargetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder target %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderTarget) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PriceLadderTarget) EffectiveLoad() float64 {
	return math.Round(float64(p.GraceDays)*float64(p.DurationMinutes)*100) / 100
}

func (p *PriceLadderTarget) Copy() *PriceLadderTarget {
	return &PriceLadderTarget{
		Code:            p.Code,
		Title:           p.Title,
		GraceDays:       p.GraceDays,
		DurationMinutes: p.DurationMinutes,
		Source:          p.Source,
		Name:            p.Name,
		Checksum:        p.Checksum,
		Capacity:        p.Capacity,
		Status:          p.Status,
	}
}

func (p *PriceLadderTarget) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPriceLadderTarget starts a price ladder target in status requested.
func NewPriceLadderTarget(code string, title string) *PriceLadderTarget {
	return &PriceLadderTarget{
		Code:            code,
		Title:           title,
		GraceDays:       0,
		DurationMinutes: 0,
		Source:          "",
		Name:            "",
		Checksum:        "",
		Capacity:        0,
		Status:          PriceLadderTargetStatusRequested,
	}
}

// PriceLadderTargetRule is a rule a price ladder target must pass. Check returns its problems, or none.
type PriceLadderTargetRule interface {
	Check(item *PriceLadderTarget) []string
}

type PriceLadderTargetRequiredNameRule struct {
	Message string
}

var _ PriceLadderTargetRule = (*PriceLadderTargetRequiredNameRule)(nil)

func (p *PriceLadderTargetRequiredNameRule) Check(item *PriceLadderTarget) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderTargetNameLengthRule struct {
	MaxLength int
}

var _ PriceLadderTargetRule = (*PriceLadderTargetNameLengthRule)(nil)

func (p *PriceLadderTargetNameLengthRule) Check(item *PriceLadderTarget) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderTargetCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderTargetRule = (*PriceLadderTargetCodeLengthRule)(nil)

func (p *PriceLadderTargetCodeLengthRule) Check(item *PriceLadderTarget) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderTargetCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderTargetRule = (*PriceLadderTargetCodePrefixRule)(nil)

func (p *PriceLadderTargetCodePrefixRule) Check(item *PriceLadderTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PriceLadderTargetValidator runs every rule of a price ladder target.
type PriceLadderTargetValidator struct {
	Rules []PriceLadderTargetRule
}

func (p *PriceLadderTargetValidator) Validate(item *PriceLadderTarget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceLadderTargetValidator) RequireValid(item *PriceLadderTarget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderTargetValidator) ValidateAll(items []*PriceLadderTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderTargetValidator() *PriceLadderTargetValidator {
	return &PriceLadderTargetValidator{
		Rules: []PriceLadderTargetRule{
			&PriceLadderTargetRequiredNameRule{Message: "price ladder target needs an entry"},
			&PriceLadderTargetNameLengthRule{MaxLength: 16},
			&PriceLadderTargetCodeLengthRule{MaxLength: 255},
			&PriceLadderTargetCodePrefixRule{Prefix: "Q"},
		},
	}
}

// PriceLadderTargetStep is one step of the price ladder target calculation.
type PriceLadderTargetStep interface {
	Describe() string
	Adjust(item *PriceLadderTarget, value float64) float64
}

type TieredPriceLadderTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderTargetStep = (*TieredPriceLadderTargetAdjuster)(nil)

func (tplta *TieredPriceLadderTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplta.Bounds))
}

func (tplta *TieredPriceLadderTargetAdjuster) Adjust(item *PriceLadderTarget, value float64) float64 {
	for index := range len(tplta.Bounds) {
		if value <= tplta.Bounds[index] && index < len(tplta.Rates) {
			return value * tplta.Rates[index]
		}
	}
	return value
}

type MinimumPriceLadderTargetAdjuster struct {
	Minimum float64
}

var _ PriceLadderTargetStep = (*MinimumPriceLadderTargetAdjuster)(nil)

func (m *MinimumPriceLadderTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderTargetAdjuster) Adjust(item *PriceLadderTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourcePriceLadderTargetAdjuster struct {
	Factors map[string]float64
}

var _ PriceLadderTargetStep = (*SourcePriceLadderTargetAdjuster)(nil)

func (s *SourcePriceLadderTargetAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePriceLadderTargetAdjuster) Adjust(item *PriceLadderTarget, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PriceLadderTargetDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderTargetStep = (*PriceLadderTargetDurationMinutesOffsetAdjuster)(nil)

func (p *PriceLadderTargetDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", p.Weight)
}

func (p *PriceLadderTargetDurationMinutesOffsetAdjuster) Adjust(item *PriceLadderTarget, value float64) float64 {
	return value + float64(item.DurationMinutes)*p.Weight
}

type RoundingPriceLadderTargetAdjuster struct {
	Step float64
}

var _ PriceLadderTargetStep = (*RoundingPriceLadderTargetAdjuster)(nil)

func (r *RoundingPriceLadderTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderTargetAdjuster) Adjust(item *PriceLadderTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPriceLadderTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderTargetStep = (*FlaggedPriceLadderTargetAdjuster)(nil)

func (f *FlaggedPriceLadderTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderTargetAdjuster) Adjust(item *PriceLadderTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PriceLadderTargetEngine runs the price ladder target steps in order and keeps a trace of each.
type PriceLadderTargetEngine struct {
	Steps   []PriceLadderTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderTargetEngine) Compute(item *PriceLadderTarget) float64 {
	current := item.EffectiveLoad()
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

func (p *PriceLadderTargetEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderTargetEngine) EvaluateAll(items []*PriceLadderTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceLadderTargetEngine(flagsValue *flags.Registry) *PriceLadderTargetEngine {
	return &PriceLadderTargetEngine{
		Steps: []PriceLadderTargetStep{
			&TieredPriceLadderTargetAdjuster{
				Bounds: []float64{5796.0, 7108.0, 7428.0, 8861.0},
				Rates:  []float64{1.16, 0.89, 1.02, 1.11},
			},
			&MinimumPriceLadderTargetAdjuster{Minimum: 2.5},
			&SourcePriceLadderTargetAdjuster{Factors: map[string]float64{"north": 0.96}},
			&PriceLadderTargetDurationMinutesOffsetAdjuster{Weight: 1.54},
			&RoundingPriceLadderTargetAdjuster{Step: 0.05},
			&FlaggedPriceLadderTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-target-batched",
				Percent: 9.2,
			},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 52065.5,
	}
}

// PriceLadderTargetView how screens and exports show a price ladder target.
type PriceLadderTargetView struct {
	CodeText        string
	Title           string
	GraceDays       string
	DurationMinutes string
	Source          string
	Name            string
	Checksum        string
	CapacityText    string
	StatusLabel     string
}

func ToPriceLadderTargetView(item *PriceLadderTarget) *PriceLadderTargetView {
	return &PriceLadderTargetView{
		CodeText:        item.Code,
		Title:           text.Truncate(item.Title, 40),
		GraceDays:       strconv.Itoa(item.GraceDays),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Source:          item.Source,
		Name:            item.Name,
		Checksum:        item.Checksum,
		CapacityText:    strconv.Itoa(item.Capacity),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderTargetViews(items []*PriceLadderTarget) []*PriceLadderTargetView {
	views := []*PriceLadderTargetView{}
	for _, item := range items {
		views = append(views, ToPriceLadderTargetView(item))
	}
	return views
}

func SumPriceLadderTargetView(view *PriceLadderTargetView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedDurationMinutes) + float64(parsedCapacity), nil
}

func PriceLadderTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbePriceLadderTarget runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderTarget() int {
	policy := retry.DefaultPolicy("price-ladder-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
