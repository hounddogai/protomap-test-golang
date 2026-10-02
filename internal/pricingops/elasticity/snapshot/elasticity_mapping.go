package snapshot

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityMappingStatus where a elasticity mapping is in its life cycle.
type ElasticityMappingStatus string

const (
	ElasticityMappingStatusPlanned    ElasticityMappingStatus = "planned"
	ElasticityMappingStatusScheduled  ElasticityMappingStatus = "scheduled"
	ElasticityMappingStatusInProgress ElasticityMappingStatus = "in_progress"
	ElasticityMappingStatusCompleted  ElasticityMappingStatus = "completed"
	ElasticityMappingStatusCancelled  ElasticityMappingStatus = "cancelled"
)

// ElasticityMapping is the record of a elasticity mapping and its current status.
type ElasticityMapping struct {
	Code         string
	Name         string
	Amount       float64
	Sequence     int
	LeadTimeDays int
	Segment      string
	WindowDays   int
	Approved     bool
	BatchSize    int
	Cost         float64
	ReorderPoint int
	Status       ElasticityMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityMapping) IsTerminal() bool {
	switch e.Status {
	case ElasticityMappingStatusCancelled:
		return true
	}
	return false
}

func (e *ElasticityMapping) CanMoveTo(next ElasticityMappingStatus) bool {
	switch e.Status {
	case ElasticityMappingStatusPlanned:
		return next == ElasticityMappingStatusCancelled
	case ElasticityMappingStatusScheduled:
		return next == ElasticityMappingStatusCompleted || next == ElasticityMappingStatusCancelled
	case ElasticityMappingStatusInProgress:
		return next == ElasticityMappingStatusCancelled
	case ElasticityMappingStatusCompleted:
		switch next {
		case ElasticityMappingStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityMapping) MoveTo(next ElasticityMappingStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity mapping %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityMapping) Label() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Name)
}

func (e *ElasticityMapping) NetValue() float64 {
	return math.Round((float64(e.WindowDays)+float64(e.LeadTimeDays))*100) / 100
}

func (e *ElasticityMapping) Copy() *ElasticityMapping {
	return &ElasticityMapping{
		Code:         e.Code,
		Name:         e.Name,
		Amount:       e.Amount,
		Sequence:     e.Sequence,
		LeadTimeDays: e.LeadTimeDays,
		Segment:      e.Segment,
		WindowDays:   e.WindowDays,
		Approved:     e.Approved,
		BatchSize:    e.BatchSize,
		Cost:         e.Cost,
		ReorderPoint: e.ReorderPoint,
		Status:       e.Status,
	}
}

func (e *ElasticityMapping) GroupKey() string {
	return text.Normalize(e.Segment)
}

// NewElasticityMapping starts a elasticity mapping in status planned.
func NewElasticityMapping(code string, name string) *ElasticityMapping {
	return &ElasticityMapping{
		Code:         code,
		Name:         name,
		Amount:       0.0,
		Sequence:     0,
		LeadTimeDays: 0,
		Segment:      "",
		WindowDays:   0,
		Approved:     false,
		BatchSize:    0,
		Cost:         0.0,
		ReorderPoint: 0,
		Status:       ElasticityMappingStatusPlanned,
	}
}

// ElasticityMappingStore keeps elasticity mappings by code.
type ElasticityMappingStore interface {
	Find(code string) (*ElasticityMapping, bool)
	Save(item *ElasticityMapping)
	Remove(code string) bool
	List() []*ElasticityMapping
}

// MemoryElasticityMappingStore keeps records in memory, in the order they were first saved.
type MemoryElasticityMappingStore struct {
	Items map[string]*ElasticityMapping
	Order []string
}

var _ ElasticityMappingStore = (*MemoryElasticityMappingStore)(nil)

