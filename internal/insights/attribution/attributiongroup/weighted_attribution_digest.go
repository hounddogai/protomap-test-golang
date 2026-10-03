package attributiongroup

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

// WeightedAttributionDigestStatus where a weighted attribution digest is in its life cycle.
type WeightedAttributionDigestStatus string

const (
	WeightedAttributionDigestStatusDraft     WeightedAttributionDigestStatus = "draft"
	WeightedAttributionDigestStatusPending   WeightedAttributionDigestStatus = "pending"
	WeightedAttributionDigestStatusActive    WeightedAttributionDigestStatus = "active"
	WeightedAttributionDigestStatusSuspended WeightedAttributionDigestStatus = "suspended"
	WeightedAttributionDigestStatusClosed    WeightedAttributionDigestStatus = "closed"
)

// WeightedAttributionDigest is one weighted attribution digest, with what the planners need to act on it.
type WeightedAttributionDigest struct {
	Code            string
	Name            string
	DurationMinutes int
	FloorValue      float64
	Tags            []string
	Status          WeightedAttributionDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedAttributionDigest) IsTerminal() bool {
	switch w.Status {
	case WeightedAttributionDigestStatusClosed:
		return true
	}
	return false
}

func (w *WeightedAttributionDigest) CanMoveTo(next WeightedAttributionDigestStatus) bool {
	switch w.Status {
	case WeightedAttributionDigestStatusDraft:
		switch next {
		case WeightedAttributionDigestStatusPending:
			return true
		}
		return false
	case WeightedAttributionDigestStatusPending:
		switch next {
		case WeightedAttributionDigestStatusActive, WeightedAttributionDigestStatusSuspended:
			return true
		}
		return false
	case WeightedAttributionDigestStatusActive:
		switch next {
		case WeightedAttributionDigestStatusSuspended, WeightedAttributionDigestStatusClosed:
			return true
		}
		return false
	case WeightedAttributionDigestStatusSuspended:
		return next == WeightedAttributionDigestStatusClosed
	}
	return false
}

func (w *WeightedAttributionDigest) MoveTo(next WeightedAttributionDigestStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted attribution digest %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedAttributionDigest) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Name)
}

func (w *WeightedAttributionDigest) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WeightedAttributionDigest) WeightedExposure() float64 {
	return math.Round((float64(w.DurationMinutes)+w.FloorValue)*100) / 100
}

func (w *WeightedAttributionDigest) Copy() *WeightedAttributionDigest {
	return &WeightedAttributionDigest{
		Code:            w.Code,
		Name:            w.Name,
		DurationMinutes: w.DurationMinutes,
		FloorValue:      w.FloorValue,
		Tags:            w.Tags,
		Status:          w.Status,
	}
}

func (w *WeightedAttributionDigest) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedAttributionDigest starts a weighted attribution digest in status draft.
func NewWeightedAttributionDigest(code string, name string) *WeightedAttributionDigest {
	return &WeightedAttributionDigest{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		FloorValue:      0.0,
		Tags:            []string{},
		Status:          WeightedAttributionDigestStatusDraft,
	}
}

// WeightedAttributionDigestRule is a rule a weighted attribution digest must pass. Check returns its
// problems, or none.
type WeightedAttributionDigestRule interface {
	Check(item *WeightedAttributionDigest) []string
}

type WeightedAttributionDigestRequiredNameRule struct {
	Message string
}

var _ WeightedAttributionDigestRule = (*WeightedAttributionDigestRequiredNameRule)(nil)

func (w *WeightedAttributionDigestRequiredNameRule) Check(item *WeightedAttributionDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedAttributionDigestCodeLengthRule struct {
	MaxLength int
}

var _ WeightedAttributionDigestRule = (*WeightedAttributionDigestCodeLengthRule)(nil)

func (w *WeightedAttributionDigestCodeLengthRule) Check(item *WeightedAttributionDigest) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedAttributionDigestCodePrefixRule struct {
	Prefix string
}

var _ WeightedAttributionDigestRule = (*WeightedAttributionDigestCodePrefixRule)(nil)

func (w *WeightedAttributionDigestCodePrefixRule) Check(item *WeightedAttributionDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedAttributionDigestAllowedCodeRule struct {
	Allowed []string
}

var _ WeightedAttributionDigestRule = (*WeightedAttributionDigestAllowedCodeRule)(nil)

func (w *WeightedAttributionDigestAllowedCodeRule) Check(item *WeightedAttributionDigest) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type WeightedAttributionDigestTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ WeightedAttributionDigestRule = (*WeightedAttributionDigestTagsLimitRule)(nil)

func (w *WeightedAttributionDigestTagsLimitRule) Check(item *WeightedAttributionDigest) []string {
	problems := []string{}
	if len(item.Tags) > w.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), w.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(w.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type WeightedAttributionDigestFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedAttributionDigestRule = (*WeightedAttributionDigestFloorValueRangeRule)(nil)

func (w *WeightedAttributionDigestFloorValueRangeRule) Check(item *WeightedAttributionDigest) []string {
	value := item.FloorValue
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, w.Max))
	}
	return problems
}

// WeightedAttributionDigestValidator runs every rule of a weighted attribution digest.
type WeightedAttributionDigestValidator struct {
	Rules []WeightedAttributionDigestRule
}

