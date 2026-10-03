package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalJournalRollupStatus where a global journal rollup is in its life cycle.
type GlobalJournalRollupStatus string

const (
	GlobalJournalRollupStatusOpen     GlobalJournalRollupStatus = "open"
	GlobalJournalRollupStatusInReview GlobalJournalRollupStatus = "in_review"
	GlobalJournalRollupStatusResolved GlobalJournalRollupStatus = "resolved"
	GlobalJournalRollupStatusReopened GlobalJournalRollupStatus = "reopened"
	GlobalJournalRollupStatusArchived GlobalJournalRollupStatus = "archived"
)

// GlobalJournalRollup is a global journal rollup as the journal team keeps it.
type GlobalJournalRollup struct {
	Code         string
	Name         string
	DiscountRate float64
	Tags         []string
	Category     string
	PackSize     int
	Status       GlobalJournalRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalJournalRollup) IsTerminal() bool {
	switch g.Status {
	case GlobalJournalRollupStatusArchived:
		return true
	}
	return false
}

func (g *GlobalJournalRollup) CanMoveTo(next GlobalJournalRollupStatus) bool {
	switch g.Status {
	case GlobalJournalRollupStatusOpen:
		switch next {
		case GlobalJournalRollupStatusResolved, GlobalJournalRollupStatusArchived:
			return true
		}
		return false
	case GlobalJournalRollupStatusInReview:
		switch next {
		case GlobalJournalRollupStatusReopened:
			return true
		}
		return false
	case GlobalJournalRollupStatusResolved:
		return next == GlobalJournalRollupStatusReopened
	case GlobalJournalRollupStatusReopened:
		return next == GlobalJournalRollupStatusArchived
	}
	return false
}

func (g *GlobalJournalRollup) MoveTo(next GlobalJournalRollupStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global journal rollup %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalJournalRollup) Label() string {
	return fmt.Sprintf("%v %v", "global journal rollup", g.Code)
}

func (g *GlobalJournalRollup) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalJournalRollup) ProjectedExposure() float64 {
	return math.Round((float64(g.PackSize)-g.DiscountRate)*100) / 100
}

func (g *GlobalJournalRollup) Copy() *GlobalJournalRollup {
	return &GlobalJournalRollup{
		Code:         g.Code,
		Name:         g.Name,
		DiscountRate: g.DiscountRate,
		Tags:         g.Tags,
		Category:     g.Category,
		PackSize:     g.PackSize,
		Status:       g.Status,
	}
}

func (g *GlobalJournalRollup) GroupKey() string {
	return text.Normalize(g.Category)
}

// NewGlobalJournalRollup starts a global journal rollup in status open.
func NewGlobalJournalRollup(code string, name string) *GlobalJournalRollup {
	return &GlobalJournalRollup{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Tags:         []string{},
		Category:     "",
		PackSize:     0,
		Status:       GlobalJournalRollupStatusOpen,
	}
}

// GlobalJournalRollupRule is a rule a global journal rollup must pass. Check returns its problems, or none.
type GlobalJournalRollupRule interface {
	Check(item *GlobalJournalRollup) []string
}

type GlobalJournalRollupDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalJournalRollupRule = (*GlobalJournalRollupDiscountRateRangeRule)(nil)

func (g *GlobalJournalRollupDiscountRateRangeRule) Check(item *GlobalJournalRollup) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalJournalRollupAllowedCodeRule struct {
	Allowed []string
}

var _ GlobalJournalRollupRule = (*GlobalJournalRollupAllowedCodeRule)(nil)

func (g *GlobalJournalRollupAllowedCodeRule) Check(item *GlobalJournalRollup) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type GlobalJournalRollupRequiredCategoryRule struct {
	Message string
}

var _ GlobalJournalRollupRule = (*GlobalJournalRollupRequiredCategoryRule)(nil)

func (g *GlobalJournalRollupRequiredCategoryRule) Check(item *GlobalJournalRollup) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalJournalRollupCategoryLengthRule struct {
	MaxLength int
}

var _ GlobalJournalRollupRule = (*GlobalJournalRollupCategoryLengthRule)(nil)

