// Package tier holds the promo plan tier records of pricingops's promo plan work, and the rules, stores, and
// calculations around them.
package tier

import (
	"fmt"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanTierStatus where a promo plan tier is in its life cycle.
type PromoPlanTierStatus string

const (
	PromoPlanTierStatusIdle     PromoPlanTierStatus = "idle"
	PromoPlanTierStatusWarming  PromoPlanTierStatus = "warming"
	PromoPlanTierStatusReady    PromoPlanTierStatus = "ready"
	PromoPlanTierStatusDraining PromoPlanTierStatus = "draining"
	PromoPlanTierStatusStopped  PromoPlanTierStatus = "stopped"
)

// PromoPlanTier is the record of a promo plan tier and its current status.
type PromoPlanTier struct {
	Code      string
	Name      string
	Region    string
	PromoCode string
	ExpiresAt int
	VendorID  string
	StoreID   string
	Status    PromoPlanTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanTier) IsTerminal() bool {
	switch p.Status {
	case PromoPlanTierStatusStopped:
		return true
	}
	return false
}

func (p *PromoPlanTier) CanMoveTo(next PromoPlanTierStatus) bool {
	switch p.Status {
	case PromoPlanTierStatusIdle:
		switch next {
		case PromoPlanTierStatusReady:
			return true
		}
		return false
	case PromoPlanTierStatusWarming:
		switch next {
		case PromoPlanTierStatusReady, PromoPlanTierStatusStopped:
			return true
		}
		return false
	case PromoPlanTierStatusReady:
		return next == PromoPlanTierStatusDraining || next == PromoPlanTierStatusStopped
	case PromoPlanTierStatusDraining:
		switch next {
		case PromoPlanTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanTier) MoveTo(next PromoPlanTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanTier) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PromoPlanTier) MeasuredValue() float64 {
	return float64(p.ExpiresAt)
}

func (p *PromoPlanTier) Copy() *PromoPlanTier {
	return &PromoPlanTier{
		Code:      p.Code,
		Name:      p.Name,
		Region:    p.Region,
		PromoCode: p.PromoCode,
		ExpiresAt: p.ExpiresAt,
		VendorID:  p.VendorID,
		StoreID:   p.StoreID,
		Status:    p.Status,
	}
}

func (p *PromoPlanTier) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPromoPlanTier starts a promo plan tier in status idle.
func NewPromoPlanTier(code string, name string) *PromoPlanTier {
	return &PromoPlanTier{
		Code:      code,
		Name:      name,
		Region:    "",
		PromoCode: "",
		ExpiresAt: 0,
		VendorID:  "",
		StoreID:   "",
		Status:    PromoPlanTierStatusIdle,
	}
}

// PromoPlanTierRule is a rule a promo plan tier must pass. Check returns its problems, or none.
type PromoPlanTierRule interface {
	Check(item *PromoPlanTier) []string
}

type PromoPlanTierPromoCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanTierRule = (*PromoPlanTierPromoCodeLengthRule)(nil)

func (p *PromoPlanTierPromoCodeLengthRule) Check(item *PromoPlanTier) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanTierRequiredNameRule struct {
	Message string
}

var _ PromoPlanTierRule = (*PromoPlanTierRequiredNameRule)(nil)

func (p *PromoPlanTierRequiredNameRule) Check(item *PromoPlanTier) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanTierExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanTierRule = (*PromoPlanTierExpiresAtRangeRule)(nil)

func (p *PromoPlanTierExpiresAtRangeRule) Check(item *PromoPlanTier) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanTierRegionLengthRule struct {
	MaxLength int
}

var _ PromoPlanTierRule = (*PromoPlanTierRegionLengthRule)(nil)

func (p *PromoPlanTierRegionLengthRule) Check(item *PromoPlanTier) []string {
	size := len(item.Region)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanTierRequiredPromoCodeRule struct {
	Message string
}

var _ PromoPlanTierRule = (*PromoPlanTierRequiredPromoCodeRule)(nil)

func (p *PromoPlanTierRequiredPromoCodeRule) Check(item *PromoPlanTier) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanTierValidator runs every rule of a promo plan tier.
type PromoPlanTierValidator struct {
	Rules []PromoPlanTierRule
}

func (p *PromoPlanTierValidator) Validate(item *PromoPlanTier) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanTierValidator) RequireValid(item *PromoPlanTier) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanTierValidator) ValidateAll(items []*PromoPlanTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanTierValidator() *PromoPlanTierValidator {
	return &PromoPlanTierValidator{
		Rules: []PromoPlanTierRule{
			&PromoPlanTierPromoCodeLengthRule{MaxLength: 255},
			&PromoPlanTierRequiredNameRule{Message: "promo plan tier needs this field"},
			&PromoPlanTierExpiresAtRangeRule{Min: 16, Max: 32},
			&PromoPlanTierRegionLengthRule{MaxLength: 255},
			&PromoPlanTierRequiredPromoCodeRule{Message: "promo plan tier needs this field"},
		},
	}
}

// ClassifyPromoPlanTier names the band a promo plan tier score falls in.
func ClassifyPromoPlanTier(score float64) string {
	if score < 53.9 {
		return "minimal"
	}
	if score < 96.0 {
		return "critical"
	}
	return "elevated"
}

// PromoPlanTierBudgetFit counts how many amounts fit in a budget of 17936.0, in order.
func PromoPlanTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17936.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePromoPlanTierCode puts a promo plan tier code in its canonical PPT- form.
func NormalizePromoPlanTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPT-") {
		return clean
	}
	return fmt.Sprintf("PPT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePromoPlanTier runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanTier() int {
	policy := retry.DefaultPolicy("promo-plan-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
