package quota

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

// BuyBoxLedgerStatus where a buy box ledger is in its life cycle.
type BuyBoxLedgerStatus string

const (
	BuyBoxLedgerStatusProposed  BuyBoxLedgerStatus = "proposed"
	BuyBoxLedgerStatusApproved  BuyBoxLedgerStatus = "approved"
	BuyBoxLedgerStatusRejected  BuyBoxLedgerStatus = "rejected"
	BuyBoxLedgerStatusWithdrawn BuyBoxLedgerStatus = "withdrawn"
)

// BuyBoxLedger is one buy box ledger, with what the planners need to act on it.
type BuyBoxLedger struct {
	Code      string
	Label     string
	UpdatedAt int
	Capacity  int
	VendorID  string
	Quantity  int
	Status    BuyBoxLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxLedger) IsTerminal() bool {
	switch b.Status {
	case BuyBoxLedgerStatusWithdrawn:
		return true
	}
	return false
}

func (b *BuyBoxLedger) CanMoveTo(next BuyBoxLedgerStatus) bool {
	switch b.Status {
	case BuyBoxLedgerStatusProposed:
		switch next {
		case BuyBoxLedgerStatusRejected:
			return true
		}
		return false
	case BuyBoxLedgerStatusApproved:
		switch next {
		case BuyBoxLedgerStatusRejected, BuyBoxLedgerStatusWithdrawn:
			return true
		}
		return false
	case BuyBoxLedgerStatusRejected:
		switch next {
		case BuyBoxLedgerStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxLedger) MoveTo(next BuyBoxLedgerStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box ledger %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxLedger) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BuyBoxLedger) WeightedLoad() float64 {
	return math.Round((float64(b.Quantity)-float64(b.Capacity))*100) / 100
}

func (b *BuyBoxLedger) Copy() *BuyBoxLedger {
	return &BuyBoxLedger{
		Code:      b.Code,
		Label:     b.Label,
		UpdatedAt: b.UpdatedAt,
		Capacity:  b.Capacity,
		VendorID:  b.VendorID,
		Quantity:  b.Quantity,
		Status:    b.Status,
	}
}

func (b *BuyBoxLedger) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBuyBoxLedger starts a buy box ledger in status proposed.
func NewBuyBoxLedger(code string, label string) *BuyBoxLedger {
	return &BuyBoxLedger{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Capacity:  0,
		VendorID:  "",
		Quantity:  0,
		Status:    BuyBoxLedgerStatusProposed,
	}
}

// BuyBoxLedgerRule is a rule a buy box ledger must pass. Check returns its problems, or none.
type BuyBoxLedgerRule interface {
	Check(item *BuyBoxLedger) []string
}

type BuyBoxLedgerQuantityRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxLedgerRule = (*BuyBoxLedgerQuantityRangeRule)(nil)

func (b *BuyBoxLedgerQuantityRangeRule) Check(item *BuyBoxLedger) []string {
	value := item.Quantity
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxLedgerCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxLedgerRule = (*BuyBoxLedgerCodePrefixRule)(nil)

func (b *BuyBoxLedgerCodePrefixRule) Check(item *BuyBoxLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BuyBoxLedgerRequiredVendorIDRule struct {
	Message string
}

var _ BuyBoxLedgerRule = (*BuyBoxLedgerRequiredVendorIDRule)(nil)

func (b *BuyBoxLedgerRequiredVendorIDRule) Check(item *BuyBoxLedger) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BuyBoxLedgerValidator runs every rule of a buy box ledger.
type BuyBoxLedgerValidator struct {
	Rules []BuyBoxLedgerRule
}

func (b *BuyBoxLedgerValidator) Validate(item *BuyBoxLedger) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxLedgerValidator) RequireValid(item *BuyBoxLedger) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxLedgerValidator) ValidateAll(items []*BuyBoxLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxLedgerValidator() *BuyBoxLedgerValidator {
	return &BuyBoxLedgerValidator{
		Rules: []BuyBoxLedgerRule{
			&BuyBoxLedgerQuantityRangeRule{Min: 255, Max: 1000},
			&BuyBoxLedgerCodePrefixRule{Prefix: "OPS"},
			&BuyBoxLedgerRequiredVendorIDRule{Message: "buy box ledger needs an entry"},
		},
	}
}

// BuyBoxLedgerStore keeps buy box ledgers by code.
type BuyBoxLedgerStore interface {
	Find(code string) (*BuyBoxLedger, bool)
	Save(item *BuyBoxLedger)
	Remove(code string) bool
	List() []*BuyBoxLedger
}

// MemoryBuyBoxLedgerStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxLedgerStore struct {
	Items map[string]*BuyBoxLedger
	Order []string
}

var _ BuyBoxLedgerStore = (*MemoryBuyBoxLedgerStore)(nil)

func (m *MemoryBuyBoxLedgerStore) Find(code string) (*BuyBoxLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxLedgerStore) Save(item *BuyBoxLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxLedgerStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxLedgerStore) List() []*BuyBoxLedger {
	out := []*BuyBoxLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxLedgerStore() BuyBoxLedgerStore {
	return &MemoryBuyBoxLedgerStore{Items: map[string]*BuyBoxLedger{}, Order: []string{}}
}

// CachedBuyBoxLedgerStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxLedgerStore struct {
	Inner  BuyBoxLedgerStore
	Cache  *cache.TTLCache[*BuyBoxLedger]
	Hits   int
	Misses int
}

var _ BuyBoxLedgerStore = (*CachedBuyBoxLedgerStore)(nil)

func (c *CachedBuyBoxLedgerStore) Find(code string) (*BuyBoxLedger, bool) {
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

func (c *CachedBuyBoxLedgerStore) Save(item *BuyBoxLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxLedgerStore) List() []*BuyBoxLedger {
	return c.Inner.List()
}

func NewCachedBuyBoxLedgerStore(inner BuyBoxLedgerStore, ttl int, clockValue clock.Clock) BuyBoxLedgerStore {
	return &CachedBuyBoxLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxLedgerQuery selects buy box ledgers. Empty fields match all.
type BuyBoxLedgerQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (b *BuyBoxLedgerQuery) Matches(item *BuyBoxLedger) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.UpdatedAt < b.MinUpdatedAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxLedgerQuery) Apply(items []*BuyBoxLedger) []*BuyBoxLedger {
	matched := collections.Filter(items, func(candidate *BuyBoxLedger) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxLedgers(store BuyBoxLedgerStore, query *BuyBoxLedgerQuery) []*BuyBoxLedger {
	return query.Apply(store.List())
}

// BuyBoxLedgerReport totals of buy box ledgers by label.
type BuyBoxLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxLedgerReport) Render() string {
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

func BuildBuyBoxLedgerReport(title string, items []*BuyBoxLedger, clockValue clock.Clock) *BuyBoxLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &BuyBoxLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeBuyBoxLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func BuyBoxLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func BuyBoxLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BuyBoxLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
