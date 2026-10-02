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

// CatalogFeedMilestoneStatus where a catalog feed milestone is in its life cycle.
type CatalogFeedMilestoneStatus string

const (
	CatalogFeedMilestoneStatusRequested CatalogFeedMilestoneStatus = "requested"
	CatalogFeedMilestoneStatusGranted   CatalogFeedMilestoneStatus = "granted"
	CatalogFeedMilestoneStatusRevoked   CatalogFeedMilestoneStatus = "revoked"
	CatalogFeedMilestoneStatusExpired   CatalogFeedMilestoneStatus = "expired"
)

// CatalogFeedMilestone is a catalog feed milestone. Its code is unique within a tenant.
type CatalogFeedMilestone struct {
	Code        string
	Title       string
	FloorValue  float64
	Threshold   float64
	WindowDays  int
	ExternalRef string
	Name        string
	Visible     bool
	TaxCode     string
	Status      CatalogFeedMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedMilestone) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedMilestoneStatusExpired:
		return true
	}
	return false
}

func (c *CatalogFeedMilestone) CanMoveTo(next CatalogFeedMilestoneStatus) bool {
	switch c.Status {
	case CatalogFeedMilestoneStatusRequested:
		return next == CatalogFeedMilestoneStatusRevoked || next == CatalogFeedMilestoneStatusExpired
	case CatalogFeedMilestoneStatusGranted:
		return next == CatalogFeedMilestoneStatusRevoked || next == CatalogFeedMilestoneStatusExpired
	case CatalogFeedMilestoneStatusRevoked:
		switch next {
		case CatalogFeedMilestoneStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedMilestone) MoveTo(next CatalogFeedMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedMilestone) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CatalogFeedMilestone) AdjustedLoad() float64 {
	return math.Round((c.Threshold+float64(c.WindowDays))*100) / 100
}

func (c *CatalogFeedMilestone) Copy() *CatalogFeedMilestone {
	return &CatalogFeedMilestone{
		Code:        c.Code,
		Title:       c.Title,
		FloorValue:  c.FloorValue,
		Threshold:   c.Threshold,
		WindowDays:  c.WindowDays,
		ExternalRef: c.ExternalRef,
		Name:        c.Name,
		Visible:     c.Visible,
		TaxCode:     c.TaxCode,
		Status:      c.Status,
	}
}

func (c *CatalogFeedMilestone) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCatalogFeedMilestone starts a catalog feed milestone in status requested.
func NewCatalogFeedMilestone(code string, title string) *CatalogFeedMilestone {
	return &CatalogFeedMilestone{
		Code:        code,
		Title:       title,
		FloorValue:  0.0,
		Threshold:   0.0,
		WindowDays:  0,
		ExternalRef: "",
		Name:        "",
		Visible:     false,
		TaxCode:     "",
		Status:      CatalogFeedMilestoneStatusRequested,
	}
}

// CatalogFeedMilestoneRule is a rule a catalog feed milestone must pass. Check returns its problems, or none.
type CatalogFeedMilestoneRule interface {
	Check(item *CatalogFeedMilestone) []string
}

type CatalogFeedMilestoneRequiredNameRule struct {
	Message string
}

var _ CatalogFeedMilestoneRule = (*CatalogFeedMilestoneRequiredNameRule)(nil)

func (c *CatalogFeedMilestoneRequiredNameRule) Check(item *CatalogFeedMilestone) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedMilestoneCodePrefixRule struct {
	Prefix string
}

var _ CatalogFeedMilestoneRule = (*CatalogFeedMilestoneCodePrefixRule)(nil)

func (c *CatalogFeedMilestoneCodePrefixRule) Check(item *CatalogFeedMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CatalogFeedMilestoneAllowedCodeRule struct {
	Allowed []string
}

var _ CatalogFeedMilestoneRule = (*CatalogFeedMilestoneAllowedCodeRule)(nil)

func (c *CatalogFeedMilestoneAllowedCodeRule) Check(item *CatalogFeedMilestone) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type CatalogFeedMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedMilestoneRule = (*CatalogFeedMilestoneCodeLengthRule)(nil)

func (c *CatalogFeedMilestoneCodeLengthRule) Check(item *CatalogFeedMilestone) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedMilestoneValidator runs every rule of a catalog feed milestone.
type CatalogFeedMilestoneValidator struct {
	Rules []CatalogFeedMilestoneRule
}

func (c *CatalogFeedMilestoneValidator) Validate(item *CatalogFeedMilestone) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedMilestoneValidator) RequireValid(item *CatalogFeedMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedMilestoneValidator) ValidateAll(items []*CatalogFeedMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedMilestoneValidator() *CatalogFeedMilestoneValidator {
	return &CatalogFeedMilestoneValidator{
		Rules: []CatalogFeedMilestoneRule{
			&CatalogFeedMilestoneRequiredNameRule{Message: "catalog feed milestone needs this field"},
			&CatalogFeedMilestoneCodePrefixRule{Prefix: "Q"},
			&CatalogFeedMilestoneAllowedCodeRule{Allowed: []string{}},
			&CatalogFeedMilestoneCodeLengthRule{MaxLength: 16},
		},
	}
}

// CatalogFeedMilestoneModifier is one step of the catalog feed milestone calculation.
type CatalogFeedMilestoneModifier interface {
	Describe() string
	Adjust(item *CatalogFeedMilestone, value float64) float64
}

type CatalogFeedMilestoneFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedMilestoneModifier = (*CatalogFeedMilestoneFloorValueOffsetAdjuster)(nil)

func (c *CatalogFeedMilestoneFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", c.Weight)
}

func (c *CatalogFeedMilestoneFloorValueOffsetAdjuster) Adjust(item *CatalogFeedMilestone, value float64) float64 {
	return value + item.FloorValue*c.Weight
}

type MinimumCatalogFeedMilestoneAdjuster struct {
	Minimum float64
}

var _ CatalogFeedMilestoneModifier = (*MinimumCatalogFeedMilestoneAdjuster)(nil)

func (m *MinimumCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedMilestoneAdjuster) Adjust(item *CatalogFeedMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCatalogFeedMilestoneAdjuster struct {
	Step float64
}

var _ CatalogFeedMilestoneModifier = (*RoundingCatalogFeedMilestoneAdjuster)(nil)

func (r *RoundingCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedMilestoneAdjuster) Adjust(item *CatalogFeedMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CatalogFeedMilestoneEngine runs the catalog feed milestone steps in order and keeps a trace of each.
type CatalogFeedMilestoneEngine struct {
	Steps   []CatalogFeedMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedMilestoneEngine) Evaluate(item *CatalogFeedMilestone) float64 {
	current := item.AdjustedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedMilestoneEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedMilestoneEngine) EvaluateAll(items []*CatalogFeedMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCatalogFeedMilestoneEngine() *CatalogFeedMilestoneEngine {
	return &CatalogFeedMilestoneEngine{
		Steps: []CatalogFeedMilestoneModifier{
			&CatalogFeedMilestoneFloorValueOffsetAdjuster{Weight: 1.1},
			&MinimumCatalogFeedMilestoneAdjuster{Minimum: 40.4},
			&RoundingCatalogFeedMilestoneAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 28728.6,
	}
}

// CatalogFeedMilestoneView how screens and exports show a catalog feed milestone.
type CatalogFeedMilestoneView struct {
	Code        string
	TitleText   string
	FloorValue  string
	Threshold   string
	WindowDays  string
	ExternalRef string
	Name        string
	Visible     string
	TaxCodeText string
	StatusLabel string
}

func ToCatalogFeedMilestoneView(item *CatalogFeedMilestone) *CatalogFeedMilestoneView {
	return &CatalogFeedMilestoneView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		ExternalRef: item.ExternalRef,
		Name:        item.Name,
		Visible:     fmt.Sprintf("%v", item.Visible),
		TaxCodeText: item.TaxCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedMilestoneViews(items []*CatalogFeedMilestone) []*CatalogFeedMilestoneView {
	views := []*CatalogFeedMilestoneView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedMilestoneView(item))
	}
	return views
}

func SumCatalogFeedMilestoneView(view *CatalogFeedMilestoneView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedFloorValue + parsedThreshold + float64(parsedWindowDays), nil
}

// CatalogFeedMilestoneReport totals of catalog feed milestones by title.
type CatalogFeedMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedMilestoneReport) Render() string {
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

func BuildCatalogFeedMilestoneReport(title string, items []*CatalogFeedMilestone, clockValue clock.Clock) *CatalogFeedMilestoneReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedMilestone) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CatalogFeedMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCatalogFeedMilestone names the band a catalog feed milestone score falls in.
func ClassifyCatalogFeedMilestone(score float64) string {
	if score < 28.4 {
		return "high"
	}
	if score < 36.4 {
		return "watch"
	}
	if score < 86.8 {
		return "minimal"
	}
	return "low"
}
