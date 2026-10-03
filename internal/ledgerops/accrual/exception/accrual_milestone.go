package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualMilestoneStatus where a accrual milestone is in its life cycle.
type AccrualMilestoneStatus string

const (
	AccrualMilestoneStatusDraft     AccrualMilestoneStatus = "draft"
	AccrualMilestoneStatusPending   AccrualMilestoneStatus = "pending"
	AccrualMilestoneStatusActive    AccrualMilestoneStatus = "active"
	AccrualMilestoneStatusSuspended AccrualMilestoneStatus = "suspended"
	AccrualMilestoneStatusClosed    AccrualMilestoneStatus = "closed"
)

// AccrualMilestone is a accrual milestone as the accrual team keeps it.
type AccrualMilestone struct {
	Code      string
	Title     string
	Tags      []string
	Ratio     float64
	Phone     string
	Visible   bool
	Retries   int
	Pinned    bool
	Source    string
	CreatedAt int
	Segment   string
	Status    AccrualMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualMilestone) IsTerminal() bool {
	switch a.Status {
	case AccrualMilestoneStatusClosed:
		return true
	}
	return false
}

func (a *AccrualMilestone) CanMoveTo(next AccrualMilestoneStatus) bool {
	switch a.Status {
	case AccrualMilestoneStatusDraft:
		switch next {
		case AccrualMilestoneStatusPending, AccrualMilestoneStatusSuspended:
			return true
		}
		return false
	case AccrualMilestoneStatusPending:
		switch next {
		case AccrualMilestoneStatusActive, AccrualMilestoneStatusClosed:
			return true
		}
		return false
	case AccrualMilestoneStatusActive:
		switch next {
		case AccrualMilestoneStatusSuspended, AccrualMilestoneStatusClosed:
			return true
		}
		return false
	case AccrualMilestoneStatusSuspended:
		switch next {
		case AccrualMilestoneStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualMilestone) MoveTo(next AccrualMilestoneStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual milestone %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualMilestone) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AccrualMilestone) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AccrualMilestone) EffectiveValue() float64 {
	return math.Round(float64(a.Retries)*a.Ratio*100) / 100
}

func (a *AccrualMilestone) Copy() *AccrualMilestone {
	return &AccrualMilestone{
		Code:      a.Code,
		Title:     a.Title,
		Tags:      a.Tags,
		Ratio:     a.Ratio,
		Phone:     a.Phone,
		Visible:   a.Visible,
		Retries:   a.Retries,
		Pinned:    a.Pinned,
		Source:    a.Source,
		CreatedAt: a.CreatedAt,
		Segment:   a.Segment,
		Status:    a.Status,
	}
}

func (a *AccrualMilestone) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAccrualMilestone starts a accrual milestone in status draft.
func NewAccrualMilestone(code string, title string) *AccrualMilestone {
	return &AccrualMilestone{
		Code:      code,
		Title:     title,
		Tags:      []string{},
		Ratio:     0.0,
		Phone:     "",
		Visible:   false,
		Retries:   0,
		Pinned:    false,
		Source:    "",
		CreatedAt: 0,
		Segment:   "",
		Status:    AccrualMilestoneStatusDraft,
	}
}

// AccrualMilestoneRule is a rule a accrual milestone must pass. Check returns its problems, or none.
type AccrualMilestoneRule interface {
	Check(item *AccrualMilestone) []string
}

type AccrualMilestoneAllowedSegmentRule struct {
	Allowed []string
}

var _ AccrualMilestoneRule = (*AccrualMilestoneAllowedSegmentRule)(nil)

func (a *AccrualMilestoneAllowedSegmentRule) Check(item *AccrualMilestone) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is unknown", item.Segment)}
	}
	return []string{}
}

type AccrualMilestoneRequiredCodeRule struct {
	Message string
}

var _ AccrualMilestoneRule = (*AccrualMilestoneRequiredCodeRule)(nil)

func (a *AccrualMilestoneRequiredCodeRule) Check(item *AccrualMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualMilestoneSourceLengthRule struct {
	MaxLength int
}

var _ AccrualMilestoneRule = (*AccrualMilestoneSourceLengthRule)(nil)

func (a *AccrualMilestoneSourceLengthRule) Check(item *AccrualMilestone) []string {
	size := len(item.Source)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualMilestoneValidator runs every rule of a accrual milestone.
type AccrualMilestoneValidator struct {
	Rules []AccrualMilestoneRule
}

func (a *AccrualMilestoneValidator) Validate(item *AccrualMilestone) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualMilestoneValidator) RequireValid(item *AccrualMilestone) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualMilestoneValidator) ValidateAll(items []*AccrualMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualMilestoneValidator() *AccrualMilestoneValidator {
	return &AccrualMilestoneValidator{
		Rules: []AccrualMilestoneRule{
			&AccrualMilestoneAllowedSegmentRule{Allowed: []string{"strict", "capped"}},
			&AccrualMilestoneRequiredCodeRule{Message: "accrual milestone needs an entry"},
			&AccrualMilestoneSourceLengthRule{MaxLength: 32},
		},
	}
}

// AccrualMilestoneView how screens and exports show a accrual milestone.
type AccrualMilestoneView struct {
	Code          string
	Title         string
	Ratio         string
	Phone         string
	Visible       string
	RetriesText   string
	Pinned        string
	Source        string
	CreatedAtText string
	SegmentText   string
	StatusLabel   string
}

func ToAccrualMilestoneView(item *AccrualMilestone) *AccrualMilestoneView {
	return &AccrualMilestoneView{
		Code:          text.Truncate(item.Code, 120),
		Title:         text.Truncate(item.Title, 80),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Phone:         item.Phone,
		Visible:       fmt.Sprintf("%v", item.Visible),
		RetriesText:   strconv.Itoa(item.Retries),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		Source:        item.Source,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		SegmentText:   item.Segment,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualMilestoneViews(items []*AccrualMilestone) []*AccrualMilestoneView {
	views := []*AccrualMilestoneView{}
	for _, item := range items {
		views = append(views, ToAccrualMilestoneView(item))
	}
	return views
}

func SumAccrualMilestoneView(view *AccrualMilestoneView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedRatio + float64(parsedRetries) + float64(parsedCreatedAt), nil
}

// AccrualMilestoneReport totals of accrual milestones by source.
type AccrualMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualMilestoneReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualMilestoneReport(title string, items []*AccrualMilestone, clockValue clock.Clock) *AccrualMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &AccrualMilestoneReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeAccrualMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAccrualMilestoneCode puts a accrual milestone code in its canonical AM- form.
func NormalizeAccrualMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AM-") {
		return clean
	}
	return fmt.Sprintf("AM-%v", strings.ReplaceAll(clean, " ", "-"))
}
