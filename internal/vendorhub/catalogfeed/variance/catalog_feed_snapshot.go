package variance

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

// CatalogFeedSnapshotStatus where a catalog feed snapshot is in its life cycle.
type CatalogFeedSnapshotStatus string

const (
	CatalogFeedSnapshotStatusRequested CatalogFeedSnapshotStatus = "requested"
	CatalogFeedSnapshotStatusGranted   CatalogFeedSnapshotStatus = "granted"
	CatalogFeedSnapshotStatusRevoked   CatalogFeedSnapshotStatus = "revoked"
	CatalogFeedSnapshotStatusExpired   CatalogFeedSnapshotStatus = "expired"
)

// CatalogFeedSnapshot is the record of a catalog feed snapshot and its current status.
type CatalogFeedSnapshot struct {
	Code         string
	Name         string
	Phone        string
	Reviewer     string
	ContactEmail string
	Rate         float64
	Priority     int
	FloorValue   float64
	Summary      string
	Category     string
	Status       CatalogFeedSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedSnapshot) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedSnapshotStatusExpired:
		return true
	}
	return false
}

func (c *CatalogFeedSnapshot) CanMoveTo(next CatalogFeedSnapshotStatus) bool {
	switch c.Status {
	case CatalogFeedSnapshotStatusRequested:
		return next == CatalogFeedSnapshotStatusRevoked || next == CatalogFeedSnapshotStatusExpired
	case CatalogFeedSnapshotStatusGranted:
		switch next {
		case CatalogFeedSnapshotStatusRevoked:
			return true
		}
		return false
	case CatalogFeedSnapshotStatusRevoked:
		return next == CatalogFeedSnapshotStatusExpired
	}
	return false
}

func (c *CatalogFeedSnapshot) MoveTo(next CatalogFeedSnapshotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed snapshot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedSnapshot) Label() string {
	return fmt.Sprintf("%v %v", "catalog feed snapshot", c.Code)
}

func (c *CatalogFeedSnapshot) AdjustedExposure() float64 {
	return math.Round((c.FloorValue-float64(c.Priority))*100) / 100
}

func (c *CatalogFeedSnapshot) Copy() *CatalogFeedSnapshot {
	return &CatalogFeedSnapshot{
		Code:         c.Code,
		Name:         c.Name,
		Phone:        c.Phone,
		Reviewer:     c.Reviewer,
		ContactEmail: c.ContactEmail,
		Rate:         c.Rate,
		Priority:     c.Priority,
		FloorValue:   c.FloorValue,
		Summary:      c.Summary,
		Category:     c.Category,
		Status:       c.Status,
	}
}

func (c *CatalogFeedSnapshot) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCatalogFeedSnapshot starts a catalog feed snapshot in status requested.
func NewCatalogFeedSnapshot(code string, name string) *CatalogFeedSnapshot {
	return &CatalogFeedSnapshot{
		Code:         code,
		Name:         name,
		Phone:        "",
		Reviewer:     "",
		ContactEmail: "",
		Rate:         0.0,
		Priority:     0,
		FloorValue:   0.0,
		Summary:      "",
		Category:     "",
		Status:       CatalogFeedSnapshotStatusRequested,
	}
}

// CatalogFeedSnapshotRule is a rule a catalog feed snapshot must pass. Check returns its problems, or none.
type CatalogFeedSnapshotRule interface {
	Check(item *CatalogFeedSnapshot) []string
}

type CatalogFeedSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedSnapshotRule = (*CatalogFeedSnapshotCodeLengthRule)(nil)

func (c *CatalogFeedSnapshotCodeLengthRule) Check(item *CatalogFeedSnapshot) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedSnapshotRequiredCodeRule struct {
	Message string
}

var _ CatalogFeedSnapshotRule = (*CatalogFeedSnapshotRequiredCodeRule)(nil)

