package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackClearanceAssignmentStatus where a fallback clearance assignment is in its life cycle.
type FallbackClearanceAssignmentStatus string

const (
	FallbackClearanceAssignmentStatusRequested FallbackClearanceAssignmentStatus = "requested"
	FallbackClearanceAssignmentStatusGranted   FallbackClearanceAssignmentStatus = "granted"
	FallbackClearanceAssignmentStatusRevoked   FallbackClearanceAssignmentStatus = "revoked"
	FallbackClearanceAssignmentStatusExpired   FallbackClearanceAssignmentStatus = "expired"
)

// FallbackClearanceAssignment is a fallback clearance assignment. Its code is unique within a tenant.
type FallbackClearanceAssignment struct {
	Code       string
	Name       string
	Discount   float64
	FloorValue float64
	Approved   bool
	Status     FallbackClearanceAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackClearanceAssignment) IsTerminal() bool {
	switch f.Status {
	case FallbackClearanceAssignmentStatusExpired:
		return true
	}
	return false
}

func (f *FallbackClearanceAssignment) CanMoveTo(next FallbackClearanceAssignmentStatus) bool {
	switch f.Status {
	case FallbackClearanceAssignmentStatusRequested:
		switch next {
		case FallbackClearanceAssignmentStatusGranted, FallbackClearanceAssignmentStatusRevoked:
			return true
		}
		return false
	case FallbackClearanceAssignmentStatusGranted:
		return next == FallbackClearanceAssignmentStatusRevoked || next == FallbackClearanceAssignmentStatusExpired
	case FallbackClearanceAssignmentStatusRevoked:
		switch next {
		case FallbackClearanceAssignmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackClearanceAssignment) MoveTo(next FallbackClearanceAssignmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback clearance assignment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackClearanceAssignment) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FallbackClearanceAssignment) NetTotal() float64 {
	return math.Round((f.Discount+f.FloorValue)*100) / 100
}

func (f *FallbackClearanceAssignment) Copy() *FallbackClearanceAssignment {
	return &FallbackClearanceAssignment{
		Code:       f.Code,
		Name:       f.Name,
		Discount:   f.Discount,
		FloorValue: f.FloorValue,
		Approved:   f.Approved,
		Status:     f.Status,
	}
}

func (f *FallbackClearanceAssignment) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackClearanceAssignment starts a fallback clearance assignment in status requested.
func NewFallbackClearanceAssignment(code string, name string) *FallbackClearanceAssignment {
	return &FallbackClearanceAssignment{
		Code:       code,
		Name:       name,
		Discount:   0.0,
		FloorValue: 0.0,
		Approved:   false,
		Status:     FallbackClearanceAssignmentStatusRequested,
	}
}

// FallbackClearanceAssignmentRule is a rule a fallback clearance assignment must pass. Check returns its
// problems, or none.
type FallbackClearanceAssignmentRule interface {
	Check(item *FallbackClearanceAssignment) []string
}

type FallbackClearanceAssignmentCodePrefixRule struct {
	Prefix string
}

var _ FallbackClearanceAssignmentRule = (*FallbackClearanceAssignmentCodePrefixRule)(nil)

func (f *FallbackClearanceAssignmentCodePrefixRule) Check(item *FallbackClearanceAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackClearanceAssignmentNameLengthRule struct {
	MaxLength int
}

var _ FallbackClearanceAssignmentRule = (*FallbackClearanceAssignmentNameLengthRule)(nil)

func (f *FallbackClearanceAssignmentNameLengthRule) Check(item *FallbackClearanceAssignment) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackClearanceAssignmentApprovedGuardRule struct {
	Limit float64
}

var _ FallbackClearanceAssignmentRule = (*FallbackClearanceAssignmentApprovedGuardRule)(nil)

func (f *FallbackClearanceAssignmentApprovedGuardRule) Check(item *FallbackClearanceAssignment) []string {
	if item.Approved && item.Discount > f.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while approved", item.Discount, f.Limit)}
	}
	return []string{}
}

type FallbackClearanceAssignmentAllowedNameRule struct {
	Allowed []string
}

var _ FallbackClearanceAssignmentRule = (*FallbackClearanceAssignmentAllowedNameRule)(nil)

func (f *FallbackClearanceAssignmentAllowedNameRule) Check(item *FallbackClearanceAssignment) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

// FallbackClearanceAssignmentValidator runs every rule of a fallback clearance assignment.
type FallbackClearanceAssignmentValidator struct {
	Rules []FallbackClearanceAssignmentRule
}

func (f *FallbackClearanceAssignmentValidator) Validate(item *FallbackClearanceAssignment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackClearanceAssignmentValidator) RequireValid(item *FallbackClearanceAssignment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackClearanceAssignmentValidator) ValidateAll(items []*FallbackClearanceAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackClearanceAssignmentValidator() *FallbackClearanceAssignmentValidator {
	return &FallbackClearanceAssignmentValidator{
		Rules: []FallbackClearanceAssignmentRule{
			&FallbackClearanceAssignmentCodePrefixRule{Prefix: "ACM"},
			&FallbackClearanceAssignmentNameLengthRule{MaxLength: 32},
			&FallbackClearanceAssignmentApprovedGuardRule{Limit: 1.0},
			&FallbackClearanceAssignmentAllowedNameRule{Allowed: []string{"fallback", "tiered", "weighted"}},
		},
	}
}

// FallbackClearanceAssignmentAdjuster is one step of the fallback clearance assignment calculation.
type FallbackClearanceAssignmentAdjuster interface {
	Describe() string
	Adjust(item *FallbackClearanceAssignment, value float64) float64
}

type NameFallbackClearanceAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ FallbackClearanceAssignmentAdjuster = (*NameFallbackClearanceAssignmentAdjuster)(nil)

func (n *NameFallbackClearanceAssignmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameFallbackClearanceAssignmentAdjuster) Adjust(item *FallbackClearanceAssignment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapFallbackClearanceAssignmentAdjuster struct {
	Cap float64
}

var _ FallbackClearanceAssignmentAdjuster = (*CapFallbackClearanceAssignmentAdjuster)(nil)

func (c *CapFallbackClearanceAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackClearanceAssignmentAdjuster) Adjust(item *FallbackClearanceAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumFallbackClearanceAssignmentAdjuster struct {
	Minimum float64
}

var _ FallbackClearanceAssignmentAdjuster = (*MinimumFallbackClearanceAssignmentAdjuster)(nil)

func (m *MinimumFallbackClearanceAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackClearanceAssignmentAdjuster) Adjust(item *FallbackClearanceAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FallbackClearanceAssignmentDiscountOffsetAdjuster struct {
	Weight float64
}

var _ FallbackClearanceAssignmentAdjuster = (*FallbackClearanceAssignmentDiscountOffsetAdjuster)(nil)

func (f *FallbackClearanceAssignmentDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", f.Weight)
}

func (f *FallbackClearanceAssignmentDiscountOffsetAdjuster) Adjust(item *FallbackClearanceAssignment, value float64) float64 {
	return value + item.Discount*f.Weight
}

type FlaggedFallbackClearanceAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackClearanceAssignmentAdjuster = (*FlaggedFallbackClearanceAssignmentAdjuster)(nil)

func (f *FlaggedFallbackClearanceAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackClearanceAssignmentAdjuster) Adjust(item *FallbackClearanceAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFallbackClearanceAssignmentAdjuster struct {
	Step float64
}

var _ FallbackClearanceAssignmentAdjuster = (*RoundingFallbackClearanceAssignmentAdjuster)(nil)

func (r *RoundingFallbackClearanceAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackClearanceAssignmentAdjuster) Adjust(item *FallbackClearanceAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FallbackClearanceAssignmentEngine runs the fallback clearance assignment steps in order and keeps a trace
// of each.
type FallbackClearanceAssignmentEngine struct {
	Steps   []FallbackClearanceAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackClearanceAssignmentEngine) Run(item *FallbackClearanceAssignment) float64 {
	current := item.NetTotal()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackClearanceAssignmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackClearanceAssignmentEngine) EvaluateAll(items []*FallbackClearanceAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackClearanceAssignmentEngine(flagsValue *flags.Registry) *FallbackClearanceAssignmentEngine {
	return &FallbackClearanceAssignmentEngine{
		Steps: []FallbackClearanceAssignmentAdjuster{
			&NameFallbackClearanceAssignmentAdjuster{
				Factors: map[string]float64{"east": 1.36, "north": 1.26, "south": 1.19},
			},
			&CapFallbackClearanceAssignmentAdjuster{Cap: 10246.0},
			&MinimumFallbackClearanceAssignmentAdjuster{Minimum: 41.5},
			&FallbackClearanceAssignmentDiscountOffsetAdjuster{Weight: 0.57},
			&FlaggedFallbackClearanceAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-clearance-assignment-pending",
				Percent: 7.4,
			},
			&RoundingFallbackClearanceAssignmentAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 88533.9,
	}
}

// FallbackClearanceAssignmentView how screens and exports show a fallback clearance assignment.
type FallbackClearanceAssignmentView struct {
	Code         string
	Name         string
	DiscountText string
	FloorValue   string
	Approved     string
	StatusLabel  string
}

func ToFallbackClearanceAssignmentView(item *FallbackClearanceAssignment) *FallbackClearanceAssignmentView {
	return &FallbackClearanceAssignmentView{
		Code:         item.Code,
		Name:         item.Name,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackClearanceAssignmentViews(items []*FallbackClearanceAssignment) []*FallbackClearanceAssignmentView {
	views := []*FallbackClearanceAssignmentView{}
	for _, item := range items {
		views = append(views, ToFallbackClearanceAssignmentView(item))
	}
	return views
}

func SumFallbackClearanceAssignmentView(view *FallbackClearanceAssignmentView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedDiscount + parsedFloorValue, nil
}

// FallbackClearanceAssignmentReport totals of fallback clearance assignments by name.
type FallbackClearanceAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackClearanceAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackClearanceAssignmentReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackClearanceAssignmentReport(title string, items []*FallbackClearanceAssignment, clockValue clock.Clock) *FallbackClearanceAssignmentReport {
	groups := collections.GroupBy(items, func(entry *FallbackClearanceAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackClearanceAssignment) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackClearanceAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeFallbackClearanceAssignment runs the default retry policy against a probe that succeeds late.
func ProbeFallbackClearanceAssignment() int {
	policy := retry.DefaultPolicy("fallback-clearance-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackClearanceAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeFallbackClearanceAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FallbackClearanceAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
