package assignment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackRollupStatus where a chargeback rollup is in its life cycle.
type ChargebackRollupStatus string

const (
	ChargebackRollupStatusProposed  ChargebackRollupStatus = "proposed"
	ChargebackRollupStatusApproved  ChargebackRollupStatus = "approved"
	ChargebackRollupStatusRejected  ChargebackRollupStatus = "rejected"
	ChargebackRollupStatusWithdrawn ChargebackRollupStatus = "withdrawn"
)

// ChargebackRollup is a chargeback rollup. Its code is unique within a tenant.
type ChargebackRollup struct {
	Code       string
	Label      string
	Attributes map[string]string
	Ceiling    float64
	Attempts   int
	Discount   float64
	Tags       []string
	GraceDays  int
	Region     string
	ExpiresAt  int
	VendorID   string
	Status     ChargebackRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackRollup) IsTerminal() bool {
	switch c.Status {
	case ChargebackRollupStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChargebackRollup) CanMoveTo(next ChargebackRollupStatus) bool {
	switch c.Status {
	case ChargebackRollupStatusProposed:
		switch next {
		case ChargebackRollupStatusRejected:
			return true
		}
		return false
	case ChargebackRollupStatusApproved:
		switch next {
		case ChargebackRollupStatusWithdrawn:
			return true
		}
		return false
	case ChargebackRollupStatusRejected:
		return next == ChargebackRollupStatusWithdrawn
	}
	return false
}

func (c *ChargebackRollup) MoveTo(next ChargebackRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackRollup) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *ChargebackRollup) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *ChargebackRollup) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ChargebackRollup) NetExposure() float64 {
	return math.Round((float64(c.Attempts)+c.Ceiling)*100) / 100
}

func (c *ChargebackRollup) Copy() *ChargebackRollup {
	return &ChargebackRollup{
		Code:       c.Code,
		Label:      c.Label,
		Attributes: c.Attributes,
		Ceiling:    c.Ceiling,
		Attempts:   c.Attempts,
		Discount:   c.Discount,
		Tags:       c.Tags,
		GraceDays:  c.GraceDays,
		Region:     c.Region,
		ExpiresAt:  c.ExpiresAt,
		VendorID:   c.VendorID,
		Status:     c.Status,
	}
}

func (c *ChargebackRollup) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewChargebackRollup starts a chargeback rollup in status proposed.
func NewChargebackRollup(code string, label string) *ChargebackRollup {
	return &ChargebackRollup{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		Ceiling:    0.0,
		Attempts:   0,
		Discount:   0.0,
		Tags:       []string{},
		GraceDays:  0,
		Region:     "",
		ExpiresAt:  0,
		VendorID:   "",
		Status:     ChargebackRollupStatusProposed,
	}
}

// ChargebackRollupRule is a rule a chargeback rollup must pass. Check returns its problems, or none.
type ChargebackRollupRule interface {
	Check(item *ChargebackRollup) []string
}

type ChargebackRollupCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackRollupRule = (*ChargebackRollupCeilingRangeRule)(nil)

