package window

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistProfileStatus where a stylist profile is in its life cycle.
type StylistProfileStatus string

const (
	StylistProfileStatusPlanned    StylistProfileStatus = "planned"
	StylistProfileStatusScheduled  StylistProfileStatus = "scheduled"
	StylistProfileStatusInProgress StylistProfileStatus = "in_progress"
	StylistProfileStatusCompleted  StylistProfileStatus = "completed"
	StylistProfileStatusCancelled  StylistProfileStatus = "cancelled"
)

// StylistProfile is the record of a stylist profile and its current status.
type StylistProfile struct {
	Code      string
	Name      string
	Checksum  string
	Reviewer  string
	Ratio     float64
	Approved  bool
	CreatedAt int
	Status    StylistProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistProfile) IsTerminal() bool {
	switch s.Status {
	case StylistProfileStatusCancelled:
		return true
	}
	return false
}

func (s *StylistProfile) CanMoveTo(next StylistProfileStatus) bool {
	switch s.Status {
	case StylistProfileStatusPlanned:
		return next == StylistProfileStatusScheduled
	case StylistProfileStatusScheduled:
		switch next {
		case StylistProfileStatusInProgress, StylistProfileStatusCancelled:
			return true
		}
		return false
	case StylistProfileStatusInProgress:
		return next == StylistProfileStatusCancelled
	case StylistProfileStatusCompleted:
		return next == StylistProfileStatusCancelled
	}
	return false
}

func (s *StylistProfile) MoveTo(next StylistProfileStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist profile %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *StylistProfile) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *StylistProfile) AdjustedValue() float64 {
	return math.Round((s.Ratio+float64(s.CreatedAt))*100) / 100
}

func (s *StylistProfile) Copy() *StylistProfile {
	return &StylistProfile{
		Code:      s.Code,
		Name:      s.Name,
		Checksum:  s.Checksum,
		Reviewer:  s.Reviewer,
		Ratio:     s.Ratio,
		Approved:  s.Approved,
		CreatedAt: s.CreatedAt,
		Status:    s.Status,
	}
}

func (s *StylistProfile) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStylistProfile starts a stylist profile in status planned.
func NewStylistProfile(code string, name string) *StylistProfile {
	return &StylistProfile{
		Code:      code,
		Name:      name,
		Checksum:  "",
		Reviewer:  "",
		Ratio:     0.0,
		Approved:  false,
		CreatedAt: 0,
		Status:    StylistProfileStatusPlanned,
	}
}

// StylistProfileRule is a rule a stylist profile must pass. Check returns its problems, or none.
type StylistProfileRule interface {
	Check(item *StylistProfile) []string
}

type StylistProfileCodeLengthRule struct {
	MaxLength int
}

var _ StylistProfileRule = (*StylistProfileCodeLengthRule)(nil)

func (s *StylistProfileCodeLengthRule) Check(item *StylistProfile) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistProfileNameLengthRule struct {
	MaxLength int
}

var _ StylistProfileRule = (*StylistProfileNameLengthRule)(nil)

func (s *StylistProfileNameLengthRule) Check(item *StylistProfile) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistProfileRequiredReviewerRule struct {
	Message string
}

var _ StylistProfileRule = (*StylistProfileRequiredReviewerRule)(nil)

func (s *StylistProfileRequiredReviewerRule) Check(item *StylistProfile) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistProfileRequiredNameRule struct {
	Message string
}

var _ StylistProfileRule = (*StylistProfileRequiredNameRule)(nil)

func (s *StylistProfileRequiredNameRule) Check(item *StylistProfile) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistProfileAllowedCodeRule struct {
	Allowed []string
}

var _ StylistProfileRule = (*StylistProfileAllowedCodeRule)(nil)

func (s *StylistProfileAllowedCodeRule) Check(item *StylistProfile) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type StylistProfileChecksumLengthRule struct {
	MaxLength int
}

var _ StylistProfileRule = (*StylistProfileChecksumLengthRule)(nil)

func (s *StylistProfileChecksumLengthRule) Check(item *StylistProfile) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistProfileValidator runs every rule of a stylist profile.
type StylistProfileValidator struct {
	Rules []StylistProfileRule
}

func (s *StylistProfileValidator) Validate(item *StylistProfile) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistProfileValidator) RequireValid(item *StylistProfile) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistProfileValidator) ValidateAll(items []*StylistProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistProfileValidator() *StylistProfileValidator {
	return &StylistProfileValidator{
		Rules: []StylistProfileRule{
			&StylistProfileCodeLengthRule{MaxLength: 32},
			&StylistProfileNameLengthRule{MaxLength: 86400},
			&StylistProfileRequiredReviewerRule{Message: "stylist profile needs a value"},
			&StylistProfileRequiredNameRule{Message: "stylist profile needs an entry"},
			&StylistProfileAllowedCodeRule{Allowed: []string{"default", "seasonal", "adaptive"}},
			&StylistProfileChecksumLengthRule{MaxLength: 255},
		},
	}
}

// StylistProfileAdjuster is one step of the stylist profile calculation.
type StylistProfileAdjuster interface {
	Describe() string
	Adjust(item *StylistProfile, value float64) float64
}

type FlaggedStylistProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistProfileAdjuster = (*FlaggedStylistProfileAdjuster)(nil)

func (f *FlaggedStylistProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistProfileAdjuster) Adjust(item *StylistProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredStylistProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistProfileAdjuster = (*TieredStylistProfileAdjuster)(nil)

func (tspa *TieredStylistProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredStylistProfileAdjuster) Adjust(item *StylistProfile, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

type CapStylistProfileAdjuster struct {
	Cap float64
}

var _ StylistProfileAdjuster = (*CapStylistProfileAdjuster)(nil)

func (c *CapStylistProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistProfileAdjuster) Adjust(item *StylistProfile, value float64) float64 {
	return min(value, c.Cap)
}

type NameStylistProfileAdjuster struct {
	Factors map[string]float64
}

var _ StylistProfileAdjuster = (*NameStylistProfileAdjuster)(nil)

func (n *NameStylistProfileAdjuster) Describe() string {
	return "by name"
}

func (n *NameStylistProfileAdjuster) Adjust(item *StylistProfile, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// StylistProfileEngine runs the stylist profile steps in order and keeps a trace of each.
type StylistProfileEngine struct {
	Steps   []StylistProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistProfileEngine) Run(item *StylistProfile) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistProfileEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistProfileEngine) EvaluateAll(items []*StylistProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStylistProfileEngine(flagsValue *flags.Registry) *StylistProfileEngine {
	return &StylistProfileEngine{
		Steps: []StylistProfileAdjuster{
			&FlaggedStylistProfileAdjuster{Flags: flagsValue, Flag: "stylist-profile-primary", Percent: -1.5},
			&TieredStylistProfileAdjuster{Bounds: []float64{5751.0, 7298.0}, Rates: []float64{1.03, 1.11}},
			&CapStylistProfileAdjuster{Cap: 14027.0},
			&NameStylistProfileAdjuster{Factors: map[string]float64{"retail": 1.13}},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 1430.9,
	}
}

// StylistProfileReport totals of stylist profiles by name.
type StylistProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistProfileReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStylistProfileReport(title string, items []*StylistProfile, clockValue clock.Clock) *StylistProfileReport {
	groups := collections.GroupBy(items, func(entry *StylistProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistProfile) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func StylistProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func StylistProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeStylistProfile runs the default retry policy against a probe that succeeds late.
func ProbeStylistProfile() int {
	policy := retry.DefaultPolicy("stylist-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeStylistProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
