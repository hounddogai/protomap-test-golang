// Package audit holds the preference audit records of clienteling's preference work, and the rules, stores,
// and calculations around them.
package audit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceAuditStatus where a preference audit is in its life cycle.
type PreferenceAuditStatus string

const (
	PreferenceAuditStatusOpen     PreferenceAuditStatus = "open"
	PreferenceAuditStatusInReview PreferenceAuditStatus = "in_review"
	PreferenceAuditStatusResolved PreferenceAuditStatus = "resolved"
	PreferenceAuditStatusReopened PreferenceAuditStatus = "reopened"
	PreferenceAuditStatusArchived PreferenceAuditStatus = "archived"
)

// PreferenceAudit is a preference audit. Its code is unique within a tenant.
type PreferenceAudit struct {
	Code       string
	Name       string
	Aisle      string
	MarginRate float64
	Margin     float64
	Status     PreferenceAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceAudit) IsTerminal() bool {
	switch p.Status {
	case PreferenceAuditStatusArchived:
		return true
	}
	return false
}

func (p *PreferenceAudit) CanMoveTo(next PreferenceAuditStatus) bool {
	switch p.Status {
	case PreferenceAuditStatusOpen:
		switch next {
		case PreferenceAuditStatusInReview:
			return true
		}
		return false
	case PreferenceAuditStatusInReview:
		return next == PreferenceAuditStatusResolved || next == PreferenceAuditStatusReopened
	case PreferenceAuditStatusResolved:
		return next == PreferenceAuditStatusReopened
	case PreferenceAuditStatusReopened:
		switch next {
		case PreferenceAuditStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceAudit) MoveTo(next PreferenceAuditStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference audit %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceAudit) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PreferenceAudit) EffectiveTotal() float64 {
	return math.Round((p.Margin-p.MarginRate)*100) / 100
}

func (p *PreferenceAudit) Copy() *PreferenceAudit {
	return &PreferenceAudit{
		Code:       p.Code,
		Name:       p.Name,
		Aisle:      p.Aisle,
		MarginRate: p.MarginRate,
		Margin:     p.Margin,
		Status:     p.Status,
	}
}

func (p *PreferenceAudit) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPreferenceAudit starts a preference audit in status open.
func NewPreferenceAudit(code string, name string) *PreferenceAudit {
	return &PreferenceAudit{
		Code:       code,
		Name:       name,
		Aisle:      "",
		MarginRate: 0.0,
		Margin:     0.0,
		Status:     PreferenceAuditStatusOpen,
	}
}

// PreferenceAuditStore keeps preference audits by code.
type PreferenceAuditStore interface {
	Find(code string) (*PreferenceAudit, bool)
	Save(item *PreferenceAudit)
	Remove(code string) bool
	List() []*PreferenceAudit
}

// MemoryPreferenceAuditStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceAuditStore struct {
	Items map[string]*PreferenceAudit
	Order []string
}

var _ PreferenceAuditStore = (*MemoryPreferenceAuditStore)(nil)

func (m *MemoryPreferenceAuditStore) Find(code string) (*PreferenceAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceAuditStore) Save(item *PreferenceAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceAuditStore) Remove(code string) bool {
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

func (m *MemoryPreferenceAuditStore) List() []*PreferenceAudit {
	out := []*PreferenceAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceAuditStore() PreferenceAuditStore {
	return &MemoryPreferenceAuditStore{Items: map[string]*PreferenceAudit{}, Order: []string{}}
}

// CachedPreferenceAuditStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceAuditStore struct {
	Inner  PreferenceAuditStore
	Cache  *cache.TTLCache[*PreferenceAudit]
	Hits   int
	Misses int
}

var _ PreferenceAuditStore = (*CachedPreferenceAuditStore)(nil)

func (c *CachedPreferenceAuditStore) Find(code string) (*PreferenceAudit, bool) {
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

func (c *CachedPreferenceAuditStore) Save(item *PreferenceAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceAuditStore) List() []*PreferenceAudit {
	return c.Inner.List()
}

func NewCachedPreferenceAuditStore(inner PreferenceAuditStore, ttl int, clockValue clock.Clock) PreferenceAuditStore {
	return &CachedPreferenceAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceAuditQuery selects preference audits. Empty fields match all.
type PreferenceAuditQuery struct {
	Name          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PreferenceAuditQuery) Matches(item *PreferenceAudit) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceAuditQuery) Apply(items []*PreferenceAudit) []*PreferenceAudit {
	matched := collections.Filter(items, func(candidate *PreferenceAudit) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceAudits(store PreferenceAuditStore, query *PreferenceAuditQuery) []*PreferenceAudit {
	return query.Apply(store.List())
}

// PreferenceAuditReport totals of preference audits by name.
type PreferenceAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceAuditReport) Render() string {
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

func BuildPreferenceAuditReport(title string, items []*PreferenceAudit, clockValue clock.Clock) *PreferenceAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &PreferenceAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PreferenceAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PreferenceAuditBudgetFit counts how many amounts fit in a budget of 78100.0, in order.
func PreferenceAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78100.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
