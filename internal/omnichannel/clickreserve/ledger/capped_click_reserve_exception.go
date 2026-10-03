package ledger

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedClickReserveExceptionStatus where a capped click reserve exception is in its life cycle.
type CappedClickReserveExceptionStatus string

const (
	CappedClickReserveExceptionStatusRequested CappedClickReserveExceptionStatus = "requested"
	CappedClickReserveExceptionStatusGranted   CappedClickReserveExceptionStatus = "granted"
	CappedClickReserveExceptionStatusRevoked   CappedClickReserveExceptionStatus = "revoked"
	CappedClickReserveExceptionStatusExpired   CappedClickReserveExceptionStatus = "expired"
)

// CappedClickReserveException is one capped click reserve exception, with what the planners need to act on
// it.
type CappedClickReserveException struct {
	Code    string
	Label   string
	Version int
	Budget  float64
	SKU     string
	Status  CappedClickReserveExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedClickReserveException) IsTerminal() bool {
	switch c.Status {
	case CappedClickReserveExceptionStatusExpired:
		return true
	}
	return false
}

func (c *CappedClickReserveException) CanMoveTo(next CappedClickReserveExceptionStatus) bool {
	switch c.Status {
	case CappedClickReserveExceptionStatusRequested:
		switch next {
		case CappedClickReserveExceptionStatusRevoked, CappedClickReserveExceptionStatusExpired:
			return true
		}
		return false
	case CappedClickReserveExceptionStatusGranted:
		switch next {
		case CappedClickReserveExceptionStatusRevoked:
			return true
		}
		return false
	case CappedClickReserveExceptionStatusRevoked:
		return next == CappedClickReserveExceptionStatusExpired
	}
	return false
}

func (c *CappedClickReserveException) MoveTo(next CappedClickReserveExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped click reserve exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CappedClickReserveException) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CappedClickReserveException) EffectiveLoad() float64 {
	return math.Round((c.Budget+float64(c.Version))*100) / 100
}

func (c *CappedClickReserveException) Copy() *CappedClickReserveException {
	return &CappedClickReserveException{
		Code:    c.Code,
		Label:   c.Label,
		Version: c.Version,
		Budget:  c.Budget,
		SKU:     c.SKU,
		Status:  c.Status,
	}
}

func (c *CappedClickReserveException) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedClickReserveException starts a capped click reserve exception in status requested.
func NewCappedClickReserveException(code string, label string) *CappedClickReserveException {
	return &CappedClickReserveException{
		Code:    code,
		Label:   label,
		Version: 0,
		Budget:  0.0,
		SKU:     "",
		Status:  CappedClickReserveExceptionStatusRequested,
	}
}

// CappedClickReserveExceptionStore keeps capped click reserve exceptions by code.
type CappedClickReserveExceptionStore interface {
	Find(code string) (*CappedClickReserveException, bool)
	Save(item *CappedClickReserveException)
	Remove(code string) bool
	List() []*CappedClickReserveException
}

// MemoryCappedClickReserveExceptionStore keeps records in memory, in the order they were first saved.
type MemoryCappedClickReserveExceptionStore struct {
	Items map[string]*CappedClickReserveException
	Order []string
}

var _ CappedClickReserveExceptionStore = (*MemoryCappedClickReserveExceptionStore)(nil)

func (m *MemoryCappedClickReserveExceptionStore) Find(code string) (*CappedClickReserveException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedClickReserveExceptionStore) Save(item *CappedClickReserveException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedClickReserveExceptionStore) Remove(code string) bool {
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

func (m *MemoryCappedClickReserveExceptionStore) List() []*CappedClickReserveException {
	out := []*CappedClickReserveException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedClickReserveExceptionStore() CappedClickReserveExceptionStore {
	return &MemoryCappedClickReserveExceptionStore{
		Items: map[string]*CappedClickReserveException{},
		Order: []string{},
	}
}

// CachedCappedClickReserveExceptionStore serves reads from a short-lived cache in front of another store.
type CachedCappedClickReserveExceptionStore struct {
	Inner  CappedClickReserveExceptionStore
	Cache  *cache.TTLCache[*CappedClickReserveException]
	Hits   int
	Misses int
}

var _ CappedClickReserveExceptionStore = (*CachedCappedClickReserveExceptionStore)(nil)

func (c *CachedCappedClickReserveExceptionStore) Find(code string) (*CappedClickReserveException, bool) {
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

func (c *CachedCappedClickReserveExceptionStore) Save(item *CappedClickReserveException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedClickReserveExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedClickReserveExceptionStore) List() []*CappedClickReserveException {
	return c.Inner.List()
}

func NewCachedCappedClickReserveExceptionStore(inner CappedClickReserveExceptionStore, ttl int, clockValue clock.Clock) CappedClickReserveExceptionStore {
	return &CachedCappedClickReserveExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedClickReserveException](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedClickReserveExceptionQuery selects capped click reserve exceptions. Empty fields match all.
type CappedClickReserveExceptionQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (c *CappedClickReserveExceptionQuery) Matches(item *CappedClickReserveException) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Budget < c.MinBudget {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedClickReserveExceptionQuery) Apply(items []*CappedClickReserveException) []*CappedClickReserveException {
	matched := collections.Filter(items, func(candidate *CappedClickReserveException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedClickReserveExceptions(store CappedClickReserveExceptionStore, query *CappedClickReserveExceptionQuery) []*CappedClickReserveException {
	return query.Apply(store.List())
}

func CappedClickReserveExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyCappedClickReserveException names the band a capped click reserve exception score falls in.
func ClassifyCappedClickReserveException(score float64) string {
	if score < 44.8 {
		return "ok"
	}
	if score < 99.3 {
		return "critical"
	}
	return "minimal"
}

// ProbeCappedClickReserveException runs the default retry policy against a probe that succeeds late.
func ProbeCappedClickReserveException() int {
	policy := retry.DefaultPolicy("capped-click-reserve-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeCappedClickReserveExceptionCode puts a capped click reserve exception code in its canonical CCRE-
// form.
func NormalizeCappedClickReserveExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CCRE-") {
		return clean
	}
	return fmt.Sprintf("CCRE-%v", strings.ReplaceAll(clean, " ", "-"))
}
