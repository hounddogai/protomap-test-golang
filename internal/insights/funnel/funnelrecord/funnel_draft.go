package funnelrecord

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

// FunnelDraftStatus where a funnel draft is in its life cycle.
type FunnelDraftStatus string

const (
	FunnelDraftStatusProposed  FunnelDraftStatus = "proposed"
	FunnelDraftStatusApproved  FunnelDraftStatus = "approved"
	FunnelDraftStatusRejected  FunnelDraftStatus = "rejected"
	FunnelDraftStatusWithdrawn FunnelDraftStatus = "withdrawn"
)

// FunnelDraft is a funnel draft. Its code is unique within a tenant.
type FunnelDraft struct {
	Code       string
	Name       string
	Priority   int
	Region     string
	MarginRate float64
	Status     FunnelDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelDraft) IsTerminal() bool {
	switch f.Status {
	case FunnelDraftStatusWithdrawn:
		return true
	}
	return false
}

func (f *FunnelDraft) CanMoveTo(next FunnelDraftStatus) bool {
	switch f.Status {
	case FunnelDraftStatusProposed:
		return next == FunnelDraftStatusRejected
	case FunnelDraftStatusApproved:
		switch next {
		case FunnelDraftStatusRejected:
			return true
		}
		return false
	case FunnelDraftStatusRejected:
		switch next {
		case FunnelDraftStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelDraft) MoveTo(next FunnelDraftStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel draft %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelDraft) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FunnelDraft) EffectiveExposure() float64 {
	return math.Round((float64(f.Priority)-f.MarginRate)*100) / 100
}

func (f *FunnelDraft) Copy() *FunnelDraft {
	return &FunnelDraft{
		Code:       f.Code,
		Name:       f.Name,
		Priority:   f.Priority,
		Region:     f.Region,
		MarginRate: f.MarginRate,
		Status:     f.Status,
	}
}

func (f *FunnelDraft) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFunnelDraft starts a funnel draft in status proposed.
func NewFunnelDraft(code string, name string) *FunnelDraft {
	return &FunnelDraft{
		Code:       code,
		Name:       name,
		Priority:   0,
		Region:     "",
		MarginRate: 0.0,
		Status:     FunnelDraftStatusProposed,
	}
}

// FunnelDraftRule is a rule a funnel draft must pass. Check returns its problems, or none.
type FunnelDraftRule interface {
	Check(item *FunnelDraft) []string
}

type FunnelDraftNameLengthRule struct {
	MaxLength int
}

var _ FunnelDraftRule = (*FunnelDraftNameLengthRule)(nil)

func (f *FunnelDraftNameLengthRule) Check(item *FunnelDraft) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelDraftCodePrefixRule struct {
	Prefix string
}

var _ FunnelDraftRule = (*FunnelDraftCodePrefixRule)(nil)

func (f *FunnelDraftCodePrefixRule) Check(item *FunnelDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelDraftRequiredCodeRule struct {
	Message string
}

var _ FunnelDraftRule = (*FunnelDraftRequiredCodeRule)(nil)

func (f *FunnelDraftRequiredCodeRule) Check(item *FunnelDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelDraftRegionLengthRule struct {
	MaxLength int
}

var _ FunnelDraftRule = (*FunnelDraftRegionLengthRule)(nil)

func (f *FunnelDraftRegionLengthRule) Check(item *FunnelDraft) []string {
	size := len(item.Region)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FunnelDraftValidator runs every rule of a funnel draft.
type FunnelDraftValidator struct {
	Rules []FunnelDraftRule
}

func (f *FunnelDraftValidator) Validate(item *FunnelDraft) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelDraftValidator) RequireValid(item *FunnelDraft) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelDraftValidator) ValidateAll(items []*FunnelDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelDraftValidator() *FunnelDraftValidator {
	return &FunnelDraftValidator{
		Rules: []FunnelDraftRule{
			&FunnelDraftNameLengthRule{MaxLength: 32},
			&FunnelDraftCodePrefixRule{Prefix: "Q"},
			&FunnelDraftRequiredCodeRule{Message: "funnel draft needs a value"},
			&FunnelDraftRegionLengthRule{MaxLength: 86400},
		},
	}
}

// FunnelDraftModifier is one step of the funnel draft calculation.
type FunnelDraftModifier interface {
	Describe() string
	Adjust(item *FunnelDraft, value float64) float64
}

type RoundingFunnelDraftAdjuster struct {
	Step float64
}

var _ FunnelDraftModifier = (*RoundingFunnelDraftAdjuster)(nil)

func (r *RoundingFunnelDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFunnelDraftAdjuster) Adjust(item *FunnelDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapFunnelDraftAdjuster struct {
	Cap float64
}

var _ FunnelDraftModifier = (*CapFunnelDraftAdjuster)(nil)

func (c *CapFunnelDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFunnelDraftAdjuster) Adjust(item *FunnelDraft, value float64) float64 {
	return min(value, c.Cap)
}

type FunnelDraftPriorityOffsetAdjuster struct {
	Weight float64
}

var _ FunnelDraftModifier = (*FunnelDraftPriorityOffsetAdjuster)(nil)

func (f *FunnelDraftPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", f.Weight)
}

func (f *FunnelDraftPriorityOffsetAdjuster) Adjust(item *FunnelDraft, value float64) float64 {
	return value + float64(item.Priority)*f.Weight
}

type RegionFunnelDraftAdjuster struct {
	Factors map[string]float64
}

var _ FunnelDraftModifier = (*RegionFunnelDraftAdjuster)(nil)

func (r *RegionFunnelDraftAdjuster) Describe() string {
	return "by region"
}

func (r *RegionFunnelDraftAdjuster) Adjust(item *FunnelDraft, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentFunnelDraftAdjuster struct {
	Percent float64
}

var _ FunnelDraftModifier = (*PercentFunnelDraftAdjuster)(nil)

func (p *PercentFunnelDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelDraftAdjuster) Adjust(item *FunnelDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FunnelDraftEngine runs the funnel draft steps in order and keeps a trace of each.
type FunnelDraftEngine struct {
	Steps   []FunnelDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelDraftEngine) Compute(item *FunnelDraft) float64 {
	current := item.EffectiveExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelDraftEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelDraftEngine) EvaluateAll(items []*FunnelDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFunnelDraftEngine() *FunnelDraftEngine {
	return &FunnelDraftEngine{
		Steps: []FunnelDraftModifier{
			&RoundingFunnelDraftAdjuster{Step: 0.5},
			&CapFunnelDraftAdjuster{Cap: 31095.0},
			&FunnelDraftPriorityOffsetAdjuster{Weight: 1.59},
			&RegionFunnelDraftAdjuster{Factors: map[string]float64{"east": 1.04, "south": 1.34}},
			&PercentFunnelDraftAdjuster{Percent: -15.5},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 34581.1,
	}
}

// FunnelDraftView how screens and exports show a funnel draft.
type FunnelDraftView struct {
	Code        string
	Name        string
	Priority    string
	RegionText  string
	MarginRate  string
	StatusLabel string
}

func ToFunnelDraftView(item *FunnelDraft) *FunnelDraftView {
	return &FunnelDraftView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 64),
		Priority:    strconv.Itoa(item.Priority),
		RegionText:  text.Truncate(item.Region, 120),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelDraftViews(items []*FunnelDraft) []*FunnelDraftView {
	views := []*FunnelDraftView{}
	for _, item := range items {
		views = append(views, ToFunnelDraftView(item))
	}
	return views
}

func SumFunnelDraftView(view *FunnelDraftView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedPriority) + parsedMarginRate, nil
}

// FunnelDraftReport totals of funnel drafts by region.
type FunnelDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelDraftReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"region", "count", "total", "share"})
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

func BuildFunnelDraftReport(title string, items []*FunnelDraft, clockValue clock.Clock) *FunnelDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &FunnelDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func FunnelDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// FunnelDraftBudgetFit counts how many amounts fit in a budget of 55081.0, in order.
func FunnelDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55081.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFunnelDraft names the band a funnel draft score falls in.
func ClassifyFunnelDraft(score float64) string {
	if score < 13.0 {
		return "watch"
	}
	if score < 98.3 {
		return "low"
	}
	return "critical"
}
