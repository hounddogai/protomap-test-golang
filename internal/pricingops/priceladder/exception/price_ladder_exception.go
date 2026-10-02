// Package exception holds the price ladder exception records of pricingops's price ladder work, and the
// rules, stores, and calculations around them.
package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderExceptionStatus where a price ladder exception is in its life cycle.
type PriceLadderExceptionStatus string

const (
	PriceLadderExceptionStatusProposed  PriceLadderExceptionStatus = "proposed"
	PriceLadderExceptionStatusApproved  PriceLadderExceptionStatus = "approved"
	PriceLadderExceptionStatusRejected  PriceLadderExceptionStatus = "rejected"
	PriceLadderExceptionStatusWithdrawn PriceLadderExceptionStatus = "withdrawn"
)

// PriceLadderException is one price ladder exception, with what the planners need to act on it.
type PriceLadderException struct {
	Code      string
	Label     string
	BatchSize int
	Amount    float64
	Archived  bool
	Cost      float64
	Threshold float64
	Name      string
	Status    PriceLadderExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderException) IsTerminal() bool {
	switch p.Status {
	case PriceLadderExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceLadderException) CanMoveTo(next PriceLadderExceptionStatus) bool {
	switch p.Status {
	case PriceLadderExceptionStatusProposed:
		switch next {
		case PriceLadderExceptionStatusApproved, PriceLadderExceptionStatusRejected:
			return true
		}
		return false
	case PriceLadderExceptionStatusApproved:
		switch next {
		case PriceLadderExceptionStatusRejected, PriceLadderExceptionStatusWithdrawn:
			return true
		}
		return false
	case PriceLadderExceptionStatusRejected:
		switch next {
		case PriceLadderExceptionStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderException) MoveTo(next PriceLadderExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderException) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PriceLadderException) ProjectedTotal() float64 {
	return math.Round((p.Amount-p.Cost)*100) / 100
}

func (p *PriceLadderException) Copy() *PriceLadderException {
	return &PriceLadderException{
		Code:      p.Code,
		Label:     p.Label,
		BatchSize: p.BatchSize,
		Amount:    p.Amount,
		Archived:  p.Archived,
		Cost:      p.Cost,
		Threshold: p.Threshold,
		Name:      p.Name,
		Status:    p.Status,
	}
}

func (p *PriceLadderException) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceLadderException starts a price ladder exception in status proposed.
func NewPriceLadderException(code string, label string) *PriceLadderException {
	return &PriceLadderException{
		Code:      code,
		Label:     label,
		BatchSize: 0,
		Amount:    0.0,
		Archived:  false,
		Cost:      0.0,
		Threshold: 0.0,
		Name:      "",
		Status:    PriceLadderExceptionStatusProposed,
	}
}

// PriceLadderExceptionStore keeps price ladder exceptions by code.
type PriceLadderExceptionStore interface {
	Find(code string) (*PriceLadderException, bool)
	Save(item *PriceLadderException)
	Remove(code string) bool
	List() []*PriceLadderException
}

// MemoryPriceLadderExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderExceptionStore struct {
	Items map[string]*PriceLadderException
	Order []string
}

var _ PriceLadderExceptionStore = (*MemoryPriceLadderExceptionStore)(nil)

func (m *MemoryPriceLadderExceptionStore) Find(code string) (*PriceLadderException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderExceptionStore) Save(item *PriceLadderException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderExceptionStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderExceptionStore) List() []*PriceLadderException {
	out := []*PriceLadderException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderExceptionStore() PriceLadderExceptionStore {
	return &MemoryPriceLadderExceptionStore{Items: map[string]*PriceLadderException{}, Order: []string{}}
}

// CachedPriceLadderExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderExceptionStore struct {
	Inner  PriceLadderExceptionStore
	Cache  *cache.TTLCache[*PriceLadderException]
	Hits   int
	Misses int
}

var _ PriceLadderExceptionStore = (*CachedPriceLadderExceptionStore)(nil)

func (c *CachedPriceLadderExceptionStore) Find(code string) (*PriceLadderException, bool) {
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

func (c *CachedPriceLadderExceptionStore) Save(item *PriceLadderException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderExceptionStore) List() []*PriceLadderException {
	return c.Inner.List()
}

func NewCachedPriceLadderExceptionStore(inner PriceLadderExceptionStore, ttl int, clockValue clock.Clock) PriceLadderExceptionStore {
	return &CachedPriceLadderExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderExceptionQuery selects price ladder exceptions. Empty fields match all.
type PriceLadderExceptionQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (p *PriceLadderExceptionQuery) Matches(item *PriceLadderException) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Cost < p.MinCost {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderExceptionQuery) Apply(items []*PriceLadderException) []*PriceLadderException {
	matched := collections.Filter(items, func(candidate *PriceLadderException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderExceptions(store PriceLadderExceptionStore, query *PriceLadderExceptionQuery) []*PriceLadderException {
	return query.Apply(store.List())
}

func MergePriceLadderExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizePriceLadderExceptionCode puts a price ladder exception code in its canonical PLE- form.
func NormalizePriceLadderExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLE-") {
		return clean
	}
	return fmt.Sprintf("PLE-%v", strings.ReplaceAll(clean, " ", "-"))
}
