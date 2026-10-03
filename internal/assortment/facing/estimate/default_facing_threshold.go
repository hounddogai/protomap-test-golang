package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultFacingThresholdStatus where a default facing threshold is in its life cycle.
type DefaultFacingThresholdStatus string

const (
	DefaultFacingThresholdStatusOpen     DefaultFacingThresholdStatus = "open"
	DefaultFacingThresholdStatusInReview DefaultFacingThresholdStatus = "in_review"
	DefaultFacingThresholdStatusResolved DefaultFacingThresholdStatus = "resolved"
	DefaultFacingThresholdStatusReopened DefaultFacingThresholdStatus = "reopened"
	DefaultFacingThresholdStatusArchived DefaultFacingThresholdStatus = "archived"
)

// DefaultFacingThreshold is a default facing threshold as the facing team keeps it.
type DefaultFacingThreshold struct {
	Code         string
	Title        string
	Name         string
	Priority     int
	Segment      string
	Notes        string
	ReorderPoint int
	Pinned       bool
	Version      int
	UnitPrice    float64
	Status       DefaultFacingThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultFacingThreshold) IsTerminal() bool {
	switch d.Status {
	case DefaultFacingThresholdStatusArchived:
		return true
	}
	return false
}

func (d *DefaultFacingThreshold) CanMoveTo(next DefaultFacingThresholdStatus) bool {
	switch d.Status {
	case DefaultFacingThresholdStatusOpen:
		return next == DefaultFacingThresholdStatusReopened
	case DefaultFacingThresholdStatusInReview:
		return next == DefaultFacingThresholdStatusResolved || next == DefaultFacingThresholdStatusReopened
	case DefaultFacingThresholdStatusResolved:
		switch next {
		case DefaultFacingThresholdStatusArchived:
			return true
		}
		return false
	case DefaultFacingThresholdStatusReopened:
		return next == DefaultFacingThresholdStatusArchived
	}
	return false
}

func (d *DefaultFacingThreshold) MoveTo(next DefaultFacingThresholdStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default facing threshold %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DefaultFacingThreshold) Label() string {
	return fmt.Sprintf("%v %v", "default facing threshold", d.Code)
}

func (d *DefaultFacingThreshold) AdjustedLoad() float64 {
	return math.Round((float64(d.Version)-float64(d.ReorderPoint))*100) / 100
}

func (d *DefaultFacingThreshold) Copy() *DefaultFacingThreshold {
	return &DefaultFacingThreshold{
		Code:         d.Code,
		Title:        d.Title,
		Name:         d.Name,
		Priority:     d.Priority,
		Segment:      d.Segment,
		Notes:        d.Notes,
		ReorderPoint: d.ReorderPoint,
		Pinned:       d.Pinned,
		Version:      d.Version,
		UnitPrice:    d.UnitPrice,
		Status:       d.Status,
	}
}

func (d *DefaultFacingThreshold) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDefaultFacingThreshold starts a default facing threshold in status open.
func NewDefaultFacingThreshold(code string, title string) *DefaultFacingThreshold {
	return &DefaultFacingThreshold{
		Code:         code,
		Title:        title,
		Name:         "",
		Priority:     0,
		Segment:      "",
		Notes:        "",
		ReorderPoint: 0,
		Pinned:       false,
		Version:      0,
		UnitPrice:    0.0,
		Status:       DefaultFacingThresholdStatusOpen,
	}
}

// DefaultFacingThresholdRule is a rule a default facing threshold must pass. Check returns its problems, or
// none.
type DefaultFacingThresholdRule interface {
	Check(item *DefaultFacingThreshold) []string
}

type DefaultFacingThresholdNameLengthRule struct {
	MaxLength int
}

var _ DefaultFacingThresholdRule = (*DefaultFacingThresholdNameLengthRule)(nil)

func (d *DefaultFacingThresholdNameLengthRule) Check(item *DefaultFacingThreshold) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultFacingThresholdCodeLengthRule struct {
	MaxLength int
}

var _ DefaultFacingThresholdRule = (*DefaultFacingThresholdCodeLengthRule)(nil)

func (d *DefaultFacingThresholdCodeLengthRule) Check(item *DefaultFacingThreshold) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultFacingThresholdTitleLengthRule struct {
	MaxLength int
}

var _ DefaultFacingThresholdRule = (*DefaultFacingThresholdTitleLengthRule)(nil)

func (d *DefaultFacingThresholdTitleLengthRule) Check(item *DefaultFacingThreshold) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultFacingThresholdPinnedGuardRule struct {
	Limit int
}

var _ DefaultFacingThresholdRule = (*DefaultFacingThresholdPinnedGuardRule)(nil)

func (d *DefaultFacingThresholdPinnedGuardRule) Check(item *DefaultFacingThreshold) []string {
	if item.Pinned && item.Priority > d.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while pinned", item.Priority, d.Limit)}
	}
	return []string{}
}

type DefaultFacingThresholdRequiredNameRule struct {
	Message string
}

var _ DefaultFacingThresholdRule = (*DefaultFacingThresholdRequiredNameRule)(nil)

func (d *DefaultFacingThresholdRequiredNameRule) Check(item *DefaultFacingThreshold) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultFacingThresholdRequiredSegmentRule struct {
	Message string
}

var _ DefaultFacingThresholdRule = (*DefaultFacingThresholdRequiredSegmentRule)(nil)

func (d *DefaultFacingThresholdRequiredSegmentRule) Check(item *DefaultFacingThreshold) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultFacingThresholdValidator runs every rule of a default facing threshold.
type DefaultFacingThresholdValidator struct {
	Rules []DefaultFacingThresholdRule
}

func (d *DefaultFacingThresholdValidator) Validate(item *DefaultFacingThreshold) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultFacingThresholdValidator) RequireValid(item *DefaultFacingThreshold) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultFacingThresholdValidator) ValidateAll(items []*DefaultFacingThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultFacingThresholdValidator() *DefaultFacingThresholdValidator {
	return &DefaultFacingThresholdValidator{
		Rules: []DefaultFacingThresholdRule{
			&DefaultFacingThresholdNameLengthRule{MaxLength: 80},
			&DefaultFacingThresholdCodeLengthRule{MaxLength: 255},
			&DefaultFacingThresholdTitleLengthRule{MaxLength: 255},
			&DefaultFacingThresholdPinnedGuardRule{Limit: 120},
			&DefaultFacingThresholdRequiredNameRule{Message: "default facing threshold needs a value"},
			&DefaultFacingThresholdRequiredSegmentRule{Message: "default facing threshold needs an entry"},
		},
	}
}

// DefaultFacingThresholdReport totals of default facing thresholds by segment.
type DefaultFacingThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultFacingThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultFacingThresholdReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultFacingThresholdReport(title string, items []*DefaultFacingThreshold, clockValue clock.Clock) *DefaultFacingThresholdReport {
	groups := collections.GroupBy(items, func(entry *DefaultFacingThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultFacingThreshold) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultFacingThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultFacingThresholdBudgetFit counts how many amounts fit in a budget of 55762.0, in order.
func DefaultFacingThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55762.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyDefaultFacingThreshold names the band a default facing threshold score falls in.
func ClassifyDefaultFacingThreshold(score float64) string {
	if score < 20.2 {
		return "ok"
	}
	if score < 97.3 {
		return "critical"
	}
	return "low"
}

// ProbeDefaultFacingThreshold runs the default retry policy against a probe that succeeds late.
func ProbeDefaultFacingThreshold() int {
	policy := retry.DefaultPolicy("default-facing-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
