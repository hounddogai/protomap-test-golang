package review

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

// CatalogFeedExceptionStatus where a catalog feed exception is in its life cycle.
type CatalogFeedExceptionStatus string

const (
	CatalogFeedExceptionStatusPlanned    CatalogFeedExceptionStatus = "planned"
	CatalogFeedExceptionStatusScheduled  CatalogFeedExceptionStatus = "scheduled"
	CatalogFeedExceptionStatusInProgress CatalogFeedExceptionStatus = "in_progress"
	CatalogFeedExceptionStatusCompleted  CatalogFeedExceptionStatus = "completed"
	CatalogFeedExceptionStatusCancelled  CatalogFeedExceptionStatus = "cancelled"
)

// CatalogFeedException is the record of a catalog feed exception and its current status.
type CatalogFeedException struct {
	Code      string
	Title     string
	Country   string
	Visible   bool
	ListPrice float64
	Retries   int
	BatchSize int
	CreatedAt int
	Region    string
	Locale    string
	Status    CatalogFeedExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedException) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedExceptionStatusCancelled:
		return true
	}
	return false
}

func (c *CatalogFeedException) CanMoveTo(next CatalogFeedExceptionStatus) bool {
	switch c.Status {
	case CatalogFeedExceptionStatusPlanned:
		switch next {
		case CatalogFeedExceptionStatusCancelled:
			return true
		}
		return false
	case CatalogFeedExceptionStatusScheduled:
		return next == CatalogFeedExceptionStatusCompleted
	case CatalogFeedExceptionStatusInProgress:
		switch next {
		case CatalogFeedExceptionStatusCompleted:
			return true
		}
		return false
	case CatalogFeedExceptionStatusCompleted:
		switch next {
		case CatalogFeedExceptionStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedException) MoveTo(next CatalogFeedExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedException) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CatalogFeedException) AdjustedValue() float64 {
	return math.Round((float64(c.CreatedAt)-float64(c.BatchSize))*100) / 100
}

func (c *CatalogFeedException) Copy() *CatalogFeedException {
	return &CatalogFeedException{
		Code:      c.Code,
		Title:     c.Title,
		Country:   c.Country,
		Visible:   c.Visible,
		ListPrice: c.ListPrice,
		Retries:   c.Retries,
		BatchSize: c.BatchSize,
		CreatedAt: c.CreatedAt,
		Region:    c.Region,
		Locale:    c.Locale,
		Status:    c.Status,
	}
}

func (c *CatalogFeedException) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCatalogFeedException starts a catalog feed exception in status planned.
func NewCatalogFeedException(code string, title string) *CatalogFeedException {
	return &CatalogFeedException{
		Code:      code,
		Title:     title,
		Country:   "",
		Visible:   false,
		ListPrice: 0.0,
		Retries:   0,
		BatchSize: 0,
		CreatedAt: 0,
		Region:    "",
		Locale:    "",
		Status:    CatalogFeedExceptionStatusPlanned,
	}
}

// CatalogFeedExceptionStore keeps catalog feed exceptions by code.
type CatalogFeedExceptionStore interface {
	Find(code string) (*CatalogFeedException, bool)
	Save(item *CatalogFeedException)
	Remove(code string) bool
	List() []*CatalogFeedException
}

// MemoryCatalogFeedExceptionStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedExceptionStore struct {
	Items map[string]*CatalogFeedException
	Order []string
}

var _ CatalogFeedExceptionStore = (*MemoryCatalogFeedExceptionStore)(nil)

func (m *MemoryCatalogFeedExceptionStore) Find(code string) (*CatalogFeedException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedExceptionStore) Save(item *CatalogFeedException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedExceptionStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedExceptionStore) List() []*CatalogFeedException {
	out := []*CatalogFeedException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedExceptionStore() CatalogFeedExceptionStore {
	return &MemoryCatalogFeedExceptionStore{Items: map[string]*CatalogFeedException{}, Order: []string{}}
}

// CachedCatalogFeedExceptionStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedExceptionStore struct {
	Inner  CatalogFeedExceptionStore
	Cache  *cache.TTLCache[*CatalogFeedException]
	Hits   int
	Misses int
}

var _ CatalogFeedExceptionStore = (*CachedCatalogFeedExceptionStore)(nil)

func (c *CachedCatalogFeedExceptionStore) Find(code string) (*CatalogFeedException, bool) {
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

func (c *CachedCatalogFeedExceptionStore) Save(item *CatalogFeedException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedExceptionStore) List() []*CatalogFeedException {
	return c.Inner.List()
}

func NewCachedCatalogFeedExceptionStore(inner CatalogFeedExceptionStore, ttl int, clockValue clock.Clock) CatalogFeedExceptionStore {
	return &CachedCatalogFeedExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedException](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedExceptionQuery selects catalog feed exceptions. Empty fields match all.
type CatalogFeedExceptionQuery struct {
	Country      string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *CatalogFeedExceptionQuery) Matches(item *CatalogFeedException) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedExceptionQuery) Apply(items []*CatalogFeedException) []*CatalogFeedException {
	matched := collections.Filter(items, func(candidate *CatalogFeedException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedExceptions(store CatalogFeedExceptionStore, query *CatalogFeedExceptionQuery) []*CatalogFeedException {
	return query.Apply(store.List())
}

func CatalogFeedExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func CatalogFeedExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.64
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CatalogFeedExceptionBudgetFit counts how many amounts fit in a budget of 69714.0, in order.
func CatalogFeedExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69714.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
