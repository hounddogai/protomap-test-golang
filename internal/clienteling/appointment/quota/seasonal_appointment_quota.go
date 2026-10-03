// Package quota holds the seasonal appointment quota records of clienteling's appointment work, and the
// rules, stores, and calculations around them.
package quota

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalAppointmentQuotaStatus where a seasonal appointment quota is in its life cycle.
type SeasonalAppointmentQuotaStatus string

const (
	SeasonalAppointmentQuotaStatusRequested SeasonalAppointmentQuotaStatus = "requested"
	SeasonalAppointmentQuotaStatusGranted   SeasonalAppointmentQuotaStatus = "granted"
	SeasonalAppointmentQuotaStatusRevoked   SeasonalAppointmentQuotaStatus = "revoked"
	SeasonalAppointmentQuotaStatusExpired   SeasonalAppointmentQuotaStatus = "expired"
)

// SeasonalAppointmentQuota is a seasonal appointment quota. Its code is unique within a tenant.
type SeasonalAppointmentQuota struct {
	Code         string
	Title        string
	Source       string
	CreatedAt    int
	LeadTimeDays int
	Pinned       bool
	Version      int
	ContactEmail string
	Status       SeasonalAppointmentQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalAppointmentQuota) IsTerminal() bool {
	switch s.Status {
	case SeasonalAppointmentQuotaStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalAppointmentQuota) CanMoveTo(next SeasonalAppointmentQuotaStatus) bool {
	switch s.Status {
	case SeasonalAppointmentQuotaStatusRequested:
		return next == SeasonalAppointmentQuotaStatusGranted
	case SeasonalAppointmentQuotaStatusGranted:
		return next == SeasonalAppointmentQuotaStatusExpired
	case SeasonalAppointmentQuotaStatusRevoked:
		return next == SeasonalAppointmentQuotaStatusExpired
	}
	return false
}

func (s *SeasonalAppointmentQuota) MoveTo(next SeasonalAppointmentQuotaStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal appointment quota %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *SeasonalAppointmentQuota) Label() string {
	return fmt.Sprintf("%v %v", "seasonal appointment quota", s.Code)
}

func (s *SeasonalAppointmentQuota) NetValue() float64 {
	return math.Round((float64(s.CreatedAt)-float64(s.LeadTimeDays))*100) / 100
}

func (s *SeasonalAppointmentQuota) Copy() *SeasonalAppointmentQuota {
	return &SeasonalAppointmentQuota{
		Code:         s.Code,
		Title:        s.Title,
		Source:       s.Source,
		CreatedAt:    s.CreatedAt,
		LeadTimeDays: s.LeadTimeDays,
		Pinned:       s.Pinned,
		Version:      s.Version,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *SeasonalAppointmentQuota) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewSeasonalAppointmentQuota starts a seasonal appointment quota in status requested.
func NewSeasonalAppointmentQuota(code string, title string) *SeasonalAppointmentQuota {
	return &SeasonalAppointmentQuota{
		Code:         code,
		Title:        title,
		Source:       "",
		CreatedAt:    0,
		LeadTimeDays: 0,
		Pinned:       false,
		Version:      0,
		ContactEmail: "",
		Status:       SeasonalAppointmentQuotaStatusRequested,
	}
}

// SeasonalAppointmentQuotaRule is a rule a seasonal appointment quota must pass. Check returns its problems,
// or none.
type SeasonalAppointmentQuotaRule interface {
	Check(item *SeasonalAppointmentQuota) []string
}

type SeasonalAppointmentQuotaCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalAppointmentQuotaRule = (*SeasonalAppointmentQuotaCodeLengthRule)(nil)

func (s *SeasonalAppointmentQuotaCodeLengthRule) Check(item *SeasonalAppointmentQuota) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAppointmentQuotaVersionRangeRule struct {
	Min int
	Max int
}

var _ SeasonalAppointmentQuotaRule = (*SeasonalAppointmentQuotaVersionRangeRule)(nil)

func (s *SeasonalAppointmentQuotaVersionRangeRule) Check(item *SeasonalAppointmentQuota) []string {
	value := item.Version
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalAppointmentQuotaTitleLengthRule struct {
	MaxLength int
}

var _ SeasonalAppointmentQuotaRule = (*SeasonalAppointmentQuotaTitleLengthRule)(nil)

func (s *SeasonalAppointmentQuotaTitleLengthRule) Check(item *SeasonalAppointmentQuota) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAppointmentQuotaSourceLengthRule struct {
	MaxLength int
}

var _ SeasonalAppointmentQuotaRule = (*SeasonalAppointmentQuotaSourceLengthRule)(nil)

func (s *SeasonalAppointmentQuotaSourceLengthRule) Check(item *SeasonalAppointmentQuota) []string {
	size := len(item.Source)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAppointmentQuotaRequiredTitleRule struct {
	Message string
}

var _ SeasonalAppointmentQuotaRule = (*SeasonalAppointmentQuotaRequiredTitleRule)(nil)

func (s *SeasonalAppointmentQuotaRequiredTitleRule) Check(item *SeasonalAppointmentQuota) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalAppointmentQuotaRequiredCodeRule struct {
	Message string
}

var _ SeasonalAppointmentQuotaRule = (*SeasonalAppointmentQuotaRequiredCodeRule)(nil)

func (s *SeasonalAppointmentQuotaRequiredCodeRule) Check(item *SeasonalAppointmentQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalAppointmentQuotaValidator runs every rule of a seasonal appointment quota.
type SeasonalAppointmentQuotaValidator struct {
	Rules []SeasonalAppointmentQuotaRule
}

func (s *SeasonalAppointmentQuotaValidator) Validate(item *SeasonalAppointmentQuota) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SeasonalAppointmentQuotaValidator) RequireValid(item *SeasonalAppointmentQuota) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalAppointmentQuotaValidator) ValidateAll(items []*SeasonalAppointmentQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalAppointmentQuotaValidator() *SeasonalAppointmentQuotaValidator {
	return &SeasonalAppointmentQuotaValidator{
		Rules: []SeasonalAppointmentQuotaRule{
			&SeasonalAppointmentQuotaCodeLengthRule{MaxLength: 3600},
			&SeasonalAppointmentQuotaVersionRangeRule{Min: 32, Max: 32},
			&SeasonalAppointmentQuotaTitleLengthRule{MaxLength: 1000},
			&SeasonalAppointmentQuotaSourceLengthRule{MaxLength: 64},
			&SeasonalAppointmentQuotaRequiredTitleRule{Message: "seasonal appointment quota needs a value"},
			&SeasonalAppointmentQuotaRequiredCodeRule{Message: "seasonal appointment quota needs a value"},
		},
	}
}

// SeasonalAppointmentQuotaFactor is one step of the seasonal appointment quota calculation.
type SeasonalAppointmentQuotaFactor interface {
	Describe() string
	Adjust(item *SeasonalAppointmentQuota, value float64) float64
}

type CapSeasonalAppointmentQuotaAdjuster struct {
	Cap float64
}

var _ SeasonalAppointmentQuotaFactor = (*CapSeasonalAppointmentQuotaAdjuster)(nil)

func (c *CapSeasonalAppointmentQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalAppointmentQuotaAdjuster) Adjust(item *SeasonalAppointmentQuota, value float64) float64 {
	return min(value, c.Cap)
}

type PercentSeasonalAppointmentQuotaAdjuster struct {
	Percent float64
}

var _ SeasonalAppointmentQuotaFactor = (*PercentSeasonalAppointmentQuotaAdjuster)(nil)

func (p *PercentSeasonalAppointmentQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalAppointmentQuotaAdjuster) Adjust(item *SeasonalAppointmentQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedSeasonalAppointmentQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalAppointmentQuotaFactor = (*FlaggedSeasonalAppointmentQuotaAdjuster)(nil)

func (f *FlaggedSeasonalAppointmentQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalAppointmentQuotaAdjuster) Adjust(item *SeasonalAppointmentQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceSeasonalAppointmentQuotaAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalAppointmentQuotaFactor = (*SourceSeasonalAppointmentQuotaAdjuster)(nil)

func (s *SourceSeasonalAppointmentQuotaAdjuster) Describe() string {
	return "by source"
}

func (s *SourceSeasonalAppointmentQuotaAdjuster) Adjust(item *SeasonalAppointmentQuota, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SeasonalAppointmentQuotaEngine runs the seasonal appointment quota steps in order and keeps a trace of
// each.
type SeasonalAppointmentQuotaEngine struct {
	Steps   []SeasonalAppointmentQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalAppointmentQuotaEngine) Compute(item *SeasonalAppointmentQuota) float64 {
	current := item.NetValue()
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

func (s *SeasonalAppointmentQuotaEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalAppointmentQuotaEngine) EvaluateAll(items []*SeasonalAppointmentQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSeasonalAppointmentQuotaEngine(flagsValue *flags.Registry) *SeasonalAppointmentQuotaEngine {
	return &SeasonalAppointmentQuotaEngine{
		Steps: []SeasonalAppointmentQuotaFactor{
			&CapSeasonalAppointmentQuotaAdjuster{Cap: 7764.0},
			&PercentSeasonalAppointmentQuotaAdjuster{Percent: 12.8},
			&FlaggedSeasonalAppointmentQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-appointment-quota-adaptive",
				Percent: -8.2,
			},
			&SourceSeasonalAppointmentQuotaAdjuster{Factors: map[string]float64{"west": 0.84, "north": 1.3}},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 94124.0,
	}
}

// ClassifySeasonalAppointmentQuota names the band a seasonal appointment quota score falls in.
func ClassifySeasonalAppointmentQuota(score float64) string {
	if score < 7.2 {
		return "critical"
	}
	if score < 25.9 {
		return "elevated"
	}
	if score < 55.9 {
		return "high"
	}
	return "watch"
}

func MergeSeasonalAppointmentQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SeasonalAppointmentQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeSeasonalAppointmentQuota runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalAppointmentQuota() int {
	policy := retry.DefaultPolicy("seasonal-appointment-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