func (c *ChargebackRollupCeilingRangeRule) Check(item *ChargebackRollup) []string {
	value := item.Ceiling
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackRollupRequiredLabelRule struct {
	Message string
}

var _ ChargebackRollupRule = (*ChargebackRollupRequiredLabelRule)(nil)

func (c *ChargebackRollupRequiredLabelRule) Check(item *ChargebackRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackRollupVendorIDLengthRule struct {
	MaxLength int
}

var _ ChargebackRollupRule = (*ChargebackRollupVendorIDLengthRule)(nil)

func (c *ChargebackRollupVendorIDLengthRule) Check(item *ChargebackRollup) []string {
	size := len(item.VendorID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackRollupRequiredVendorIDRule struct {
	Message string
}

var _ ChargebackRollupRule = (*ChargebackRollupRequiredVendorIDRule)(nil)

func (c *ChargebackRollupRequiredVendorIDRule) Check(item *ChargebackRollup) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackRollupRequiredCodeRule struct {
	Message string
}

var _ ChargebackRollupRule = (*ChargebackRollupRequiredCodeRule)(nil)

func (c *ChargebackRollupRequiredCodeRule) Check(item *ChargebackRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChargebackRollupValidator runs every rule of a chargeback rollup.
type ChargebackRollupValidator struct {
	Rules []ChargebackRollupRule
}

func (c *ChargebackRollupValidator) Validate(item *ChargebackRollup) []string {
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

func (c *ChargebackRollupValidator) RequireValid(item *ChargebackRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackRollupValidator) ValidateAll(items []*ChargebackRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackRollupValidator() *ChargebackRollupValidator {
	return &ChargebackRollupValidator{
		Rules: []ChargebackRollupRule{
			&ChargebackRollupCeilingRangeRule{Min: 5.6, Max: 978.7},
			&ChargebackRollupRequiredLabelRule{Message: "chargeback rollup needs an entry"},
			&ChargebackRollupVendorIDLengthRule{MaxLength: 64},
			&ChargebackRollupRequiredVendorIDRule{Message: "chargeback rollup needs this field"},
			&ChargebackRollupRequiredCodeRule{Message: "chargeback rollup needs an entry"},
		},
	}
}

// ChargebackRollupModifier is one step of the chargeback rollup calculation.
type ChargebackRollupModifier interface {
	Describe() string
	Adjust(item *ChargebackRollup, value float64) float64
}

type CapChargebackRollupAdjuster struct {
	Cap float64
}

var _ ChargebackRollupModifier = (*CapChargebackRollupAdjuster)(nil)

func (c *CapChargebackRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackRollupAdjuster) Adjust(item *ChargebackRollup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingChargebackRollupAdjuster struct {
	Step float64
}

var _ ChargebackRollupModifier = (*RoundingChargebackRollupAdjuster)(nil)

func (r *RoundingChargebackRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackRollupAdjuster) Adjust(item *ChargebackRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ChargebackRollupDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackRollupModifier = (*ChargebackRollupDiscountOffsetAdjuster)(nil)

func (c *ChargebackRollupDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *ChargebackRollupDiscountOffsetAdjuster) Adjust(item *ChargebackRollup, value float64) float64 {
	return value + item.Discount*c.Weight
}

type FlaggedChargebackRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackRollupModifier = (*FlaggedChargebackRollupAdjuster)(nil)

func (f *FlaggedChargebackRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackRollupAdjuster) Adjust(item *ChargebackRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumChargebackRollupAdjuster struct {
	Minimum float64
}

var _ ChargebackRollupModifier = (*MinimumChargebackRollupAdjuster)(nil)

func (m *MinimumChargebackRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackRollupAdjuster) Adjust(item *ChargebackRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ChargebackRollupEngine runs the chargeback rollup steps in order and keeps a trace of each.
type ChargebackRollupEngine struct {
	Steps   []ChargebackRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackRollupEngine) Run(item *ChargebackRollup) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ChargebackRollupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackRollupEngine) EvaluateAll(items []*ChargebackRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChargebackRollupEngine(flagsValue *flags.Registry) *ChargebackRollupEngine {
	return &ChargebackRollupEngine{
		Steps: []ChargebackRollupModifier{
			&CapChargebackRollupAdjuster{Cap: 46423.0},
			&RoundingChargebackRollupAdjuster{Step: 5.0},
			&ChargebackRollupDiscountOffsetAdjuster{Weight: 1.99},
			&FlaggedChargebackRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-rollup-batched",
				Percent: -0.1,
			},
			&MinimumChargebackRollupAdjuster{Minimum: 26.4},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 93761.1,
	}
}

// ChargebackRollupView how screens and exports show a chargeback rollup.
type ChargebackRollupView struct {
	Code        string
	LabelText   string
	Ceiling     string
	Attempts    string
	Discount    string
	GraceDays   string
	RegionText  string
	ExpiresAt   string
	VendorID    string
	StatusLabel string
}

func ToChargebackRollupView(item *ChargebackRollup) *ChargebackRollupView {
	return &ChargebackRollupView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 80),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		RegionText:  text.Truncate(item.Region, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		VendorID:    item.VendorID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackRollupViews(items []*ChargebackRollup) []*ChargebackRollupView {
	views := []*ChargebackRollupView{}
	for _, item := range items {
		views = append(views, ToChargebackRollupView(item))
	}
	return views
}

func SumChargebackRollupView(view *ChargebackRollupView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedCeiling + float64(parsedAttempts) + parsedDiscount, nil
}

// ChargebackRollupReport totals of chargeback rollups by region.
type ChargebackRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackRollupReport) Render() string {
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

func BuildChargebackRollupReport(title string, items []*ChargebackRollup, clockValue clock.Clock) *ChargebackRollupReport {
	groups := collections.GroupBy(items, func(entry *ChargebackRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChargebackRollup) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ChargebackRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeChargebackRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ChargebackRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChargebackRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
