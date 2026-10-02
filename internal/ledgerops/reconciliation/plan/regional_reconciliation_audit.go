package plan

import (
	"fmt"
	"math"
	"slices"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalReconciliationAuditStatus where a regional reconciliation audit is in its life cycle.
type RegionalReconciliationAuditStatus string

const (
	RegionalReconciliationAuditStatusCreated   RegionalReconciliationAuditStatus = "created"
	RegionalReconciliationAuditStatusValidated RegionalReconciliationAuditStatus = "validated"
	RegionalReconciliationAuditStatusPublished RegionalReconciliationAuditStatus = "published"
	RegionalReconciliationAuditStatusRetired   RegionalReconciliationAuditStatus = "retired"
)

// RegionalReconciliationAudit is a regional reconciliation audit. Its code is unique within a tenant.
type RegionalReconciliationAudit struct {
	Code    string
	Label   string
	Weight  float64
	Maximum float64
	Visible bool
	Ceiling float64
	Status  RegionalReconciliationAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalReconciliationAudit) IsTerminal() bool {
	switch r.Status {
	case RegionalReconciliationAuditStatusRetired:
		return true
	}
	return false
}

func (r *RegionalReconciliationAudit) CanMoveTo(next RegionalReconciliationAuditStatus) bool {
	switch r.Status {
	case RegionalReconciliationAuditStatusCreated:
		return next == RegionalReconciliationAuditStatusValidated
	case RegionalReconciliationAuditStatusValidated:
		return next == RegionalReconciliationAuditStatusPublished || next == RegionalReconciliationAuditStatusRetired
	case RegionalReconciliationAuditStatusPublished:
		switch next {
		case RegionalReconciliationAuditStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalReconciliationAudit) MoveTo(next RegionalReconciliationAuditStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional reconciliation audit %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalReconciliationAudit) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RegionalReconciliationAudit) ProjectedTotal() float64 {
	return math.Round((r.Weight+r.Maximum)*100) / 100
}

func (r *RegionalReconciliationAudit) Copy() *RegionalReconciliationAudit {
	return &RegionalReconciliationAudit{
		Code:    r.Code,
		Label:   r.Label,
		Weight:  r.Weight,
		Maximum: r.Maximum,
		Visible: r.Visible,
		Ceiling: r.Ceiling,
		Status:  r.Status,
	}
}

func (r *RegionalReconciliationAudit) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalReconciliationAudit starts a regional reconciliation audit in status created.
func NewRegionalReconciliationAudit(code string, label string) *RegionalReconciliationAudit {
	return &RegionalReconciliationAudit{
		Code:    code,
		Label:   label,
		Weight:  0.0,
		Maximum: 0.0,
		Visible: false,
		Ceiling: 0.0,
		Status:  RegionalReconciliationAuditStatusCreated,
	}
}

// RegionalReconciliationAuditStore keeps regional reconciliation audits by code.
type RegionalReconciliationAuditStore interface {
	Find(code string) (*RegionalReconciliationAudit, bool)
	Save(item *RegionalReconciliationAudit)
	Remove(code string) bool
	List() []*RegionalReconciliationAudit
}

// MemoryRegionalReconciliationAuditStore keeps records in memory, in the order they were first saved.
type MemoryRegionalReconciliationAuditStore struct {
	Items map[string]*RegionalReconciliationAudit
	Order []string
}

var _ RegionalReconciliationAuditStore = (*MemoryRegionalReconciliationAuditStore)(nil)

func (m *MemoryRegionalReconciliationAuditStore) Find(code string) (*RegionalReconciliationAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalReconciliationAuditStore) Save(item *RegionalReconciliationAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalReconciliationAuditStore) Remove(code string) bool {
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

func (m *MemoryRegionalReconciliationAuditStore) List() []*RegionalReconciliationAudit {
	out := []*RegionalReconciliationAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalReconciliationAuditStore() RegionalReconciliationAuditStore {
	return &MemoryRegionalReconciliationAuditStore{
		Items: map[string]*RegionalReconciliationAudit{},
		Order: []string{},
	}
}

// CachedRegionalReconciliationAuditStore serves reads from a short-lived cache in front of another store.
type CachedRegionalReconciliationAuditStore struct {
	Inner  RegionalReconciliationAuditStore
	Cache  *cache.TTLCache[*RegionalReconciliationAudit]
	Hits   int
	Misses int
}

var _ RegionalReconciliationAuditStore = (*CachedRegionalReconciliationAuditStore)(nil)

func (c *CachedRegionalReconciliationAuditStore) Find(code string) (*RegionalReconciliationAudit, bool) {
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

func (c *CachedRegionalReconciliationAuditStore) Save(item *RegionalReconciliationAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalReconciliationAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalReconciliationAuditStore) List() []*RegionalReconciliationAudit {
	return c.Inner.List()
}

func NewCachedRegionalReconciliationAuditStore(inner RegionalReconciliationAuditStore, ttl int, clockValue clock.Clock) RegionalReconciliationAuditStore {
	return &CachedRegionalReconciliationAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalReconciliationAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalReconciliationAuditQuery selects regional reconciliation audits. Empty fields match all.
type RegionalReconciliationAuditQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (r *RegionalReconciliationAuditQuery) Matches(item *RegionalReconciliationAudit) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Weight < r.MinWeight {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalReconciliationAuditQuery) Apply(items []*RegionalReconciliationAudit) []*RegionalReconciliationAudit {
	matched := collections.Filter(items, func(candidate *RegionalReconciliationAudit) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalReconciliationAudits(store RegionalReconciliationAuditStore, query *RegionalReconciliationAuditQuery) []*RegionalReconciliationAudit {
	return query.Apply(store.List())
}

// ClassifyRegionalReconciliationAudit names the band a regional reconciliation audit score falls in.
func ClassifyRegionalReconciliationAudit(score float64) string {
	if score < 41.7 {
		return "ok"
	}
	if score < 71.2 {
		return "elevated"
	}
	if score < 99.0 {
		return "low"
	}
	return "medium"
}

func RegionalReconciliationAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRegionalReconciliationAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
