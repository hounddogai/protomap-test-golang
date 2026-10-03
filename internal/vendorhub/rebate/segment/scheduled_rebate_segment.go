// Package segment holds the scheduled rebate segment records of vendorhub's rebate work, and the rules,
// stores, and calculations around them.
package segment

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledRebateSegmentStatus where a scheduled rebate segment is in its life cycle.
type ScheduledRebateSegmentStatus string

const (
	ScheduledRebateSegmentStatusCreated   ScheduledRebateSegmentStatus = "created"
	ScheduledRebateSegmentStatusValidated ScheduledRebateSegmentStatus = "validated"
	ScheduledRebateSegmentStatusPublished ScheduledRebateSegmentStatus = "published"
	ScheduledRebateSegmentStatusRetired   ScheduledRebateSegmentStatus = "retired"
)

// ScheduledRebateSegment is a scheduled rebate segment as the rebate team keeps it.
type ScheduledRebateSegment struct {
	Code     string
	Title    string
	Checksum string
	Phone    string
	Summary  string
	Timezone string
	Tags     []string
	Amount   float64
	Status   ScheduledRebateSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledRebateSegment) IsTerminal() bool {
	switch s.Status {
	case ScheduledRebateSegmentStatusRetired:
		return true
	}
	return false
}

func (s *ScheduledRebateSegment) CanMoveTo(next ScheduledRebateSegmentStatus) bool {
	switch s.Status {
	case ScheduledRebateSegmentStatusCreated:
		switch next {
		case ScheduledRebateSegmentStatusRetired:
			return true
		}
		return false
	case ScheduledRebateSegmentStatusValidated:
		return next == ScheduledRebateSegmentStatusPublished || next == ScheduledRebateSegmentStatusRetired
	case ScheduledRebateSegmentStatusPublished:
		switch next {
		case ScheduledRebateSegmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledRebateSegment) MoveTo(next ScheduledRebateSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled rebate segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledRebateSegment) Label() string {
	return fmt.Sprintf("%v %v", "scheduled rebate segment", s.Code)
}

func (s *ScheduledRebateSegment) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScheduledRebateSegment) MeasuredValue() float64 {
	return s.Amount
}

func (s *ScheduledRebateSegment) Copy() *ScheduledRebateSegment {
	return &ScheduledRebateSegment{
		Code:     s.Code,
		Title:    s.Title,
		Checksum: s.Checksum,
		Phone:    s.Phone,
		Summary:  s.Summary,
		Timezone: s.Timezone,
		Tags:     s.Tags,
		Amount:   s.Amount,
		Status:   s.Status,
	}
}

func (s *ScheduledRebateSegment) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScheduledRebateSegment starts a scheduled rebate segment in status created.
func NewScheduledRebateSegment(code string, title string) *ScheduledRebateSegment {
	return &ScheduledRebateSegment{
		Code:     code,
		Title:    title,
		Checksum: "",
		Phone:    "",
		Summary:  "",
		Timezone: "",
		Tags:     []string{},
		Amount:   0.0,
		Status:   ScheduledRebateSegmentStatusCreated,
	}
}

// ScheduledRebateSegmentRule is a rule a scheduled rebate segment must pass. Check returns its problems, or
// none.
type ScheduledRebateSegmentRule interface {
	Check(item *ScheduledRebateSegment) []string
}

type ScheduledRebateSegmentRequiredCodeRule struct {
	Message string
}

var _ ScheduledRebateSegmentRule = (*ScheduledRebateSegmentRequiredCodeRule)(nil)

func (s *ScheduledRebateSegmentRequiredCodeRule) Check(item *ScheduledRebateSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledRebateSegmentRequiredChecksumRule struct {
	Message string
}

var _ ScheduledRebateSegmentRule = (*ScheduledRebateSegmentRequiredChecksumRule)(nil)

func (s *ScheduledRebateSegmentRequiredChecksumRule) Check(item *ScheduledRebateSegment) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledRebateSegmentTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ScheduledRebateSegmentRule = (*ScheduledRebateSegmentTagsLimitRule)(nil)

func (s *ScheduledRebateSegmentTagsLimitRule) Check(item *ScheduledRebateSegment) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ScheduledRebateSegmentChecksumLengthRule struct {
	MaxLength int
}

var _ ScheduledRebateSegmentRule = (*ScheduledRebateSegmentChecksumLengthRule)(nil)

func (s *ScheduledRebateSegmentChecksumLengthRule) Check(item *ScheduledRebateSegment) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledRebateSegmentValidator runs every rule of a scheduled rebate segment.
type ScheduledRebateSegmentValidator struct {
	Rules []ScheduledRebateSegmentRule
}

func (s *ScheduledRebateSegmentValidator) Validate(item *ScheduledRebateSegment) []string {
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

func (s *ScheduledRebateSegmentValidator) RequireValid(item *ScheduledRebateSegment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledRebateSegmentValidator) ValidateAll(items []*ScheduledRebateSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledRebateSegmentValidator() *ScheduledRebateSegmentValidator {
	return &ScheduledRebateSegmentValidator{
		Rules: []ScheduledRebateSegmentRule{
			&ScheduledRebateSegmentRequiredCodeRule{Message: "scheduled rebate segment needs this field"},
			&ScheduledRebateSegmentRequiredChecksumRule{Message: "scheduled rebate segment needs an entry"},
			&ScheduledRebateSegmentTagsLimitRule{MaxCount: 80, Banned: []string{}},
			&ScheduledRebateSegmentChecksumLengthRule{MaxLength: 86400},
		},
	}
}

// ScheduledRebateSegmentView how screens and exports show a scheduled rebate segment.
type ScheduledRebateSegmentView struct {
	Code        string
	Title       string
	Checksum    string
	PhoneText   string
	SummaryText string
	Timezone    string
	Amount      string
	StatusLabel string
}

func ToScheduledRebateSegmentView(item *ScheduledRebateSegment) *ScheduledRebateSegmentView {
	return &ScheduledRebateSegmentView{
		Code:        item.Code,
		Title:       item.Title,
		Checksum:    item.Checksum,
		PhoneText:   text.Truncate(item.Phone, 120),
		SummaryText: item.Summary,
		Timezone:    item.Timezone,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledRebateSegmentViews(items []*ScheduledRebateSegment) []*ScheduledRebateSegmentView {
	views := []*ScheduledRebateSegmentView{}
	for _, item := range items {
		views = append(views, ToScheduledRebateSegmentView(item))
	}
	return views
}

func SumScheduledRebateSegmentView(view *ScheduledRebateSegmentView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// ClassifyScheduledRebateSegment names the band a scheduled rebate segment score falls in.
func ClassifyScheduledRebateSegment(score float64) string {
	if score < 29.9 {
		return "low"
	}
	if score < 33.2 {
		return "minimal"
	}
	if score < 61.9 {
		return "watch"
	}
	return "high"
}

// ProbeScheduledRebateSegment runs the default retry policy against a probe that succeeds late.
func ProbeScheduledRebateSegment() int {
	policy := retry.DefaultPolicy("scheduled-rebate-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeScheduledRebateSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
