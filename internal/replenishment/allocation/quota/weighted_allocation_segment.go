package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedAllocationSegmentStatus where a weighted allocation segment is in its life cycle.
type WeightedAllocationSegmentStatus string

const (
	WeightedAllocationSegmentStatusIdle     WeightedAllocationSegmentStatus = "idle"
	WeightedAllocationSegmentStatusWarming  WeightedAllocationSegmentStatus = "warming"
	WeightedAllocationSegmentStatusReady    WeightedAllocationSegmentStatus = "ready"
	WeightedAllocationSegmentStatusDraining WeightedAllocationSegmentStatus = "draining"
	WeightedAllocationSegmentStatusStopped  WeightedAllocationSegmentStatus = "stopped"
)

// WeightedAllocationSegment is the record of a weighted allocation segment and its current status.
type WeightedAllocationSegment struct {
	Code         string
	Label        string
	Currency     string
	MarginRate   float64
	FloorValue   float64
	ReorderPoint int
	Unit         string
	Status       WeightedAllocationSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedAllocationSegment) IsTerminal() bool {
	switch w.Status {
	case WeightedAllocationSegmentStatusStopped:
		return true
	}
	return false
}

func (w *WeightedAllocationSegment) CanMoveTo(next WeightedAllocationSegmentStatus) bool {
	switch w.Status {
	case WeightedAllocationSegmentStatusIdle:
		return next == WeightedAllocationSegmentStatusDraining || next == WeightedAllocationSegmentStatusStopped
	case WeightedAllocationSegmentStatusWarming:
		switch next {
		case WeightedAllocationSegmentStatusReady, WeightedAllocationSegmentStatusDraining:
			return true
		}
		return false
	case WeightedAllocationSegmentStatusReady:
		return next == WeightedAllocationSegmentStatusStopped
	case WeightedAllocationSegmentStatusDraining:
		switch next {
		case WeightedAllocationSegmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedAllocationSegment) MoveTo(next WeightedAllocationSegmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted allocation segment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedAllocationSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "weighted allocation segment", w.Code)
}

func (w *WeightedAllocationSegment) NetLoad() float64 {
	return math.Round((w.FloorValue+float64(w.ReorderPoint))*100) / 100
}

func (w *WeightedAllocationSegment) Copy() *WeightedAllocationSegment {
	return &WeightedAllocationSegment{
		Code:         w.Code,
		Label:        w.Label,
		Currency:     w.Currency,
		MarginRate:   w.MarginRate,
		FloorValue:   w.FloorValue,
		ReorderPoint: w.ReorderPoint,
		Unit:         w.Unit,
		Status:       w.Status,
	}
}

func (w *WeightedAllocationSegment) GroupKey() string {
	return text.Normalize(w.Unit)
}

// NewWeightedAllocationSegment starts a weighted allocation segment in status idle.
func NewWeightedAllocationSegment(code string, label string) *WeightedAllocationSegment {
	return &WeightedAllocationSegment{
		Code:         code,
		Label:        label,
		Currency:     "",
		MarginRate:   0.0,
		FloorValue:   0.0,
		ReorderPoint: 0,
		Unit:         "",
		Status:       WeightedAllocationSegmentStatusIdle,
	}
}

// WeightedAllocationSegmentRule is a rule a weighted allocation segment must pass. Check returns its
// problems, or none.
type WeightedAllocationSegmentRule interface {
	Check(item *WeightedAllocationSegment) []string
}

type WeightedAllocationSegmentRequiredCodeRule struct {
	Message string
}

var _ WeightedAllocationSegmentRule = (*WeightedAllocationSegmentRequiredCodeRule)(nil)

func (w *WeightedAllocationSegmentRequiredCodeRule) Check(item *WeightedAllocationSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedAllocationSegmentAllowedCurrencyRule struct {
	Allowed []string
}

var _ WeightedAllocationSegmentRule = (*WeightedAllocationSegmentAllowedCurrencyRule)(nil)

func (w *WeightedAllocationSegmentAllowedCurrencyRule) Check(item *WeightedAllocationSegment) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is not allowed", item.Currency)}
	}
	return []string{}
}

type WeightedAllocationSegmentMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedAllocationSegmentRule = (*WeightedAllocationSegmentMarginRateRangeRule)(nil)

