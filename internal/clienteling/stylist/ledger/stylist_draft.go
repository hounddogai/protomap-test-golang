package ledger

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistDraftStatus where a stylist draft is in its life cycle.
type StylistDraftStatus string

const (
	StylistDraftStatusPlanned    StylistDraftStatus = "planned"
	StylistDraftStatusScheduled  StylistDraftStatus = "scheduled"
	StylistDraftStatusInProgress StylistDraftStatus = "in_progress"
	StylistDraftStatusCompleted  StylistDraftStatus = "completed"
	StylistDraftStatusCancelled  StylistDraftStatus = "cancelled"
)

// StylistDraft is the record of a stylist draft and its current status.
type StylistDraft struct {
	Code     string
	Name     string
	Weight   float64
	Limit    int
	Channel  string
	Unit     string
	StoreID  string
	Currency string
	Summary  string
	Approved bool
	Status   StylistDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistDraft) IsTerminal() bool {
	switch s.Status {
	case StylistDraftStatusCancelled:
		return true
	}
	return false
}

func (s *StylistDraft) CanMoveTo(next StylistDraftStatus) bool {
	switch s.Status {
	case StylistDraftStatusPlanned:
		return next == StylistDraftStatusInProgress
	case StylistDraftStatusScheduled:
		return next == StylistDraftStatusInProgress || next == StylistDraftStatusCancelled
	case StylistDraftStatusInProgress:
		switch next {
		case StylistDraftStatusCompleted, StylistDraftStatusCancelled:
			return true
		}
		return false
	case StylistDraftStatusCompleted:
		switch next {
		case StylistDraftStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *StylistDraft) MoveTo(next StylistDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistDraft) Label() string {
	return fmt.Sprintf("%v %v", "stylist draft", s.Code)
}

func (s *StylistDraft) AdjustedTotal() float64 {
	return math.Round((float64(s.Limit)+s.Weight)*100) / 100
}

func (s *StylistDraft) Copy() *StylistDraft {
	return &StylistDraft{
		Code:     s.Code,
		Name:     s.Name,
		Weight:   s.Weight,
		Limit:    s.Limit,
		Channel:  s.Channel,
		Unit:     s.Unit,
		StoreID:  s.StoreID,
		Currency: s.Currency,
		Summary:  s.Summary,
		Approved: s.Approved,
		Status:   s.Status,
	}
}

func (s *StylistDraft) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewStylistDraft starts a stylist draft in status planned.
func NewStylistDraft(code string, name string) *StylistDraft {
	return &StylistDraft{
		Code:     code,
		Name:     name,
		Weight:   0.0,
		Limit:    0,
		Channel:  "",
		Unit:     "",
		StoreID:  "",
		Currency: "",
		Summary:  "",
		Approved: false,
		Status:   StylistDraftStatusPlanned,
	}
}

// StylistDraftRule is a rule a stylist draft must pass. Check returns its problems, or none.
type StylistDraftRule interface {
	Check(item *StylistDraft) []string
}

type StylistDraftLimitRangeRule struct {
	Min int
	Max int
}

var _ StylistDraftRule = (*StylistDraftLimitRangeRule)(nil)

func (s *StylistDraftLimitRangeRule) Check(item *StylistDraft) []string {
	value := item.Limit
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistDraftApprovedGuardRule struct {
	Limit float64
}

var _ StylistDraftRule = (*StylistDraftApprovedGuardRule)(nil)

func (s *StylistDraftApprovedGuardRule) Check(item *StylistDraft) []string {
	if item.Approved && item.Weight > s.Limit {
		return []string{fmt.Sprintf("weight %v exceeds %v while approved", item.Weight, s.Limit)}
	}
	return []string{}
}

type StylistDraftRequiredChannelRule struct {
	Message string
}

var _ StylistDraftRule = (*StylistDraftRequiredChannelRule)(nil)

func (s *StylistDraftRequiredChannelRule) Check(item *StylistDraft) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistDraftAllowedChannelRule struct {
	Allowed []string
}

var _ StylistDraftRule = (*StylistDraftAllowedChannelRule)(nil)

func (s *StylistDraftAllowedChannelRule) Check(item *StylistDraft) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is duplicated", item.Channel)}
	}
	return []string{}
}

type StylistDraftWeightRangeRule struct {
	Min float64
	Max float64
}

var _ StylistDraftRule = (*StylistDraftWeightRangeRule)(nil)

func (s *StylistDraftWeightRangeRule) Check(item *StylistDraft) []string {
	value := item.Weight
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, s.Max))
	}
	return problems
}

// StylistDraftValidator runs every rule of a stylist draft.
type StylistDraftValidator struct {
	Rules []StylistDraftRule
}

func (s *StylistDraftValidator) Validate(item *StylistDraft) []string {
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

func (s *StylistDraftValidator) RequireValid(item *StylistDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistDraftValidator) ValidateAll(items []*StylistDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistDraftValidator() *StylistDraftValidator {
	return &StylistDraftValidator{
		Rules: []StylistDraftRule{
			&StylistDraftLimitRangeRule{Min: 16, Max: 255},
			&StylistDraftApprovedGuardRule{Limit: 0.5},
			&StylistDraftRequiredChannelRule{Message: "stylist draft needs an entry"},
			&StylistDraftAllowedChannelRule{Allowed: []string{"legacy", "fallback", "capped"}},
			&StylistDraftWeightRangeRule{Min: 4.5, Max: 4450.8},
		},
	}
}

// StylistDraftModifier is one step of the stylist draft calculation.
type StylistDraftModifier interface {
	Describe() string
	Adjust(item *StylistDraft, value float64) float64
}

type TieredStylistDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistDraftModifier = (*TieredStylistDraftAdjuster)(nil)

func (tsda *TieredStylistDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsda.Bounds))
}

func (tsda *TieredStylistDraftAdjuster) Adjust(item *StylistDraft, value float64) float64 {
	for index := range len(tsda.Bounds) {
		if value <= tsda.Bounds[index] && index < len(tsda.Rates) {
			return value * tsda.Rates[index]
		}
	}
	return value
}

type ChannelStylistDraftAdjuster struct {
	Factors map[string]float64
}

var _ StylistDraftModifier = (*ChannelStylistDraftAdjuster)(nil)

func (c *ChannelStylistDraftAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelStylistDraftAdjuster) Adjust(item *StylistDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStylistDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistDraftModifier = (*FlaggedStylistDraftAdjuster)(nil)

func (f *FlaggedStylistDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistDraftAdjuster) Adjust(item *StylistDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StylistDraftEngine runs the stylist draft steps in order and keeps a trace of each.
type StylistDraftEngine struct {
	Steps   []StylistDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistDraftEngine) Run(item *StylistDraft) float64 {
	current := item.AdjustedTotal()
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

func (s *StylistDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistDraftEngine) EvaluateAll(items []*StylistDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStylistDraftEngine(flagsValue *flags.Registry) *StylistDraftEngine {
	return &StylistDraftEngine{
		Steps: []StylistDraftModifier{
			&TieredStylistDraftAdjuster{Bounds: []float64{301.0, 3258.0}, Rates: []float64{0.81, 1.13}},
			&ChannelStylistDraftAdjuster{Factors: map[string]float64{"west": 0.76}},
			&FlaggedStylistDraftAdjuster{Flags: flagsValue, Flag: "stylist-draft-adaptive", Percent: -8.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 71650.0,
	}
}

func StylistDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func StylistDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func StylistDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeStylistDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
