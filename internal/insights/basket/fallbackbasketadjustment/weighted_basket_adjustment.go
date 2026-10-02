// Package fallbackbasketadjustment holds the weighted basket adjustment records of insights's basket work,
// and the rules, stores, and calculations around them.
package fallbackbasketadjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedBasketAdjustmentStatus where a weighted basket adjustment is in its life cycle.
type WeightedBasketAdjustmentStatus string

const (
	WeightedBasketAdjustmentStatusIdle     WeightedBasketAdjustmentStatus = "idle"
	WeightedBasketAdjustmentStatusWarming  WeightedBasketAdjustmentStatus = "warming"
	WeightedBasketAdjustmentStatusReady    WeightedBasketAdjustmentStatus = "ready"
	WeightedBasketAdjustmentStatusDraining WeightedBasketAdjustmentStatus = "draining"
	WeightedBasketAdjustmentStatusStopped  WeightedBasketAdjustmentStatus = "stopped"
)

// WeightedBasketAdjustment is a weighted basket adjustment. Its code is unique within a tenant.
type WeightedBasketAdjustment struct {
	Code         string
	Title        string
	ReorderPoint int
	Timezone     string
	Budget       float64
	ContactEmail string
	PackSize     int
	Notes        string
	Status       WeightedBasketAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedBasketAdjustment) IsTerminal() bool {
	switch w.Status {
	case WeightedBasketAdjustmentStatusStopped:
		return true
	}
	return false
}

func (w *WeightedBasketAdjustment) CanMoveTo(next WeightedBasketAdjustmentStatus) bool {
	switch w.Status {
	case WeightedBasketAdjustmentStatusIdle:
		return next == WeightedBasketAdjustmentStatusDraining
	case WeightedBasketAdjustmentStatusWarming:
		return next == WeightedBasketAdjustmentStatusReady || next == WeightedBasketAdjustmentStatusStopped
	case WeightedBasketAdjustmentStatusReady:
		return next == WeightedBasketAdjustmentStatusDraining || next == WeightedBasketAdjustmentStatusStopped
	case WeightedBasketAdjustmentStatusDraining:
		return next == WeightedBasketAdjustmentStatusStopped
	}
	return false
}

func (w *WeightedBasketAdjustment) MoveTo(next WeightedBasketAdjustmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted basket adjustment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedBasketAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "weighted basket adjustment", w.Code)
}

func (w *WeightedBasketAdjustment) ProjectedExposure() float64 {
	return math.Round(float64(w.PackSize)*w.Budget*100) / 100
}

func (w *WeightedBasketAdjustment) Copy() *WeightedBasketAdjustment {
	return &WeightedBasketAdjustment{
		Code:         w.Code,
		Title:        w.Title,
		ReorderPoint: w.ReorderPoint,
		Timezone:     w.Timezone,
		Budget:       w.Budget,
		ContactEmail: w.ContactEmail,
		PackSize:     w.PackSize,
		Notes:        w.Notes,
		Status:       w.Status,
	}
}

func (w *WeightedBasketAdjustment) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedBasketAdjustment starts a weighted basket adjustment in status idle.
func NewWeightedBasketAdjustment(code string, title string) *WeightedBasketAdjustment {
	return &WeightedBasketAdjustment{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Timezone:     "",
		Budget:       0.0,
		ContactEmail: "",
		PackSize:     0,
		Notes:        "",
		Status:       WeightedBasketAdjustmentStatusIdle,
	}
}

// WeightedBasketAdjustmentRule is a rule a weighted basket adjustment must pass. Check returns its problems,
// or none.
type WeightedBasketAdjustmentRule interface {
	Check(item *WeightedBasketAdjustment) []string
}

type WeightedBasketAdjustmentRequiredTitleRule struct {
	Message string
}

var _ WeightedBasketAdjustmentRule = (*WeightedBasketAdjustmentRequiredTitleRule)(nil)