func (w *WeightedAttributionDigestValidator) Validate(item *WeightedAttributionDigest) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedAttributionDigestValidator) RequireValid(item *WeightedAttributionDigest) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedAttributionDigestValidator) ValidateAll(items []*WeightedAttributionDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedAttributionDigestValidator() *WeightedAttributionDigestValidator {
	return &WeightedAttributionDigestValidator{
		Rules: []WeightedAttributionDigestRule{
			&WeightedAttributionDigestRequiredNameRule{Message: "weighted attribution digest needs an entry"},
			&WeightedAttributionDigestCodeLengthRule{MaxLength: 80},
			&WeightedAttributionDigestCodePrefixRule{Prefix: "X"},
			&WeightedAttributionDigestAllowedCodeRule{Allowed: []string{}},
			&WeightedAttributionDigestTagsLimitRule{MaxCount: 16, Banned: []string{"primary"}},
			&WeightedAttributionDigestFloorValueRangeRule{Min: 8.6, Max: 2596.5},
		},
	}
}

// WeightedAttributionDigestModifier is one step of the weighted attribution digest calculation.
type WeightedAttributionDigestModifier interface {
	Describe() string
	Adjust(item *WeightedAttributionDigest, value float64) float64
}

type TieredWeightedAttributionDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedAttributionDigestModifier = (*TieredWeightedAttributionDigestAdjuster)(nil)

func (twada *TieredWeightedAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twada.Bounds))
}

func (twada *TieredWeightedAttributionDigestAdjuster) Adjust(item *WeightedAttributionDigest, value float64) float64 {
	for index := range len(twada.Bounds) {
		if value <= twada.Bounds[index] && index < len(twada.Rates) {
			return value * twada.Rates[index]
		}
	}
	return value
}

type CapWeightedAttributionDigestAdjuster struct {
	Cap float64
}

var _ WeightedAttributionDigestModifier = (*CapWeightedAttributionDigestAdjuster)(nil)

func (c *CapWeightedAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedAttributionDigestAdjuster) Adjust(item *WeightedAttributionDigest, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumWeightedAttributionDigestAdjuster struct {
	Minimum float64
}

var _ WeightedAttributionDigestModifier = (*MinimumWeightedAttributionDigestAdjuster)(nil)

func (m *MinimumWeightedAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedAttributionDigestAdjuster) Adjust(item *WeightedAttributionDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingWeightedAttributionDigestAdjuster struct {
	Step float64
}

var _ WeightedAttributionDigestModifier = (*RoundingWeightedAttributionDigestAdjuster)(nil)

func (r *RoundingWeightedAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedAttributionDigestAdjuster) Adjust(item *WeightedAttributionDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedWeightedAttributionDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedAttributionDigestModifier = (*FlaggedWeightedAttributionDigestAdjuster)(nil)

func (f *FlaggedWeightedAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedAttributionDigestAdjuster) Adjust(item *WeightedAttributionDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type WeightedAttributionDigestFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ WeightedAttributionDigestModifier = (*WeightedAttributionDigestFloorValueOffsetAdjuster)(nil)

func (w *WeightedAttributionDigestFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", w.Weight)
}

func (w *WeightedAttributionDigestFloorValueOffsetAdjuster) Adjust(item *WeightedAttributionDigest, value float64) float64 {
	return value + item.FloorValue*w.Weight
}

// WeightedAttributionDigestEngine runs the weighted attribution digest steps in order and keeps a trace of
// each.
type WeightedAttributionDigestEngine struct {
	Steps   []WeightedAttributionDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedAttributionDigestEngine) Run(item *WeightedAttributionDigest) float64 {
	current := item.WeightedExposure()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedAttributionDigestEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedAttributionDigestEngine) EvaluateAll(items []*WeightedAttributionDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWeightedAttributionDigestEngine(flagsValue *flags.Registry) *WeightedAttributionDigestEngine {
	return &WeightedAttributionDigestEngine{
		Steps: []WeightedAttributionDigestModifier{
			&TieredWeightedAttributionDigestAdjuster{
				Bounds: []float64{199.0, 4227.0, 4326.0},
				Rates:  []float64{0.86, 0.91, 1.19},
			},
			&CapWeightedAttributionDigestAdjuster{Cap: 42660.0},
			&MinimumWeightedAttributionDigestAdjuster{Minimum: 44.0},
			&RoundingWeightedAttributionDigestAdjuster{Step: 1.0},
			&FlaggedWeightedAttributionDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-attribution-digest-pending",
				Percent: 3.5,
			},
			&WeightedAttributionDigestFloorValueOffsetAdjuster{Weight: 0.29},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 26831.6,
	}
}

// ProbeWeightedAttributionDigest runs the default retry policy against a probe that succeeds late.
func ProbeWeightedAttributionDigest() int {
	policy := retry.DefaultPolicy("weighted-attribution-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyWeightedAttributionDigest names the band a weighted attribution digest score falls in.
func ClassifyWeightedAttributionDigest(score float64) string {
	if score < 36.1 {
		return "low"
	}
	if score < 42.7 {
		return "ok"
	}
	return "elevated"
}

func WeightedAttributionDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
