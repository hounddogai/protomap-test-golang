// Package funnelrecord holds the batched funnel record records of insights's funnel work, and the rules,
// stores, and calculations around them.
package funnelrecord

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedFunnelRecordStatus where a batched funnel record is in its life cycle.
type BatchedFunnelRecordStatus string

const (
	BatchedFunnelRecordStatusRequested BatchedFunnelRecordStatus = "requested"
	BatchedFunnelRecordStatusGranted   BatchedFunnelRecordStatus = "granted"
	BatchedFunnelRecordStatusRevoked   BatchedFunnelRecordStatus = "revoked"
	BatchedFunnelRecordStatusExpired   BatchedFunnelRecordStatus = "expired"
)

// BatchedFunnelRecord is a batched funnel record. Its code is unique within a tenant.
type BatchedFunnelRecord struct {
	Code       string
	Label      string
	ShelfCode  string
	EndsAt     int
	Category   string
	Minimum    float64
	Retries    int
	BasketSize int
	Attempts   int
	Status     BatchedFunnelRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedFunnelRecord) IsTerminal() bool {
	switch b.Status {
	case BatchedFunnelRecordStatusExpired:
		return true
	}
	return false
}

func (b *BatchedFunnelRecord) CanMoveTo(next BatchedFunnelRecordStatus) bool {
	switch b.Status {
	case BatchedFunnelRecordStatusRequested:
		return next == BatchedFunnelRecordStatusGranted
	case BatchedFunnelRecordStatusGranted:
		return next == BatchedFunnelRecordStatusExpired
	case BatchedFunnelRecordStatusRevoked:
		return next == BatchedFunnelRecordStatusExpired
	}
	return false
}

func (b *BatchedFunnelRecord) MoveTo(next BatchedFunnelRecordStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched funnel record %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedFunnelRecord) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BatchedFunnelRecord) EffectiveLoad() float64 {
	return math.Round(float64(b.BasketSize)*b.Minimum*100) / 100
}

func (b *BatchedFunnelRecord) Copy() *BatchedFunnelRecord {
	return &BatchedFunnelRecord{
		Code:       b.Code,
		Label:      b.Label,
		ShelfCode:  b.ShelfCode,
		EndsAt:     b.EndsAt,
		Category:   b.Category,
		Minimum:    b.Minimum,
		Retries:    b.Retries,
		BasketSize: b.BasketSize,
		Attempts:   b.Attempts,
		Status:     b.Status,
	}
}

func (b *BatchedFunnelRecord) GroupKey() string {
	return text.Normalize(b.Category)
}

// NewBatchedFunnelRecord starts a batched funnel record in status requested.
func NewBatchedFunnelRecord(code string, label string) *BatchedFunnelRecord {
	return &BatchedFunnelRecord{
		Code:       code,
		Label:      label,
		ShelfCode:  "",
		EndsAt:     0,
		Category:   "",
		Minimum:    0.0,
		Retries:    0,
		BasketSize: 0,
		Attempts:   0,
		Status:     BatchedFunnelRecordStatusRequested,
	}
}

// BatchedFunnelRecordStore keeps batched funnel records by code.
type BatchedFunnelRecordStore interface {
	Find(code string) (*BatchedFunnelRecord, bool)
	Save(item *BatchedFunnelRecord)
	Remove(code string) bool
	List() []*BatchedFunnelRecord
}

// MemoryBatchedFunnelRecordStore keeps records in memory, in the order they were first saved.
type MemoryBatchedFunnelRecordStore struct {
	Items map[string]*BatchedFunnelRecord
	Order []string
}

var _ BatchedFunnelRecordStore = (*MemoryBatchedFunnelRecordStore)(nil)

