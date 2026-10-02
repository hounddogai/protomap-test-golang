package profile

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

// CappedSettlementTargetStatus where a capped settlement target is in its life cycle.
type CappedSettlementTargetStatus string

const (
	CappedSettlementTargetStatusDraft     CappedSettlementTargetStatus = "draft"
	CappedSettlementTargetStatusPending   CappedSettlementTargetStatus = "pending"
	CappedSettlementTargetStatusActive    CappedSettlementTargetStatus = "active"
	CappedSettlementTargetStatusSuspended CappedSettlementTargetStatus = "suspended"
	CappedSettlementTargetStatusClosed    CappedSettlementTargetStatus = "closed"
)

// CappedSettlementTarget is a capped settlement target as the settlement team keeps it.
type CappedSettlementTarget struct {
	Code       string
	Label      string
	Attributes map[string]string
	Brand      string
	Pinned     bool
	PackSize   int
	Discount   float64
	Name       string
	Weight     float64
	UnitPrice  float64
	Status     CappedSettlementTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedSettlementTarget) IsTerminal() bool {
	switch c.Status {
	case CappedSettlementTargetStatusClosed:
		return true
	}
	return false
}

func (c *CappedSettlementTarget) CanMoveTo(next CappedSettlementTargetStatus) bool {
	switch c.Status {
	case CappedSettlementTargetStatusDraft:
		switch next {
		case CappedSettlementTargetStatusPending, CappedSettlementTargetStatusActive:
			return true
		}
		return false
	case CappedSettlementTargetStatusPending:
		return next == CappedSettlementTargetStatusSuspended
	case CappedSettlementTargetStatusActive:
		switch next {
		case CappedSettlementTargetStatusSuspended, CappedSettlementTargetStatusClosed:
			return true
		}
		return false
	case CappedSettlementTargetStatusSuspended:
		return next == CappedSettlementTargetStatusClosed
	}
	return false
}

func (c *CappedSettlementTarget) MoveTo(next CappedSettlementTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped settlement target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedSettlementTarget) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CappedSettlementTarget) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CappedSettlementTarget) ProjectedExposure() float64 {
	return math.Round(c.Weight*c.Discount*100) / 100
}

func (c *CappedSettlementTarget) Copy() *CappedSettlementTarget {
	return &CappedSettlementTarget{
		Code:       c.Code,
		Label:      c.Label,
		Attributes: c.Attributes,
		Brand:      c.Brand,
		Pinned:     c.Pinned,
		PackSize:   c.PackSize,
		Discount:   c.Discount,
		Name:       c.Name,
		Weight:     c.Weight,
		UnitPrice:  c.UnitPrice,
		Status:     c.Status,
	}
}

func (c *CappedSettlementTarget) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedSettlementTarget starts a capped settlement target in status draft.
func NewCappedSettlementTarget(code string, label string) *CappedSettlementTarget {
	return &CappedSettlementTarget{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		Brand:      "",
		Pinned:     false,
		PackSize:   0,
		Discount:   0.0,
		Name:       "",
		Weight:     0.0,
		UnitPrice:  0.0,
		Status:     CappedSettlementTargetStatusDraft,
	}
}

// CappedSettlementTargetRule is a rule a capped settlement target must pass. Check returns its problems, or
// none.
type CappedSettlementTargetRule interface {
	Check(item *CappedSettlementTarget) []string
}

type CappedSettlementTargetRequiredCodeRule struct {
	Message string
}

var _ CappedSettlementTargetRule = (*CappedSettlementTargetRequiredCodeRule)(nil)

func (c *CappedSettlementTargetRequiredCodeRule) Check(item *CappedSettlementTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedSettlementTargetAllowedBrandRule struct {
	Allowed []string
}

var _ CappedSettlementTargetRule = (*CappedSettlementTargetAllowedBrandRule)(nil)

func (c *CappedSettlementTargetAllowedBrandRule) Check(item *CappedSettlementTarget) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is unknown", item.Brand)}
	}
	return []string{}
}

type CappedSettlementTargetLabelLengthRule struct {
	MaxLength int
}

var _ CappedSettlementTargetRule = (*CappedSettlementTargetLabelLengthRule)(nil)

func (c *CappedSettlementTargetLabelLengthRule) Check(item *CappedSettlementTarget) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedSettlementTargetUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CappedSettlementTargetRule = (*CappedSettlementTargetUnitPriceRangeRule)(nil)

func (c *CappedSettlementTargetUnitPriceRangeRule) Check(item *CappedSettlementTarget) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, c.Max))
	}
	return problems
}

// CappedSettlementTargetValidator runs every rule of a capped settlement target.
type CappedSettlementTargetValidator struct {
	Rules []CappedSettlementTargetRule
}

func (c *CappedSettlementTargetValidator) Validate(item *CappedSettlementTarget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedSettlementTargetValidator) RequireValid(item *CappedSettlementTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedSettlementTargetValidator) ValidateAll(items []*CappedSettlementTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedSettlementTargetValidator() *CappedSettlementTargetValidator {
	return &CappedSettlementTargetValidator{
		Rules: []CappedSettlementTargetRule{
			&CappedSettlementTargetRequiredCodeRule{Message: "capped settlement target needs this field"},
			&CappedSettlementTargetAllowedBrandRule{Allowed: []string{"strict", "adaptive"}},
			&CappedSettlementTargetLabelLengthRule{MaxLength: 16},
			&CappedSettlementTargetUnitPriceRangeRule{Min: 2.5, Max: 1628.0},
		},
	}
}

// CappedSettlementTargetView how screens and exports show a capped settlement target.
type CappedSettlementTargetView struct {
	CodeText     string
	Label        string
	Brand        string
	PinnedText   string
	PackSizeText string
	DiscountText string
	Name         string
	Weight       string
	UnitPrice    string
	StatusLabel  string
}

func ToCappedSettlementTargetView(item *CappedSettlementTarget) *CappedSettlementTargetView {
	return &CappedSettlementTargetView{
		CodeText:     item.Code,
		Label:        item.Label,
		Brand:        item.Brand,
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		PackSizeText: strconv.Itoa(item.PackSize),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Name:         item.Name,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedSettlementTargetViews(items []*CappedSettlementTarget) []*CappedSettlementTargetView {
	views := []*CappedSettlementTargetView{}
	for _, item := range items {
		views = append(views, ToCappedSettlementTargetView(item))
	}
	return views
}

func SumCappedSettlementTargetView(view *CappedSettlementTargetView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedPackSize) + parsedDiscount + parsedWeight, nil
}

// CappedSettlementTargetReport totals of capped settlement targets by label.
type CappedSettlementTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedSettlementTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedSettlementTargetReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCappedSettlementTargetReport(title string, items []*CappedSettlementTarget, clockValue clock.Clock) *CappedSettlementTargetReport {
	groups := collections.GroupBy(items, func(entry *CappedSettlementTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedSettlementTarget) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedSettlementTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyCappedSettlementTarget names the band a capped settlement target score falls in.
func ClassifyCappedSettlementTarget(score float64) string {
	if score < 23.0 {
		return "watch"
	}
	if score < 64.3 {
		return "ok"
	}
	return "critical"
}

func CappedSettlementTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
