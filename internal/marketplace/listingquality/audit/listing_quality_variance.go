package audit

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

// ListingQualityVarianceStatus where a listing quality variance is in its life cycle.
type ListingQualityVarianceStatus string

const (
	ListingQualityVarianceStatusOpen     ListingQualityVarianceStatus = "open"
	ListingQualityVarianceStatusInReview ListingQualityVarianceStatus = "in_review"
	ListingQualityVarianceStatusResolved ListingQualityVarianceStatus = "resolved"
	ListingQualityVarianceStatusReopened ListingQualityVarianceStatus = "reopened"
	ListingQualityVarianceStatusArchived ListingQualityVarianceStatus = "archived"
)

// ListingQualityVariance is a listing quality variance. Its code is unique within a tenant.
type ListingQualityVariance struct {
	Code            string
	Name            string
	Pinned          bool
	Ceiling         float64
	ExternalRef     string
	DurationMinutes int
	DiscountRate    float64
	Region          string
	Unit            string
	TaxCode         string
	Status          ListingQualityVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityVariance) IsTerminal() bool {
	switch l.Status {
	case ListingQualityVarianceStatusArchived:
		return true
	}
	return false
}

func (l *ListingQualityVariance) CanMoveTo(next ListingQualityVarianceStatus) bool {
	switch l.Status {
	case ListingQualityVarianceStatusOpen:
		return next == ListingQualityVarianceStatusInReview || next == ListingQualityVarianceStatusArchived
	case ListingQualityVarianceStatusInReview:
		switch next {
		case ListingQualityVarianceStatusReopened:
			return true
		}
		return false
	case ListingQualityVarianceStatusResolved:
		switch next {
		case ListingQualityVarianceStatusReopened, ListingQualityVarianceStatusArchived:
			return true
		}
		return false
	case ListingQualityVarianceStatusReopened:
		return next == ListingQualityVarianceStatusArchived
	}
	return false
}

func (l *ListingQualityVariance) MoveTo(next ListingQualityVarianceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality variance %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityVariance) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *ListingQualityVariance) ProjectedVolume() float64 {
	return math.Round(l.DiscountRate*l.Ceiling*100) / 100
}

func (l *ListingQualityVariance) Copy() *ListingQualityVariance {
	return &ListingQualityVariance{
		Code:            l.Code,
		Name:            l.Name,
		Pinned:          l.Pinned,
		Ceiling:         l.Ceiling,
		ExternalRef:     l.ExternalRef,
		DurationMinutes: l.DurationMinutes,
		DiscountRate:    l.DiscountRate,
		Region:          l.Region,
		Unit:            l.Unit,
		TaxCode:         l.TaxCode,
		Status:          l.Status,
	}
}

func (l *ListingQualityVariance) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingQualityVariance starts a listing quality variance in status open.
func NewListingQualityVariance(code string, name string) *ListingQualityVariance {
	return &ListingQualityVariance{
		Code:            code,
		Name:            name,
		Pinned:          false,
		Ceiling:         0.0,
		ExternalRef:     "",
		DurationMinutes: 0,
		DiscountRate:    0.0,
		Region:          "",
		Unit:            "",
		TaxCode:         "",
		Status:          ListingQualityVarianceStatusOpen,
	}
}

// ListingQualityVarianceRule is a rule a listing quality variance must pass. Check returns its problems, or
// none.
type ListingQualityVarianceRule interface {
	Check(item *ListingQualityVariance) []string
}

type ListingQualityVarianceCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityVarianceRule = (*ListingQualityVarianceCodeLengthRule)(nil)

func (l *ListingQualityVarianceCodeLengthRule) Check(item *ListingQualityVariance) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityVarianceRegionLengthRule struct {
	MaxLength int
}

var _ ListingQualityVarianceRule = (*ListingQualityVarianceRegionLengthRule)(nil)

func (l *ListingQualityVarianceRegionLengthRule) Check(item *ListingQualityVariance) []string {
	size := len(item.Region)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityVarianceNameLengthRule struct {
	MaxLength int
}

var _ ListingQualityVarianceRule = (*ListingQualityVarianceNameLengthRule)(nil)

func (l *ListingQualityVarianceNameLengthRule) Check(item *ListingQualityVariance) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityVarianceAllowedExternalRefRule struct {
	Allowed []string
}

var _ ListingQualityVarianceRule = (*ListingQualityVarianceAllowedExternalRefRule)(nil)

func (l *ListingQualityVarianceAllowedExternalRefRule) Check(item *ListingQualityVariance) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is below minimum", item.ExternalRef)}
	}
	return []string{}
}

