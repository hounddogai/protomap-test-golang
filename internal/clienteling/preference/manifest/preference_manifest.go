// Package manifest holds the preference manifest records of clienteling's preference work, and the rules,
// stores, and calculations around them.
package manifest

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceManifestStatus where a preference manifest is in its life cycle.
type PreferenceManifestStatus string

const (
	PreferenceManifestStatusDraft     PreferenceManifestStatus = "draft"
	PreferenceManifestStatusPending   PreferenceManifestStatus = "pending"
	PreferenceManifestStatusActive    PreferenceManifestStatus = "active"
	PreferenceManifestStatusSuspended PreferenceManifestStatus = "suspended"
	PreferenceManifestStatusClosed    PreferenceManifestStatus = "closed"
)

// PreferenceManifest is one preference manifest, with what the planners need to act on it.
type PreferenceManifest struct {
	Code        string
	Title       string
	Attempts    int
	BasketSize  int
	Budget      float64
	Quantity    int
	PromoCode   string
	Description string
	Currency    string
	Revision    int
	Status      PreferenceManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceManifest) IsTerminal() bool {
	switch p.Status {
	case PreferenceManifestStatusClosed:
		return true
	}
	return false
}

func (p *PreferenceManifest) CanMoveTo(next PreferenceManifestStatus) bool {
	switch p.Status {
	case PreferenceManifestStatusDraft:
		switch next {
		case PreferenceManifestStatusSuspended:
			return true
		}
		return false
	case PreferenceManifestStatusPending:
		return next == PreferenceManifestStatusSuspended
	case PreferenceManifestStatusActive:
		switch next {
		case PreferenceManifestStatusClosed:
			return true
		}
		return false
	case PreferenceManifestStatusSuspended:
		return next == PreferenceManifestStatusClosed
	}
	return false
}

func (p *PreferenceManifest) MoveTo(next PreferenceManifestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference manifest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PreferenceManifest) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PreferenceManifest) WeightedTotal() float64 {
	return math.Round((float64(p.BasketSize)+float64(p.Revision))*100) / 100
}

func (p *PreferenceManifest) Copy() *PreferenceManifest {
	return &PreferenceManifest{
		Code:        p.Code,
		Title:       p.Title,
		Attempts:    p.Attempts,
		BasketSize:  p.BasketSize,
		Budget:      p.Budget,
		Quantity:    p.Quantity,
		PromoCode:   p.PromoCode,
		Description: p.Description,
		Currency:    p.Currency,
		Revision:    p.Revision,
		Status:      p.Status,
	}
}

func (p *PreferenceManifest) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPreferenceManifest starts a preference manifest in status draft.
func NewPreferenceManifest(code string, title string) *PreferenceManifest {
	return &PreferenceManifest{
		Code:        code,
		Title:       title,
		Attempts:    0,
		BasketSize:  0,
		Budget:      0.0,
		Quantity:    0,
		PromoCode:   "",
		Description: "",
		Currency:    "",
		Revision:    0,
		Status:      PreferenceManifestStatusDraft,
	}
}

// PreferenceManifestRule is a rule a preference manifest must pass. Check returns its problems, or none.
type PreferenceManifestRule interface {
	Check(item *PreferenceManifest) []string
}

type PreferenceManifestPromoCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceManifestRule = (*PreferenceManifestPromoCodeLengthRule)(nil)

func (p *PreferenceManifestPromoCodeLengthRule) Check(item *PreferenceManifest) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceManifestRequiredCodeRule struct {
	Message string
}

var _ PreferenceManifestRule = (*PreferenceManifestRequiredCodeRule)(nil)

