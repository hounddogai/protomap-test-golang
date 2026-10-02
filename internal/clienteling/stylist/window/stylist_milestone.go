package window

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistMilestoneStatus where a stylist milestone is in its life cycle.
type StylistMilestoneStatus string

const (
	StylistMilestoneStatusDraft     StylistMilestoneStatus = "draft"
	StylistMilestoneStatusPending   StylistMilestoneStatus = "pending"
	StylistMilestoneStatusActive    StylistMilestoneStatus = "active"
	StylistMilestoneStatusSuspended StylistMilestoneStatus = "suspended"
	StylistMilestoneStatusClosed    StylistMilestoneStatus = "closed"
)

// StylistMilestone is a stylist milestone. Its code is unique within a tenant.
type StylistMilestone struct {
	Code      string
	Title     string
	ListPrice float64
	GraceDays int
	Ratio     float64
	Currency  string
	Segment   string
	Status    StylistMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistMilestone) IsTerminal() bool {
	switch s.Status {
	case StylistMilestoneStatusClosed:
		return true
	}
	return false
}

func (s *StylistMilestone) CanMoveTo(next StylistMilestoneStatus) bool {
	switch s.Status {
	case StylistMilestoneStatusDraft:
		switch next {
		case StylistMilestoneStatusSuspended:
			return true
		}
		return false
	case StylistMilestoneStatusPending:
		return next == StylistMilestoneStatusSuspended
	case StylistMilestoneStatusActive:
		return next == StylistMilestoneStatusSuspended
	case StylistMilestoneStatusSuspended:
		return next == StylistMilestoneStatusClosed
	}
	return false
}

func (s *StylistMilestone) MoveTo(next StylistMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistMilestone) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *StylistMilestone) ProjectedVolume() float64 {
	return math.Round((s.Ratio-s.ListPrice)*100) / 100
}

func (s *StylistMilestone) Copy() *StylistMilestone {
	return &StylistMilestone{
		Code:      s.Code,
		Title:     s.Title,
		ListPrice: s.ListPrice,
		GraceDays: s.GraceDays,
		Ratio:     s.Ratio,
		Currency:  s.Currency,
		Segment:   s.Segment,
		Status:    s.Status,
	}
}

func (s *StylistMilestone) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewStylistMilestone starts a stylist milestone in status draft.
func NewStylistMilestone(code string, title string) *StylistMilestone {
	return &StylistMilestone{
		Code:      code,
		Title:     title,
		ListPrice: 0.0,
		GraceDays: 0,
		Ratio:     0.0,
		Currency:  "",
		Segment:   "",
		Status:    StylistMilestoneStatusDraft,
	}
}

// StylistMilestoneRule is a rule a stylist milestone must pass. Check returns its problems, or none.
type StylistMilestoneRule interface {
	Check(item *StylistMilestone) []string
}

type StylistMilestoneListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ StylistMilestoneRule = (*StylistMilestoneListPriceRangeRule)(nil)

func (s *StylistMilestoneListPriceRangeRule) Check(item *StylistMilestone) []string {
	value := item.ListPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistMilestoneGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ StylistMilestoneRule = (*StylistMilestoneGraceDaysRangeRule)(nil)

func (s *StylistMilestoneGraceDaysRangeRule) Check(item *StylistMilestone) []string {
	value := item.GraceDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, s.Max))
	}
	return problems
}

type StylistMilestoneRequiredCodeRule struct {
	Message string
}

var _ StylistMilestoneRule = (*StylistMilestoneRequiredCodeRule)(nil)

func (s *StylistMilestoneRequiredCodeRule) Check(item *StylistMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistMilestoneRequiredCurrencyRule struct {
	Message string
}

var _ StylistMilestoneRule = (*StylistMilestoneRequiredCurrencyRule)(nil)

func (s *StylistMilestoneRequiredCurrencyRule) Check(item *StylistMilestone) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ StylistMilestoneRule = (*StylistMilestoneTitleLengthRule)(nil)

func (s *StylistMilestoneTitleLengthRule) Check(item *StylistMilestone) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistMilestoneSegmentLengthRule struct {
	MaxLength int
}

var _ StylistMilestoneRule = (*StylistMilestoneSegmentLengthRule)(nil)

func (s *StylistMilestoneSegmentLengthRule) Check(item *StylistMilestone) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistMilestoneValidator runs every rule of a stylist milestone.
type StylistMilestoneValidator struct {
	Rules []StylistMilestoneRule
}

func (s *StylistMilestoneValidator) Validate(item *StylistMilestone) []string {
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

func (s *StylistMilestoneValidator) RequireValid(item *StylistMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistMilestoneValidator) ValidateAll(items []*StylistMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistMilestoneValidator() *StylistMilestoneValidator {
	return &StylistMilestoneValidator{
		Rules: []StylistMilestoneRule{
			&StylistMilestoneListPriceRangeRule{Min: 8.8, Max: 3415.7},
			&StylistMilestoneGraceDaysRangeRule{Min: 32, Max: 3600},
			&StylistMilestoneRequiredCodeRule{Message: "stylist milestone needs an entry"},
			&StylistMilestoneRequiredCurrencyRule{Message: "stylist milestone needs this field"},
			&StylistMilestoneTitleLengthRule{MaxLength: 64},
			&StylistMilestoneSegmentLengthRule{MaxLength: 3600},
		},
	}
}

// StylistMilestoneView how screens and exports show a stylist milestone.
type StylistMilestoneView struct {
	CodeText    string
	Title       string
	ListPrice   string
	GraceDays   string
	Ratio       string
	Currency    string
	Segment     string
	StatusLabel string
}

func ToStylistMilestoneView(item *StylistMilestone) *StylistMilestoneView {
	return &StylistMilestoneView{
		CodeText:    text.Truncate(item.Code, 64),
		Title:       item.Title,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Currency:    text.Truncate(item.Currency, 80),
		Segment:     item.Segment,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToStylistMilestoneViews(items []*StylistMilestone) []*StylistMilestoneView {
	views := []*StylistMilestoneView{}
	for _, item := range items {
		views = append(views, ToStylistMilestoneView(item))
	}
	return views
}

func SumStylistMilestoneView(view *StylistMilestoneView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedListPrice + float64(parsedGraceDays) + parsedRatio, nil
}

// StylistMilestoneReport totals of stylist milestones by segment.
type StylistMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistMilestoneReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"segment", "count", "total", "share"})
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

func BuildStylistMilestoneReport(title string, items []*StylistMilestone, clockValue clock.Clock) *StylistMilestoneReport {
	groups := collections.GroupBy(items, func(entry *StylistMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistMilestone) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistMilestoneReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func StylistMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// StylistMilestoneBudgetFit counts how many amounts fit in a budget of 11781.0, in order.
func StylistMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11781.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
