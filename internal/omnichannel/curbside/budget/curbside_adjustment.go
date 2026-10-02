package budget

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

// CurbsideAdjustmentStatus where a curbside adjustment is in its life cycle.
type CurbsideAdjustmentStatus string

const (
	CurbsideAdjustmentStatusIdle     CurbsideAdjustmentStatus = "idle"
	CurbsideAdjustmentStatusWarming  CurbsideAdjustmentStatus = "warming"
	CurbsideAdjustmentStatusReady    CurbsideAdjustmentStatus = "ready"
	CurbsideAdjustmentStatusDraining CurbsideAdjustmentStatus = "draining"
	CurbsideAdjustmentStatusStopped  CurbsideAdjustmentStatus = "stopped"
)

// CurbsideAdjustment is a curbside adjustment as the curbside team keeps it.
type CurbsideAdjustment struct {
	Code         string
	Label        string
	UpdatedAt    int
	Discount     float64
	ShelfCode    string
	Notes        string
	Region       string
	ReorderPoint int
	Status       CurbsideAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideAdjustment) IsTerminal() bool {
	switch c.Status {
	case CurbsideAdjustmentStatusStopped:
		return true
	}
	return false
}

func (c *CurbsideAdjustment) CanMoveTo(next CurbsideAdjustmentStatus) bool {
	switch c.Status {
	case CurbsideAdjustmentStatusIdle:
		return next == CurbsideAdjustmentStatusWarming || next == CurbsideAdjustmentStatusStopped
	case CurbsideAdjustmentStatusWarming:
		switch next {
		case CurbsideAdjustmentStatusReady:
			return true
		}
		return false
	case CurbsideAdjustmentStatusReady:
		return next == CurbsideAdjustmentStatusStopped
	case CurbsideAdjustmentStatusDraining:
		return next == CurbsideAdjustmentStatusStopped
	}
	return false
}

func (c *CurbsideAdjustment) MoveTo(next CurbsideAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CurbsideAdjustment) WeightedTotal() float64 {
	return math.Round((c.Discount-float64(c.ReorderPoint))*100) / 100
}

func (c *CurbsideAdjustment) Copy() *CurbsideAdjustment {
	return &CurbsideAdjustment{
		Code:         c.Code,
		Label:        c.Label,
		UpdatedAt:    c.UpdatedAt,
		Discount:     c.Discount,
		ShelfCode:    c.ShelfCode,
		Notes:        c.Notes,
		Region:       c.Region,
		ReorderPoint: c.ReorderPoint,
		Status:       c.Status,
	}
}

func (c *CurbsideAdjustment) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCurbsideAdjustment starts a curbside adjustment in status idle.
func NewCurbsideAdjustment(code string, label string) *CurbsideAdjustment {
	return &CurbsideAdjustment{
		Code:         code,
		Label:        label,
		UpdatedAt:    0,
		Discount:     0.0,
		ShelfCode:    "",
		Notes:        "",
		Region:       "",
		ReorderPoint: 0,
		Status:       CurbsideAdjustmentStatusIdle,
	}
}

// CurbsideAdjustmentRule is a rule a curbside adjustment must pass. Check returns its problems, or none.
type CurbsideAdjustmentRule interface {
	Check(item *CurbsideAdjustment) []string
}

type CurbsideAdjustmentRequiredNotesRule struct {
	Message string
}

var _ CurbsideAdjustmentRule = (*CurbsideAdjustmentRequiredNotesRule)(nil)

func (c *CurbsideAdjustmentRequiredNotesRule) Check(item *CurbsideAdjustment) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideAdjustmentRequiredLabelRule struct {
	Message string
}

var _ CurbsideAdjustmentRule = (*CurbsideAdjustmentRequiredLabelRule)(nil)

