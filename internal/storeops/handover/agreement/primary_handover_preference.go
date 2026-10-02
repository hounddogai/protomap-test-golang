package agreement

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryHandoverPreferenceStatus where a primary handover preference is in its life cycle.
type PrimaryHandoverPreferenceStatus string

const (
	PrimaryHandoverPreferenceStatusCreated   PrimaryHandoverPreferenceStatus = "created"
	PrimaryHandoverPreferenceStatusValidated PrimaryHandoverPreferenceStatus = "validated"
	PrimaryHandoverPreferenceStatusPublished PrimaryHandoverPreferenceStatus = "published"
	PrimaryHandoverPreferenceStatusRetired   PrimaryHandoverPreferenceStatus = "retired"
)

// PrimaryHandoverPreference is a primary handover preference as the handover team keeps it.
type PrimaryHandoverPreference struct {
	Code         string
	Name         string
	Version      int
	GraceDays    int
	Threshold    float64
	Aisle        string
	ReorderPoint int
	PromoCode    string
	Brand        string
	BasketSize   int
	VendorID     string
	Status       PrimaryHandoverPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryHandoverPreference) IsTerminal() bool {
	switch p.Status {
	case PrimaryHandoverPreferenceStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryHandoverPreference) CanMoveTo(next PrimaryHandoverPreferenceStatus) bool {
	switch p.Status {
	case PrimaryHandoverPreferenceStatusCreated:
		return next == PrimaryHandoverPreferenceStatusPublished
	case PrimaryHandoverPreferenceStatusValidated:
		switch next {
		case PrimaryHandoverPreferenceStatusPublished:
			return true
		}
		return false
	case PrimaryHandoverPreferenceStatusPublished:
		return next == PrimaryHandoverPreferenceStatusRetired
	}
	return false
}

func (p *PrimaryHandoverPreference) MoveTo(next PrimaryHandoverPreferenceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary handover preference %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PrimaryHandoverPreference) Label() string {
	return fmt.Sprintf("%v %v", "primary handover preference", p.Code)
}

func (p *PrimaryHandoverPreference) ProjectedValue() float64 {
	return math.Round((float64(p.BasketSize)-float64(p.Version))*100) / 100
}

func (p *PrimaryHandoverPreference) Copy() *PrimaryHandoverPreference {
	return &PrimaryHandoverPreference{
		Code:         p.Code,
		Name:         p.Name,
		Version:      p.Version,
		GraceDays:    p.GraceDays,
		Threshold:    p.Threshold,
		Aisle:        p.Aisle,
		ReorderPoint: p.ReorderPoint,
		PromoCode:    p.PromoCode,
		Brand:        p.Brand,
		BasketSize:   p.BasketSize,
		VendorID:     p.VendorID,
		Status:       p.Status,
	}
}

func (p *PrimaryHandoverPreference) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryHandoverPreference starts a primary handover preference in status created.
func NewPrimaryHandoverPreference(code string, name string) *PrimaryHandoverPreference {
	return &PrimaryHandoverPreference{
		Code:         code,
		Name:         name,
		Version:      0,
		GraceDays:    0,
		Threshold:    0.0,
		Aisle:        "",
		ReorderPoint: 0,
		PromoCode:    "",
		Brand:        "",
		BasketSize:   0,
		VendorID:     "",
		Status:       PrimaryHandoverPreferenceStatusCreated,
	}
}

// PrimaryHandoverPreferenceRule is a rule a primary handover preference must pass. Check returns its
// problems, or none.
type PrimaryHandoverPreferenceRule interface {
	Check(item *PrimaryHandoverPreference) []string
}

type PrimaryHandoverPreferenceRequiredNameRule struct {
	Message string
}

var _ PrimaryHandoverPreferenceRule = (*PrimaryHandoverPreferenceRequiredNameRule)(nil)

func (p *PrimaryHandoverPreferenceRequiredNameRule) Check(item *PrimaryHandoverPreference) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryHandoverPreferencePromoCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryHandoverPreferenceRule = (*PrimaryHandoverPreferencePromoCodeLengthRule)(nil)

func (p *PrimaryHandoverPreferencePromoCodeLengthRule) Check(item *PrimaryHandoverPreference) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryHandoverPreferenceAllowedBrandRule struct {
	Allowed []string
}

var _ PrimaryHandoverPreferenceRule = (*PrimaryHandoverPreferenceAllowedBrandRule)(nil)

func (p *PrimaryHandoverPreferenceAllowedBrandRule) Check(item *PrimaryHandoverPreference) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is out of range", item.Brand)}
	}
	return []string{}
}

