package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalAccrualBundleStatus where a global accrual bundle is in its life cycle.
type GlobalAccrualBundleStatus string

const (
	GlobalAccrualBundleStatusCreated   GlobalAccrualBundleStatus = "created"
	GlobalAccrualBundleStatusValidated GlobalAccrualBundleStatus = "validated"
	GlobalAccrualBundleStatusPublished GlobalAccrualBundleStatus = "published"
	GlobalAccrualBundleStatusRetired   GlobalAccrualBundleStatus = "retired"
)

// GlobalAccrualBundle is the record of a global accrual bundle and its current status.
type GlobalAccrualBundle struct {
	Code       string
	Label      string
	Weight     float64
	Unit       string
	MarginRate float64
	EndsAt     int
	Ceiling    float64
	Limit      int
	Status     GlobalAccrualBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalAccrualBundle) IsTerminal() bool {
	switch g.Status {
	case GlobalAccrualBundleStatusRetired:
		return true
	}
	return false
}

func (g *GlobalAccrualBundle) CanMoveTo(next GlobalAccrualBundleStatus) bool {
	switch g.Status {
	case GlobalAccrualBundleStatusCreated:
		switch next {
		case GlobalAccrualBundleStatusValidated:
			return true
		}
		return false
	case GlobalAccrualBundleStatusValidated:
		switch next {
		case GlobalAccrualBundleStatusPublished:
			return true
		}
		return false
	case GlobalAccrualBundleStatusPublished:
		return next == GlobalAccrualBundleStatusRetired
	}
	return false
}

func (g *GlobalAccrualBundle) MoveTo(next GlobalAccrualBundleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global accrual bundle %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.EndsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalAccrualBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global accrual bundle", g.Code)
}

func (g *GlobalAccrualBundle) AdjustedExposure() float64 {
	return math.Round((float64(g.EndsAt)+g.Ceiling)*100) / 100
}

func (g *GlobalAccrualBundle) Copy() *GlobalAccrualBundle {
	return &GlobalAccrualBundle{
		Code:       g.Code,
		Label:      g.Label,
		Weight:     g.Weight,
		Unit:       g.Unit,
		MarginRate: g.MarginRate,
		EndsAt:     g.EndsAt,
		Ceiling:    g.Ceiling,
		Limit:      g.Limit,
		Status:     g.Status,
	}
}

func (g *GlobalAccrualBundle) GroupKey() string {
	return text.Normalize(g.Unit)
}

// NewGlobalAccrualBundle starts a global accrual bundle in status created.
func NewGlobalAccrualBundle(code string, label string) *GlobalAccrualBundle {
	return &GlobalAccrualBundle{
		Code:       code,
		Label:      label,
		Weight:     0.0,
		Unit:       "",
		MarginRate: 0.0,
		EndsAt:     0,
		Ceiling:    0.0,
		Limit:      0,
		Status:     GlobalAccrualBundleStatusCreated,
	}
}

// GlobalAccrualBundleRule is a rule a global accrual bundle must pass. Check returns its problems, or none.
type GlobalAccrualBundleRule interface {
	Check(item *GlobalAccrualBundle) []string
}

type GlobalAccrualBundleAllowedLabelRule struct {
	Allowed []string
}

var _ GlobalAccrualBundleRule = (*GlobalAccrualBundleAllowedLabelRule)(nil)

func (g *GlobalAccrualBundleAllowedLabelRule) Check(item *GlobalAccrualBundle) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type GlobalAccrualBundleWeightRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalAccrualBundleRule = (*GlobalAccrualBundleWeightRangeRule)(nil)