func (c *CurbsideAdjustmentRequiredLabelRule) Check(item *CurbsideAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideAdjustmentRequiredCodeRule struct {
	Message string
}

var _ CurbsideAdjustmentRule = (*CurbsideAdjustmentRequiredCodeRule)(nil)

func (c *CurbsideAdjustmentRequiredCodeRule) Check(item *CurbsideAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideAdjustmentRule = (*CurbsideAdjustmentCodeLengthRule)(nil)

func (c *CurbsideAdjustmentCodeLengthRule) Check(item *CurbsideAdjustment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideAdjustmentReorderPointRangeRule struct {
	Min int
	Max int
}

var _ CurbsideAdjustmentRule = (*CurbsideAdjustmentReorderPointRangeRule)(nil)

func (c *CurbsideAdjustmentReorderPointRangeRule) Check(item *CurbsideAdjustment) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ CurbsideAdjustmentRule = (*CurbsideAdjustmentLabelLengthRule)(nil)

func (c *CurbsideAdjustmentLabelLengthRule) Check(item *CurbsideAdjustment) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideAdjustmentValidator runs every rule of a curbside adjustment.
type CurbsideAdjustmentValidator struct {
	Rules []CurbsideAdjustmentRule
}

func (c *CurbsideAdjustmentValidator) Validate(item *CurbsideAdjustment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideAdjustmentValidator) RequireValid(item *CurbsideAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideAdjustmentValidator) ValidateAll(items []*CurbsideAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideAdjustmentValidator() *CurbsideAdjustmentValidator {
	return &CurbsideAdjustmentValidator{
		Rules: []CurbsideAdjustmentRule{
			&CurbsideAdjustmentRequiredNotesRule{Message: "curbside adjustment needs this field"},
			&CurbsideAdjustmentRequiredLabelRule{Message: "curbside adjustment needs a value"},
			&CurbsideAdjustmentRequiredCodeRule{Message: "curbside adjustment needs this field"},
			&CurbsideAdjustmentCodeLengthRule{MaxLength: 255},
			&CurbsideAdjustmentReorderPointRangeRule{Min: 32, Max: 120},
			&CurbsideAdjustmentLabelLengthRule{MaxLength: 120},
		},
	}
}

// CurbsideAdjustmentView how screens and exports show a curbside adjustment.
type CurbsideAdjustmentView struct {
	CodeText         string
	LabelText        string
	UpdatedAt        string
	DiscountText     string
	ShelfCodeText    string
	Notes            string
	Region           string
	ReorderPointText string
	StatusLabel      string
}

func ToCurbsideAdjustmentView(item *CurbsideAdjustment) *CurbsideAdjustmentView {
	return &CurbsideAdjustmentView{
		CodeText:         item.Code,
		LabelText:        text.Truncate(item.Label, 40),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		DiscountText:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ShelfCodeText:    text.Truncate(item.ShelfCode, 40),
		Notes:            text.Truncate(item.Notes, 120),
		Region:           item.Region,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideAdjustmentViews(items []*CurbsideAdjustment) []*CurbsideAdjustmentView {
	views := []*CurbsideAdjustmentView{}
	for _, item := range items {
		views = append(views, ToCurbsideAdjustmentView(item))
	}
	return views
}

func SumCurbsideAdjustmentView(view *CurbsideAdjustmentView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedDiscount + float64(parsedReorderPoint), nil
}

// CurbsideAdjustmentReport totals of curbside adjustments by region.
type CurbsideAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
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

func BuildCurbsideAdjustmentReport(title string, items []*CurbsideAdjustment, clockValue clock.Clock) *CurbsideAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &CurbsideAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeCurbsideAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CurbsideAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyCurbsideAdjustment names the band a curbside adjustment score falls in.
func ClassifyCurbsideAdjustment(score float64) string {
	if score < 15.4 {
		return "elevated"
	}
	if score < 58.8 {
		return "low"
	}
	if score < 60.7 {
		return "high"
	}
	return "ok"
}

// CurbsideAdjustmentBudgetFit counts how many amounts fit in a budget of 41164.0, in order.
func CurbsideAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41164.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
