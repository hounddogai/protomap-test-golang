// Package digest holds the rolling lookbook digest records of clienteling's lookbook work, and the rules,
// stores, and calculations around them.
package digest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingLookbookDigestStatus where a rolling lookbook digest is in its life cycle.
type RollingLookbookDigestStatus string

const (
	RollingLookbookDigestStatusNew     RollingLookbookDigestStatus = "new"
	RollingLookbookDigestStatusQueued  RollingLookbookDigestStatus = "queued"
	RollingLookbookDigestStatusRunning RollingLookbookDigestStatus = "running"
	RollingLookbookDigestStatusDone    RollingLookbookDigestStatus = "done"
	RollingLookbookDigestStatusFailed  RollingLookbookDigestStatus = "failed"
)

// RollingLookbookDigest is the record of a rolling lookbook digest and its current status.
type RollingLookbookDigest struct {
	Code       string
	Name       string
	Margin     float64
	TaxCode    string
	Rate       float64
	Attributes map[string]string
	Pinned     bool
	Status     RollingLookbookDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingLookbookDigest) IsTerminal() bool {
	switch r.Status {
	case RollingLookbookDigestStatusFailed:
		return true
	}
	return false
}

func (r *RollingLookbookDigest) CanMoveTo(next RollingLookbookDigestStatus) bool {
	switch r.Status {
	case RollingLookbookDigestStatusNew:
		switch next {
		case RollingLookbookDigestStatusDone, RollingLookbookDigestStatusFailed:
			return true
		}
		return false
	case RollingLookbookDigestStatusQueued:
		return next == RollingLookbookDigestStatusFailed
	case RollingLookbookDigestStatusRunning:
		switch next {
		case RollingLookbookDigestStatusDone, RollingLookbookDigestStatusFailed:
			return true
		}
		return false
	case RollingLookbookDigestStatusDone:
		switch next {
		case RollingLookbookDigestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingLookbookDigest) MoveTo(next RollingLookbookDigestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling lookbook digest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingLookbookDigest) Label() string {
	return fmt.Sprintf("%v %v", "rolling lookbook digest", r.Code)
}

func (r *RollingLookbookDigest) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RollingLookbookDigest) EffectiveValue() float64 {
	return math.Round((r.Rate-r.Margin)*100) / 100
}

func (r *RollingLookbookDigest) Copy() *RollingLookbookDigest {
	return &RollingLookbookDigest{
		Code:       r.Code,
		Name:       r.Name,
		Margin:     r.Margin,
		TaxCode:    r.TaxCode,
		Rate:       r.Rate,
		Attributes: r.Attributes,
		Pinned:     r.Pinned,
		Status:     r.Status,
	}
}

func (r *RollingLookbookDigest) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingLookbookDigest starts a rolling lookbook digest in status new.
func NewRollingLookbookDigest(code string, name string) *RollingLookbookDigest {
	return &RollingLookbookDigest{
		Code:       code,
		Name:       name,
		Margin:     0.0,
		TaxCode:    "",
		Rate:       0.0,
		Attributes: map[string]string{},
		Pinned:     false,
		Status:     RollingLookbookDigestStatusNew,
	}
}

// RollingLookbookDigestRule is a rule a rolling lookbook digest must pass. Check returns its problems, or
// none.
type RollingLookbookDigestRule interface {
	Check(item *RollingLookbookDigest) []string
}

type RollingLookbookDigestRateRangeRule struct {
	Min float64
	Max float64
}

var _ RollingLookbookDigestRule = (*RollingLookbookDigestRateRangeRule)(nil)

func (r *RollingLookbookDigestRateRangeRule) Check(item *RollingLookbookDigest) []string {
	value := item.Rate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingLookbookDigestCodeLengthRule struct {
	MaxLength int
}

var _ RollingLookbookDigestRule = (*RollingLookbookDigestCodeLengthRule)(nil)

func (r *RollingLookbookDigestCodeLengthRule) Check(item *RollingLookbookDigest) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingLookbookDigestTaxCodeLengthRule struct {
	MaxLength int
}

var _ RollingLookbookDigestRule = (*RollingLookbookDigestTaxCodeLengthRule)(nil)

func (r *RollingLookbookDigestTaxCodeLengthRule) Check(item *RollingLookbookDigest) []string {
	size := len(item.TaxCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingLookbookDigestRequiredNameRule struct {
	Message string
}

var _ RollingLookbookDigestRule = (*RollingLookbookDigestRequiredNameRule)(nil)

func (r *RollingLookbookDigestRequiredNameRule) Check(item *RollingLookbookDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingLookbookDigestPinnedGuardRule struct {
	Limit float64
}

var _ RollingLookbookDigestRule = (*RollingLookbookDigestPinnedGuardRule)(nil)

func (r *RollingLookbookDigestPinnedGuardRule) Check(item *RollingLookbookDigest) []string {
	if item.Pinned && item.Margin > r.Limit {
		return []string{fmt.Sprintf("margin %v exceeds %v while pinned", item.Margin, r.Limit)}
	}
	return []string{}
}

// RollingLookbookDigestValidator runs every rule of a rolling lookbook digest.
type RollingLookbookDigestValidator struct {
	Rules []RollingLookbookDigestRule
}

func (r *RollingLookbookDigestValidator) Validate(item *RollingLookbookDigest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingLookbookDigestValidator) RequireValid(item *RollingLookbookDigest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingLookbookDigestValidator) ValidateAll(items []*RollingLookbookDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingLookbookDigestValidator() *RollingLookbookDigestValidator {
	return &RollingLookbookDigestValidator{
		Rules: []RollingLookbookDigestRule{
			&RollingLookbookDigestRateRangeRule{Min: 5.2, Max: 240.5},
			&RollingLookbookDigestCodeLengthRule{MaxLength: 120},
			&RollingLookbookDigestTaxCodeLengthRule{MaxLength: 255},
			&RollingLookbookDigestRequiredNameRule{Message: "rolling lookbook digest needs an entry"},
			&RollingLookbookDigestPinnedGuardRule{Limit: 7.3},
		},
	}
}

// RollingLookbookDigestBudgetFit counts how many amounts fit in a budget of 12958.0, in order.
func RollingLookbookDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 12958.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeRollingLookbookDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingLookbookDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRollingLookbookDigest names the band a rolling lookbook digest score falls in.
func ClassifyRollingLookbookDigest(score float64) string {
	if score < 3.6 {
		return "low"
	}
	if score < 4.8 {
		return "elevated"
	}
	if score < 83.8 {
		return "watch"
	}
	if score < 97.7 {
		return "medium"
	}
	return "critical"
}
