package profile

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketAllocationStatus where a basket allocation is in its life cycle.
type BasketAllocationStatus string

const (
	BasketAllocationStatusPlanned    BasketAllocationStatus = "planned"
	BasketAllocationStatusScheduled  BasketAllocationStatus = "scheduled"
	BasketAllocationStatusInProgress BasketAllocationStatus = "in_progress"
	BasketAllocationStatusCompleted  BasketAllocationStatus = "completed"
	BasketAllocationStatusCancelled  BasketAllocationStatus = "cancelled"
)

// BasketAllocation is one basket allocation, with what the planners need to act on it.
type BasketAllocation struct {
	Code       string
	Name       string
	CreatedAt  int
	PromoCode  string
	Active     bool
	Channel    string
	Reviewer   string
	Ceiling    float64
	BatchSize  int
	MarginRate float64
	Status     BasketAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketAllocation) IsTerminal() bool {
	switch b.Status {
	case BasketAllocationStatusCancelled:
		return true
	}
	return false
}

func (b *BasketAllocation) CanMoveTo(next BasketAllocationStatus) bool {
	switch b.Status {
	case BasketAllocationStatusPlanned:
		switch next {
		case BasketAllocationStatusCompleted, BasketAllocationStatusCancelled:
			return true
		}
		return false
	case BasketAllocationStatusScheduled:
		switch next {
		case BasketAllocationStatusInProgress, BasketAllocationStatusCancelled:
			return true
		}
		return false
	case BasketAllocationStatusInProgress:
		switch next {
		case BasketAllocationStatusCompleted, BasketAllocationStatusCancelled:
			return true
		}
		return false
	case BasketAllocationStatusCompleted:
		return next == BasketAllocationStatusCancelled
	}
	return false
}

func (b *BasketAllocation) MoveTo(next BasketAllocationStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket allocation %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.CreatedAt = int(time.Now().Unix())
	return nil
}

func (b *BasketAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Name)
}

func (b *BasketAllocation) WeightedLoad() float64 {
	return math.Round((float64(b.CreatedAt)-float64(b.BatchSize))*100) / 100
}

func (b *BasketAllocation) Copy() *BasketAllocation {
	return &BasketAllocation{
		Code:       b.Code,
		Name:       b.Name,
		CreatedAt:  b.CreatedAt,
		PromoCode:  b.PromoCode,
		Active:     b.Active,
		Channel:    b.Channel,
		Reviewer:   b.Reviewer,
		Ceiling:    b.Ceiling,
		BatchSize:  b.BatchSize,
		MarginRate: b.MarginRate,
		Status:     b.Status,
	}
}

func (b *BasketAllocation) GroupKey() string {
	return text.Normalize(b.Channel)
}

// NewBasketAllocation starts a basket allocation in status planned.
func NewBasketAllocation(code string, name string) *BasketAllocation {
	return &BasketAllocation{
		Code:       code,
		Name:       name,
		CreatedAt:  0,
		PromoCode:  "",
		Active:     false,
		Channel:    "",
		Reviewer:   "",
		Ceiling:    0.0,
		BatchSize:  0,
		MarginRate: 0.0,
		Status:     BasketAllocationStatusPlanned,
	}
}

// BasketAllocationRule is a rule a basket allocation must pass. Check returns its problems, or none.
type BasketAllocationRule interface {
	Check(item *BasketAllocation) []string
}

type BasketAllocationCodePrefixRule struct {
	Prefix string
}

var _ BasketAllocationRule = (*BasketAllocationCodePrefixRule)(nil)

func (b *BasketAllocationCodePrefixRule) Check(item *BasketAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketAllocationRequiredNameRule struct {
	Message string
}

var _ BasketAllocationRule = (*BasketAllocationRequiredNameRule)(nil)

func (b *BasketAllocationRequiredNameRule) Check(item *BasketAllocation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketAllocationRequiredPromoCodeRule struct {
	Message string
}

var _ BasketAllocationRule = (*BasketAllocationRequiredPromoCodeRule)(nil)

func (b *BasketAllocationRequiredPromoCodeRule) Check(item *BasketAllocation) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketAllocationValidator runs every rule of a basket allocation.
type BasketAllocationValidator struct {
	Rules []BasketAllocationRule
}

func (b *BasketAllocationValidator) Validate(item *BasketAllocation) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketAllocationValidator) RequireValid(item *BasketAllocation) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketAllocationValidator) ValidateAll(items []*BasketAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketAllocationValidator() *BasketAllocationValidator {
	return &BasketAllocationValidator{
		Rules: []BasketAllocationRule{
			&BasketAllocationCodePrefixRule{Prefix: "Q"},
			&BasketAllocationRequiredNameRule{Message: "basket allocation needs an entry"},
			&BasketAllocationRequiredPromoCodeRule{Message: "basket allocation needs an entry"},
		},
	}
}

// BasketAllocationAdjuster is one step of the basket allocation calculation.
type BasketAllocationAdjuster interface {
	Describe() string
	Adjust(item *BasketAllocation, value float64) float64
}

type TieredBasketAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketAllocationAdjuster = (*TieredBasketAllocationAdjuster)(nil)

func (tbaa *TieredBasketAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbaa.Bounds))
}