func (m *MemoryBatchedFunnelRecordStore) Find(code string) (*BatchedFunnelRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedFunnelRecordStore) Save(item *BatchedFunnelRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedFunnelRecordStore) Remove(code string) bool {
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

func (m *MemoryBatchedFunnelRecordStore) List() []*BatchedFunnelRecord {
	out := []*BatchedFunnelRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedFunnelRecordStore() BatchedFunnelRecordStore {
	return &MemoryBatchedFunnelRecordStore{Items: map[string]*BatchedFunnelRecord{}, Order: []string{}}
}

// CachedBatchedFunnelRecordStore serves reads from a short-lived cache in front of another store.
type CachedBatchedFunnelRecordStore struct {
	Inner  BatchedFunnelRecordStore
	Cache  *cache.TTLCache[*BatchedFunnelRecord]
	Hits   int
	Misses int
}

var _ BatchedFunnelRecordStore = (*CachedBatchedFunnelRecordStore)(nil)

func (c *CachedBatchedFunnelRecordStore) Find(code string) (*BatchedFunnelRecord, bool) {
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

func (c *CachedBatchedFunnelRecordStore) Save(item *BatchedFunnelRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedFunnelRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedFunnelRecordStore) List() []*BatchedFunnelRecord {
	return c.Inner.List()
}

func NewCachedBatchedFunnelRecordStore(inner BatchedFunnelRecordStore, ttl int, clockValue clock.Clock) BatchedFunnelRecordStore {
	return &CachedBatchedFunnelRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedFunnelRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedFunnelRecordQuery selects batched funnel records. Empty fields match all.
type BatchedFunnelRecordQuery struct {
	Category    string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (b *BatchedFunnelRecordQuery) Matches(item *BatchedFunnelRecord) bool {
	if b.Category != "" && text.Normalize(item.Category) != text.Normalize(b.Category) {
		return false
	}
	if item.Attempts < b.MinAttempts {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedFunnelRecordQuery) Apply(items []*BatchedFunnelRecord) []*BatchedFunnelRecord {
	matched := collections.Filter(items, func(candidate *BatchedFunnelRecord) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedFunnelRecords(store BatchedFunnelRecordStore, query *BatchedFunnelRecordQuery) []*BatchedFunnelRecord {
	return query.Apply(store.List())
}

// BatchedFunnelRecordFactor is one step of the batched funnel record calculation.
type BatchedFunnelRecordFactor interface {
	Describe() string
	Adjust(item *BatchedFunnelRecord, value float64) float64
}

type BatchedFunnelRecordAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ BatchedFunnelRecordFactor = (*BatchedFunnelRecordAttemptsOffsetAdjuster)(nil)

func (b *BatchedFunnelRecordAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", b.Weight)
}

func (b *BatchedFunnelRecordAttemptsOffsetAdjuster) Adjust(item *BatchedFunnelRecord, value float64) float64 {
	return value + float64(item.Attempts)*b.Weight
}

type MinimumBatchedFunnelRecordAdjuster struct {
	Minimum float64
}

var _ BatchedFunnelRecordFactor = (*MinimumBatchedFunnelRecordAdjuster)(nil)

func (m *MinimumBatchedFunnelRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedFunnelRecordAdjuster) Adjust(item *BatchedFunnelRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingBatchedFunnelRecordAdjuster struct {
	Step float64
}

var _ BatchedFunnelRecordFactor = (*RoundingBatchedFunnelRecordAdjuster)(nil)

func (r *RoundingBatchedFunnelRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedFunnelRecordAdjuster) Adjust(item *BatchedFunnelRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BatchedFunnelRecordEngine runs the batched funnel record steps in order and keeps a trace of each.
type BatchedFunnelRecordEngine struct {
	Steps   []BatchedFunnelRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedFunnelRecordEngine) Run(item *BatchedFunnelRecord) float64 {
	current := item.EffectiveLoad()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedFunnelRecordEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedFunnelRecordEngine) EvaluateAll(items []*BatchedFunnelRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedFunnelRecordEngine() *BatchedFunnelRecordEngine {
	return &BatchedFunnelRecordEngine{
		Steps: []BatchedFunnelRecordFactor{
			&BatchedFunnelRecordAttemptsOffsetAdjuster{Weight: 0.18},
			&MinimumBatchedFunnelRecordAdjuster{Minimum: 14.6},
			&RoundingBatchedFunnelRecordAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 64859.2,
	}
}

// BatchedFunnelRecordView how screens and exports show a batched funnel record.
type BatchedFunnelRecordView struct {
	Code           string
	LabelText      string
	ShelfCode      string
	EndsAt         string
	CategoryText   string
	Minimum        string
	Retries        string
	BasketSizeText string
	Attempts       string
	StatusLabel    string
}

func ToBatchedFunnelRecordView(item *BatchedFunnelRecord) *BatchedFunnelRecordView {
	return &BatchedFunnelRecordView{
		Code:           item.Code,
		LabelText:      item.Label,
		ShelfCode:      item.ShelfCode,
		EndsAt:         strconv.Itoa(item.EndsAt),
		CategoryText:   item.Category,
		Minimum:        strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Retries:        strconv.Itoa(item.Retries),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Attempts:       strconv.Itoa(item.Attempts),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedFunnelRecordViews(items []*BatchedFunnelRecord) []*BatchedFunnelRecordView {
	views := []*BatchedFunnelRecordView{}
	for _, item := range items {
		views = append(views, ToBatchedFunnelRecordView(item))
	}
	return views
}

func SumBatchedFunnelRecordView(view *BatchedFunnelRecordView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedEndsAt) + parsedMinimum + float64(parsedRetries), nil
}

// BatchedFunnelRecordReport totals of batched funnel records by category.
type BatchedFunnelRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedFunnelRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedFunnelRecordReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedFunnelRecordReport(title string, items []*BatchedFunnelRecord, clockValue clock.Clock) *BatchedFunnelRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &BatchedFunnelRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func BatchedFunnelRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// BatchedFunnelRecordBudgetFit counts how many amounts fit in a budget of 23566.0, in order.
func BatchedFunnelRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23566.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
