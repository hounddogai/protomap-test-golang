// Package manifest holds the commission manifest records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package manifest

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionManifestStatus where a commission manifest is in its life cycle.
type CommissionManifestStatus string

const (
	CommissionManifestStatusPlanned    CommissionManifestStatus = "planned"
	CommissionManifestStatusScheduled  CommissionManifestStatus = "scheduled"
	CommissionManifestStatusInProgress CommissionManifestStatus = "in_progress"
	CommissionManifestStatusCompleted  CommissionManifestStatus = "completed"
	CommissionManifestStatusCancelled  CommissionManifestStatus = "cancelled"
)

// CommissionManifest is the record of a commission manifest and its current status.
type CommissionManifest struct {
	Code     string
	Label    string
	Priority int
	Ratio    float64
	Maximum  float64
	Category string
	VendorID string
	Revision int
	Ceiling  float64
	Approved bool
	Phone    string
	Status   CommissionManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionManifest) IsTerminal() bool {
	switch c.Status {
	case CommissionManifestStatusCancelled:
		return true
	}
	return false
}

func (c *CommissionManifest) CanMoveTo(next CommissionManifestStatus) bool {
	switch c.Status {
	case CommissionManifestStatusPlanned:
		switch next {
		case CommissionManifestStatusScheduled, CommissionManifestStatusInProgress:
			return true
		}
		return false
	case CommissionManifestStatusScheduled:
		switch next {
		case CommissionManifestStatusInProgress, CommissionManifestStatusCancelled:
			return true
		}
		return false
	case CommissionManifestStatusInProgress:
		return next == CommissionManifestStatusCompleted || next == CommissionManifestStatusCancelled
	case CommissionManifestStatusCompleted:
		switch next {
		case CommissionManifestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionManifest) MoveTo(next CommissionManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CommissionManifest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CommissionManifest) WeightedExposure() float64 {
	return math.Round((float64(c.Revision)+float64(c.Priority))*100) / 100
}

func (c *CommissionManifest) Copy() *CommissionManifest {
	return &CommissionManifest{
		Code:     c.Code,
		Label:    c.Label,
		Priority: c.Priority,
		Ratio:    c.Ratio,
		Maximum:  c.Maximum,
		Category: c.Category,
		VendorID: c.VendorID,
		Revision: c.Revision,
		Ceiling:  c.Ceiling,
		Approved: c.Approved,
		Phone:    c.Phone,
		Status:   c.Status,
	}
}

func (c *CommissionManifest) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCommissionManifest starts a commission manifest in status planned.
func NewCommissionManifest(code string, label string) *CommissionManifest {
	return &CommissionManifest{
		Code:     code,
		Label:    label,
		Priority: 0,
		Ratio:    0.0,
		Maximum:  0.0,
		Category: "",
		VendorID: "",
		Revision: 0,
		Ceiling:  0.0,
		Approved: false,
		Phone:    "",
		Status:   CommissionManifestStatusPlanned,
	}
}

// CommissionManifestRule is a rule a commission manifest must pass. Check returns its problems, or none.
type CommissionManifestRule interface {
	Check(item *CommissionManifest) []string
}

type CommissionManifestCodePrefixRule struct {
	Prefix string
}

var _ CommissionManifestRule = (*CommissionManifestCodePrefixRule)(nil)

func (c *CommissionManifestCodePrefixRule) Check(item *CommissionManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionManifestCodeLengthRule struct {
	MaxLength int
}

var _ CommissionManifestRule = (*CommissionManifestCodeLengthRule)(nil)

func (c *CommissionManifestCodeLengthRule) Check(item *CommissionManifest) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionManifestLabelLengthRule struct {
	MaxLength int
}

var _ CommissionManifestRule = (*CommissionManifestLabelLengthRule)(nil)

func (c *CommissionManifestLabelLengthRule) Check(item *CommissionManifest) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionManifestVendorIDLengthRule struct {
	MaxLength int
}

var _ CommissionManifestRule = (*CommissionManifestVendorIDLengthRule)(nil)

func (c *CommissionManifestVendorIDLengthRule) Check(item *CommissionManifest) []string {
	size := len(item.VendorID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionManifestApprovedGuardRule struct {
	Limit int
}

var _ CommissionManifestRule = (*CommissionManifestApprovedGuardRule)(nil)

func (c *CommissionManifestApprovedGuardRule) Check(item *CommissionManifest) []string {
	if item.Approved && item.Priority > c.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while approved", item.Priority, c.Limit)}
	}
	return []string{}
}

type CommissionManifestRequiredVendorIDRule struct {
	Message string
}

var _ CommissionManifestRule = (*CommissionManifestRequiredVendorIDRule)(nil)

func (c *CommissionManifestRequiredVendorIDRule) Check(item *CommissionManifest) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionManifestValidator runs every rule of a commission manifest.
type CommissionManifestValidator struct {
	Rules []CommissionManifestRule
}

func (c *CommissionManifestValidator) Validate(item *CommissionManifest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionManifestValidator) RequireValid(item *CommissionManifest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionManifestValidator) ValidateAll(items []*CommissionManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionManifestValidator() *CommissionManifestValidator {
	return &CommissionManifestValidator{
		Rules: []CommissionManifestRule{
			&CommissionManifestCodePrefixRule{Prefix: "ACM"},
			&CommissionManifestCodeLengthRule{MaxLength: 3600},
			&CommissionManifestLabelLengthRule{MaxLength: 80},
			&CommissionManifestVendorIDLengthRule{MaxLength: 64},
			&CommissionManifestApprovedGuardRule{Limit: 32},
			&CommissionManifestRequiredVendorIDRule{Message: "commission manifest needs an entry"},
		},
	}
}

// CommissionManifestFactor is one step of the commission manifest calculation.
type CommissionManifestFactor interface {
	Describe() string
	Adjust(item *CommissionManifest, value float64) float64
}

type CapCommissionManifestAdjuster struct {
	Cap float64
}

var _ CommissionManifestFactor = (*CapCommissionManifestAdjuster)(nil)

func (c *CapCommissionManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionManifestAdjuster) Adjust(item *CommissionManifest, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCommissionManifestAdjuster struct {
	Percent float64
}

var _ CommissionManifestFactor = (*PercentCommissionManifestAdjuster)(nil)

func (p *PercentCommissionManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionManifestAdjuster) Adjust(item *CommissionManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingCommissionManifestAdjuster struct {
	Step float64
}

var _ CommissionManifestFactor = (*RoundingCommissionManifestAdjuster)(nil)

func (r *RoundingCommissionManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCommissionManifestAdjuster) Adjust(item *CommissionManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedCommissionManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionManifestFactor = (*FlaggedCommissionManifestAdjuster)(nil)

func (f *FlaggedCommissionManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionManifestAdjuster) Adjust(item *CommissionManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CategoryCommissionManifestAdjuster struct {
	Factors map[string]float64
}

var _ CommissionManifestFactor = (*CategoryCommissionManifestAdjuster)(nil)

func (c *CategoryCommissionManifestAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryCommissionManifestAdjuster) Adjust(item *CommissionManifest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CommissionManifestPriorityOffsetAdjuster struct {
	Weight float64
}

var _ CommissionManifestFactor = (*CommissionManifestPriorityOffsetAdjuster)(nil)

func (c *CommissionManifestPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", c.Weight)
}

func (c *CommissionManifestPriorityOffsetAdjuster) Adjust(item *CommissionManifest, value float64) float64 {
	return value + float64(item.Priority)*c.Weight
}

// CommissionManifestEngine runs the commission manifest steps in order and keeps a trace of each.
type CommissionManifestEngine struct {
	Steps   []CommissionManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionManifestEngine) Evaluate(item *CommissionManifest) float64 {
	current := item.WeightedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionManifestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionManifestEngine) EvaluateAll(items []*CommissionManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCommissionManifestEngine(flagsValue *flags.Registry) *CommissionManifestEngine {
	return &CommissionManifestEngine{
		Steps: []CommissionManifestFactor{
			&CapCommissionManifestAdjuster{Cap: 15496.0},
			&PercentCommissionManifestAdjuster{Percent: 11.7},
			&RoundingCommissionManifestAdjuster{Step: 0.25},
			&FlaggedCommissionManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-manifest-regional",
				Percent: -0.2,
			},
			&CategoryCommissionManifestAdjuster{Factors: map[string]float64{"retail": 0.87}},
			&CommissionManifestPriorityOffsetAdjuster{Weight: 1.15},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 40933.4,
	}
}

// CommissionManifestView how screens and exports show a commission manifest.
type CommissionManifestView struct {
	CodeText     string
	Label        string
	PriorityText string
	Ratio        string
	MaximumText  string
	Category     string
	VendorIDText string
	Revision     string
	Ceiling      string
	Approved     string
	Phone        string
	StatusLabel  string
}

func ToCommissionManifestView(item *CommissionManifest) *CommissionManifestView {
	return &CommissionManifestView{
		CodeText:     text.Truncate(item.Code, 40),
		Label:        text.Truncate(item.Label, 40),
		PriorityText: strconv.Itoa(item.Priority),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Category:     item.Category,
		VendorIDText: text.Truncate(item.VendorID, 80),
		Revision:     strconv.Itoa(item.Revision),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		Phone:        item.Phone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionManifestViews(items []*CommissionManifest) []*CommissionManifestView {
	views := []*CommissionManifestView{}
	for _, item := range items {
		views = append(views, ToCommissionManifestView(item))
	}
	return views
}

func SumCommissionManifestView(view *CommissionManifestView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedPriority) + parsedRatio + parsedMaximum, nil
}

// CommissionManifestReport totals of commission manifests by category.
type CommissionManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionManifestReport) Render() string {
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

func BuildCommissionManifestReport(title string, items []*CommissionManifest, clockValue clock.Clock) *CommissionManifestReport {
	groups := collections.GroupBy(items, func(entry *CommissionManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionManifest) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyCommissionManifest names the band a commission manifest score falls in.
func ClassifyCommissionManifest(score float64) string {
	if score < 82.8 {
		return "medium"
	}
	if score < 88.5 {
		return "critical"
	}
	if score < 97.9 {
		return "watch"
	}
	return "minimal"
}

func CommissionManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CommissionManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizeCommissionManifestCode puts a commission manifest code in its canonical CM- form.
func NormalizeCommissionManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}