// PrimaryHandoverPreferenceValidator runs every rule of a primary handover preference.
type PrimaryHandoverPreferenceValidator struct {
	Rules []PrimaryHandoverPreferenceRule
}

func (p *PrimaryHandoverPreferenceValidator) Validate(item *PrimaryHandoverPreference) []string {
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

func (p *PrimaryHandoverPreferenceValidator) RequireValid(item *PrimaryHandoverPreference) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryHandoverPreferenceValidator) ValidateAll(items []*PrimaryHandoverPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryHandoverPreferenceValidator() *PrimaryHandoverPreferenceValidator {
	return &PrimaryHandoverPreferenceValidator{
		Rules: []PrimaryHandoverPreferenceRule{
			&PrimaryHandoverPreferenceRequiredNameRule{Message: "primary handover preference needs a value"},
			&PrimaryHandoverPreferencePromoCodeLengthRule{MaxLength: 16},
			&PrimaryHandoverPreferenceAllowedBrandRule{Allowed: []string{"rolling", "tiered"}},
		},
	}
}

// PrimaryHandoverPreferenceModifier is one step of the primary handover preference calculation.
type PrimaryHandoverPreferenceModifier interface {
	Describe() string
	Adjust(item *PrimaryHandoverPreference, value float64) float64
}

type RoundingPrimaryHandoverPreferenceAdjuster struct {
	Step float64
}

var _ PrimaryHandoverPreferenceModifier = (*RoundingPrimaryHandoverPreferenceAdjuster)(nil)

func (r *RoundingPrimaryHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryHandoverPreferenceAdjuster) Adjust(item *PrimaryHandoverPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPrimaryHandoverPreferenceAdjuster struct {
	Percent float64
}

var _ PrimaryHandoverPreferenceModifier = (*PercentPrimaryHandoverPreferenceAdjuster)(nil)

func (p *PercentPrimaryHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryHandoverPreferenceAdjuster) Adjust(item *PrimaryHandoverPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPrimaryHandoverPreferenceAdjuster struct {
	Cap float64
}

var _ PrimaryHandoverPreferenceModifier = (*CapPrimaryHandoverPreferenceAdjuster)(nil)

func (c *CapPrimaryHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryHandoverPreferenceAdjuster) Adjust(item *PrimaryHandoverPreference, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPrimaryHandoverPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryHandoverPreferenceModifier = (*FlaggedPrimaryHandoverPreferenceAdjuster)(nil)

func (f *FlaggedPrimaryHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryHandoverPreferenceAdjuster) Adjust(item *PrimaryHandoverPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PrimaryHandoverPreferenceEngine runs the primary handover preference steps in order and keeps a trace of
// each.
type PrimaryHandoverPreferenceEngine struct {
	Steps   []PrimaryHandoverPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryHandoverPreferenceEngine) Run(item *PrimaryHandoverPreference) float64 {
	current := item.ProjectedValue()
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

func (p *PrimaryHandoverPreferenceEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryHandoverPreferenceEngine) EvaluateAll(items []*PrimaryHandoverPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPrimaryHandoverPreferenceEngine(flagsValue *flags.Registry) *PrimaryHandoverPreferenceEngine {
	return &PrimaryHandoverPreferenceEngine{
		Steps: []PrimaryHandoverPreferenceModifier{
			&RoundingPrimaryHandoverPreferenceAdjuster{Step: 0.25},
			&PercentPrimaryHandoverPreferenceAdjuster{Percent: -13.5},
			&CapPrimaryHandoverPreferenceAdjuster{Cap: 25432.0},
			&FlaggedPrimaryHandoverPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-handover-preference-primary",
				Percent: -8.2,
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 58899.1,
	}
}

func PrimaryHandoverPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbePrimaryHandoverPreference runs the default retry policy against a probe that succeeds late.
func ProbePrimaryHandoverPreference() int {
	policy := retry.DefaultPolicy("primary-handover-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePrimaryHandoverPreferenceCode puts a primary handover preference code in its canonical PHP- form.
func NormalizePrimaryHandoverPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHP-") {
		return clean
	}
	return fmt.Sprintf("PHP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PrimaryHandoverPreferenceBudgetFit counts how many amounts fit in a budget of 80780.0, in order.
func PrimaryHandoverPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80780.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