func (w *WeightedAllocationSegmentMarginRateRangeRule) Check(item *WeightedAllocationSegment) []string {
	value := item.MarginRate
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedAllocationSegmentRequiredLabelRule struct {
	Message string
}

var _ WeightedAllocationSegmentRule = (*WeightedAllocationSegmentRequiredLabelRule)(nil)

func (w *WeightedAllocationSegmentRequiredLabelRule) Check(item *WeightedAllocationSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedAllocationSegmentValidator runs every rule of a weighted allocation segment.
type WeightedAllocationSegmentValidator struct {
	Rules []WeightedAllocationSegmentRule
}

func (w *WeightedAllocationSegmentValidator) Validate(item *WeightedAllocationSegment) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedAllocationSegmentValidator) RequireValid(item *WeightedAllocationSegment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedAllocationSegmentValidator) ValidateAll(items []*WeightedAllocationSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedAllocationSegmentValidator() *WeightedAllocationSegmentValidator {
	return &WeightedAllocationSegmentValidator{
		Rules: []WeightedAllocationSegmentRule{
			&WeightedAllocationSegmentRequiredCodeRule{Message: "weighted allocation segment needs a value"},
			&WeightedAllocationSegmentAllowedCurrencyRule{Allowed: []string{"tiered", "batched"}},
			&WeightedAllocationSegmentMarginRateRangeRule{Min: 0.5, Max: 4614.3},
			&WeightedAllocationSegmentRequiredLabelRule{Message: "weighted allocation segment needs a value"},
		},
	}
}

// WeightedAllocationSegmentStore keeps weighted allocation segments by code.
type WeightedAllocationSegmentStore interface {
	Find(code string) (*WeightedAllocationSegment, bool)
	Save(item *WeightedAllocationSegment)
	Remove(code string) bool
	List() []*WeightedAllocationSegment
}

// MemoryWeightedAllocationSegmentStore keeps records in memory, in the order they were first saved.
type MemoryWeightedAllocationSegmentStore struct {
	Items map[string]*WeightedAllocationSegment
	Order []string
}

var _ WeightedAllocationSegmentStore = (*MemoryWeightedAllocationSegmentStore)(nil)

func (m *MemoryWeightedAllocationSegmentStore) Find(code string) (*WeightedAllocationSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedAllocationSegmentStore) Save(item *WeightedAllocationSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedAllocationSegmentStore) Remove(code string) bool {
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

func (m *MemoryWeightedAllocationSegmentStore) List() []*WeightedAllocationSegment {
	out := []*WeightedAllocationSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedAllocationSegmentStore() WeightedAllocationSegmentStore {
	return &MemoryWeightedAllocationSegmentStore{
		Items: map[string]*WeightedAllocationSegment{},
		Order: []string{},
	}
}

// CachedWeightedAllocationSegmentStore serves reads from a short-lived cache in front of another store.
type CachedWeightedAllocationSegmentStore struct {
	Inner  WeightedAllocationSegmentStore
	Cache  *cache.TTLCache[*WeightedAllocationSegment]
	Hits   int
	Misses int
}

var _ WeightedAllocationSegmentStore = (*CachedWeightedAllocationSegmentStore)(nil)

func (c *CachedWeightedAllocationSegmentStore) Find(code string) (*WeightedAllocationSegment, bool) {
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

func (c *CachedWeightedAllocationSegmentStore) Save(item *WeightedAllocationSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedAllocationSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedAllocationSegmentStore) List() []*WeightedAllocationSegment {
	return c.Inner.List()
}

func NewCachedWeightedAllocationSegmentStore(inner WeightedAllocationSegmentStore, ttl int, clockValue clock.Clock) WeightedAllocationSegmentStore {
	return &CachedWeightedAllocationSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedAllocationSegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedAllocationSegmentQuery selects weighted allocation segments. Empty fields match all.
type WeightedAllocationSegmentQuery struct {
	Unit            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (w *WeightedAllocationSegmentQuery) Matches(item *WeightedAllocationSegment) bool {
	if w.Unit != "" && text.Normalize(item.Unit) != text.Normalize(w.Unit) {
		return false
	}
	if item.ReorderPoint < w.MinReorderPoint {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedAllocationSegmentQuery) Apply(items []*WeightedAllocationSegment) []*WeightedAllocationSegment {
	matched := collections.Filter(items, func(candidate *WeightedAllocationSegment) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedAllocationSegments(store WeightedAllocationSegmentStore, query *WeightedAllocationSegmentQuery) []*WeightedAllocationSegment {
	return query.Apply(store.List())
}

// WeightedAllocationSegmentFactor is one step of the weighted allocation segment calculation.
type WeightedAllocationSegmentFactor interface {
	Describe() string
	Adjust(item *WeightedAllocationSegment, value float64) float64
}

type PercentWeightedAllocationSegmentAdjuster struct {
	Percent float64
}

var _ WeightedAllocationSegmentFactor = (*PercentWeightedAllocationSegmentAdjuster)(nil)

func (p *PercentWeightedAllocationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedAllocationSegmentAdjuster) Adjust(item *WeightedAllocationSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedAllocationSegmentAdjuster struct {
	Step float64
}

var _ WeightedAllocationSegmentFactor = (*RoundingWeightedAllocationSegmentAdjuster)(nil)

func (r *RoundingWeightedAllocationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedAllocationSegmentAdjuster) Adjust(item *WeightedAllocationSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type WeightedAllocationSegmentFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ WeightedAllocationSegmentFactor = (*WeightedAllocationSegmentFloorValueOffsetAdjuster)(nil)

func (w *WeightedAllocationSegmentFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", w.Weight)
}

func (w *WeightedAllocationSegmentFloorValueOffsetAdjuster) Adjust(item *WeightedAllocationSegment, value float64) float64 {
	return value + item.FloorValue*w.Weight
}

type TieredWeightedAllocationSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedAllocationSegmentFactor = (*TieredWeightedAllocationSegmentAdjuster)(nil)

func (twasa *TieredWeightedAllocationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twasa.Bounds))
}

func (twasa *TieredWeightedAllocationSegmentAdjuster) Adjust(item *WeightedAllocationSegment, value float64) float64 {
	for index := range len(twasa.Bounds) {
		if value <= twasa.Bounds[index] && index < len(twasa.Rates) {
			return value * twasa.Rates[index]
		}
	}
	return value
}

// WeightedAllocationSegmentEngine runs the weighted allocation segment steps in order and keeps a trace of
// each.
type WeightedAllocationSegmentEngine struct {
	Steps   []WeightedAllocationSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedAllocationSegmentEngine) Compute(item *WeightedAllocationSegment) float64 {
	current := item.NetLoad()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedAllocationSegmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedAllocationSegmentEngine) EvaluateAll(items []*WeightedAllocationSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedAllocationSegmentEngine() *WeightedAllocationSegmentEngine {
	return &WeightedAllocationSegmentEngine{
		Steps: []WeightedAllocationSegmentFactor{
			&PercentWeightedAllocationSegmentAdjuster{Percent: -11.0},
			&RoundingWeightedAllocationSegmentAdjuster{Step: 0.25},
			&WeightedAllocationSegmentFloorValueOffsetAdjuster{Weight: 1.87},
			&TieredWeightedAllocationSegmentAdjuster{
				Bounds: []float64{3952.0, 8367.0},
				Rates:  []float64{1.08, 1.14},
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 19267.2,
	}
}

// WeightedAllocationSegmentView how screens and exports show a weighted allocation segment.
type WeightedAllocationSegmentView struct {
	Code             string
	LabelText        string
	Currency         string
	MarginRate       string
	FloorValueText   string
	ReorderPointText string
	UnitText         string
	StatusLabel      string
}

func ToWeightedAllocationSegmentView(item *WeightedAllocationSegment) *WeightedAllocationSegmentView {
	return &WeightedAllocationSegmentView{
		Code:             item.Code,
		LabelText:        text.Truncate(item.Label, 120),
		Currency:         item.Currency,
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		UnitText:         item.Unit,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedAllocationSegmentViews(items []*WeightedAllocationSegment) []*WeightedAllocationSegmentView {
	views := []*WeightedAllocationSegmentView{}
	for _, item := range items {
		views = append(views, ToWeightedAllocationSegmentView(item))
	}
	return views
}

func SumWeightedAllocationSegmentView(view *WeightedAllocationSegmentView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedMarginRate + parsedFloorValue + float64(parsedReorderPoint), nil
}

// WeightedAllocationSegmentReport totals of weighted allocation segments by unit.
type WeightedAllocationSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedAllocationSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedAllocationSegmentReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedAllocationSegmentReport(title string, items []*WeightedAllocationSegment, clockValue clock.Clock) *WeightedAllocationSegmentReport {
	groups := collections.GroupBy(items, func(entry *WeightedAllocationSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedAllocationSegment) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedAllocationSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedAllocationSegmentCode puts a weighted allocation segment code in its canonical WAS- form.
func NormalizeWeightedAllocationSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WAS-") {
		return clean
	}
	return fmt.Sprintf("WAS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func WeightedAllocationSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ClassifyWeightedAllocationSegment names the band a weighted allocation segment score falls in.
func ClassifyWeightedAllocationSegment(score float64) string {
	if score < 6.4 {
		return "medium"
	}
	if score < 55.1 {
		return "high"
	}
	if score < 97.2 {
		return "watch"
	}
	return "ok"
}

// WeightedAllocationSegmentBudgetFit counts how many amounts fit in a budget of 35432.0, in order.
func WeightedAllocationSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 35432.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