func (m *MemoryElasticityMappingStore) Find(code string) (*ElasticityMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityMappingStore) Save(item *ElasticityMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityMappingStore) Remove(code string) bool {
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

func (m *MemoryElasticityMappingStore) List() []*ElasticityMapping {
	out := []*ElasticityMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityMappingStore() ElasticityMappingStore {
	return &MemoryElasticityMappingStore{Items: map[string]*ElasticityMapping{}, Order: []string{}}
}

// CachedElasticityMappingStore serves reads from a short-lived cache in front of another store.
type CachedElasticityMappingStore struct {
	Inner  ElasticityMappingStore
	Cache  *cache.TTLCache[*ElasticityMapping]
	Hits   int
	Misses int
}

var _ ElasticityMappingStore = (*CachedElasticityMappingStore)(nil)

func (c *CachedElasticityMappingStore) Find(code string) (*ElasticityMapping, bool) {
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

func (c *CachedElasticityMappingStore) Save(item *ElasticityMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityMappingStore) List() []*ElasticityMapping {
	return c.Inner.List()
}

func NewCachedElasticityMappingStore(inner ElasticityMappingStore, ttl int, clockValue clock.Clock) ElasticityMappingStore {
	return &CachedElasticityMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityMappingQuery selects elasticity mappings. Empty fields match all.
type ElasticityMappingQuery struct {
	Segment         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (e *ElasticityMappingQuery) Matches(item *ElasticityMapping) bool {
	if e.Segment != "" && text.Normalize(item.Segment) != text.Normalize(e.Segment) {
		return false
	}
	if item.ReorderPoint < e.MinReorderPoint {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityMappingQuery) Apply(items []*ElasticityMapping) []*ElasticityMapping {
	matched := collections.Filter(items, func(candidate *ElasticityMapping) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityMappings(store ElasticityMappingStore, query *ElasticityMappingQuery) []*ElasticityMapping {
	return query.Apply(store.List())
}

// ElasticityMappingStep is one step of the elasticity mapping calculation.
type ElasticityMappingStep interface {
	Describe() string
	Adjust(item *ElasticityMapping, value float64) float64
}

type PercentElasticityMappingAdjuster struct {
	Percent float64
}

var _ ElasticityMappingStep = (*PercentElasticityMappingAdjuster)(nil)

func (p *PercentElasticityMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityMappingAdjuster) Adjust(item *ElasticityMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ElasticityMappingLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityMappingStep = (*ElasticityMappingLeadTimeDaysOffsetAdjuster)(nil)

func (e *ElasticityMappingLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", e.Weight)
}

func (e *ElasticityMappingLeadTimeDaysOffsetAdjuster) Adjust(item *ElasticityMapping, value float64) float64 {
	return value + float64(item.LeadTimeDays)*e.Weight
}

type SegmentElasticityMappingAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityMappingStep = (*SegmentElasticityMappingAdjuster)(nil)

func (s *SegmentElasticityMappingAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentElasticityMappingAdjuster) Adjust(item *ElasticityMapping, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredElasticityMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityMappingStep = (*TieredElasticityMappingAdjuster)(nil)

func (tema *TieredElasticityMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tema.Bounds))
}

func (tema *TieredElasticityMappingAdjuster) Adjust(item *ElasticityMapping, value float64) float64 {
	for index := range len(tema.Bounds) {
		if value <= tema.Bounds[index] && index < len(tema.Rates) {
			return value * tema.Rates[index]
		}
	}
	return value
}

type FlaggedElasticityMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityMappingStep = (*FlaggedElasticityMappingAdjuster)(nil)

func (f *FlaggedElasticityMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityMappingAdjuster) Adjust(item *ElasticityMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapElasticityMappingAdjuster struct {
	Cap float64
}

var _ ElasticityMappingStep = (*CapElasticityMappingAdjuster)(nil)

func (c *CapElasticityMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityMappingAdjuster) Adjust(item *ElasticityMapping, value float64) float64 {
	return min(value, c.Cap)
}

// ElasticityMappingEngine runs the elasticity mapping steps in order and keeps a trace of each.
type ElasticityMappingEngine struct {
	Steps   []ElasticityMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityMappingEngine) Evaluate(item *ElasticityMapping) float64 {
	current := item.NetValue()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *ElasticityMappingEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityMappingEngine) EvaluateAll(items []*ElasticityMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultElasticityMappingEngine(flagsValue *flags.Registry) *ElasticityMappingEngine {
	return &ElasticityMappingEngine{
		Steps: []ElasticityMappingStep{
			&PercentElasticityMappingAdjuster{Percent: 2.2},
			&ElasticityMappingLeadTimeDaysOffsetAdjuster{Weight: 1.41},
			&SegmentElasticityMappingAdjuster{
				Factors: map[string]float64{"east": 0.99, "central": 1.07, "west": 0.93},
			},
			&TieredElasticityMappingAdjuster{
				Bounds: []float64{4203.0, 4309.0, 7399.0, 9004.0},
				Rates:  []float64{0.96, 1.18, 0.95, 1.06},
			},
			&FlaggedElasticityMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "elasticity-mapping-fallback",
				Percent: 7.9,
			},
			&CapElasticityMappingAdjuster{Cap: 9406.0},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 90928.5,
	}
}

// ElasticityMappingView how screens and exports show a elasticity mapping.
type ElasticityMappingView struct {
	Code             string
	NameText         string
	Amount           string
	Sequence         string
	LeadTimeDaysText string
	SegmentText      string
	WindowDays       string
	Approved         string
	BatchSize        string
	Cost             string
	ReorderPointText string
	StatusLabel      string
}

func ToElasticityMappingView(item *ElasticityMapping) *ElasticityMappingView {
	return &ElasticityMappingView{
		Code:             item.Code,
		NameText:         item.Name,
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Sequence:         strconv.Itoa(item.Sequence),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		SegmentText:      item.Segment,
		WindowDays:       strconv.Itoa(item.WindowDays),
		Approved:         fmt.Sprintf("%v", item.Approved),
		BatchSize:        strconv.Itoa(item.BatchSize),
		Cost:             strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityMappingViews(items []*ElasticityMapping) []*ElasticityMappingView {
	views := []*ElasticityMappingView{}
	for _, item := range items {
		views = append(views, ToElasticityMappingView(item))
	}
	return views
}

func SumElasticityMappingView(view *ElasticityMappingView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedAmount + float64(parsedSequence) + float64(parsedLeadTimeDays), nil
}

// ElasticityMappingReport totals of elasticity mappings by segment.
type ElasticityMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityMappingReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityMappingReport(title string, items []*ElasticityMapping, clockValue clock.Clock) *ElasticityMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &ElasticityMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ElasticityMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyElasticityMapping names the band a elasticity mapping score falls in.
func ClassifyElasticityMapping(score float64) string {
	if score < 6.4 {
		return "low"
	}
	if score < 57.8 {
		return "high"
	}
	return "critical"
}

func MergeElasticityMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
