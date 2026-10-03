// Package bundle holds the catalog feed bundle records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package bundle

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedBundleStatus where a catalog feed bundle is in its life cycle.
type CatalogFeedBundleStatus string

const (
	CatalogFeedBundleStatusCreated   CatalogFeedBundleStatus = "created"
	CatalogFeedBundleStatusValidated CatalogFeedBundleStatus = "validated"
	CatalogFeedBundleStatusPublished CatalogFeedBundleStatus = "published"
	CatalogFeedBundleStatusRetired   CatalogFeedBundleStatus = "retired"
)

// CatalogFeedBundle is a catalog feed bundle. Its code is unique within a tenant.
type CatalogFeedBundle struct {
	Code            string
	Label           string
	BatchSize       int
	Segment         string
	DurationMinutes int
	Phone           string
	ShelfCode       string
	Title           string
	PromoCode       string
	Unit            string
	EndsAt          int
	Status          CatalogFeedBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedBundle) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedBundleStatusRetired:
		return true
	}
	return false
}

func (c *CatalogFeedBundle) CanMoveTo(next CatalogFeedBundleStatus) bool {
	switch c.Status {
	case CatalogFeedBundleStatusCreated:
		return next == CatalogFeedBundleStatusValidated || next == CatalogFeedBundleStatusPublished
	case CatalogFeedBundleStatusValidated:
		switch next {
		case CatalogFeedBundleStatusPublished, CatalogFeedBundleStatusRetired:
			return true
		}
		return false
	case CatalogFeedBundleStatusPublished:
		return next == CatalogFeedBundleStatusRetired
	}
	return false
}

func (c *CatalogFeedBundle) MoveTo(next CatalogFeedBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CatalogFeedBundle) EffectiveLoad() float64 {
	return math.Round(float64(c.BatchSize)*float64(c.EndsAt)*100) / 100
}

func (c *CatalogFeedBundle) Copy() *CatalogFeedBundle {
	return &CatalogFeedBundle{
		Code:            c.Code,
		Label:           c.Label,
		BatchSize:       c.BatchSize,
		Segment:         c.Segment,
		DurationMinutes: c.DurationMinutes,
		Phone:           c.Phone,
		ShelfCode:       c.ShelfCode,
		Title:           c.Title,
		PromoCode:       c.PromoCode,
		Unit:            c.Unit,
		EndsAt:          c.EndsAt,
		Status:          c.Status,
	}
}

func (c *CatalogFeedBundle) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCatalogFeedBundle starts a catalog feed bundle in status created.
func NewCatalogFeedBundle(code string, label string) *CatalogFeedBundle {
	return &CatalogFeedBundle{
		Code:            code,
		Label:           label,
		BatchSize:       0,
		Segment:         "",
		DurationMinutes: 0,
		Phone:           "",
		ShelfCode:       "",
		Title:           "",
		PromoCode:       "",
		Unit:            "",
		EndsAt:          0,
		Status:          CatalogFeedBundleStatusCreated,
	}
}

// CatalogFeedBundleStore keeps catalog feed bundles by code.
type CatalogFeedBundleStore interface {
	Find(code string) (*CatalogFeedBundle, bool)
	Save(item *CatalogFeedBundle)
	Remove(code string) bool
	List() []*CatalogFeedBundle
}

// MemoryCatalogFeedBundleStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedBundleStore struct {
	Items map[string]*CatalogFeedBundle
	Order []string
}

var _ CatalogFeedBundleStore = (*MemoryCatalogFeedBundleStore)(nil)

func (m *MemoryCatalogFeedBundleStore) Find(code string) (*CatalogFeedBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedBundleStore) Save(item *CatalogFeedBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedBundleStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedBundleStore) List() []*CatalogFeedBundle {
	out := []*CatalogFeedBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedBundleStore() CatalogFeedBundleStore {
	return &MemoryCatalogFeedBundleStore{Items: map[string]*CatalogFeedBundle{}, Order: []string{}}
}

// CachedCatalogFeedBundleStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedBundleStore struct {
	Inner  CatalogFeedBundleStore
	Cache  *cache.TTLCache[*CatalogFeedBundle]
	Hits   int
	Misses int
}

var _ CatalogFeedBundleStore = (*CachedCatalogFeedBundleStore)(nil)

func (c *CachedCatalogFeedBundleStore) Find(code string) (*CatalogFeedBundle, bool) {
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

func (c *CachedCatalogFeedBundleStore) Save(item *CatalogFeedBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedBundleStore) List() []*CatalogFeedBundle {
	return c.Inner.List()
}

func NewCachedCatalogFeedBundleStore(inner CatalogFeedBundleStore, ttl int, clockValue clock.Clock) CatalogFeedBundleStore {
	return &CachedCatalogFeedBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedBundleQuery selects catalog feed bundles. Empty fields match all.
type CatalogFeedBundleQuery struct {
	Segment   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *CatalogFeedBundleQuery) Matches(item *CatalogFeedBundle) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedBundleQuery) Apply(items []*CatalogFeedBundle) []*CatalogFeedBundle {
	matched := collections.Filter(items, func(candidate *CatalogFeedBundle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedBundles(store CatalogFeedBundleStore, query *CatalogFeedBundleQuery) []*CatalogFeedBundle {
	return query.Apply(store.List())
}

func CatalogFeedBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func CatalogFeedBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// CatalogFeedBundleBudgetFit counts how many amounts fit in a budget of 25826.0, in order.
func CatalogFeedBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25826.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