func (c *CatalogFeedSnapshotRequiredCodeRule) Check(item *CatalogFeedSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedSnapshotPriorityRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedSnapshotRule = (*CatalogFeedSnapshotPriorityRangeRule)(nil)

func (c *CatalogFeedSnapshotPriorityRangeRule) Check(item *CatalogFeedSnapshot) []string {
	value := item.Priority
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedSnapshotFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedSnapshotRule = (*CatalogFeedSnapshotFloorValueRangeRule)(nil)

func (c *CatalogFeedSnapshotFloorValueRangeRule) Check(item *CatalogFeedSnapshot) []string {
	value := item.FloorValue
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedSnapshotRequiredNameRule struct {
	Message string
}

var _ CatalogFeedSnapshotRule = (*CatalogFeedSnapshotRequiredNameRule)(nil)

func (c *CatalogFeedSnapshotRequiredNameRule) Check(item *CatalogFeedSnapshot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedSnapshotPhoneLengthRule struct {
	MaxLength int
}

var _ CatalogFeedSnapshotRule = (*CatalogFeedSnapshotPhoneLengthRule)(nil)

func (c *CatalogFeedSnapshotPhoneLengthRule) Check(item *CatalogFeedSnapshot) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedSnapshotValidator runs every rule of a catalog feed snapshot.
type CatalogFeedSnapshotValidator struct {
	Rules []CatalogFeedSnapshotRule
}

func (c *CatalogFeedSnapshotValidator) Validate(item *CatalogFeedSnapshot) []string {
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

func (c *CatalogFeedSnapshotValidator) RequireValid(item *CatalogFeedSnapshot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedSnapshotValidator) ValidateAll(items []*CatalogFeedSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedSnapshotValidator() *CatalogFeedSnapshotValidator {
	return &CatalogFeedSnapshotValidator{
		Rules: []CatalogFeedSnapshotRule{
			&CatalogFeedSnapshotCodeLengthRule{MaxLength: 255},
			&CatalogFeedSnapshotRequiredCodeRule{Message: "catalog feed snapshot needs this field"},
			&CatalogFeedSnapshotPriorityRangeRule{Min: 16, Max: 120},
			&CatalogFeedSnapshotFloorValueRangeRule{Min: 8.0, Max: 1013.5},
			&CatalogFeedSnapshotRequiredNameRule{Message: "catalog feed snapshot needs this field"},
			&CatalogFeedSnapshotPhoneLengthRule{MaxLength: 80},
		},
	}
}

// CatalogFeedSnapshotView how screens and exports show a catalog feed snapshot.
type CatalogFeedSnapshotView struct {
	CodeText         string
	Name             string
	Phone            string
	Reviewer         string
	ContactEmailText string
	Rate             string
	PriorityText     string
	FloorValueText   string
	Summary          string
	CategoryText     string
	StatusLabel      string
}

func ToCatalogFeedSnapshotView(item *CatalogFeedSnapshot) *CatalogFeedSnapshotView {
	return &CatalogFeedSnapshotView{
		CodeText:         item.Code,
		Name:             item.Name,
		Phone:            item.Phone,
		Reviewer:         item.Reviewer,
		ContactEmailText: item.ContactEmail,
		Rate:             strconv.FormatFloat(item.Rate, 'f', 2, 64),
		PriorityText:     strconv.Itoa(item.Priority),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Summary:          item.Summary,
		CategoryText:     item.Category,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedSnapshotViews(items []*CatalogFeedSnapshot) []*CatalogFeedSnapshotView {
	views := []*CatalogFeedSnapshotView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedSnapshotView(item))
	}
	return views
}

func SumCatalogFeedSnapshotView(view *CatalogFeedSnapshotView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedRate + float64(parsedPriority) + parsedFloorValue, nil
}

// CatalogFeedSnapshotReport totals of catalog feed snapshots by category.
type CatalogFeedSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedSnapshotReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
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

func BuildCatalogFeedSnapshotReport(title string, items []*CatalogFeedSnapshot, clockValue clock.Clock) *CatalogFeedSnapshotReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedSnapshot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedSnapshot) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CatalogFeedSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeCatalogFeedSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedSnapshot() int {
	policy := retry.DefaultPolicy("catalog-feed-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CatalogFeedSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCatalogFeedSnapshot names the band a catalog feed snapshot score falls in.
func ClassifyCatalogFeedSnapshot(score float64) string {
	if score < 10.2 {
		return "high"
	}
	if score < 19.1 {
		return "medium"
	}
	return "watch"
}
