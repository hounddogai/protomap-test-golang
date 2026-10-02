package audit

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

// CommissionSegmentStatus where a commission segment is in its life cycle.
type CommissionSegmentStatus string

const (
	CommissionSegmentStatusProposed  CommissionSegmentStatus = "proposed"
	CommissionSegmentStatusApproved  CommissionSegmentStatus = "approved"
	CommissionSegmentStatusRejected  CommissionSegmentStatus = "rejected"
	CommissionSegmentStatusWithdrawn CommissionSegmentStatus = "withdrawn"
)

// CommissionSegment is the record of a commission segment and its current status.
type CommissionSegment struct {
	Code      string
	Title     string
	Archived  bool
	ExpiresAt int
	Budget    float64
	Attempts  int
	Status    CommissionSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionSegment) IsTerminal() bool {
	switch c.Status {
	case CommissionSegmentStatusWithdrawn:
		return true
	}
	return false
}

func (c *CommissionSegment) CanMoveTo(next CommissionSegmentStatus) bool {
	switch c.Status {
	case CommissionSegmentStatusProposed:
		switch next {
		case CommissionSegmentStatusApproved, CommissionSegmentStatusWithdrawn:
			return true
		}
		return false
	case CommissionSegmentStatusApproved:
		switch next {
		case CommissionSegmentStatusWithdrawn:
			return true
		}
		return false
	case CommissionSegmentStatusRejected:
		switch next {
		case CommissionSegmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionSegment) MoveTo(next CommissionSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CommissionSegment) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CommissionSegment) EffectiveLoad() float64 {
	return math.Round((c.Budget-float64(c.ExpiresAt))*100) / 100
}

func (c *CommissionSegment) Copy() *CommissionSegment {
	return &CommissionSegment{
		Code:      c.Code,
		Title:     c.Title,
		Archived:  c.Archived,
		ExpiresAt: c.ExpiresAt,
		Budget:    c.Budget,
		Attempts:  c.Attempts,
		Status:    c.Status,
	}
}

func (c *CommissionSegment) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCommissionSegment starts a commission segment in status proposed.
func NewCommissionSegment(code string, title string) *CommissionSegment {
	return &CommissionSegment{
		Code:      code,
		Title:     title,
		Archived:  false,
		ExpiresAt: 0,
		Budget:    0.0,
		Attempts:  0,
		Status:    CommissionSegmentStatusProposed,
	}
}

// CommissionSegmentRule is a rule a commission segment must pass. Check returns its problems, or none.
type CommissionSegmentRule interface {
	Check(item *CommissionSegment) []string
}

type CommissionSegmentAllowedCodeRule struct {
	Allowed []string
}

var _ CommissionSegmentRule = (*CommissionSegmentAllowedCodeRule)(nil)

func (c *CommissionSegmentAllowedCodeRule) Check(item *CommissionSegment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type CommissionSegmentAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CommissionSegmentRule = (*CommissionSegmentAttemptsRangeRule)(nil)

func (c *CommissionSegmentAttemptsRangeRule) Check(item *CommissionSegment) []string {
	value := item.Attempts
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionSegmentBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionSegmentRule = (*CommissionSegmentBudgetRangeRule)(nil)

func (c *CommissionSegmentBudgetRangeRule) Check(item *CommissionSegment) []string {
	value := item.Budget
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionSegmentExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ CommissionSegmentRule = (*CommissionSegmentExpiresAtRangeRule)(nil)

func (c *CommissionSegmentExpiresAtRangeRule) Check(item *CommissionSegment) []string {
	value := item.ExpiresAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionSegmentCodeLengthRule struct {
	MaxLength int
}

var _ CommissionSegmentRule = (*CommissionSegmentCodeLengthRule)(nil)

func (c *CommissionSegmentCodeLengthRule) Check(item *CommissionSegment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionSegmentValidator runs every rule of a commission segment.
type CommissionSegmentValidator struct {
	Rules []CommissionSegmentRule
}

func (c *CommissionSegmentValidator) Validate(item *CommissionSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CommissionSegmentValidator) RequireValid(item *CommissionSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionSegmentValidator) ValidateAll(items []*CommissionSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionSegmentValidator() *CommissionSegmentValidator {
	return &CommissionSegmentValidator{
		Rules: []CommissionSegmentRule{
			&CommissionSegmentAllowedCodeRule{Allowed: []string{"strict"}},
			&CommissionSegmentAttemptsRangeRule{Min: 80, Max: 80},
			&CommissionSegmentBudgetRangeRule{Min: 5.2, Max: 4716.4},
			&CommissionSegmentExpiresAtRangeRule{Min: 32, Max: 120},
			&CommissionSegmentCodeLengthRule{MaxLength: 80},
		},
	}
}

// CommissionSegmentView how screens and exports show a commission segment.
type CommissionSegmentView struct {
	CodeText    string
	Title       string
	Archived    string
	ExpiresAt   string
	Budget      string
	Attempts    string
	StatusLabel string
}

func ToCommissionSegmentView(item *CommissionSegment) *CommissionSegmentView {
	return &CommissionSegmentView{
		CodeText:    text.Truncate(item.Code, 120),
		Title:       text.Truncate(item.Title, 80),
		Archived:    fmt.Sprintf("%v", item.Archived),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionSegmentViews(items []*CommissionSegment) []*CommissionSegmentView {
	views := []*CommissionSegmentView{}
	for _, item := range items {
		views = append(views, ToCommissionSegmentView(item))
	}
	return views
}

func SumCommissionSegmentView(view *CommissionSegmentView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedExpiresAt) + parsedBudget + float64(parsedAttempts), nil
}

// CommissionSegmentReport totals of commission segments by title.
type CommissionSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionSegmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionSegmentReport(title string, items []*CommissionSegment, clockValue clock.Clock) *CommissionSegmentReport {
	groups := collections.GroupBy(items, func(entry *CommissionSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionSegment) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CommissionSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// NormalizeCommissionSegmentCode puts a commission segment code in its canonical CS- form.
func NormalizeCommissionSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CS-") {
		return clean
	}
	return fmt.Sprintf("CS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CommissionSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
