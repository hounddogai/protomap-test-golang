package planogrampolicy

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

// PlanogramNoticeStatus where a planogram notice is in its life cycle.
type PlanogramNoticeStatus string

const (
	PlanogramNoticeStatusProposed  PlanogramNoticeStatus = "proposed"
	PlanogramNoticeStatusApproved  PlanogramNoticeStatus = "approved"
	PlanogramNoticeStatusRejected  PlanogramNoticeStatus = "rejected"
	PlanogramNoticeStatusWithdrawn PlanogramNoticeStatus = "withdrawn"
)

// PlanogramNotice is the record of a planogram notice and its current status.
type PlanogramNotice struct {
	Code         string
	Name         string
	ReorderPoint int
	Amount       float64
	WindowDays   int
	SKU          string
	Status       PlanogramNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramNotice) IsTerminal() bool {
	switch p.Status {
	case PlanogramNoticeStatusWithdrawn:
		return true
	}
	return false
}

func (p *PlanogramNotice) CanMoveTo(next PlanogramNoticeStatus) bool {
	switch p.Status {
	case PlanogramNoticeStatusProposed:
		switch next {
		case PlanogramNoticeStatusRejected, PlanogramNoticeStatusWithdrawn:
			return true
		}
		return false
	case PlanogramNoticeStatusApproved:
		switch next {
		case PlanogramNoticeStatusWithdrawn:
			return true
		}
		return false
	case PlanogramNoticeStatusRejected:
		switch next {
		case PlanogramNoticeStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramNotice) MoveTo(next PlanogramNoticeStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram notice %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramNotice) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PlanogramNotice) NetLoad() float64 {
	return math.Round(p.Amount*float64(p.ReorderPoint)*100) / 100
}

func (p *PlanogramNotice) Copy() *PlanogramNotice {
	return &PlanogramNotice{
		Code:         p.Code,
		Name:         p.Name,
		ReorderPoint: p.ReorderPoint,
		Amount:       p.Amount,
		WindowDays:   p.WindowDays,
		SKU:          p.SKU,
		Status:       p.Status,
	}
}

func (p *PlanogramNotice) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPlanogramNotice starts a planogram notice in status proposed.
func NewPlanogramNotice(code string, name string) *PlanogramNotice {
	return &PlanogramNotice{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Amount:       0.0,
		WindowDays:   0,
		SKU:          "",
		Status:       PlanogramNoticeStatusProposed,
	}
}

// PlanogramNoticeStore keeps planogram notices by code.
type PlanogramNoticeStore interface {
	Find(code string) (*PlanogramNotice, bool)
	Save(item *PlanogramNotice)
	Remove(code string) bool
	List() []*PlanogramNotice
}

// MemoryPlanogramNoticeStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramNoticeStore struct {
	Items map[string]*PlanogramNotice
	Order []string
}

var _ PlanogramNoticeStore = (*MemoryPlanogramNoticeStore)(nil)

func (m *MemoryPlanogramNoticeStore) Find(code string) (*PlanogramNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramNoticeStore) Save(item *PlanogramNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramNoticeStore) Remove(code string) bool {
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

func (m *MemoryPlanogramNoticeStore) List() []*PlanogramNotice {
	out := []*PlanogramNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramNoticeStore() PlanogramNoticeStore {
	return &MemoryPlanogramNoticeStore{Items: map[string]*PlanogramNotice{}, Order: []string{}}
}

// CachedPlanogramNoticeStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramNoticeStore struct {
	Inner  PlanogramNoticeStore
	Cache  *cache.TTLCache[*PlanogramNotice]
	Hits   int
	Misses int
}

var _ PlanogramNoticeStore = (*CachedPlanogramNoticeStore)(nil)

func (c *CachedPlanogramNoticeStore) Find(code string) (*PlanogramNotice, bool) {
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

func (c *CachedPlanogramNoticeStore) Save(item *PlanogramNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramNoticeStore) List() []*PlanogramNotice {
	return c.Inner.List()
}

func NewCachedPlanogramNoticeStore(inner PlanogramNoticeStore, ttl int, clockValue clock.Clock) PlanogramNoticeStore {
	return &CachedPlanogramNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramNoticeQuery selects planogram notices. Empty fields match all.
type PlanogramNoticeQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (p *PlanogramNoticeQuery) Matches(item *PlanogramNotice) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.WindowDays < p.MinWindowDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramNoticeQuery) Apply(items []*PlanogramNotice) []*PlanogramNotice {
	matched := collections.Filter(items, func(candidate *PlanogramNotice) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramNotices(store PlanogramNoticeStore, query *PlanogramNoticeQuery) []*PlanogramNotice {
	return query.Apply(store.List())
}

// PlanogramNoticeReport totals of planogram notices by name.
type PlanogramNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramNoticeReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPlanogramNoticeReport(title string, items []*PlanogramNotice, clockValue clock.Clock) *PlanogramNoticeReport {
	groups := collections.GroupBy(items, func(entry *PlanogramNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PlanogramNotice) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PlanogramNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PlanogramNoticeBudgetFit counts how many amounts fit in a budget of 20120.0, in order.
func PlanogramNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20120.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePlanogramNoticeCode puts a planogram notice code in its canonical PN- form.
func NormalizePlanogramNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PN-") {
		return clean
	}
	return fmt.Sprintf("PN-%v", strings.ReplaceAll(clean, " ", "-"))
}
