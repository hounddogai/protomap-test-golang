package profile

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

// BatchedBuyBoxLedgerStatus where a batched buy box ledger is in its life cycle.
type BatchedBuyBoxLedgerStatus string

const (
	BatchedBuyBoxLedgerStatusPlanned    BatchedBuyBoxLedgerStatus = "planned"
	BatchedBuyBoxLedgerStatusScheduled  BatchedBuyBoxLedgerStatus = "scheduled"
	BatchedBuyBoxLedgerStatusInProgress BatchedBuyBoxLedgerStatus = "in_progress"
	BatchedBuyBoxLedgerStatusCompleted  BatchedBuyBoxLedgerStatus = "completed"
	BatchedBuyBoxLedgerStatusCancelled  BatchedBuyBoxLedgerStatus = "cancelled"
)

// BatchedBuyBoxLedger is a batched buy box ledger. Its code is unique within a tenant.
type BatchedBuyBoxLedger struct {
	Code         string
	Label        string
	LeadTimeDays int
	Weight       float64
	BatchSize    int
	PromoCode    string
	Status       BatchedBuyBoxLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedBuyBoxLedger) IsTerminal() bool {
	switch b.Status {
	case BatchedBuyBoxLedgerStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedBuyBoxLedger) CanMoveTo(next BatchedBuyBoxLedgerStatus) bool {
	switch b.Status {
	case BatchedBuyBoxLedgerStatusPlanned:
		return next == BatchedBuyBoxLedgerStatusCompleted || next == BatchedBuyBoxLedgerStatusCancelled
	case BatchedBuyBoxLedgerStatusScheduled:
		return next == BatchedBuyBoxLedgerStatusCompleted
	case BatchedBuyBoxLedgerStatusInProgress:
		switch next {
		case BatchedBuyBoxLedgerStatusCompleted, BatchedBuyBoxLedgerStatusCancelled:
			return true
		}
		return false
	case BatchedBuyBoxLedgerStatusCompleted:
		return next == BatchedBuyBoxLedgerStatusCancelled
	}
	return false
}

func (b *BatchedBuyBoxLedger) MoveTo(next BatchedBuyBoxLedgerStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched buy box ledger %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedBuyBoxLedger) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BatchedBuyBoxLedger) AdjustedLoad() float64 {
	return math.Round(b.Weight*float64(b.LeadTimeDays)*100) / 100
}

func (b *BatchedBuyBoxLedger) Copy() *BatchedBuyBoxLedger {
	return &BatchedBuyBoxLedger{
		Code:         b.Code,
		Label:        b.Label,
		LeadTimeDays: b.LeadTimeDays,
		Weight:       b.Weight,
		BatchSize:    b.BatchSize,
		PromoCode:    b.PromoCode,
		Status:       b.Status,
	}
}

func (b *BatchedBuyBoxLedger) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedBuyBoxLedger starts a batched buy box ledger in status planned.
func NewBatchedBuyBoxLedger(code string, label string) *BatchedBuyBoxLedger {
	return &BatchedBuyBoxLedger{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Weight:       0.0,
		BatchSize:    0,
		PromoCode:    "",
		Status:       BatchedBuyBoxLedgerStatusPlanned,
	}
}

// BatchedBuyBoxLedgerStore keeps batched buy box ledgers by code.
type BatchedBuyBoxLedgerStore interface {
	Find(code string) (*BatchedBuyBoxLedger, bool)
	Save(item *BatchedBuyBoxLedger)
	Remove(code string) bool
	List() []*BatchedBuyBoxLedger
}

// MemoryBatchedBuyBoxLedgerStore keeps records in memory, in the order they were first saved.
type MemoryBatchedBuyBoxLedgerStore struct {
	Items map[string]*BatchedBuyBoxLedger
	Order []string
}

var _ BatchedBuyBoxLedgerStore = (*MemoryBatchedBuyBoxLedgerStore)(nil)

func (m *MemoryBatchedBuyBoxLedgerStore) Find(code string) (*BatchedBuyBoxLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedBuyBoxLedgerStore) Save(item *BatchedBuyBoxLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedBuyBoxLedgerStore) Remove(code string) bool {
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

func (m *MemoryBatchedBuyBoxLedgerStore) List() []*BatchedBuyBoxLedger {
	out := []*BatchedBuyBoxLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedBuyBoxLedgerStore() BatchedBuyBoxLedgerStore {
	return &MemoryBatchedBuyBoxLedgerStore{Items: map[string]*BatchedBuyBoxLedger{}, Order: []string{}}
}

// CachedBatchedBuyBoxLedgerStore serves reads from a short-lived cache in front of another store.
type CachedBatchedBuyBoxLedgerStore struct {
	Inner  BatchedBuyBoxLedgerStore
	Cache  *cache.TTLCache[*BatchedBuyBoxLedger]
	Hits   int
	Misses int
}

var _ BatchedBuyBoxLedgerStore = (*CachedBatchedBuyBoxLedgerStore)(nil)

func (c *CachedBatchedBuyBoxLedgerStore) Find(code string) (*BatchedBuyBoxLedger, bool) {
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

func (c *CachedBatchedBuyBoxLedgerStore) Save(item *BatchedBuyBoxLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedBuyBoxLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedBuyBoxLedgerStore) List() []*BatchedBuyBoxLedger {
	return c.Inner.List()
}

func NewCachedBatchedBuyBoxLedgerStore(inner BatchedBuyBoxLedgerStore, ttl int, clockValue clock.Clock) BatchedBuyBoxLedgerStore {
	return &CachedBatchedBuyBoxLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedBuyBoxLedger](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedBuyBoxLedgerQuery selects batched buy box ledgers. Empty fields match all.
type BatchedBuyBoxLedgerQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (b *BatchedBuyBoxLedgerQuery) Matches(item *BatchedBuyBoxLedger) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.LeadTimeDays < b.MinLeadTimeDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedBuyBoxLedgerQuery) Apply(items []*BatchedBuyBoxLedger) []*BatchedBuyBoxLedger {
	matched := collections.Filter(items, func(candidate *BatchedBuyBoxLedger) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedBuyBoxLedgers(store BatchedBuyBoxLedgerStore, query *BatchedBuyBoxLedgerQuery) []*BatchedBuyBoxLedger {
	return query.Apply(store.List())
}

// BatchedBuyBoxLedgerReport totals of batched buy box ledgers by label.
type BatchedBuyBoxLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedBuyBoxLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedBuyBoxLedgerReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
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

func BuildBatchedBuyBoxLedgerReport(title string, items []*BatchedBuyBoxLedger, clockValue clock.Clock) *BatchedBuyBoxLedgerReport {
	groups := collections.GroupBy(items, func(entry *BatchedBuyBoxLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedBuyBoxLedger) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedBuyBoxLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeBatchedBuyBoxLedgerCode puts a batched buy box ledger code in its canonical BBBL- form.
func NormalizeBatchedBuyBoxLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBBL-") {
		return clean
	}
	return fmt.Sprintf("BBBL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeBatchedBuyBoxLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
