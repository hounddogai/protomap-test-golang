package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardRollupStatus where a scorecard rollup is in its life cycle.
type ScorecardRollupStatus string

const (
	ScorecardRollupStatusDraft     ScorecardRollupStatus = "draft"
	ScorecardRollupStatusPending   ScorecardRollupStatus = "pending"
	ScorecardRollupStatusActive    ScorecardRollupStatus = "active"
	ScorecardRollupStatusSuspended ScorecardRollupStatus = "suspended"
	ScorecardRollupStatusClosed    ScorecardRollupStatus = "closed"
)

// ScorecardRollup is the record of a scorecard rollup and its current status.
type ScorecardRollup struct {
	Code            string
	Name            string
	Summary         string
	TaxCode         string
	Label           string
	Visible         bool
	Checksum        string
	DurationMinutes int
	VendorID        string
	Active          bool
	Status          ScorecardRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardRollup) IsTerminal() bool {
	switch s.Status {
	case ScorecardRollupStatusClosed:
		return true
	}
	return false
}

func (s *ScorecardRollup) CanMoveTo(next ScorecardRollupStatus) bool {
	switch s.Status {
	case ScorecardRollupStatusDraft:
		return next == ScorecardRollupStatusPending || next == ScorecardRollupStatusClosed
	case ScorecardRollupStatusPending:
		return next == ScorecardRollupStatusActive || next == ScorecardRollupStatusClosed
	case ScorecardRollupStatusActive:
		switch next {
		case ScorecardRollupStatusSuspended, ScorecardRollupStatusClosed:
			return true
		}
		return false
	case ScorecardRollupStatusSuspended:
		switch next {
		case ScorecardRollupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardRollup) MoveTo(next ScorecardRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardRollup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ScorecardRollup) MeasuredValue() float64 {
	return float64(s.DurationMinutes)
}

func (s *ScorecardRollup) Copy() *ScorecardRollup {
	return &ScorecardRollup{
		Code:            s.Code,
		Name:            s.Name,
		Summary:         s.Summary,
		TaxCode:         s.TaxCode,
		Label:           s.Label,
		Visible:         s.Visible,
		Checksum:        s.Checksum,
		DurationMinutes: s.DurationMinutes,
		VendorID:        s.VendorID,
		Active:          s.Active,
		Status:          s.Status,
	}
}

func (s *ScorecardRollup) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScorecardRollup starts a scorecard rollup in status draft.
func NewScorecardRollup(code string, name string) *ScorecardRollup {
	return &ScorecardRollup{
		Code:            code,
		Name:            name,
		Summary:         "",
		TaxCode:         "",
		Label:           "",
		Visible:         false,
		Checksum:        "",
		DurationMinutes: 0,
		VendorID:        "",
		Active:          false,
		Status:          ScorecardRollupStatusDraft,
	}
}

// ScorecardRollupRule is a rule a scorecard rollup must pass. Check returns its problems, or none.
type ScorecardRollupRule interface {
	Check(item *ScorecardRollup) []string
}

type ScorecardRollupCodePrefixRule struct {
	Prefix string
}

var _ ScorecardRollupRule = (*ScorecardRollupCodePrefixRule)(nil)

func (s *ScorecardRollupCodePrefixRule) Check(item *ScorecardRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScorecardRollupCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardRollupRule = (*ScorecardRollupCodeLengthRule)(nil)

func (s *ScorecardRollupCodeLengthRule) Check(item *ScorecardRollup) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardRollupVisibleGuardRule struct {
	Limit int
}

var _ ScorecardRollupRule = (*ScorecardRollupVisibleGuardRule)(nil)

func (s *ScorecardRollupVisibleGuardRule) Check(item *ScorecardRollup) []string {
	if item.Visible && item.DurationMinutes > s.Limit {
		return []string{fmt.Sprintf("duration minutes %v exceeds %v while visible", item.DurationMinutes, s.Limit)}
	}
	return []string{}
}

type ScorecardRollupRequiredTaxCodeRule struct {
	Message string
}

var _ ScorecardRollupRule = (*ScorecardRollupRequiredTaxCodeRule)(nil)

func (s *ScorecardRollupRequiredTaxCodeRule) Check(item *ScorecardRollup) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardRollupAllowedVendorIDRule struct {
	Allowed []string
}

var _ ScorecardRollupRule = (*ScorecardRollupAllowedVendorIDRule)(nil)

func (s *ScorecardRollupAllowedVendorIDRule) Check(item *ScorecardRollup) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is unknown", item.VendorID)}
	}
	return []string{}
}

// ScorecardRollupValidator runs every rule of a scorecard rollup.
type ScorecardRollupValidator struct {
	Rules []ScorecardRollupRule
}

func (s *ScorecardRollupValidator) Validate(item *ScorecardRollup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardRollupValidator) RequireValid(item *ScorecardRollup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardRollupValidator) ValidateAll(items []*ScorecardRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardRollupValidator() *ScorecardRollupValidator {
	return &ScorecardRollupValidator{
		Rules: []ScorecardRollupRule{
			&ScorecardRollupCodePrefixRule{Prefix: "OPS"},
			&ScorecardRollupCodeLengthRule{MaxLength: 64},
			&ScorecardRollupVisibleGuardRule{Limit: 1000},
			&ScorecardRollupRequiredTaxCodeRule{Message: "scorecard rollup needs an entry"},
			&ScorecardRollupAllowedVendorIDRule{Allowed: []string{"global"}},
		},
	}
}

// ScorecardRollupAdjuster is one step of the scorecard rollup calculation.
type ScorecardRollupAdjuster interface {
	Describe() string
	Adjust(item *ScorecardRollup, value float64) float64
}

type TieredScorecardRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardRollupAdjuster = (*TieredScorecardRollupAdjuster)(nil)

func (tsra *TieredScorecardRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsra.Bounds))
}

