package baseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateLedgerStatus where a rebate ledger is in its life cycle.
type RebateLedgerStatus string

const (
	RebateLedgerStatusCreated   RebateLedgerStatus = "created"
	RebateLedgerStatusValidated RebateLedgerStatus = "validated"
	RebateLedgerStatusPublished RebateLedgerStatus = "published"
	RebateLedgerStatusRetired   RebateLedgerStatus = "retired"
)

// RebateLedger is one rebate ledger, with what the planners need to act on it.
type RebateLedger struct {
	Code         string
	Name         string
	Channel      string
	Score        float64
	Phone        string
	ContactEmail string
	Status       RebateLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateLedger) IsTerminal() bool {
	switch r.Status {
	case RebateLedgerStatusRetired:
		return true
	}
	return false
}

func (r *RebateLedger) CanMoveTo(next RebateLedgerStatus) bool {
	switch r.Status {
	case RebateLedgerStatusCreated:
		return next == RebateLedgerStatusValidated || next == RebateLedgerStatusRetired
	case RebateLedgerStatusValidated:
		return next == RebateLedgerStatusRetired
	case RebateLedgerStatusPublished:
		switch next {
		case RebateLedgerStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RebateLedger) MoveTo(next RebateLedgerStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate ledger %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateLedger) Label() string {
	return fmt.Sprintf("%v %v", "rebate ledger", r.Code)
}

func (r *RebateLedger) MeasuredValue() float64 {
	return r.Score
}

func (r *RebateLedger) Copy() *RebateLedger {
	return &RebateLedger{
		Code:         r.Code,
		Name:         r.Name,
		Channel:      r.Channel,
		Score:        r.Score,
		Phone:        r.Phone,
		ContactEmail: r.ContactEmail,
		Status:       r.Status,
	}
}

func (r *RebateLedger) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRebateLedger starts a rebate ledger in status created.
func NewRebateLedger(code string, name string) *RebateLedger {
	return &RebateLedger{
		Code:         code,
		Name:         name,
		Channel:      "",
		Score:        0.0,
		Phone:        "",
		ContactEmail: "",
		Status:       RebateLedgerStatusCreated,
	}
}

// RebateLedgerStore keeps rebate ledgers by code.
type RebateLedgerStore interface {
	Find(code string) (*RebateLedger, bool)
	Save(item *RebateLedger)
	Remove(code string) bool
	List() []*RebateLedger
}

// MemoryRebateLedgerStore keeps records in memory, in the order they were first saved.
type MemoryRebateLedgerStore struct {
	Items map[string]*RebateLedger
	Order []string
}

var _ RebateLedgerStore = (*MemoryRebateLedgerStore)(nil)

func (m *MemoryRebateLedgerStore) Find(code string) (*RebateLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateLedgerStore) Save(item *RebateLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateLedgerStore) Remove(code string) bool {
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

func (m *MemoryRebateLedgerStore) List() []*RebateLedger {
	out := []*RebateLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateLedgerStore() RebateLedgerStore {
	return &MemoryRebateLedgerStore{Items: map[string]*RebateLedger{}, Order: []string{}}
}

// CachedRebateLedgerStore serves reads from a short-lived cache in front of another store.
type CachedRebateLedgerStore struct {
	Inner  RebateLedgerStore
	Cache  *cache.TTLCache[*RebateLedger]
	Hits   int
	Misses int
}

var _ RebateLedgerStore = (*CachedRebateLedgerStore)(nil)

func (c *CachedRebateLedgerStore) Find(code string) (*RebateLedger, bool) {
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

func (c *CachedRebateLedgerStore) Save(item *RebateLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateLedgerStore) List() []*RebateLedger {
	return c.Inner.List()
}

func NewCachedRebateLedgerStore(inner RebateLedgerStore, ttl int, clockValue clock.Clock) RebateLedgerStore {
	return &CachedRebateLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateLedgerQuery selects rebate ledgers. Empty fields match all.
type RebateLedgerQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (r *RebateLedgerQuery) Matches(item *RebateLedger) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Score < r.MinScore {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateLedgerQuery) Apply(items []*RebateLedger) []*RebateLedger {
	matched := collections.Filter(items, func(candidate *RebateLedger) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateLedgers(store RebateLedgerStore, query *RebateLedgerQuery) []*RebateLedger {
	return query.Apply(store.List())
}

// NormalizeRebateLedgerCode puts a rebate ledger code in its canonical RL- form.
func NormalizeRebateLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RL-") {
		return clean
	}
	return fmt.Sprintf("RL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RebateLedgerBudgetFit counts how many amounts fit in a budget of 52912.0, in order.
func RebateLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52912.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RebateLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