// ListingQualityVarianceValidator runs every rule of a listing quality variance.
type ListingQualityVarianceValidator struct {
	Rules []ListingQualityVarianceRule
}

func (l *ListingQualityVarianceValidator) Validate(item *ListingQualityVariance) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityVarianceValidator) RequireValid(item *ListingQualityVariance) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityVarianceValidator) ValidateAll(items []*ListingQualityVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityVarianceValidator() *ListingQualityVarianceValidator {
	return &ListingQualityVarianceValidator{
		Rules: []ListingQualityVarianceRule{
			&ListingQualityVarianceCodeLengthRule{MaxLength: 120},
			&ListingQualityVarianceRegionLengthRule{MaxLength: 32},
			&ListingQualityVarianceNameLengthRule{MaxLength: 32},
			&ListingQualityVarianceAllowedExternalRefRule{Allowed: []string{"tiered"}},
		},
	}
}

// ListingQualityVarianceFactor is one step of the listing quality variance calculation.
type ListingQualityVarianceFactor interface {
	Describe() string
	Adjust(item *ListingQualityVariance, value float64) float64
}

type PercentListingQualityVarianceAdjuster struct {
	Percent float64
}

var _ ListingQualityVarianceFactor = (*PercentListingQualityVarianceAdjuster)(nil)

func (p *PercentListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityVarianceAdjuster) Adjust(item *ListingQualityVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionListingQualityVarianceAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityVarianceFactor = (*RegionListingQualityVarianceAdjuster)(nil)

func (r *RegionListingQualityVarianceAdjuster) Describe() string {
	return "by region"
}

func (r *RegionListingQualityVarianceAdjuster) Adjust(item *ListingQualityVariance, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumListingQualityVarianceAdjuster struct {
	Minimum float64
}

var _ ListingQualityVarianceFactor = (*MinimumListingQualityVarianceAdjuster)(nil)

func (m *MinimumListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityVarianceAdjuster) Adjust(item *ListingQualityVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapListingQualityVarianceAdjuster struct {
	Cap float64
}

var _ ListingQualityVarianceFactor = (*CapListingQualityVarianceAdjuster)(nil)

func (c *CapListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityVarianceAdjuster) Adjust(item *ListingQualityVariance, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingListingQualityVarianceAdjuster struct {
	Step float64
}

var _ ListingQualityVarianceFactor = (*RoundingListingQualityVarianceAdjuster)(nil)

func (r *RoundingListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityVarianceAdjuster) Adjust(item *ListingQualityVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedListingQualityVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityVarianceFactor = (*FlaggedListingQualityVarianceAdjuster)(nil)

func (f *FlaggedListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityVarianceAdjuster) Adjust(item *ListingQualityVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ListingQualityVarianceEngine runs the listing quality variance steps in order and keeps a trace of each.
type ListingQualityVarianceEngine struct {
	Steps   []ListingQualityVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityVarianceEngine) Evaluate(item *ListingQualityVariance) float64 {
	current := item.ProjectedVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityVarianceEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityVarianceEngine) EvaluateAll(items []*ListingQualityVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualityVarianceEngine(flagsValue *flags.Registry) *ListingQualityVarianceEngine {
	return &ListingQualityVarianceEngine{
		Steps: []ListingQualityVarianceFactor{
			&PercentListingQualityVarianceAdjuster{Percent: -1.0},
			&RegionListingQualityVarianceAdjuster{
				Factors: map[string]float64{"online": 1.39, "south": 0.84, "west": 0.78},
			},
			&MinimumListingQualityVarianceAdjuster{Minimum: 16.4},
			&CapListingQualityVarianceAdjuster{Cap: 24155.0},
			&RoundingListingQualityVarianceAdjuster{Step: 0.25},
			&FlaggedListingQualityVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-variance-weighted",
				Percent: 5.6,
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 1467.8,
	}
}

// ProbeListingQualityVariance runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityVariance() int {
	policy := retry.DefaultPolicy("listing-quality-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ListingQualityVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
