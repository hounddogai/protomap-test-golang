package baseline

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

// RebateBundleStatus where a rebate bundle is in its life cycle.
type RebateBundleStatus string

const (
	RebateBundleStatusCreated   RebateBundleStatus = "created"
	RebateBundleStatusValidated RebateBundleStatus = "validated"
	RebateBundleStatusPublished RebateBundleStatus = "published"
	RebateBundleStatusRetired   RebateBundleStatus = "retired"
)

// RebateBundle is the record of a rebate bundle and its current status.
type RebateBundle struct {
	Code            string
	Title           string
	Reviewer        string
	Checksum        string
	BatchSize       int
	ExternalRef     string
	Maximum         float64
	ListPrice       float64
	DurationMinutes int
	Status          RebateBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateBundle) IsTerminal() bool {
	switch r.Status {
	case RebateBundleStatusRetired:
		return true
	}
	return false
}

func (r *RebateBundle) CanMoveTo(next RebateBundleStatus) bool {
	switch r.Status {
	case RebateBundleStatusCreated:
		switch next {
		case RebateBundleStatusValidated, RebateBundleStatusRetired:
			return true
		}
		return false
	case RebateBundleStatusValidated:
		return next == RebateBundleStatusRetired
	case RebateBundleStatusPublished:
		return next == RebateBundleStatusRetired
	}
	return false
}

func (r *RebateBundle) MoveTo(next RebateBundleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate bundle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateBundle) Label() string {
	return fmt.Sprintf("%v %v", "rebate bundle", r.Code)
}

func (r *RebateBundle) WeightedLoad() float64 {
	return math.Round((r.ListPrice-r.Maximum)*100) / 100
}

func (r *RebateBundle) Copy() *RebateBundle {
	return &RebateBundle{
		Code:            r.Code,
		Title:           r.Title,
		Reviewer:        r.Reviewer,
		Checksum:        r.Checksum,
		BatchSize:       r.BatchSize,
		ExternalRef:     r.ExternalRef,
		Maximum:         r.Maximum,
		ListPrice:       r.ListPrice,
		DurationMinutes: r.DurationMinutes,
		Status:          r.Status,
	}
}

func (r *RebateBundle) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateBundle starts a rebate bundle in status created.
func NewRebateBundle(code string, title string) *RebateBundle {
	return &RebateBundle{
		Code:            code,
		Title:           title,
		Reviewer:        "",
		Checksum:        "",
		BatchSize:       0,
		ExternalRef:     "",
		Maximum:         0.0,
		ListPrice:       0.0,
		DurationMinutes: 0,
		Status:          RebateBundleStatusCreated,
	}
}

// RebateBundleRule is a rule a rebate bundle must pass. Check returns its problems, or none.
type RebateBundleRule interface {
	Check(item *RebateBundle) []string
}

type RebateBundleAllowedReviewerRule struct {
	Allowed []string
}

var _ RebateBundleRule = (*RebateBundleAllowedReviewerRule)(nil)

func (r *RebateBundleAllowedReviewerRule) Check(item *RebateBundle) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is not allowed", item.Reviewer)}
	}
	return []string{}
}

type RebateBundleDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ RebateBundleRule = (*RebateBundleDurationMinutesRangeRule)(nil)

func (r *RebateBundleDurationMinutesRangeRule) Check(item *RebateBundle) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, r.Max))
	}
	return problems
}

type RebateBundleRequiredTitleRule struct {
	Message string
}

var _ RebateBundleRule = (*RebateBundleRequiredTitleRule)(nil)

