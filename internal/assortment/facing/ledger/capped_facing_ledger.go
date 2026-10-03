// Package ledger holds the capped facing ledger records of assortment's facing work, and the rules, stores,
// and calculations around them.
package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedFacingLedgerStatus where a capped facing ledger is in its life cycle.
type CappedFacingLedgerStatus string

const (
	CappedFacingLedgerStatusIdle     CappedFacingLedgerStatus = "idle"
	CappedFacingLedgerStatusWarming  CappedFacingLedgerStatus = "warming"
	CappedFacingLedgerStatusReady    CappedFacingLedgerStatus = "ready"
	CappedFacingLedgerStatusDraining CappedFacingLedgerStatus = "draining"
	CappedFacingLedgerStatusStopped  CappedFacingLedgerStatus = "stopped"
)

// CappedFacingLedger is a capped facing ledger. Its code is unique within a tenant.
type CappedFacingLedger struct {
	Code         string
	Title        string
	Minimum      float64
	Locale       string
	MarginRate   float64
	ReorderPoint int
	Priority     int
	Status       CappedFacingLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedFacingLedger) IsTerminal() bool {
	switch c.Status {
	case CappedFacingLedgerStatusStopped:
		return true
	}
	return false
}

func (c *CappedFacingLedger) CanMoveTo(next CappedFacingLedgerStatus) bool {
	switch c.Status {
	case CappedFacingLedgerStatusIdle:
		return next == CappedFacingLedgerStatusStopped
	case CappedFacingLedgerStatusWarming:
		switch next {
		case CappedFacingLedgerStatusReady, CappedFacingLedgerStatusStopped:
			return true
		}
		return false
	case CappedFacingLedgerStatusReady:
		return next == CappedFacingLedgerStatusDraining || next == CappedFacingLedgerStatusStopped
	case CappedFacingLedgerStatusDraining:
		return next == CappedFacingLedgerStatusStopped
	}
	return false
}

func (c *CappedFacingLedger) MoveTo(next CappedFacingLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped facing ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedFacingLedger) Label() string {
	return fmt.Sprintf("%v %v", "capped facing ledger", c.Code)
}

func (c *CappedFacingLedger) AdjustedVolume() float64 {
	return math.Round((float64(c.ReorderPoint)-c.Minimum)*100) / 100
}

func (c *CappedFacingLedger) Copy() *CappedFacingLedger {
	return &CappedFacingLedger{
		Code:         c.Code,
		Title:        c.Title,
		Minimum:      c.Minimum,
		Locale:       c.Locale,
		MarginRate:   c.MarginRate,
		ReorderPoint: c.ReorderPoint,
		Priority:     c.Priority,
		Status:       c.Status,
	}
}

func (c *CappedFacingLedger) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCappedFacingLedger starts a capped facing ledger in status idle.
func NewCappedFacingLedger(code string, title string) *CappedFacingLedger {
	return &CappedFacingLedger{
		Code:         code,
		Title:        title,
		Minimum:      0.0,
		Locale:       "",
		MarginRate:   0.0,
		ReorderPoint: 0,
		Priority:     0,
		Status:       CappedFacingLedgerStatusIdle,
	}
}

// CappedFacingLedgerStore keeps capped facing ledgers by code.
type CappedFacingLedgerStore interface {
	Find(code string) (*CappedFacingLedger, bool)
	Save(item *CappedFacingLedger)
	Remove(code string) bool
	List() []*CappedFacingLedger
}

// MemoryCappedFacingLedgerStore keeps records in memory, in the order they were first saved.
type MemoryCappedFacingLedgerStore struct {
	Items map[string]*CappedFacingLedger
	Order []string
}

var _ CappedFacingLedgerStore = (*MemoryCappedFacingLedgerStore)(nil)

func (m *MemoryCappedFacingLedgerStore) Find(code string) (*CappedFacingLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedFacingLedgerStore) Save(item *CappedFacingLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedFacingLedgerStore) Remove(code string) bool {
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

func (m *MemoryCappedFacingLedgerStore) List() []*CappedFacingLedger {
	out := []*CappedFacingLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedFacingLedgerStore() CappedFacingLedgerStore {
	return &MemoryCappedFacingLedgerStore{Items: map[string]*CappedFacingLedger{}, Order: []string{}}
}

// CachedCappedFacingLedgerStore serves reads from a short-lived cache in front of another store.
type CachedCappedFacingLedgerStore struct {
	Inner  CappedFacingLedgerStore
	Cache  *cache.TTLCache[*CappedFacingLedger]
	Hits   int
	Misses int
}

var _ CappedFacingLedgerStore = (*CachedCappedFacingLedgerStore)(nil)

func (c *CachedCappedFacingLedgerStore) Find(code string) (*CappedFacingLedger, bool) {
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

func (c *CachedCappedFacingLedgerStore) Save(item *CappedFacingLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedFacingLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedFacingLedgerStore) List() []*CappedFacingLedger {
	return c.Inner.List()
}

func NewCachedCappedFacingLedgerStore(inner CappedFacingLedgerStore, ttl int, clockValue clock.Clock) CappedFacingLedgerStore {
	return &CachedCappedFacingLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedFacingLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedFacingLedgerQuery selects capped facing ledgers. Empty fields match all.
type CappedFacingLedgerQuery struct {
	Locale          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (c *CappedFacingLedgerQuery) Matches(item *CappedFacingLedger) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.ReorderPoint < c.MinReorderPoint {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedFacingLedgerQuery) Apply(items []*CappedFacingLedger) []*CappedFacingLedger {
	matched := collections.Filter(items, func(candidate *CappedFacingLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedFacingLedgers(store CappedFacingLedgerStore, query *CappedFacingLedgerQuery) []*CappedFacingLedger {
	return query.Apply(store.List())
}

// CappedFacingLedgerView how screens and exports show a capped facing ledger.
type CappedFacingLedgerView struct {
	CodeText       string
	Title          string
	Minimum        string
	LocaleText     string
	MarginRateText string
	ReorderPoint   string
	PriorityText   string
	StatusLabel    string
}

func ToCappedFacingLedgerView(item *CappedFacingLedger) *CappedFacingLedgerView {
	return &CappedFacingLedgerView{
		CodeText:       item.Code,
		Title:          text.Truncate(item.Title, 64),
		Minimum:        strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		LocaleText:     item.Locale,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		PriorityText:   strconv.Itoa(item.Priority),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCappedFacingLedgerViews(items []*CappedFacingLedger) []*CappedFacingLedgerView {
	views := []*CappedFacingLedgerView{}
	for _, item := range items {
		views = append(views, ToCappedFacingLedgerView(item))
	}
	return views
}

func SumCappedFacingLedgerView(view *CappedFacingLedgerView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedMinimum + parsedMarginRate + float64(parsedReorderPoint), nil
}

func MergeCappedFacingLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CappedFacingLedgerBudgetFit counts how many amounts fit in a budget of 31896.0, in order.
func CappedFacingLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31896.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedFacingLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func CappedFacingLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