func (g *GlobalJournalRollupCategoryLengthRule) Check(item *GlobalJournalRollup) []string {
	size := len(item.Category)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalJournalRollupNameLengthRule struct {
	MaxLength int
}

var _ GlobalJournalRollupRule = (*GlobalJournalRollupNameLengthRule)(nil)

func (g *GlobalJournalRollupNameLengthRule) Check(item *GlobalJournalRollup) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalJournalRollupValidator runs every rule of a global journal rollup.
type GlobalJournalRollupValidator struct {
	Rules []GlobalJournalRollupRule
}

func (g *GlobalJournalRollupValidator) Validate(item *GlobalJournalRollup) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalJournalRollupValidator) RequireValid(item *GlobalJournalRollup) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalJournalRollupValidator) ValidateAll(items []*GlobalJournalRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalJournalRollupValidator() *GlobalJournalRollupValidator {
	return &GlobalJournalRollupValidator{
		Rules: []GlobalJournalRollupRule{
			&GlobalJournalRollupDiscountRateRangeRule{Min: 2.6, Max: 3600.3},
			&GlobalJournalRollupAllowedCodeRule{Allowed: []string{"lenient"}},
			&GlobalJournalRollupRequiredCategoryRule{Message: "global journal rollup needs this field"},
			&GlobalJournalRollupCategoryLengthRule{MaxLength: 86400},
			&GlobalJournalRollupNameLengthRule{MaxLength: 16},
		},
	}
}

// GlobalJournalRollupStep is one step of the global journal rollup calculation.
type GlobalJournalRollupStep interface {
	Describe() string
	Adjust(item *GlobalJournalRollup, value float64) float64
}

type CategoryGlobalJournalRollupAdjuster struct {
	Factors map[string]float64
}

var _ GlobalJournalRollupStep = (*CategoryGlobalJournalRollupAdjuster)(nil)

func (c *CategoryGlobalJournalRollupAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryGlobalJournalRollupAdjuster) Adjust(item *GlobalJournalRollup, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type GlobalJournalRollupPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ GlobalJournalRollupStep = (*GlobalJournalRollupPackSizeOffsetAdjuster)(nil)

func (g *GlobalJournalRollupPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", g.Weight)
}

func (g *GlobalJournalRollupPackSizeOffsetAdjuster) Adjust(item *GlobalJournalRollup, value float64) float64 {
	return value + float64(item.PackSize)*g.Weight
}

type RoundingGlobalJournalRollupAdjuster struct {
	Step float64
}

var _ GlobalJournalRollupStep = (*RoundingGlobalJournalRollupAdjuster)(nil)

func (r *RoundingGlobalJournalRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalJournalRollupAdjuster) Adjust(item *GlobalJournalRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedGlobalJournalRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalJournalRollupStep = (*FlaggedGlobalJournalRollupAdjuster)(nil)

func (f *FlaggedGlobalJournalRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalJournalRollupAdjuster) Adjust(item *GlobalJournalRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentGlobalJournalRollupAdjuster struct {
	Percent float64
}

var _ GlobalJournalRollupStep = (*PercentGlobalJournalRollupAdjuster)(nil)

func (p *PercentGlobalJournalRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalJournalRollupAdjuster) Adjust(item *GlobalJournalRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapGlobalJournalRollupAdjuster struct {
	Cap float64
}

var _ GlobalJournalRollupStep = (*CapGlobalJournalRollupAdjuster)(nil)

func (c *CapGlobalJournalRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalJournalRollupAdjuster) Adjust(item *GlobalJournalRollup, value float64) float64 {
	return min(value, c.Cap)
}

// GlobalJournalRollupEngine runs the global journal rollup steps in order and keeps a trace of each.
type GlobalJournalRollupEngine struct {
	Steps   []GlobalJournalRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalJournalRollupEngine) Evaluate(item *GlobalJournalRollup) float64 {
	current := item.ProjectedExposure()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalJournalRollupEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalJournalRollupEngine) EvaluateAll(items []*GlobalJournalRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalJournalRollupEngine(flagsValue *flags.Registry) *GlobalJournalRollupEngine {
	return &GlobalJournalRollupEngine{
		Steps: []GlobalJournalRollupStep{
			&CategoryGlobalJournalRollupAdjuster{Factors: map[string]float64{"west": 1.1}},
			&GlobalJournalRollupPackSizeOffsetAdjuster{Weight: 0.7},
			&RoundingGlobalJournalRollupAdjuster{Step: 0.05},
			&FlaggedGlobalJournalRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "global-journal-rollup-rolling",
				Percent: 4.1,
			},
			&PercentGlobalJournalRollupAdjuster{Percent: -13.8},
			&CapGlobalJournalRollupAdjuster{Cap: 17406.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 77434.0,
	}
}

// GlobalJournalRollupView how screens and exports show a global journal rollup.
type GlobalJournalRollupView struct {
	Code             string
	Name             string
	DiscountRateText string
	Category         string
	PackSize         string
	StatusLabel      string
}

func ToGlobalJournalRollupView(item *GlobalJournalRollup) *GlobalJournalRollupView {
	return &GlobalJournalRollupView{
		Code:             text.Truncate(item.Code, 40),
		Name:             text.Truncate(item.Name, 80),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Category:         item.Category,
		PackSize:         strconv.Itoa(item.PackSize),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalJournalRollupViews(items []*GlobalJournalRollup) []*GlobalJournalRollupView {
	views := []*GlobalJournalRollupView{}
	for _, item := range items {
		views = append(views, ToGlobalJournalRollupView(item))
	}
	return views
}

func SumGlobalJournalRollupView(view *GlobalJournalRollupView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedDiscountRate + float64(parsedPackSize), nil
}

func GlobalJournalRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// GlobalJournalRollupBudgetFit counts how many amounts fit in a budget of 70359.0, in order.
func GlobalJournalRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70359.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeGlobalJournalRollupCode puts a global journal rollup code in its canonical GJR- form.
func NormalizeGlobalJournalRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GJR-") {
		return clean
	}
	return fmt.Sprintf("GJR-%v", strings.ReplaceAll(clean, " ", "-"))
}
