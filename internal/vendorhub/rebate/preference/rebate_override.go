package preference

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

// RebateOverrideStatus where a rebate override is in its life cycle.
type RebateOverrideStatus string

const (
	RebateOverrideStatusDraft     RebateOverrideStatus = "draft"
	RebateOverrideStatusPending   RebateOverrideStatus = "pending"
	RebateOverrideStatusActive    RebateOverrideStatus = "active"
	RebateOverrideStatusSuspended RebateOverrideStatus = "suspended"
	RebateOverrideStatusClosed    RebateOverrideStatus = "closed"
)

// RebateOverride is a rebate override. Its code is unique within a tenant.
type RebateOverride struct {
	Code      string
	Name      string
	ListPrice float64
	Version   int
	Maximum   float64
	Cost      float64
	Status    RebateOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateOverride) IsTerminal() bool {
	switch r.Status {
	case RebateOverrideStatusClosed:
		return true
	}
	return false
}

func (r *RebateOverride) CanMoveTo(next RebateOverrideStatus) bool {
	switch r.Status {
	case RebateOverrideStatusDraft:
		switch next {
		case RebateOverrideStatusClosed:
			return true
		}
		return false
	case RebateOverrideStatusPending:
		switch next {
		case RebateOverrideStatusClosed:
			return true
		}
		return false
	case RebateOverrideStatusActive:
		switch next {
		case RebateOverrideStatusSuspended:
			return true
		}
		return false
	case RebateOverrideStatusSuspended:
		switch next {
		case RebateOverrideStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RebateOverride) MoveTo(next RebateOverrideStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate override %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RebateOverride) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *RebateOverride) ProjectedLoad() float64 {
	return math.Round((r.ListPrice+r.Maximum)*100) / 100
}

func (r *RebateOverride) Copy() *RebateOverride {
	return &RebateOverride{
		Code:      r.Code,
		Name:      r.Name,
		ListPrice: r.ListPrice,
		Version:   r.Version,
		Maximum:   r.Maximum,
		Cost:      r.Cost,
		Status:    r.Status,
	}
}

func (r *RebateOverride) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebateOverride starts a rebate override in status draft.
func NewRebateOverride(code string, name string) *RebateOverride {
	return &RebateOverride{
		Code:      code,
		Name:      name,
		ListPrice: 0.0,
		Version:   0,
		Maximum:   0.0,
		Cost:      0.0,
		Status:    RebateOverrideStatusDraft,
	}
}

// RebateOverrideFactor is one step of the rebate override calculation.
type RebateOverrideFactor interface {
	Describe() string
	Adjust(item *RebateOverride, value float64) float64
}

type MinimumRebateOverrideAdjuster struct {
	Minimum float64
}

var _ RebateOverrideFactor = (*MinimumRebateOverrideAdjuster)(nil)

func (m *MinimumRebateOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateOverrideAdjuster) Adjust(item *RebateOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RebateOverrideVersionOffsetAdjuster struct {
	Weight float64
}

var _ RebateOverrideFactor = (*RebateOverrideVersionOffsetAdjuster)(nil)

func (r *RebateOverrideVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", r.Weight)
}

func (r *RebateOverrideVersionOffsetAdjuster) Adjust(item *RebateOverride, value float64) float64 {
	return value + float64(item.Version)*r.Weight
}

type CapRebateOverrideAdjuster struct {
	Cap float64
}

var _ RebateOverrideFactor = (*CapRebateOverrideAdjuster)(nil)

func (c *CapRebateOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateOverrideAdjuster) Adjust(item *RebateOverride, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRebateOverrideAdjuster struct {
	Step float64
}

var _ RebateOverrideFactor = (*RoundingRebateOverrideAdjuster)(nil)

func (r *RoundingRebateOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateOverrideAdjuster) Adjust(item *RebateOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RebateOverrideEngine runs the rebate override steps in order and keeps a trace of each.
type RebateOverrideEngine struct {
	Steps   []RebateOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateOverrideEngine) Compute(item *RebateOverride) float64 {
	current := item.ProjectedLoad()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateOverrideEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateOverrideEngine) EvaluateAll(items []*RebateOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRebateOverrideEngine() *RebateOverrideEngine {
	return &RebateOverrideEngine{
		Steps: []RebateOverrideFactor{
			&MinimumRebateOverrideAdjuster{Minimum: 19.5},
			&RebateOverrideVersionOffsetAdjuster{Weight: 0.46},
			&CapRebateOverrideAdjuster{Cap: 41814.0},
			&RoundingRebateOverrideAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 2931.3,
	}
}

// RebateOverrideView how screens and exports show a rebate override.
type RebateOverrideView struct {
	Code          string
	Name          string
	ListPriceText string
	VersionText   string
	Maximum       string
	Cost          string
	StatusLabel   string
}

func ToRebateOverrideView(item *RebateOverride) *RebateOverrideView {
	return &RebateOverrideView{
		Code:          text.Truncate(item.Code, 80),
		Name:          item.Name,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		VersionText:   strconv.Itoa(item.Version),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRebateOverrideViews(items []*RebateOverride) []*RebateOverrideView {
	views := []*RebateOverrideView{}
	for _, item := range items {
		views = append(views, ToRebateOverrideView(item))
	}
	return views
}

func SumRebateOverrideView(view *RebateOverrideView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedListPrice + float64(parsedVersion) + parsedMaximum, nil
}

// RebateOverrideReport totals of rebate overrides by name.
type RebateOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateOverrideReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateOverrideReport(title string, items []*RebateOverride, clockValue clock.Clock) *RebateOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &RebateOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeRebateOverride runs the default retry policy against a probe that succeeds late.
func ProbeRebateOverride() int {
	policy := retry.DefaultPolicy("rebate-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeRebateOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// RebateOverrideBudgetFit counts how many amounts fit in a budget of 84580.0, in order.
func RebateOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84580.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
