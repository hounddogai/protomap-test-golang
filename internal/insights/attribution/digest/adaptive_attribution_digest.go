// Package digest holds the adaptive attribution digest records of insights's attribution work, and the rules,
// stores, and calculations around them.
package digest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveAttributionDigestStatus where a adaptive attribution digest is in its life cycle.
type AdaptiveAttributionDigestStatus string

const (
	AdaptiveAttributionDigestStatusDraft     AdaptiveAttributionDigestStatus = "draft"
	AdaptiveAttributionDigestStatusPending   AdaptiveAttributionDigestStatus = "pending"
	AdaptiveAttributionDigestStatusActive    AdaptiveAttributionDigestStatus = "active"
	AdaptiveAttributionDigestStatusSuspended AdaptiveAttributionDigestStatus = "suspended"
	AdaptiveAttributionDigestStatusClosed    AdaptiveAttributionDigestStatus = "closed"
)

// AdaptiveAttributionDigest is a adaptive attribution digest as the attribution team keeps it.
type AdaptiveAttributionDigest struct {
	Code     string
	Label    string
	Pinned   bool
	Ceiling  float64
	Capacity int
	Cost     float64
	Status   AdaptiveAttributionDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveAttributionDigest) IsTerminal() bool {
	switch a.Status {
	case AdaptiveAttributionDigestStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveAttributionDigest) CanMoveTo(next AdaptiveAttributionDigestStatus) bool {
	switch a.Status {
	case AdaptiveAttributionDigestStatusDraft:
		return next == AdaptiveAttributionDigestStatusActive || next == AdaptiveAttributionDigestStatusSuspended
	case AdaptiveAttributionDigestStatusPending:
		return next == AdaptiveAttributionDigestStatusClosed
	case AdaptiveAttributionDigestStatusActive:
		switch next {
		case AdaptiveAttributionDigestStatusSuspended, AdaptiveAttributionDigestStatusClosed:
			return true
		}
		return false
	case AdaptiveAttributionDigestStatusSuspended:
		switch next {
		case AdaptiveAttributionDigestStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveAttributionDigest) MoveTo(next AdaptiveAttributionDigestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive attribution digest %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveAttributionDigest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AdaptiveAttributionDigest) WeightedTotal() float64 {
	return math.Round((a.Ceiling+a.Cost)*100) / 100
}

func (a *AdaptiveAttributionDigest) Copy() *AdaptiveAttributionDigest {
	return &AdaptiveAttributionDigest{
		Code:     a.Code,
		Label:    a.Label,
		Pinned:   a.Pinned,
		Ceiling:  a.Ceiling,
		Capacity: a.Capacity,
		Cost:     a.Cost,
		Status:   a.Status,
	}
}

func (a *AdaptiveAttributionDigest) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveAttributionDigest starts a adaptive attribution digest in status draft.
func NewAdaptiveAttributionDigest(code string, label string) *AdaptiveAttributionDigest {
	return &AdaptiveAttributionDigest{
		Code:     code,
		Label:    label,
		Pinned:   false,
		Ceiling:  0.0,
		Capacity: 0,
		Cost:     0.0,
		Status:   AdaptiveAttributionDigestStatusDraft,
	}
}

// AdaptiveAttributionDigestRule is a rule a adaptive attribution digest must pass. Check returns its
// problems, or none.
type AdaptiveAttributionDigestRule interface {
	Check(item *AdaptiveAttributionDigest) []string
}

type AdaptiveAttributionDigestCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveAttributionDigestRule = (*AdaptiveAttributionDigestCeilingRangeRule)(nil)

func (a *AdaptiveAttributionDigestCeilingRangeRule) Check(item *AdaptiveAttributionDigest) []string {
	value := item.Ceiling
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveAttributionDigestRequiredCodeRule struct {
	Message string
}

var _ AdaptiveAttributionDigestRule = (*AdaptiveAttributionDigestRequiredCodeRule)(nil)

func (a *AdaptiveAttributionDigestRequiredCodeRule) Check(item *AdaptiveAttributionDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveAttributionDigestCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveAttributionDigestRule = (*AdaptiveAttributionDigestCodePrefixRule)(nil)

func (a *AdaptiveAttributionDigestCodePrefixRule) Check(item *AdaptiveAttributionDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveAttributionDigestAllowedCodeRule struct {
	Allowed []string
}

var _ AdaptiveAttributionDigestRule = (*AdaptiveAttributionDigestAllowedCodeRule)(nil)

func (a *AdaptiveAttributionDigestAllowedCodeRule) Check(item *AdaptiveAttributionDigest) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

// AdaptiveAttributionDigestValidator runs every rule of a adaptive attribution digest.
type AdaptiveAttributionDigestValidator struct {
	Rules []AdaptiveAttributionDigestRule
}

func (a *AdaptiveAttributionDigestValidator) Validate(item *AdaptiveAttributionDigest) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveAttributionDigestValidator) RequireValid(item *AdaptiveAttributionDigest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveAttributionDigestValidator) ValidateAll(items []*AdaptiveAttributionDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveAttributionDigestValidator() *AdaptiveAttributionDigestValidator {
	return &AdaptiveAttributionDigestValidator{
		Rules: []AdaptiveAttributionDigestRule{
			&AdaptiveAttributionDigestCeilingRangeRule{Min: 4.7, Max: 688.6},
			&AdaptiveAttributionDigestRequiredCodeRule{Message: "adaptive attribution digest needs a value"},
			&AdaptiveAttributionDigestCodePrefixRule{Prefix: "X"},
			&AdaptiveAttributionDigestAllowedCodeRule{Allowed: []string{}},
		},
	}
}

func AdaptiveAttributionDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// AdaptiveAttributionDigestBudgetFit counts how many amounts fit in a budget of 4531.0, in order.
func AdaptiveAttributionDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4531.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AdaptiveAttributionDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