func (g *GlobalAccrualBundleWeightRangeRule) Check(item *GlobalAccrualBundle) []string {
	value := item.Weight
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalAccrualBundleCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalAccrualBundleRule = (*GlobalAccrualBundleCeilingRangeRule)(nil)

func (g *GlobalAccrualBundleCeilingRangeRule) Check(item *GlobalAccrualBundle) []string {
	value := item.Ceiling
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalAccrualBundleUnitLengthRule struct {
	MaxLength int
}

var _ GlobalAccrualBundleRule = (*GlobalAccrualBundleUnitLengthRule)(nil)

func (g *GlobalAccrualBundleUnitLengthRule) Check(item *GlobalAccrualBundle) []string {
	size := len(item.Unit)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalAccrualBundleValidator runs every rule of a global accrual bundle.
type GlobalAccrualBundleValidator struct {
	Rules []GlobalAccrualBundleRule
}

func (g *GlobalAccrualBundleValidator) Validate(item *GlobalAccrualBundle) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalAccrualBundleValidator) RequireValid(item *GlobalAccrualBundle) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalAccrualBundleValidator) ValidateAll(items []*GlobalAccrualBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalAccrualBundleValidator() *GlobalAccrualBundleValidator {
	return &GlobalAccrualBundleValidator{
		Rules: []GlobalAccrualBundleRule{
			&GlobalAccrualBundleAllowedLabelRule{Allowed: []string{}},
			&GlobalAccrualBundleWeightRangeRule{Min: 4.1, Max: 3668.8},
			&GlobalAccrualBundleCeilingRangeRule{Min: 9.0, Max: 2241.7},
			&GlobalAccrualBundleUnitLengthRule{MaxLength: 32},
		},
	}
}

// GlobalAccrualBundleModifier is one step of the global accrual bundle calculation.
type GlobalAccrualBundleModifier interface {
	Describe() string
	Adjust(item *GlobalAccrualBundle, value float64) float64
}

type GlobalAccrualBundleMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ GlobalAccrualBundleModifier = (*GlobalAccrualBundleMarginRateOffsetAdjuster)(nil)

func (g *GlobalAccrualBundleMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", g.Weight)
}

func (g *GlobalAccrualBundleMarginRateOffsetAdjuster) Adjust(item *GlobalAccrualBundle, value float64) float64 {
	return value + item.MarginRate*g.Weight
}

type CapGlobalAccrualBundleAdjuster struct {
	Cap float64
}

var _ GlobalAccrualBundleModifier = (*CapGlobalAccrualBundleAdjuster)(nil)

func (c *CapGlobalAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalAccrualBundleAdjuster) Adjust(item *GlobalAccrualBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredGlobalAccrualBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalAccrualBundleModifier = (*TieredGlobalAccrualBundleAdjuster)(nil)

func (tgaba *TieredGlobalAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgaba.Bounds))
}

func (tgaba *TieredGlobalAccrualBundleAdjuster) Adjust(item *GlobalAccrualBundle, value float64) float64 {
	for index := range len(tgaba.Bounds) {
		if value <= tgaba.Bounds[index] && index < len(tgaba.Rates) {
			return value * tgaba.Rates[index]
		}
	}
	return value
}

type PercentGlobalAccrualBundleAdjuster struct {
	Percent float64
}

var _ GlobalAccrualBundleModifier = (*PercentGlobalAccrualBundleAdjuster)(nil)

func (p *PercentGlobalAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalAccrualBundleAdjuster) Adjust(item *GlobalAccrualBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// GlobalAccrualBundleEngine runs the global accrual bundle steps in order and keeps a trace of each.
type GlobalAccrualBundleEngine struct {
	Steps   []GlobalAccrualBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalAccrualBundleEngine) Run(item *GlobalAccrualBundle) float64 {
	current := item.AdjustedExposure()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalAccrualBundleEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalAccrualBundleEngine) EvaluateAll(items []*GlobalAccrualBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalAccrualBundleEngine() *GlobalAccrualBundleEngine {
	return &GlobalAccrualBundleEngine{
		Steps: []GlobalAccrualBundleModifier{
			&GlobalAccrualBundleMarginRateOffsetAdjuster{Weight: 1.9},
			&CapGlobalAccrualBundleAdjuster{Cap: 1588.0},
			&TieredGlobalAccrualBundleAdjuster{Bounds: []float64{1487.0, 3237.0}, Rates: []float64{0.88, 0.83}},
			&PercentGlobalAccrualBundleAdjuster{Percent: -16.8},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 35565.2,
	}
}

// GlobalAccrualBundleView how screens and exports show a global accrual bundle.
type GlobalAccrualBundleView struct {
	CodeText       string
	Label          string
	Weight         string
	Unit           string
	MarginRateText string
	EndsAt         string
	Ceiling        string
	Limit          string
	StatusLabel    string
}

func ToGlobalAccrualBundleView(item *GlobalAccrualBundle) *GlobalAccrualBundleView {
	return &GlobalAccrualBundleView{
		CodeText:       item.Code,
		Label:          text.Truncate(item.Label, 40),
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Unit:           item.Unit,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		EndsAt:         strconv.Itoa(item.EndsAt),
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Limit:          strconv.Itoa(item.Limit),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalAccrualBundleViews(items []*GlobalAccrualBundle) []*GlobalAccrualBundleView {
	views := []*GlobalAccrualBundleView{}
	for _, item := range items {
		views = append(views, ToGlobalAccrualBundleView(item))
	}
	return views
}

func SumGlobalAccrualBundleView(view *GlobalAccrualBundleView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedWeight + parsedMarginRate + float64(parsedEndsAt), nil
}

// NormalizeGlobalAccrualBundleCode puts a global accrual bundle code in its canonical GAB- form.
func NormalizeGlobalAccrualBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GAB-") {
		return clean
	}
	return fmt.Sprintf("GAB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalAccrualBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