func (p *PreferenceManifestRequiredCodeRule) Check(item *PreferenceManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceManifestBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceManifestRule = (*PreferenceManifestBudgetRangeRule)(nil)

func (p *PreferenceManifestBudgetRangeRule) Check(item *PreferenceManifest) []string {
	value := item.Budget
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PreferenceManifestValidator runs every rule of a preference manifest.
type PreferenceManifestValidator struct {
	Rules []PreferenceManifestRule
}

func (p *PreferenceManifestValidator) Validate(item *PreferenceManifest) []string {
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

func (p *PreferenceManifestValidator) RequireValid(item *PreferenceManifest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceManifestValidator) ValidateAll(items []*PreferenceManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceManifestValidator() *PreferenceManifestValidator {
	return &PreferenceManifestValidator{
		Rules: []PreferenceManifestRule{
			&PreferenceManifestPromoCodeLengthRule{MaxLength: 255},
			&PreferenceManifestRequiredCodeRule{Message: "preference manifest needs a value"},
			&PreferenceManifestBudgetRangeRule{Min: 2.8, Max: 2942.2},
		},
	}
}

// PreferenceManifestAdjuster is one step of the preference manifest calculation.
type PreferenceManifestAdjuster interface {
	Describe() string
	Adjust(item *PreferenceManifest, value float64) float64
}

type CapPreferenceManifestAdjuster struct {
	Cap float64
}

var _ PreferenceManifestAdjuster = (*CapPreferenceManifestAdjuster)(nil)

func (c *CapPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferenceManifestAdjuster) Adjust(item *PreferenceManifest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPreferenceManifestAdjuster struct {
	Step float64
}

var _ PreferenceManifestAdjuster = (*RoundingPreferenceManifestAdjuster)(nil)

func (r *RoundingPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceManifestAdjuster) Adjust(item *PreferenceManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPreferenceManifestAdjuster struct {
	Minimum float64
}

var _ PreferenceManifestAdjuster = (*MinimumPreferenceManifestAdjuster)(nil)

func (m *MinimumPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPreferenceManifestAdjuster) Adjust(item *PreferenceManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PreferenceManifestQuantityOffsetAdjuster struct {
	Weight float64
}

var _ PreferenceManifestAdjuster = (*PreferenceManifestQuantityOffsetAdjuster)(nil)

func (p *PreferenceManifestQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", p.Weight)
}

func (p *PreferenceManifestQuantityOffsetAdjuster) Adjust(item *PreferenceManifest, value float64) float64 {
	return value + float64(item.Quantity)*p.Weight
}

type PercentPreferenceManifestAdjuster struct {
	Percent float64
}

var _ PreferenceManifestAdjuster = (*PercentPreferenceManifestAdjuster)(nil)

func (p *PercentPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceManifestAdjuster) Adjust(item *PreferenceManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPreferenceManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceManifestAdjuster = (*FlaggedPreferenceManifestAdjuster)(nil)

func (f *FlaggedPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceManifestAdjuster) Adjust(item *PreferenceManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PreferenceManifestEngine runs the preference manifest steps in order and keeps a trace of each.
type PreferenceManifestEngine struct {
	Steps   []PreferenceManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceManifestEngine) Compute(item *PreferenceManifest) float64 {
	current := item.WeightedTotal()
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

func (p *PreferenceManifestEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceManifestEngine) EvaluateAll(items []*PreferenceManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPreferenceManifestEngine(flagsValue *flags.Registry) *PreferenceManifestEngine {
	return &PreferenceManifestEngine{
		Steps: []PreferenceManifestAdjuster{
			&CapPreferenceManifestAdjuster{Cap: 40536.0},
			&RoundingPreferenceManifestAdjuster{Step: 1.0},
			&MinimumPreferenceManifestAdjuster{Minimum: 6.4},
			&PreferenceManifestQuantityOffsetAdjuster{Weight: 0.35},
			&PercentPreferenceManifestAdjuster{Percent: -23.4},
			&FlaggedPreferenceManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-manifest-pending",
				Percent: -2.9,
			},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 21675.4,
	}
}

// PreferenceManifestView how screens and exports show a preference manifest.
type PreferenceManifestView struct {
	Code         string
	TitleText    string
	Attempts     string
	BasketSize   string
	BudgetText   string
	QuantityText string
	PromoCode    string
	Description  string
	CurrencyText string
	Revision     string
	StatusLabel  string
}

func ToPreferenceManifestView(item *PreferenceManifest) *PreferenceManifestView {
	return &PreferenceManifestView{
		Code:         text.Truncate(item.Code, 40),
		TitleText:    item.Title,
		Attempts:     strconv.Itoa(item.Attempts),
		BasketSize:   strconv.Itoa(item.BasketSize),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		PromoCode:    text.Truncate(item.PromoCode, 64),
		Description:  item.Description,
		CurrencyText: text.Truncate(item.Currency, 120),
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceManifestViews(items []*PreferenceManifest) []*PreferenceManifestView {
	views := []*PreferenceManifestView{}
	for _, item := range items {
		views = append(views, ToPreferenceManifestView(item))
	}
	return views
}

func SumPreferenceManifestView(view *PreferenceManifestView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedBasketSize) + parsedBudget, nil
}

// PreferenceManifestBudgetFit counts how many amounts fit in a budget of 98326.0, in order.
func PreferenceManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98326.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PreferenceManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func PreferenceManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
