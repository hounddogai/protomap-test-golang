// Package manifest holds the range review manifest records of assortment's range review work, and the rules,
// stores, and calculations around them.
package manifest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewManifestStatus where a range review manifest is in its life cycle.
type RangeReviewManifestStatus string

const (
	RangeReviewManifestStatusIdle     RangeReviewManifestStatus = "idle"
	RangeReviewManifestStatusWarming  RangeReviewManifestStatus = "warming"
	RangeReviewManifestStatusReady    RangeReviewManifestStatus = "ready"
	RangeReviewManifestStatusDraining RangeReviewManifestStatus = "draining"
	RangeReviewManifestStatusStopped  RangeReviewManifestStatus = "stopped"
)

// RangeReviewManifest is the record of a range review manifest and its current status.
type RangeReviewManifest struct {
	Code       string
	Label      string
	Version    int
	Unit       string
	Attributes map[string]string
	Score      float64
	Status     RangeReviewManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewManifest) IsTerminal() bool {
	switch r.Status {
	case RangeReviewManifestStatusStopped:
		return true
	}
	return false
}

func (r *RangeReviewManifest) CanMoveTo(next RangeReviewManifestStatus) bool {
	switch r.Status {
	case RangeReviewManifestStatusIdle:
		switch next {
		case RangeReviewManifestStatusWarming:
			return true
		}
		return false
	case RangeReviewManifestStatusWarming:
		switch next {
		case RangeReviewManifestStatusReady, RangeReviewManifestStatusStopped:
			return true
		}
		return false
	case RangeReviewManifestStatusReady:
		switch next {
		case RangeReviewManifestStatusDraining, RangeReviewManifestStatusStopped:
			return true
		}
		return false
	case RangeReviewManifestStatusDraining:
		return next == RangeReviewManifestStatusStopped
	}
	return false
}

func (r *RangeReviewManifest) MoveTo(next RangeReviewManifestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review manifest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RangeReviewManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "range review manifest", r.Code)
}

func (r *RangeReviewManifest) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RangeReviewManifest) NetTotal() float64 {
	return math.Round((r.Score-float64(r.Version))*100) / 100
}

func (r *RangeReviewManifest) Copy() *RangeReviewManifest {
	return &RangeReviewManifest{
		Code:       r.Code,
		Label:      r.Label,
		Version:    r.Version,
		Unit:       r.Unit,
		Attributes: r.Attributes,
		Score:      r.Score,
		Status:     r.Status,
	}
}

func (r *RangeReviewManifest) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRangeReviewManifest starts a range review manifest in status idle.
func NewRangeReviewManifest(code string, label string) *RangeReviewManifest {
	return &RangeReviewManifest{
		Code:       code,
		Label:      label,
		Version:    0,
		Unit:       "",
		Attributes: map[string]string{},
		Score:      0.0,
		Status:     RangeReviewManifestStatusIdle,
	}
}

// RangeReviewManifestRule is a rule a range review manifest must pass. Check returns its problems, or none.
type RangeReviewManifestRule interface {
	Check(item *RangeReviewManifest) []string
}

type RangeReviewManifestScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewManifestRule = (*RangeReviewManifestScoreRangeRule)(nil)

func (r *RangeReviewManifestScoreRangeRule) Check(item *RangeReviewManifest) []string {
	value := item.Score
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewManifestRequiredLabelRule struct {
	Message string
}

var _ RangeReviewManifestRule = (*RangeReviewManifestRequiredLabelRule)(nil)

func (r *RangeReviewManifestRequiredLabelRule) Check(item *RangeReviewManifest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewManifestLabelLengthRule struct {
	MaxLength int
}

var _ RangeReviewManifestRule = (*RangeReviewManifestLabelLengthRule)(nil)

func (r *RangeReviewManifestLabelLengthRule) Check(item *RangeReviewManifest) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewManifestValidator runs every rule of a range review manifest.
type RangeReviewManifestValidator struct {
	Rules []RangeReviewManifestRule
}

func (r *RangeReviewManifestValidator) Validate(item *RangeReviewManifest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewManifestValidator) RequireValid(item *RangeReviewManifest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewManifestValidator) ValidateAll(items []*RangeReviewManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewManifestValidator() *RangeReviewManifestValidator {
	return &RangeReviewManifestValidator{
		Rules: []RangeReviewManifestRule{
			&RangeReviewManifestScoreRangeRule{Min: 2.5, Max: 4350.7},
			&RangeReviewManifestRequiredLabelRule{Message: "range review manifest needs this field"},
			&RangeReviewManifestLabelLengthRule{MaxLength: 86400},
		},
	}
}

func MergeRangeReviewManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RangeReviewManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeRangeReviewManifestCode puts a range review manifest code in its canonical RRM- form.
func NormalizeRangeReviewManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRM-") {
		return clean
	}
	return fmt.Sprintf("RRM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRangeReviewManifest runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewManifest() int {
	policy := retry.DefaultPolicy("range-review-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
