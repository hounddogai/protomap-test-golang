package review

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveTransferAllocationStatus where a adaptive transfer allocation is in its life cycle.
type AdaptiveTransferAllocationStatus string

const (
	AdaptiveTransferAllocationStatusProposed  AdaptiveTransferAllocationStatus = "proposed"
	AdaptiveTransferAllocationStatusApproved  AdaptiveTransferAllocationStatus = "approved"
	AdaptiveTransferAllocationStatusRejected  AdaptiveTransferAllocationStatus = "rejected"
	AdaptiveTransferAllocationStatusWithdrawn AdaptiveTransferAllocationStatus = "withdrawn"
)

// AdaptiveTransferAllocation is a adaptive transfer allocation. Its code is unique within a tenant.
type AdaptiveTransferAllocation struct {
	Code         string
	Name         string
	Sequence     int
	LeadTimeDays int
	Minimum      float64
	MarginRate   float64
	Visible      bool
	Source       string
	Status       AdaptiveTransferAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveTransferAllocation) IsTerminal() bool {
	switch a.Status {
	case AdaptiveTransferAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptiveTransferAllocation) CanMoveTo(next AdaptiveTransferAllocationStatus) bool {
	switch a.Status {
	case AdaptiveTransferAllocationStatusProposed:
		switch next {
		case AdaptiveTransferAllocationStatusRejected, AdaptiveTransferAllocationStatusWithdrawn:
			return true
		}
		return false
	case AdaptiveTransferAllocationStatusApproved:
		return next == AdaptiveTransferAllocationStatusRejected || next == AdaptiveTransferAllocationStatusWithdrawn
	case AdaptiveTransferAllocationStatusRejected:
		return next == AdaptiveTransferAllocationStatusWithdrawn
	}
	return false
}

func (a *AdaptiveTransferAllocation) MoveTo(next AdaptiveTransferAllocationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive transfer allocation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveTransferAllocation) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AdaptiveTransferAllocation) ProjectedTotal() float64 {
	return math.Round((float64(a.Sequence)+float64(a.LeadTimeDays))*100) / 100
}

func (a *AdaptiveTransferAllocation) Copy() *AdaptiveTransferAllocation {
	return &AdaptiveTransferAllocation{
		Code:         a.Code,
		Name:         a.Name,
		Sequence:     a.Sequence,
		LeadTimeDays: a.LeadTimeDays,
		Minimum:      a.Minimum,
		MarginRate:   a.MarginRate,
		Visible:      a.Visible,
		Source:       a.Source,
		Status:       a.Status,
	}
}

func (a *AdaptiveTransferAllocation) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAdaptiveTransferAllocation starts a adaptive transfer allocation in status proposed.
func NewAdaptiveTransferAllocation(code string, name string) *AdaptiveTransferAllocation {
	return &AdaptiveTransferAllocation{
		Code:         code,
		Name:         name,
		Sequence:     0,
		LeadTimeDays: 0,
		Minimum:      0.0,
		MarginRate:   0.0,
		Visible:      false,
		Source:       "",
		Status:       AdaptiveTransferAllocationStatusProposed,
	}
}

// AdaptiveTransferAllocationStore keeps adaptive transfer allocations by code.
type AdaptiveTransferAllocationStore interface {
	Find(code string) (*AdaptiveTransferAllocation, bool)
	Save(item *AdaptiveTransferAllocation)
	Remove(code string) bool
	List() []*AdaptiveTransferAllocation
}

// MemoryAdaptiveTransferAllocationStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveTransferAllocationStore struct {
	Items map[string]*AdaptiveTransferAllocation
	Order []string
}

var _ AdaptiveTransferAllocationStore = (*MemoryAdaptiveTransferAllocationStore)(nil)

