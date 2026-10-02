package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerRollupStatus where a cash drawer rollup is in its life cycle.
type CashDrawerRollupStatus string

const (
	CashDrawerRollupStatusIdle     CashDrawerRollupStatus = "idle"
	CashDrawerRollupStatusWarming  CashDrawerRollupStatus = "warming"
	CashDrawerRollupStatusReady    CashDrawerRollupStatus = "ready"
	CashDrawerRollupStatusDraining CashDrawerRollupStatus = "draining"
	CashDrawerRollupStatusStopped  CashDrawerRollupStatus = "stopped"
)

// CashDrawerRollup is a cash drawer rollup. Its code is unique within a tenant.
type CashDrawerRollup struct {
	Code      string
	Name      string
	Archived  bool
	Summary   string
	CreatedAt int
	Brand     string
	UnitPrice float64
	Active    bool
	Budget    float64
	Aisle     string
	Rate      float64
	Status    CashDrawerRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerRollup) IsTerminal() bool {
	switch c.Status {
	case CashDrawerRollupStatusStopped:
		return true
	}
	return false
}

func (c *CashDrawerRollup) CanMoveTo(next CashDrawerRollupStatus) bool {
	switch c.Status {
	case CashDrawerRollupStatusIdle:
		switch next {
		case CashDrawerRollupStatusWarming:
			return true
		}
		return false
	case CashDrawerRollupStatusWarming:
		switch next {
		case CashDrawerRollupStatusReady:
			return true
		}
		return false
	case CashDrawerRollupStatusReady:
		switch next {
		case CashDrawerRollupStatusStopped:
			return true
		}
		return false
	case CashDrawerRollupStatusDraining:
		return next == CashDrawerRollupStatusStopped
	}
	return false
}

func (c *CashDrawerRollup) MoveTo(next CashDrawerRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CashDrawerRollup) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CashDrawerRollup) WeightedValue() float64 {
	return math.Round(c.Budget*float64(c.CreatedAt)*100) / 100
}

func (c *CashDrawerRollup) Copy() *CashDrawerRollup {
	return &CashDrawerRollup{
		Code:      c.Code,
		Name:      c.Name,
		Archived:  c.Archived,
		Summary:   c.Summary,
		CreatedAt: c.CreatedAt,
		Brand:     c.Brand,
		UnitPrice: c.UnitPrice,
		Active:    c.Active,
		Budget:    c.Budget,
		Aisle:     c.Aisle,
		Rate:      c.Rate,
		Status:    c.Status,
	}
}

func (c *CashDrawerRollup) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCashDrawerRollup starts a cash drawer rollup in status idle.
func NewCashDrawerRollup(code string, name string) *CashDrawerRollup {
	return &CashDrawerRollup{
		Code:      code,
		Name:      name,
		Archived:  false,
		Summary:   "",
		CreatedAt: 0,
		Brand:     "",
		UnitPrice: 0.0,
		Active:    false,
		Budget:    0.0,
		Aisle:     "",
		Rate:      0.0,
		Status:    CashDrawerRollupStatusIdle,
	}
}

// CashDrawerRollupStore keeps cash drawer rollups by code.
type CashDrawerRollupStore interface {
	Find(code string) (*CashDrawerRollup, bool)
	Save(item *CashDrawerRollup)
	Remove(code string) bool
	List() []*CashDrawerRollup
}

// MemoryCashDrawerRollupStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerRollupStore struct {
	Items map[string]*CashDrawerRollup
	Order []string
}

var _ CashDrawerRollupStore = (*MemoryCashDrawerRollupStore)(nil)

func (m *MemoryCashDrawerRollupStore) Find(code string) (*CashDrawerRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerRollupStore) Save(item *CashDrawerRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerRollupStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerRollupStore) List() []*CashDrawerRollup {
	out := []*CashDrawerRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerRollupStore() CashDrawerRollupStore {
	return &MemoryCashDrawerRollupStore{Items: map[string]*CashDrawerRollup{}, Order: []string{}}
}

// CachedCashDrawerRollupStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerRollupStore struct {
	Inner  CashDrawerRollupStore
	Cache  *cache.TTLCache[*CashDrawerRollup]
	Hits   int
	Misses int
}

var _ CashDrawerRollupStore = (*CachedCashDrawerRollupStore)(nil)

func (c *CachedCashDrawerRollupStore) Find(code string) (*CashDrawerRollup, bool) {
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

func (c *CachedCashDrawerRollupStore) Save(item *CashDrawerRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerRollupStore) List() []*CashDrawerRollup {
	return c.Inner.List()
}

func NewCachedCashDrawerRollupStore(inner CashDrawerRollupStore, ttl int, clockValue clock.Clock) CashDrawerRollupStore {
	return &CachedCashDrawerRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerRollupQuery selects cash drawer rollups. Empty fields match all.
type CashDrawerRollupQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *CashDrawerRollupQuery) Matches(item *CashDrawerRollup) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.UnitPrice < c.MinUnitPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerRollupQuery) Apply(items []*CashDrawerRollup) []*CashDrawerRollup {
	matched := collections.Filter(items, func(candidate *CashDrawerRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerRollups(store CashDrawerRollupStore, query *CashDrawerRollupQuery) []*CashDrawerRollup {
	return query.Apply(store.List())
}

// CashDrawerRollupView how screens and exports show a cash drawer rollup.
type CashDrawerRollupView struct {
	Code         string
	Name         string
	ArchivedText string
	Summary      string
	CreatedAt    string
	Brand        string
	UnitPrice    string
	Active       string
	Budget       string
	Aisle        string
	RateText     string
	StatusLabel  string
}

func ToCashDrawerRollupView(item *CashDrawerRollup) *CashDrawerRollupView {
	return &CashDrawerRollupView{
		Code:         item.Code,
		Name:         item.Name,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Summary:      item.Summary,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		Brand:        text.Truncate(item.Brand, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Aisle:        item.Aisle,
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerRollupViews(items []*CashDrawerRollup) []*CashDrawerRollupView {
	views := []*CashDrawerRollupView{}
	for _, item := range items {
		views = append(views, ToCashDrawerRollupView(item))
	}
	return views
}

func SumCashDrawerRollupView(view *CashDrawerRollupView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCreatedAt) + parsedUnitPrice + parsedBudget, nil
}

func CashDrawerRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func CashDrawerRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
