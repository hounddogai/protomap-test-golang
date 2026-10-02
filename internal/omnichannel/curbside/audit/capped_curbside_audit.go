package audit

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

// CappedCurbsideAuditStatus where a capped curbside audit is in its life cycle.
type CappedCurbsideAuditStatus string

const (
	CappedCurbsideAuditStatusNew     CappedCurbsideAuditStatus = "new"
	CappedCurbsideAuditStatusQueued  CappedCurbsideAuditStatus = "queued"
	CappedCurbsideAuditStatusRunning CappedCurbsideAuditStatus = "running"
	CappedCurbsideAuditStatusDone    CappedCurbsideAuditStatus = "done"
	CappedCurbsideAuditStatusFailed  CappedCurbsideAuditStatus = "failed"
)

// CappedCurbsideAudit is the record of a capped curbside audit and its current status.
type CappedCurbsideAudit struct {
	Code         string
	Title        string
	GraceDays    int
	Limit        int
	Brand        string
	Pinned       bool
	Phone        string
	Unit         string
	Summary      string
	LeadTimeDays int
	Cost         float64
	Status       CappedCurbsideAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedCurbsideAudit) IsTerminal() bool {
	switch c.Status {
	case CappedCurbsideAuditStatusFailed:
		return true
	}
	return false
}

func (c *CappedCurbsideAudit) CanMoveTo(next CappedCurbsideAuditStatus) bool {
	switch c.Status {
	case CappedCurbsideAuditStatusNew:
		return next == CappedCurbsideAuditStatusRunning
	case CappedCurbsideAuditStatusQueued:
		switch next {
		case CappedCurbsideAuditStatusFailed:
			return true
		}
		return false
	case CappedCurbsideAuditStatusRunning:
		return next == CappedCurbsideAuditStatusFailed
	case CappedCurbsideAuditStatusDone:
		switch next {
		case CappedCurbsideAuditStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedCurbsideAudit) MoveTo(next CappedCurbsideAuditStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped curbside audit %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedCurbsideAudit) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CappedCurbsideAudit) ProjectedVolume() float64 {
	return math.Round((float64(c.GraceDays)-c.Cost)*100) / 100
}

func (c *CappedCurbsideAudit) Copy() *CappedCurbsideAudit {
	return &CappedCurbsideAudit{
		Code:         c.Code,
		Title:        c.Title,
		GraceDays:    c.GraceDays,
		Limit:        c.Limit,
		Brand:        c.Brand,
		Pinned:       c.Pinned,
		Phone:        c.Phone,
		Unit:         c.Unit,
		Summary:      c.Summary,
		LeadTimeDays: c.LeadTimeDays,
		Cost:         c.Cost,
		Status:       c.Status,
	}
}

func (c *CappedCurbsideAudit) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedCurbsideAudit starts a capped curbside audit in status new.
func NewCappedCurbsideAudit(code string, title string) *CappedCurbsideAudit {
	return &CappedCurbsideAudit{
		Code:         code,
		Title:        title,
		GraceDays:    0,
		Limit:        0,
		Brand:        "",
		Pinned:       false,
		Phone:        "",
		Unit:         "",
		Summary:      "",
		LeadTimeDays: 0,
		Cost:         0.0,
		Status:       CappedCurbsideAuditStatusNew,
	}
}

// CappedCurbsideAuditRule is a rule a capped curbside audit must pass. Check returns its problems, or none.
type CappedCurbsideAuditRule interface {
	Check(item *CappedCurbsideAudit) []string
}

type CappedCurbsideAuditBrandLengthRule struct {
	MaxLength int
}

var _ CappedCurbsideAuditRule = (*CappedCurbsideAuditBrandLengthRule)(nil)

func (c *CappedCurbsideAuditBrandLengthRule) Check(item *CappedCurbsideAudit) []string {
	size := len(item.Brand)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedCurbsideAuditGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ CappedCurbsideAuditRule = (*CappedCurbsideAuditGraceDaysRangeRule)(nil)

func (c *CappedCurbsideAuditGraceDaysRangeRule) Check(item *CappedCurbsideAudit) []string {
	value := item.GraceDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, c.Max))
	}
	return problems
}

type CappedCurbsideAuditPhoneLengthRule struct {
	MaxLength int
}

var _ CappedCurbsideAuditRule = (*CappedCurbsideAuditPhoneLengthRule)(nil)

func (c *CappedCurbsideAuditPhoneLengthRule) Check(item *CappedCurbsideAudit) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedCurbsideAuditValidator runs every rule of a capped curbside audit.
type CappedCurbsideAuditValidator struct {
	Rules []CappedCurbsideAuditRule
}

func (c *CappedCurbsideAuditValidator) Validate(item *CappedCurbsideAudit) []string {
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

func (c *CappedCurbsideAuditValidator) RequireValid(item *CappedCurbsideAudit) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedCurbsideAuditValidator) ValidateAll(items []*CappedCurbsideAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedCurbsideAuditValidator() *CappedCurbsideAuditValidator {
	return &CappedCurbsideAuditValidator{
		Rules: []CappedCurbsideAuditRule{
			&CappedCurbsideAuditBrandLengthRule{MaxLength: 255},
			&CappedCurbsideAuditGraceDaysRangeRule{Min: 32, Max: 64},
			&CappedCurbsideAuditPhoneLengthRule{MaxLength: 120},
		},
	}
}

// CappedCurbsideAuditView how screens and exports show a capped curbside audit.
type CappedCurbsideAuditView struct {
	CodeText     string
	Title        string
	GraceDays    string
	Limit        string
	Brand        string
	Pinned       string
	PhoneText    string
	Unit         string
	Summary      string
	LeadTimeDays string
	Cost         string
	StatusLabel  string
}

func ToCappedCurbsideAuditView(item *CappedCurbsideAudit) *CappedCurbsideAuditView {
	return &CappedCurbsideAuditView{
		CodeText:     item.Code,
		Title:        text.Truncate(item.Title, 40),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Limit:        strconv.Itoa(item.Limit),
		Brand:        item.Brand,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		PhoneText:    item.Phone,
		Unit:         item.Unit,
		Summary:      item.Summary,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedCurbsideAuditViews(items []*CappedCurbsideAudit) []*CappedCurbsideAuditView {
	views := []*CappedCurbsideAuditView{}
	for _, item := range items {
		views = append(views, ToCappedCurbsideAuditView(item))
	}
	return views
}

func SumCappedCurbsideAuditView(view *CappedCurbsideAuditView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedLimit) + float64(parsedLeadTimeDays), nil
}

// CappedCurbsideAuditReport totals of capped curbside audits by unit.
type CappedCurbsideAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedCurbsideAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedCurbsideAuditReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildCappedCurbsideAuditReport(title string, items []*CappedCurbsideAudit, clockValue clock.Clock) *CappedCurbsideAuditReport {
	groups := collections.GroupBy(items, func(entry *CappedCurbsideAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedCurbsideAudit) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedCurbsideAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedCurbsideAuditBudgetFit counts how many amounts fit in a budget of 44510.0, in order.
func CappedCurbsideAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44510.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedCurbsideAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