func (r *RebateBundleRequiredTitleRule) Check(item *RebateBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateBundleRequiredChecksumRule struct {
	Message string
}

var _ RebateBundleRule = (*RebateBundleRequiredChecksumRule)(nil)

func (r *RebateBundleRequiredChecksumRule) Check(item *RebateBundle) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateBundleCodePrefixRule struct {
	Prefix string
}

var _ RebateBundleRule = (*RebateBundleCodePrefixRule)(nil)

func (r *RebateBundleCodePrefixRule) Check(item *RebateBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateBundleRequiredCodeRule struct {
	Message string
}

var _ RebateBundleRule = (*RebateBundleRequiredCodeRule)(nil)

func (r *RebateBundleRequiredCodeRule) Check(item *RebateBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RebateBundleValidator runs every rule of a rebate bundle.
type RebateBundleValidator struct {
	Rules []RebateBundleRule
}

func (r *RebateBundleValidator) Validate(item *RebateBundle) []string {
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

func (r *RebateBundleValidator) RequireValid(item *RebateBundle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateBundleValidator) ValidateAll(items []*RebateBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateBundleValidator() *RebateBundleValidator {
	return &RebateBundleValidator{
		Rules: []RebateBundleRule{
			&RebateBundleAllowedReviewerRule{Allowed: []string{"primary"}},
			&RebateBundleDurationMinutesRangeRule{Min: 3600, Max: 86400},
			&RebateBundleRequiredTitleRule{Message: "rebate bundle needs a value"},
			&RebateBundleRequiredChecksumRule{Message: "rebate bundle needs this field"},
			&RebateBundleCodePrefixRule{Prefix: "Q"},
			&RebateBundleRequiredCodeRule{Message: "rebate bundle needs a value"},
		},
	}
}

// RebateBundleModifier is one step of the rebate bundle calculation.
type RebateBundleModifier interface {
	Describe() string
	Adjust(item *RebateBundle, value float64) float64
}

type FlaggedRebateBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateBundleModifier = (*FlaggedRebateBundleAdjuster)(nil)

func (f *FlaggedRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateBundleAdjuster) Adjust(item *RebateBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingRebateBundleAdjuster struct {
	Step float64
}

var _ RebateBundleModifier = (*RoundingRebateBundleAdjuster)(nil)

func (r *RoundingRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateBundleAdjuster) Adjust(item *RebateBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRebateBundleAdjuster struct {
	Cap float64
}

var _ RebateBundleModifier = (*CapRebateBundleAdjuster)(nil)

func (c *CapRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateBundleAdjuster) Adjust(item *RebateBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRebateBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateBundleModifier = (*TieredRebateBundleAdjuster)(nil)

func (trba *TieredRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trba.Bounds))
}

func (trba *TieredRebateBundleAdjuster) Adjust(item *RebateBundle, value float64) float64 {
	for index := range len(trba.Bounds) {
		if value <= trba.Bounds[index] && index < len(trba.Rates) {
			return value * trba.Rates[index]
		}
	}
	return value
}

type PercentRebateBundleAdjuster struct {
	Percent float64
}

var _ RebateBundleModifier = (*PercentRebateBundleAdjuster)(nil)

func (p *PercentRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateBundleAdjuster) Adjust(item *RebateBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RebateBundleEngine runs the rebate bundle steps in order and keeps a trace of each.
type RebateBundleEngine struct {
	Steps   []RebateBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateBundleEngine) Price(item *RebateBundle) float64 {
	current := item.WeightedLoad()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateBundleEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateBundleEngine) EvaluateAll(items []*RebateBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRebateBundleEngine(flagsValue *flags.Registry) *RebateBundleEngine {
	return &RebateBundleEngine{
		Steps: []RebateBundleModifier{
			&FlaggedRebateBundleAdjuster{Flags: flagsValue, Flag: "rebate-bundle-seasonal", Percent: -0.7},
			&RoundingRebateBundleAdjuster{Step: 0.5},
			&CapRebateBundleAdjuster{Cap: 31008.0},
			&TieredRebateBundleAdjuster{Bounds: []float64{3592.0, 8309.0}, Rates: []float64{1.06, 1.13}},
			&PercentRebateBundleAdjuster{Percent: 12.5},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 46662.7,
	}
}

// NormalizeRebateBundleCode puts a rebate bundle code in its canonical RB- form.
func NormalizeRebateBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RB-") {
		return clean
	}
	return fmt.Sprintf("RB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// RebateBundleBudgetFit counts how many amounts fit in a budget of 83258.0, in order.
func RebateBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 83258.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeRebateBundle runs the default retry policy against a probe that succeeds late.
func ProbeRebateBundle() int {
	policy := retry.DefaultPolicy("rebate-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