func (m *MemoryAdaptiveTransferAllocationStore) Find(code string) (*AdaptiveTransferAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveTransferAllocationStore) Save(item *AdaptiveTransferAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveTransferAllocationStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryAdaptiveTransferAllocationStore) List() []*AdaptiveTransferAllocation {
	out := []*AdaptiveTransferAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveTransferAllocationStore() AdaptiveTransferAllocationStore {
	return &MemoryAdaptiveTransferAllocationStore{
		Items: map[string]*AdaptiveTransferAllocation{},
		Order: []string{},
	}
}

// CachedAdaptiveTransferAllocationStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveTransferAllocationStore struct {
	Inner  AdaptiveTransferAllocationStore
	Cache  *cache.TTLCache[*AdaptiveTransferAllocation]
	Hits   int
	Misses int
}

var _ AdaptiveTransferAllocationStore = (*CachedAdaptiveTransferAllocationStore)(nil)

func (c *CachedAdaptiveTransferAllocationStore) Find(code string) (*AdaptiveTransferAllocation, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedAdaptiveTransferAllocationStore) Save(item *AdaptiveTransferAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveTransferAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveTransferAllocationStore) List() []*AdaptiveTransferAllocation {
	return c.Inner.List()
}

func NewCachedAdaptiveTransferAllocationStore(inner AdaptiveTransferAllocationStore, ttl int, clockValue clock.Clock) AdaptiveTransferAllocationStore {
	return &CachedAdaptiveTransferAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveTransferAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveTransferAllocationQuery selects adaptive transfer allocations. Empty fields match all.
type AdaptiveTransferAllocationQuery struct {
	Source     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (a *AdaptiveTransferAllocationQuery) Matches(item *AdaptiveTransferAllocation) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.Minimum < a.MinMinimum {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveTransferAllocationQuery) Apply(items []*AdaptiveTransferAllocation) []*AdaptiveTransferAllocation {
	matched := collections.Filter(items, func(candidate *AdaptiveTransferAllocation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveTransferAllocations(store AdaptiveTransferAllocationStore, query *AdaptiveTransferAllocationQuery) []*AdaptiveTransferAllocation {
	return query.Apply(store.List())
}

// AdaptiveTransferAllocationFactor is one step of the adaptive transfer allocation calculation.
type AdaptiveTransferAllocationFactor interface {
	Describe() string
	Adjust(item *AdaptiveTransferAllocation, value float64) float64
}

type TieredAdaptiveTransferAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveTransferAllocationFactor = (*TieredAdaptiveTransferAllocationAdjuster)(nil)

func (tataa *TieredAdaptiveTransferAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tataa.Bounds))
}

func (tataa *TieredAdaptiveTransferAllocationAdjuster) Adjust(item *AdaptiveTransferAllocation, value float64) float64 {
	for index := range len(tataa.Bounds) {
		if value <= tataa.Bounds[index] && index < len(tataa.Rates) {
			return value * tataa.Rates[index]
		}
	}
	return value
}

type AdaptiveTransferAllocationMinimumOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveTransferAllocationFactor = (*AdaptiveTransferAllocationMinimumOffsetAdjuster)(nil)

func (a *AdaptiveTransferAllocationMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", a.Weight)
}

func (a *AdaptiveTransferAllocationMinimumOffsetAdjuster) Adjust(item *AdaptiveTransferAllocation, value float64) float64 {
	return value + item.Minimum*a.Weight
}

type CapAdaptiveTransferAllocationAdjuster struct {
	Cap float64
}

var _ AdaptiveTransferAllocationFactor = (*CapAdaptiveTransferAllocationAdjuster)(nil)

func (c *CapAdaptiveTransferAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveTransferAllocationAdjuster) Adjust(item *AdaptiveTransferAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type SourceAdaptiveTransferAllocationAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveTransferAllocationFactor = (*SourceAdaptiveTransferAllocationAdjuster)(nil)

func (s *SourceAdaptiveTransferAllocationAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAdaptiveTransferAllocationAdjuster) Adjust(item *AdaptiveTransferAllocation, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingAdaptiveTransferAllocationAdjuster struct {
	Step float64
}

var _ AdaptiveTransferAllocationFactor = (*RoundingAdaptiveTransferAllocationAdjuster)(nil)

func (r *RoundingAdaptiveTransferAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveTransferAllocationAdjuster) Adjust(item *AdaptiveTransferAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentAdaptiveTransferAllocationAdjuster struct {
	Percent float64
}

var _ AdaptiveTransferAllocationFactor = (*PercentAdaptiveTransferAllocationAdjuster)(nil)

func (p *PercentAdaptiveTransferAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveTransferAllocationAdjuster) Adjust(item *AdaptiveTransferAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptiveTransferAllocationEngine runs the adaptive transfer allocation steps in order and keeps a trace of
// each.
type AdaptiveTransferAllocationEngine struct {
	Steps   []AdaptiveTransferAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveTransferAllocationEngine) Compute(item *AdaptiveTransferAllocation) float64 {
	current := item.ProjectedTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptiveTransferAllocationEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveTransferAllocationEngine) EvaluateAll(items []*AdaptiveTransferAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAdaptiveTransferAllocationEngine() *AdaptiveTransferAllocationEngine {
	return &AdaptiveTransferAllocationEngine{
		Steps: []AdaptiveTransferAllocationFactor{
			&TieredAdaptiveTransferAllocationAdjuster{
				Bounds: []float64{3220.0, 5292.0, 8908.0, 9775.0},
				Rates:  []float64{0.9, 1.08, 0.97, 0.81},
			},
			&AdaptiveTransferAllocationMinimumOffsetAdjuster{Weight: 1.08},
			&CapAdaptiveTransferAllocationAdjuster{Cap: 32351.0},
			&SourceAdaptiveTransferAllocationAdjuster{Factors: map[string]float64{"south": 1.38}},
			&RoundingAdaptiveTransferAllocationAdjuster{Step: 0.1},
			&PercentAdaptiveTransferAllocationAdjuster{Percent: -16.5},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 82246.7,
	}
}

// AdaptiveTransferAllocationView how screens and exports show a adaptive transfer allocation.
type AdaptiveTransferAllocationView struct {
	Code             string
	NameText         string
	Sequence         string
	LeadTimeDaysText string
	Minimum          string
	MarginRateText   string
	VisibleText      string
	SourceText       string
	StatusLabel      string
}

func ToAdaptiveTransferAllocationView(item *AdaptiveTransferAllocation) *AdaptiveTransferAllocationView {
	return &AdaptiveTransferAllocationView{
		Code:             text.Truncate(item.Code, 120),
		NameText:         text.Truncate(item.Name, 40),
		Sequence:         strconv.Itoa(item.Sequence),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		MarginRateText:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		VisibleText:      fmt.Sprintf("%v", item.Visible),
		SourceText:       item.Source,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveTransferAllocationViews(items []*AdaptiveTransferAllocation) []*AdaptiveTransferAllocationView {
	views := []*AdaptiveTransferAllocationView{}
	for _, item := range items {
		views = append(views, ToAdaptiveTransferAllocationView(item))
	}
	return views
}

func SumAdaptiveTransferAllocationView(view *AdaptiveTransferAllocationView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedSequence) + float64(parsedLeadTimeDays) + parsedMinimum, nil
}

func MergeAdaptiveTransferAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAdaptiveTransferAllocation names the band a adaptive transfer allocation score falls in.
func ClassifyAdaptiveTransferAllocation(score float64) string {
	if score < 16.0 {
		return "elevated"
	}
	if score < 30.1 {
		return "low"
	}
	if score < 52.4 {
		return "critical"
	}
	return "high"
}

// ProbeAdaptiveTransferAllocation runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveTransferAllocation() int {
	policy := retry.DefaultPolicy("adaptive-transfer-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