func (tbaa *TieredBasketAllocationAdjuster) Adjust(item *BasketAllocation, value float64) float64 {
	for index := range len(tbaa.Bounds) {
		if value <= tbaa.Bounds[index] && index < len(tbaa.Rates) {
			return value * tbaa.Rates[index]
		}
	}
	return value
}

type FlaggedBasketAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketAllocationAdjuster = (*FlaggedBasketAllocationAdjuster)(nil)

func (f *FlaggedBasketAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketAllocationAdjuster) Adjust(item *BasketAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentBasketAllocationAdjuster struct {
	Percent float64
}

var _ BasketAllocationAdjuster = (*PercentBasketAllocationAdjuster)(nil)

func (p *PercentBasketAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketAllocationAdjuster) Adjust(item *BasketAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapBasketAllocationAdjuster struct {
	Cap float64
}

var _ BasketAllocationAdjuster = (*CapBasketAllocationAdjuster)(nil)

func (c *CapBasketAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketAllocationAdjuster) Adjust(item *BasketAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumBasketAllocationAdjuster struct {
	Minimum float64
}

var _ BasketAllocationAdjuster = (*MinimumBasketAllocationAdjuster)(nil)

func (m *MinimumBasketAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketAllocationAdjuster) Adjust(item *BasketAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingBasketAllocationAdjuster struct {
	Step float64
}

var _ BasketAllocationAdjuster = (*RoundingBasketAllocationAdjuster)(nil)

func (r *RoundingBasketAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketAllocationAdjuster) Adjust(item *BasketAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BasketAllocationEngine runs the basket allocation steps in order and keeps a trace of each.
type BasketAllocationEngine struct {
	Steps   []BasketAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketAllocationEngine) Evaluate(item *BasketAllocation) float64 {
	current := item.WeightedLoad()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketAllocationEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketAllocationEngine) EvaluateAll(items []*BasketAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBasketAllocationEngine(flagsValue *flags.Registry) *BasketAllocationEngine {
	return &BasketAllocationEngine{
		Steps: []BasketAllocationAdjuster{
			&TieredBasketAllocationAdjuster{Bounds: []float64{678.0, 2155.0}, Rates: []float64{1.12, 0.92}},
			&FlaggedBasketAllocationAdjuster{Flags: flagsValue, Flag: "basket-allocation-manual", Percent: 7.7},
			&PercentBasketAllocationAdjuster{Percent: 0.5},
			&CapBasketAllocationAdjuster{Cap: 44373.0},
			&MinimumBasketAllocationAdjuster{Minimum: 42.6},
			&RoundingBasketAllocationAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 78975.6,
	}
}

// BasketAllocationView how screens and exports show a basket allocation.
type BasketAllocationView struct {
	Code        string
	Name        string
	CreatedAt   string
	PromoCode   string
	Active      string
	Channel     string
	Reviewer    string
	CeilingText string
	BatchSize   string
	MarginRate  string
	StatusLabel string
}

func ToBasketAllocationView(item *BasketAllocation) *BasketAllocationView {
	return &BasketAllocationView{
		Code:        item.Code,
		Name:        item.Name,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		PromoCode:   item.PromoCode,
		Active:      fmt.Sprintf("%v", item.Active),
		Channel:     item.Channel,
		Reviewer:    item.Reviewer,
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBasketAllocationViews(items []*BasketAllocation) []*BasketAllocationView {
	views := []*BasketAllocationView{}
	for _, item := range items {
		views = append(views, ToBasketAllocationView(item))
	}
	return views
}

func SumBasketAllocationView(view *BasketAllocationView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedCreatedAt) + parsedCeiling + float64(parsedBatchSize), nil
}

// BasketAllocationBudgetFit counts how many amounts fit in a budget of 51774.0, in order.
func BasketAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51774.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBasketAllocation names the band a basket allocation score falls in.
func ClassifyBasketAllocation(score float64) string {
	if score < 37.9 {
		return "ok"
	}
	if score < 73.9 {
		return "watch"
	}
	if score < 79.3 {
		return "minimal"
	}
	return "high"
}