func (w *WeightedBasketAdjustmentRequiredTitleRule) Check(item *WeightedBasketAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedBasketAdjustmentRequiredContactEmailRule struct {
	Message string
}

var _ WeightedBasketAdjustmentRule = (*WeightedBasketAdjustmentRequiredContactEmailRule)(nil)

func (w *WeightedBasketAdjustmentRequiredContactEmailRule) Check(item *WeightedBasketAdjustment) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedBasketAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ WeightedBasketAdjustmentRule = (*WeightedBasketAdjustmentTitleLengthRule)(nil)

func (w *WeightedBasketAdjustmentTitleLengthRule) Check(item *WeightedBasketAdjustment) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedBasketAdjustmentValidator runs every rule of a weighted basket adjustment.
type WeightedBasketAdjustmentValidator struct {
	Rules []WeightedBasketAdjustmentRule
}

func (w *WeightedBasketAdjustmentValidator) Validate(item *WeightedBasketAdjustment) []string {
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

func (w *WeightedBasketAdjustmentValidator) RequireValid(item *WeightedBasketAdjustment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedBasketAdjustmentValidator) ValidateAll(items []*WeightedBasketAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedBasketAdjustmentValidator() *WeightedBasketAdjustmentValidator {
	return &WeightedBasketAdjustmentValidator{
		Rules: []WeightedBasketAdjustmentRule{
			&WeightedBasketAdjustmentRequiredTitleRule{Message: "weighted basket adjustment needs an entry"},
			&WeightedBasketAdjustmentRequiredContactEmailRule{
				Message: "weighted basket adjustment needs this field",
			},
			&WeightedBasketAdjustmentTitleLengthRule{MaxLength: 16},
		},
	}
}

// WeightedBasketAdjustmentStore keeps weighted basket adjustments by code.
type WeightedBasketAdjustmentStore interface {
	Find(code string) (*WeightedBasketAdjustment, bool)
	Save(item *WeightedBasketAdjustment)
	Remove(code string) bool
	List() []*WeightedBasketAdjustment
}

// MemoryWeightedBasketAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryWeightedBasketAdjustmentStore struct {
	Items map[string]*WeightedBasketAdjustment
	Order []string
}

var _ WeightedBasketAdjustmentStore = (*MemoryWeightedBasketAdjustmentStore)(nil)

func (m *MemoryWeightedBasketAdjustmentStore) Find(code string) (*WeightedBasketAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedBasketAdjustmentStore) Save(item *WeightedBasketAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedBasketAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryWeightedBasketAdjustmentStore) List() []*WeightedBasketAdjustment {
	out := []*WeightedBasketAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedBasketAdjustmentStore() WeightedBasketAdjustmentStore {
	return &MemoryWeightedBasketAdjustmentStore{
		Items: map[string]*WeightedBasketAdjustment{},
		Order: []string{},
	}
}

// CachedWeightedBasketAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedWeightedBasketAdjustmentStore struct {
	Inner  WeightedBasketAdjustmentStore
	Cache  *cache.TTLCache[*WeightedBasketAdjustment]
	Hits   int
	Misses int
}

var _ WeightedBasketAdjustmentStore = (*CachedWeightedBasketAdjustmentStore)(nil)

func (c *CachedWeightedBasketAdjustmentStore) Find(code string) (*WeightedBasketAdjustment, bool) {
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

func (c *CachedWeightedBasketAdjustmentStore) Save(item *WeightedBasketAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedBasketAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedBasketAdjustmentStore) List() []*WeightedBasketAdjustment {
	return c.Inner.List()
}

func NewCachedWeightedBasketAdjustmentStore(inner WeightedBasketAdjustmentStore, ttl int, clockValue clock.Clock) WeightedBasketAdjustmentStore {
	return &CachedWeightedBasketAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedBasketAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedBasketAdjustmentQuery selects weighted basket adjustments. Empty fields match all.
type WeightedBasketAdjustmentQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (w *WeightedBasketAdjustmentQuery) Matches(item *WeightedBasketAdjustment) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.PackSize < w.MinPackSize {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedBasketAdjustmentQuery) Apply(items []*WeightedBasketAdjustment) []*WeightedBasketAdjustment {
	matched := collections.Filter(items, func(candidate *WeightedBasketAdjustment) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedBasketAdjustments(store WeightedBasketAdjustmentStore, query *WeightedBasketAdjustmentQuery) []*WeightedBasketAdjustment {
	return query.Apply(store.List())
}

// WeightedBasketAdjustmentStep is one step of the weighted basket adjustment calculation.
type WeightedBasketAdjustmentStep interface {
	Describe() string
	Adjust(item *WeightedBasketAdjustment, value float64) float64
}

type TieredWeightedBasketAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedBasketAdjustmentStep = (*TieredWeightedBasketAdjustmentAdjuster)(nil)

func (twbaa *TieredWeightedBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twbaa.Bounds))
}

func (twbaa *TieredWeightedBasketAdjustmentAdjuster) Adjust(item *WeightedBasketAdjustment, value float64) float64 {
	for index := range len(twbaa.Bounds) {
		if value <= twbaa.Bounds[index] && index < len(twbaa.Rates) {
			return value * twbaa.Rates[index]
		}
	}
	return value
}

type PercentWeightedBasketAdjustmentAdjuster struct {
	Percent float64
}

var _ WeightedBasketAdjustmentStep = (*PercentWeightedBasketAdjustmentAdjuster)(nil)

func (p *PercentWeightedBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedBasketAdjustmentAdjuster) Adjust(item *WeightedBasketAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type WeightedBasketAdjustmentPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ WeightedBasketAdjustmentStep = (*WeightedBasketAdjustmentPackSizeOffsetAdjuster)(nil)

func (w *WeightedBasketAdjustmentPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", w.Weight)
}

func (w *WeightedBasketAdjustmentPackSizeOffsetAdjuster) Adjust(item *WeightedBasketAdjustment, value float64) float64 {
	return value + float64(item.PackSize)*w.Weight
}

type MinimumWeightedBasketAdjustmentAdjuster struct {
	Minimum float64
}

var _ WeightedBasketAdjustmentStep = (*MinimumWeightedBasketAdjustmentAdjuster)(nil)

func (m *MinimumWeightedBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedBasketAdjustmentAdjuster) Adjust(item *WeightedBasketAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// WeightedBasketAdjustmentEngine runs the weighted basket adjustment steps in order and keeps a trace of
// each.
type WeightedBasketAdjustmentEngine struct {
	Steps   []WeightedBasketAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedBasketAdjustmentEngine) Price(item *WeightedBasketAdjustment) float64 {
	current := item.ProjectedExposure()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedBasketAdjustmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedBasketAdjustmentEngine) EvaluateAll(items []*WeightedBasketAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedBasketAdjustmentEngine() *WeightedBasketAdjustmentEngine {
	return &WeightedBasketAdjustmentEngine{
		Steps: []WeightedBasketAdjustmentStep{
			&TieredWeightedBasketAdjustmentAdjuster{
				Bounds: []float64{5234.0, 7254.0},
				Rates:  []float64{1.04, 0.87},
			},
			&PercentWeightedBasketAdjustmentAdjuster{Percent: -3.2},
			&WeightedBasketAdjustmentPackSizeOffsetAdjuster{Weight: 0.34},
			&MinimumWeightedBasketAdjustmentAdjuster{Minimum: 0.3},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 44751.3,
	}
}

// WeightedBasketAdjustmentReport totals of weighted basket adjustments by title.
type WeightedBasketAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedBasketAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedBasketAdjustmentReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"title", "count", "total", "share"})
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

func BuildWeightedBasketAdjustmentReport(title string, items []*WeightedBasketAdjustment, clockValue clock.Clock) *WeightedBasketAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &WeightedBasketAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedBasketAdjustmentCode puts a weighted basket adjustment code in its canonical WBA- form.
func NormalizeWeightedBasketAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WBA-") {
		return clean
	}
	return fmt.Sprintf("WBA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyWeightedBasketAdjustment names the band a weighted basket adjustment score falls in.
func ClassifyWeightedBasketAdjustment(score float64) string {
	if score < 51.7 {
		return "elevated"
	}
	if score < 61.8 {
		return "high"
	}
	if score < 75.5 {
		return "watch"
	}
	if score < 90.4 {
		return "ok"
	}
	return "low"
}

// ProbeWeightedBasketAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeWeightedBasketAdjustment() int {
	policy := retry.DefaultPolicy("weighted-basket-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedBasketAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
