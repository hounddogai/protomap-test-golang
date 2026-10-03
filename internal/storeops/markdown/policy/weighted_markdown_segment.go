package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedMarkdownSegmentStatus where a weighted markdown segment is in its life cycle.
type WeightedMarkdownSegmentStatus string

const (
	WeightedMarkdownSegmentStatusDraft     WeightedMarkdownSegmentStatus = "draft"
	WeightedMarkdownSegmentStatusPending   WeightedMarkdownSegmentStatus = "pending"
	WeightedMarkdownSegmentStatusActive    WeightedMarkdownSegmentStatus = "active"
	WeightedMarkdownSegmentStatusSuspended WeightedMarkdownSegmentStatus = "suspended"
	WeightedMarkdownSegmentStatusClosed    WeightedMarkdownSegmentStatus = "closed"
)

// WeightedMarkdownSegment is a weighted markdown segment. Its code is unique within a tenant.
type WeightedMarkdownSegment struct {
	Code     string
	Name     string
	EndsAt   int
	Reviewer string
	Ceiling  float64
	Status   WeightedMarkdownSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedMarkdownSegment) IsTerminal() bool {
	switch w.Status {
	case WeightedMarkdownSegmentStatusClosed:
		return true
	}
	return false
}

func (w *WeightedMarkdownSegment) CanMoveTo(next WeightedMarkdownSegmentStatus) bool {
	switch w.Status {
	case WeightedMarkdownSegmentStatusDraft:
		return next == WeightedMarkdownSegmentStatusActive
	case WeightedMarkdownSegmentStatusPending:
		switch next {
		case WeightedMarkdownSegmentStatusSuspended:
			return true
		}
		return false
	case WeightedMarkdownSegmentStatusActive:
		switch next {
		case WeightedMarkdownSegmentStatusSuspended, WeightedMarkdownSegmentStatusClosed:
			return true
		}
		return false
	case WeightedMarkdownSegmentStatusSuspended:
		switch next {
		case WeightedMarkdownSegmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedMarkdownSegment) MoveTo(next WeightedMarkdownSegmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted markdown segment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedMarkdownSegment) Label() string {
	return fmt.Sprintf("%v %v", "weighted markdown segment", w.Code)
}

func (w *WeightedMarkdownSegment) EffectiveExposure() float64 {
	return math.Round((float64(w.EndsAt)+w.Ceiling)*100) / 100
}

func (w *WeightedMarkdownSegment) Copy() *WeightedMarkdownSegment {
	return &WeightedMarkdownSegment{
		Code:     w.Code,
		Name:     w.Name,
		EndsAt:   w.EndsAt,
		Reviewer: w.Reviewer,
		Ceiling:  w.Ceiling,
		Status:   w.Status,
	}
}

func (w *WeightedMarkdownSegment) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedMarkdownSegment starts a weighted markdown segment in status draft.
func NewWeightedMarkdownSegment(code string, name string) *WeightedMarkdownSegment {
	return &WeightedMarkdownSegment{
		Code:     code,
		Name:     name,
		EndsAt:   0,
		Reviewer: "",
		Ceiling:  0.0,
		Status:   WeightedMarkdownSegmentStatusDraft,
	}
}

// WeightedMarkdownSegmentRule is a rule a weighted markdown segment must pass. Check returns its problems, or
// none.
type WeightedMarkdownSegmentRule interface {
	Check(item *WeightedMarkdownSegment) []string
}

type WeightedMarkdownSegmentCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedMarkdownSegmentRule = (*WeightedMarkdownSegmentCeilingRangeRule)(nil)

func (w *WeightedMarkdownSegmentCeilingRangeRule) Check(item *WeightedMarkdownSegment) []string {
	value := item.Ceiling
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedMarkdownSegmentAllowedNameRule struct {
	Allowed []string
}

var _ WeightedMarkdownSegmentRule = (*WeightedMarkdownSegmentAllowedNameRule)(nil)

func (w *WeightedMarkdownSegmentAllowedNameRule) Check(item *WeightedMarkdownSegment) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type WeightedMarkdownSegmentRequiredReviewerRule struct {
	Message string
}

var _ WeightedMarkdownSegmentRule = (*WeightedMarkdownSegmentRequiredReviewerRule)(nil)

func (w *WeightedMarkdownSegmentRequiredReviewerRule) Check(item *WeightedMarkdownSegment) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedMarkdownSegmentCodePrefixRule struct {
	Prefix string
}

var _ WeightedMarkdownSegmentRule = (*WeightedMarkdownSegmentCodePrefixRule)(nil)

func (w *WeightedMarkdownSegmentCodePrefixRule) Check(item *WeightedMarkdownSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedMarkdownSegmentNameLengthRule struct {
	MaxLength int
}

var _ WeightedMarkdownSegmentRule = (*WeightedMarkdownSegmentNameLengthRule)(nil)

func (w *WeightedMarkdownSegmentNameLengthRule) Check(item *WeightedMarkdownSegment) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedMarkdownSegmentValidator runs every rule of a weighted markdown segment.
type WeightedMarkdownSegmentValidator struct {
	Rules []WeightedMarkdownSegmentRule
}

func (w *WeightedMarkdownSegmentValidator) Validate(item *WeightedMarkdownSegment) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedMarkdownSegmentValidator) RequireValid(item *WeightedMarkdownSegment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedMarkdownSegmentValidator) ValidateAll(items []*WeightedMarkdownSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedMarkdownSegmentValidator() *WeightedMarkdownSegmentValidator {
	return &WeightedMarkdownSegmentValidator{
		Rules: []WeightedMarkdownSegmentRule{
			&WeightedMarkdownSegmentCeilingRangeRule{Min: 4.1, Max: 4558.0},
			&WeightedMarkdownSegmentAllowedNameRule{Allowed: []string{"pending", "tiered", "manual"}},
			&WeightedMarkdownSegmentRequiredReviewerRule{Message: "weighted markdown segment needs this field"},
			&WeightedMarkdownSegmentCodePrefixRule{Prefix: "X"},
			&WeightedMarkdownSegmentNameLengthRule{MaxLength: 120},
		},
	}
}

// WeightedMarkdownSegmentView how screens and exports show a weighted markdown segment.
type WeightedMarkdownSegmentView struct {
	Code        string
	NameText    string
	EndsAt      string
	Reviewer    string
	Ceiling     string
	StatusLabel string
}

func ToWeightedMarkdownSegmentView(item *WeightedMarkdownSegment) *WeightedMarkdownSegmentView {
	return &WeightedMarkdownSegmentView{
		Code:        item.Code,
		NameText:    item.Name,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Reviewer:    item.Reviewer,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedMarkdownSegmentViews(items []*WeightedMarkdownSegment) []*WeightedMarkdownSegmentView {
	views := []*WeightedMarkdownSegmentView{}
	for _, item := range items {
		views = append(views, ToWeightedMarkdownSegmentView(item))
	}
	return views
}

func SumWeightedMarkdownSegmentView(view *WeightedMarkdownSegmentView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedEndsAt) + parsedCeiling, nil
}

// WeightedMarkdownSegmentReport totals of weighted markdown segments by name.
type WeightedMarkdownSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedMarkdownSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedMarkdownSegmentReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedMarkdownSegmentReport(title string, items []*WeightedMarkdownSegment, clockValue clock.Clock) *WeightedMarkdownSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &WeightedMarkdownSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeWeightedMarkdownSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeWeightedMarkdownSegmentCode puts a weighted markdown segment code in its canonical WMS- form.
func NormalizeWeightedMarkdownSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WMS-") {
		return clean
	}
	return fmt.Sprintf("WMS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyWeightedMarkdownSegment names the band a weighted markdown segment score falls in.
func ClassifyWeightedMarkdownSegment(score float64) string {
	if score < 17.7 {
		return "ok"
	}
	if score < 23.6 {
		return "critical"
	}
	if score < 42.6 {
		return "minimal"
	}
	if score < 58.9 {
		return "high"
	}
	return "low"
}

// ProbeWeightedMarkdownSegment runs the default retry policy against a probe that succeeds late.
func ProbeWeightedMarkdownSegment() int {
	policyValue := retry.DefaultPolicy("weighted-markdown-segment")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
