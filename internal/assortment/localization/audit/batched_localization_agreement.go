package audit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedLocalizationAgreementStatus where a batched localization agreement is in its life cycle.
type BatchedLocalizationAgreementStatus string

const (
	BatchedLocalizationAgreementStatusIdle     BatchedLocalizationAgreementStatus = "idle"
	BatchedLocalizationAgreementStatusWarming  BatchedLocalizationAgreementStatus = "warming"
	BatchedLocalizationAgreementStatusReady    BatchedLocalizationAgreementStatus = "ready"
	BatchedLocalizationAgreementStatusDraining BatchedLocalizationAgreementStatus = "draining"
	BatchedLocalizationAgreementStatusStopped  BatchedLocalizationAgreementStatus = "stopped"
)

// BatchedLocalizationAgreement is a batched localization agreement. Its code is unique within a tenant.
type BatchedLocalizationAgreement struct {
	Code         string
	Name         string
	ExpiresAt    int
	Channel      string
	ReorderPoint int
	Archived     bool
	Attempts     int
	Timezone     string
	Weight       float64
	Status       BatchedLocalizationAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedLocalizationAgreement) IsTerminal() bool {
	switch b.Status {
	case BatchedLocalizationAgreementStatusStopped:
		return true
	}
	return false
}

func (b *BatchedLocalizationAgreement) CanMoveTo(next BatchedLocalizationAgreementStatus) bool {
	switch b.Status {
	case BatchedLocalizationAgreementStatusIdle:
		return next == BatchedLocalizationAgreementStatusWarming
	case BatchedLocalizationAgreementStatusWarming:
		return next == BatchedLocalizationAgreementStatusDraining
	case BatchedLocalizationAgreementStatusReady:
		return next == BatchedLocalizationAgreementStatusDraining || next == BatchedLocalizationAgreementStatusStopped
	case BatchedLocalizationAgreementStatusDraining:
		return next == BatchedLocalizationAgreementStatusStopped
	}
	return false
}

func (b *BatchedLocalizationAgreement) MoveTo(next BatchedLocalizationAgreementStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched localization agreement %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedLocalizationAgreement) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Name)
}

func (b *BatchedLocalizationAgreement) NetLoad() float64 {
	return math.Round(float64(b.ReorderPoint)*float64(b.ExpiresAt)*100) / 100
}

func (b *BatchedLocalizationAgreement) Copy() *BatchedLocalizationAgreement {
	return &BatchedLocalizationAgreement{
		Code:         b.Code,
		Name:         b.Name,
		ExpiresAt:    b.ExpiresAt,
		Channel:      b.Channel,
		ReorderPoint: b.ReorderPoint,
		Archived:     b.Archived,
		Attempts:     b.Attempts,
		Timezone:     b.Timezone,
		Weight:       b.Weight,
		Status:       b.Status,
	}
}

func (b *BatchedLocalizationAgreement) GroupKey() string {
	return text.Normalize(b.Channel)
}

// NewBatchedLocalizationAgreement starts a batched localization agreement in status idle.
func NewBatchedLocalizationAgreement(code string, name string) *BatchedLocalizationAgreement {
	return &BatchedLocalizationAgreement{
		Code:         code,
		Name:         name,
		ExpiresAt:    0,
		Channel:      "",
		ReorderPoint: 0,
		Archived:     false,
		Attempts:     0,
		Timezone:     "",
		Weight:       0.0,
		Status:       BatchedLocalizationAgreementStatusIdle,
	}
}

// BatchedLocalizationAgreementStore keeps batched localization agreements by code.
type BatchedLocalizationAgreementStore interface {
	Find(code string) (*BatchedLocalizationAgreement, bool)
	Save(item *BatchedLocalizationAgreement)
	Remove(code string) bool
	List() []*BatchedLocalizationAgreement
}

// MemoryBatchedLocalizationAgreementStore keeps records in memory, in the order they were first saved.
type MemoryBatchedLocalizationAgreementStore struct {
	Items map[string]*BatchedLocalizationAgreement
	Order []string
}

var _ BatchedLocalizationAgreementStore = (*MemoryBatchedLocalizationAgreementStore)(nil)

func (m *MemoryBatchedLocalizationAgreementStore) Find(code string) (*BatchedLocalizationAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedLocalizationAgreementStore) Save(item *BatchedLocalizationAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedLocalizationAgreementStore) Remove(code string) bool {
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

func (m *MemoryBatchedLocalizationAgreementStore) List() []*BatchedLocalizationAgreement {
	out := []*BatchedLocalizationAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedLocalizationAgreementStore() BatchedLocalizationAgreementStore {
	return &MemoryBatchedLocalizationAgreementStore{
		Items: map[string]*BatchedLocalizationAgreement{},
		Order: []string{},
	}
}

// CachedBatchedLocalizationAgreementStore serves reads from a short-lived cache in front of another store.
type CachedBatchedLocalizationAgreementStore struct {
	Inner  BatchedLocalizationAgreementStore
	Cache  *cache.TTLCache[*BatchedLocalizationAgreement]
	Hits   int
	Misses int
}

var _ BatchedLocalizationAgreementStore = (*CachedBatchedLocalizationAgreementStore)(nil)

func (c *CachedBatchedLocalizationAgreementStore) Find(code string) (*BatchedLocalizationAgreement, bool) {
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

func (c *CachedBatchedLocalizationAgreementStore) Save(item *BatchedLocalizationAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedLocalizationAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedLocalizationAgreementStore) List() []*BatchedLocalizationAgreement {
	return c.Inner.List()
}

func NewCachedBatchedLocalizationAgreementStore(inner BatchedLocalizationAgreementStore, ttl int, clockValue clock.Clock) BatchedLocalizationAgreementStore {
	return &CachedBatchedLocalizationAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedLocalizationAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedLocalizationAgreementQuery selects batched localization agreements. Empty fields match all.
type BatchedLocalizationAgreementQuery struct {
	Channel   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (b *BatchedLocalizationAgreementQuery) Matches(item *BatchedLocalizationAgreement) bool {
	if b.Channel != "" && text.Normalize(item.Channel) != text.Normalize(b.Channel) {
		return false
	}
	if item.Weight < b.MinWeight {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedLocalizationAgreementQuery) Apply(items []*BatchedLocalizationAgreement) []*BatchedLocalizationAgreement {
	matched := collections.Filter(items, func(candidate *BatchedLocalizationAgreement) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedLocalizationAgreements(store BatchedLocalizationAgreementStore, query *BatchedLocalizationAgreementQuery) []*BatchedLocalizationAgreement {
	return query.Apply(store.List())
}

// BatchedLocalizationAgreementReport totals of batched localization agreements by channel.
type BatchedLocalizationAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedLocalizationAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedLocalizationAgreementReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"channel", "count", "total", "share"})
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

func BuildBatchedLocalizationAgreementReport(title string, items []*BatchedLocalizationAgreement, clockValue clock.Clock) *BatchedLocalizationAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &BatchedLocalizationAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyBatchedLocalizationAgreement names the band a batched localization agreement score falls in.
func ClassifyBatchedLocalizationAgreement(score float64) string {
	if score < 2.7 {
		return "watch"
	}
	if score < 13.9 {
		return "critical"
	}
	if score < 50.1 {
		return "medium"
	}
	if score < 93.1 {
		return "minimal"
	}
	return "elevated"
}

// BatchedLocalizationAgreementBudgetFit counts how many amounts fit in a budget of 59868.0, in order.
func BatchedLocalizationAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59868.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedLocalizationAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeBatchedLocalizationAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
