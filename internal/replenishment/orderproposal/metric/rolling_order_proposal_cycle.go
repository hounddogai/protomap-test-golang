package metric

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingOrderProposalCycleStatus where a rolling order proposal cycle is in its life cycle.
type RollingOrderProposalCycleStatus string

const (
	RollingOrderProposalCycleStatusProposed  RollingOrderProposalCycleStatus = "proposed"
	RollingOrderProposalCycleStatusApproved  RollingOrderProposalCycleStatus = "approved"
	RollingOrderProposalCycleStatusRejected  RollingOrderProposalCycleStatus = "rejected"
	RollingOrderProposalCycleStatusWithdrawn RollingOrderProposalCycleStatus = "withdrawn"
)

// RollingOrderProposalCycle is a rolling order proposal cycle. Its code is unique within a tenant.
type RollingOrderProposalCycle struct {
	Code         string
	Title        string
	BasketSize   int
	Weight       float64
	ShelfCode    string
	CreatedAt    int
	Limit        int
	Channel      string
	Version      int
	ContactEmail string
	Status       RollingOrderProposalCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingOrderProposalCycle) IsTerminal() bool {
	switch r.Status {
	case RollingOrderProposalCycleStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingOrderProposalCycle) CanMoveTo(next RollingOrderProposalCycleStatus) bool {
	switch r.Status {
	case RollingOrderProposalCycleStatusProposed:
		switch next {
		case RollingOrderProposalCycleStatusWithdrawn:
			return true
		}
		return false
	case RollingOrderProposalCycleStatusApproved:
		switch next {
		case RollingOrderProposalCycleStatusRejected:
			return true
		}
		return false
	case RollingOrderProposalCycleStatusRejected:
		return next == RollingOrderProposalCycleStatusWithdrawn
	}
	return false
}

func (r *RollingOrderProposalCycle) MoveTo(next RollingOrderProposalCycleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling order proposal cycle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	r.Version += 1
	return nil
}

func (r *RollingOrderProposalCycle) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RollingOrderProposalCycle) NetLoad() float64 {
	return math.Round((float64(r.BasketSize)-float64(r.Version))*100) / 100
}

func (r *RollingOrderProposalCycle) Copy() *RollingOrderProposalCycle {
	return &RollingOrderProposalCycle{
		Code:         r.Code,
		Title:        r.Title,
		BasketSize:   r.BasketSize,
		Weight:       r.Weight,
		ShelfCode:    r.ShelfCode,
		CreatedAt:    r.CreatedAt,
		Limit:        r.Limit,
		Channel:      r.Channel,
		Version:      r.Version,
		ContactEmail: r.ContactEmail,
		Status:       r.Status,
	}
}

func (r *RollingOrderProposalCycle) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingOrderProposalCycle starts a rolling order proposal cycle in status proposed.
func NewRollingOrderProposalCycle(code string, title string) *RollingOrderProposalCycle {
	return &RollingOrderProposalCycle{
		Code:         code,
		Title:        title,
		BasketSize:   0,
		Weight:       0.0,
		ShelfCode:    "",
		CreatedAt:    0,
		Limit:        0,
		Channel:      "",
		Version:      0,
		ContactEmail: "",
		Status:       RollingOrderProposalCycleStatusProposed,
	}
}

// RollingOrderProposalCycleStore keeps rolling order proposal cycles by code.
type RollingOrderProposalCycleStore interface {
	Find(code string) (*RollingOrderProposalCycle, bool)
	Save(item *RollingOrderProposalCycle)
	Remove(code string) bool
	List() []*RollingOrderProposalCycle
}

// MemoryRollingOrderProposalCycleStore keeps records in memory, in the order they were first saved.
type MemoryRollingOrderProposalCycleStore struct {
	Items map[string]*RollingOrderProposalCycle
	Order []string
}

var _ RollingOrderProposalCycleStore = (*MemoryRollingOrderProposalCycleStore)(nil)

func (m *MemoryRollingOrderProposalCycleStore) Find(code string) (*RollingOrderProposalCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingOrderProposalCycleStore) Save(item *RollingOrderProposalCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingOrderProposalCycleStore) Remove(code string) bool {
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

func (m *MemoryRollingOrderProposalCycleStore) List() []*RollingOrderProposalCycle {
	out := []*RollingOrderProposalCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingOrderProposalCycleStore() RollingOrderProposalCycleStore {
	return &MemoryRollingOrderProposalCycleStore{
		Items: map[string]*RollingOrderProposalCycle{},
		Order: []string{},
	}
}

// CachedRollingOrderProposalCycleStore serves reads from a short-lived cache in front of another store.
type CachedRollingOrderProposalCycleStore struct {
	Inner  RollingOrderProposalCycleStore
	Cache  *cache.TTLCache[*RollingOrderProposalCycle]
	Hits   int
	Misses int
}

var _ RollingOrderProposalCycleStore = (*CachedRollingOrderProposalCycleStore)(nil)

func (c *CachedRollingOrderProposalCycleStore) Find(code string) (*RollingOrderProposalCycle, bool) {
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

func (c *CachedRollingOrderProposalCycleStore) Save(item *RollingOrderProposalCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingOrderProposalCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingOrderProposalCycleStore) List() []*RollingOrderProposalCycle {
	return c.Inner.List()
}

func NewCachedRollingOrderProposalCycleStore(inner RollingOrderProposalCycleStore, ttl int, clockValue clock.Clock) RollingOrderProposalCycleStore {
	return &CachedRollingOrderProposalCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingOrderProposalCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingOrderProposalCycleQuery selects rolling order proposal cycles. Empty fields match all.
type RollingOrderProposalCycleQuery struct {
	Channel  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (r *RollingOrderProposalCycleQuery) Matches(item *RollingOrderProposalCycle) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Limit < r.MinLimit {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingOrderProposalCycleQuery) Apply(items []*RollingOrderProposalCycle) []*RollingOrderProposalCycle {
	matched := collections.Filter(items, func(candidate *RollingOrderProposalCycle) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingOrderProposalCycles(store RollingOrderProposalCycleStore, query *RollingOrderProposalCycleQuery) []*RollingOrderProposalCycle {
	return query.Apply(store.List())
}

// RollingOrderProposalCycleReport totals of rolling order proposal cycles by channel.
type RollingOrderProposalCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingOrderProposalCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingOrderProposalCycleReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"channel", "count", "total", "share"})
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

func BuildRollingOrderProposalCycleReport(title string, items []*RollingOrderProposalCycle, clockValue clock.Clock) *RollingOrderProposalCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &RollingOrderProposalCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RollingOrderProposalCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRollingOrderProposalCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRollingOrderProposalCycle runs the default retry policy against a probe that succeeds late.
func ProbeRollingOrderProposalCycle() int {
	policy := retry.DefaultPolicy("rolling-order-proposal-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