func (tsra *TieredScorecardRollupAdjuster) Adjust(item *ScorecardRollup, value float64) float64 {
	for index := range len(tsra.Bounds) {
		if value <= tsra.Bounds[index] && index < len(tsra.Rates) {
			return value * tsra.Rates[index]
		}
	}
	return value
}

type RoundingScorecardRollupAdjuster struct {
	Step float64
}

var _ ScorecardRollupAdjuster = (*RoundingScorecardRollupAdjuster)(nil)

func (r *RoundingScorecardRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardRollupAdjuster) Adjust(item *ScorecardRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedScorecardRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardRollupAdjuster = (*FlaggedScorecardRollupAdjuster)(nil)

func (f *FlaggedScorecardRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardRollupAdjuster) Adjust(item *ScorecardRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentScorecardRollupAdjuster struct {
	Percent float64
}

var _ ScorecardRollupAdjuster = (*PercentScorecardRollupAdjuster)(nil)

func (p *PercentScorecardRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardRollupAdjuster) Adjust(item *ScorecardRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ScorecardRollupDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardRollupAdjuster = (*ScorecardRollupDurationMinutesOffsetAdjuster)(nil)

func (s *ScorecardRollupDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", s.Weight)
}

func (s *ScorecardRollupDurationMinutesOffsetAdjuster) Adjust(item *ScorecardRollup, value float64) float64 {
	return value + float64(item.DurationMinutes)*s.Weight
}

type CapScorecardRollupAdjuster struct {
	Cap float64
}

var _ ScorecardRollupAdjuster = (*CapScorecardRollupAdjuster)(nil)

func (c *CapScorecardRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardRollupAdjuster) Adjust(item *ScorecardRollup, value float64) float64 {
	return min(value, c.Cap)
}

// ScorecardRollupEngine runs the scorecard rollup steps in order and keeps a trace of each.
type ScorecardRollupEngine struct {
	Steps   []ScorecardRollupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardRollupEngine) Compute(item *ScorecardRollup) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScorecardRollupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardRollupEngine) EvaluateAll(items []*ScorecardRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScorecardRollupEngine(flagsValue *flags.Registry) *ScorecardRollupEngine {
	return &ScorecardRollupEngine{
		Steps: []ScorecardRollupAdjuster{
			&TieredScorecardRollupAdjuster{
				Bounds: []float64{631.0, 1739.0, 3625.0, 6997.0},
				Rates:  []float64{1.2, 0.93, 0.82, 1.13},
			},
			&RoundingScorecardRollupAdjuster{Step: 0.25},
			&FlaggedScorecardRollupAdjuster{Flags: flagsValue, Flag: "scorecard-rollup-adaptive", Percent: -4.4},
			&PercentScorecardRollupAdjuster{Percent: 1.3},
			&ScorecardRollupDurationMinutesOffsetAdjuster{Weight: 1.19},
			&CapScorecardRollupAdjuster{Cap: 21175.0},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 37745.3,
	}
}

// ScorecardRollupView how screens and exports show a scorecard rollup.
type ScorecardRollupView struct {
	Code            string
	Name            string
	Summary         string
	TaxCode         string
	Label           string
	Visible         string
	ChecksumText    string
	DurationMinutes string
	VendorID        string
	Active          string
	StatusLabel     string
}

func ToScorecardRollupView(item *ScorecardRollup) *ScorecardRollupView {
	return &ScorecardRollupView{
		Code:            item.Code,
		Name:            item.Name,
		Summary:         item.Summary,
		TaxCode:         text.Truncate(item.TaxCode, 64),
		Label:           item.Label,
		Visible:         fmt.Sprintf("%v", item.Visible),
		ChecksumText:    item.Checksum,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		VendorID:        item.VendorID,
		Active:          fmt.Sprintf("%v", item.Active),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardRollupViews(items []*ScorecardRollup) []*ScorecardRollupView {
	views := []*ScorecardRollupView{}
	for _, item := range items {
		views = append(views, ToScorecardRollupView(item))
	}
	return views
}

func SumScorecardRollupView(view *ScorecardRollupView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedDurationMinutes), nil
}

// ClassifyScorecardRollup names the band a scorecard rollup score falls in.
func ClassifyScorecardRollup(score float64) string {
	if score < 59.0 {
		return "high"
	}
	if score < 68.3 {
		return "critical"
	}
	return "low"
}

func ScorecardRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScorecardRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ScorecardRollupBudgetFit counts how many amounts fit in a budget of 390.0, in order.
func ScorecardRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 390.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
