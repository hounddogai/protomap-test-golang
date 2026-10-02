// Package cycle holds the range review cycle records of assortment's range review work, and the rules,
// stores, and calculations around them.
package cycle

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewCycleStatus where a range review cycle is in its life cycle.
type RangeReviewCycleStatus string

const (
	RangeReviewCycleStatusRequested RangeReviewCycleStatus = "requested"
	RangeReviewCycleStatusGranted   RangeReviewCycleStatus = "granted"
	RangeReviewCycleStatusRevoked   RangeReviewCycleStatus = "revoked"
	RangeReviewCycleStatusExpired   RangeReviewCycleStatus = "expired"
)

// RangeReviewCycle is a range review cycle as the range review team keeps it.
type RangeReviewCycle struct {
	Code         string
	Title        string
	EndsAt       int
	DiscountRate float64
	Weight       float64
	Status       RangeReviewCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewCycle) IsTerminal() bool {
	switch r.Status {
	case RangeReviewCycleStatusExpired:
		return true
	}
	return false
}

func (r *RangeReviewCycle) CanMoveTo(next RangeReviewCycleStatus) bool {
	switch r.Status {
	case RangeReviewCycleStatusRequested:
		return next == RangeReviewCycleStatusExpired
	case RangeReviewCycleStatusGranted:
		switch next {
		case RangeReviewCycleStatusExpired:
			return true
		}
		return false
	case RangeReviewCycleStatusRevoked:
		return next == RangeReviewCycleStatusExpired
	}
	return false
}

func (r *RangeReviewCycle) MoveTo(next RangeReviewCycleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review cycle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewCycle) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RangeReviewCycle) WeightedExposure() float64 {
	return math.Round(float64(r.EndsAt)*r.DiscountRate*100) / 100
}

func (r *RangeReviewCycle) Copy() *RangeReviewCycle {
	return &RangeReviewCycle{
		Code:         r.Code,
		Title:        r.Title,
		EndsAt:       r.EndsAt,
		DiscountRate: r.DiscountRate,
		Weight:       r.Weight,
		Status:       r.Status,
	}
}

func (r *RangeReviewCycle) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewCycle starts a range review cycle in status requested.
func NewRangeReviewCycle(code string, title string) *RangeReviewCycle {
	return &RangeReviewCycle{
		Code:         code,
		Title:        title,
		EndsAt:       0,
		DiscountRate: 0.0,
		Weight:       0.0,
		Status:       RangeReviewCycleStatusRequested,
	}
}

// RangeReviewCycleRule is a rule a range review cycle must pass. Check returns its problems, or none.
type RangeReviewCycleRule interface {
	Check(item *RangeReviewCycle) []string
}

type RangeReviewCycleDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewCycleRule = (*RangeReviewCycleDiscountRateRangeRule)(nil)

func (r *RangeReviewCycleDiscountRateRangeRule) Check(item *RangeReviewCycle) []string {
	value := item.DiscountRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewCycleEndsAtRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewCycleRule = (*RangeReviewCycleEndsAtRangeRule)(nil)

func (r *RangeReviewCycleEndsAtRangeRule) Check(item *RangeReviewCycle) []string {
	value := item.EndsAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewCycleWeightRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewCycleRule = (*RangeReviewCycleWeightRangeRule)(nil)

func (r *RangeReviewCycleWeightRangeRule) Check(item *RangeReviewCycle) []string {
	value := item.Weight
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewCycleTitleLengthRule struct {
	MaxLength int
}

var _ RangeReviewCycleRule = (*RangeReviewCycleTitleLengthRule)(nil)

func (r *RangeReviewCycleTitleLengthRule) Check(item *RangeReviewCycle) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewCycleValidator runs every rule of a range review cycle.
type RangeReviewCycleValidator struct {
	Rules []RangeReviewCycleRule
}

func (r *RangeReviewCycleValidator) Validate(item *RangeReviewCycle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewCycleValidator) RequireValid(item *RangeReviewCycle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewCycleValidator) ValidateAll(items []*RangeReviewCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewCycleValidator() *RangeReviewCycleValidator {
	return &RangeReviewCycleValidator{
		Rules: []RangeReviewCycleRule{
			&RangeReviewCycleDiscountRateRangeRule{Min: 6.0, Max: 4196.3},
			&RangeReviewCycleEndsAtRangeRule{Min: 255, Max: 1000},
			&RangeReviewCycleWeightRangeRule{Min: 4.0, Max: 2552.7},
			&RangeReviewCycleTitleLengthRule{MaxLength: 86400},
		},
	}
}

// ClassifyRangeReviewCycle names the band a range review cycle score falls in.
func ClassifyRangeReviewCycle(score float64) string {
	if score < 14.3 {
		return "elevated"
	}
	if score < 23.3 {
		return "ok"
	}
	return "minimal"
}

// NormalizeRangeReviewCycleCode puts a range review cycle code in its canonical RRC- form.
func NormalizeRangeReviewCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRC-") {
		return clean
	}
	return fmt.Sprintf("RRC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRangeReviewCycle runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewCycle() int {
	policy := retry.DefaultPolicy("range-review-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
