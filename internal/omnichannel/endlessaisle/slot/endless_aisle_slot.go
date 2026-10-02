// Package slot holds the endless aisle slot records of omnichannel's endless aisle work, and the rules,
// stores, and calculations around them.
package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleSlotStatus where a endless aisle slot is in its life cycle.
type EndlessAisleSlotStatus string

const (
	EndlessAisleSlotStatusPlanned    EndlessAisleSlotStatus = "planned"
	EndlessAisleSlotStatusScheduled  EndlessAisleSlotStatus = "scheduled"
	EndlessAisleSlotStatusInProgress EndlessAisleSlotStatus = "in_progress"
	EndlessAisleSlotStatusCompleted  EndlessAisleSlotStatus = "completed"
	EndlessAisleSlotStatusCancelled  EndlessAisleSlotStatus = "cancelled"
)

// EndlessAisleSlot is a endless aisle slot. Its code is unique within a tenant.
type EndlessAisleSlot struct {
	Code     string
	Title    string
	Brand    string
	Visible  bool
	Ceiling  float64
	Version  int
	Quantity int
	Status   EndlessAisleSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleSlot) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleSlotStatusCancelled:
		return true
	}
	return false
}

func (e *EndlessAisleSlot) CanMoveTo(next EndlessAisleSlotStatus) bool {
	switch e.Status {
	case EndlessAisleSlotStatusPlanned:
		switch next {
		case EndlessAisleSlotStatusInProgress:
			return true
		}
		return false
	case EndlessAisleSlotStatusScheduled:
		switch next {
		case EndlessAisleSlotStatusInProgress, EndlessAisleSlotStatusCompleted:
			return true
		}
		return false
	case EndlessAisleSlotStatusInProgress:
		switch next {
		case EndlessAisleSlotStatusCompleted:
			return true
		}
		return false
	case EndlessAisleSlotStatusCompleted:
		return next == EndlessAisleSlotStatusCancelled
	}
	return false
}

func (e *EndlessAisleSlot) MoveTo(next EndlessAisleSlotStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle slot %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.Version += 1
	return nil
}

func (e *EndlessAisleSlot) Label() string {
	return fmt.Sprintf("%v %v", "endless aisle slot", e.Code)
}

func (e *EndlessAisleSlot) WeightedVolume() float64 {
	return math.Round((e.Ceiling+float64(e.Quantity))*100) / 100
}

func (e *EndlessAisleSlot) Copy() *EndlessAisleSlot {
	return &EndlessAisleSlot{
		Code:     e.Code,
		Title:    e.Title,
		Brand:    e.Brand,
		Visible:  e.Visible,
		Ceiling:  e.Ceiling,
		Version:  e.Version,
		Quantity: e.Quantity,
		Status:   e.Status,
	}
}

func (e *EndlessAisleSlot) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleSlot starts a endless aisle slot in status planned.
func NewEndlessAisleSlot(code string, title string) *EndlessAisleSlot {
	return &EndlessAisleSlot{
		Code:     code,
		Title:    title,
		Brand:    "",
		Visible:  false,
		Ceiling:  0.0,
		Version:  0,
		Quantity: 0,
		Status:   EndlessAisleSlotStatusPlanned,
	}
}

// EndlessAisleSlotStore keeps endless aisle slots by code.
type EndlessAisleSlotStore interface {
	Find(code string) (*EndlessAisleSlot, bool)
	Save(item *EndlessAisleSlot)
	Remove(code string) bool
	List() []*EndlessAisleSlot
}

// MemoryEndlessAisleSlotStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleSlotStore struct {
	Items map[string]*EndlessAisleSlot
	Order []string
}

var _ EndlessAisleSlotStore = (*MemoryEndlessAisleSlotStore)(nil)

func (m *MemoryEndlessAisleSlotStore) Find(code string) (*EndlessAisleSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleSlotStore) Save(item *EndlessAisleSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleSlotStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleSlotStore) List() []*EndlessAisleSlot {
	out := []*EndlessAisleSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleSlotStore() EndlessAisleSlotStore {
	return &MemoryEndlessAisleSlotStore{Items: map[string]*EndlessAisleSlot{}, Order: []string{}}
}

// CachedEndlessAisleSlotStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleSlotStore struct {
	Inner  EndlessAisleSlotStore
	Cache  *cache.TTLCache[*EndlessAisleSlot]
	Hits   int
	Misses int
}

var _ EndlessAisleSlotStore = (*CachedEndlessAisleSlotStore)(nil)

func (c *CachedEndlessAisleSlotStore) Find(code string) (*EndlessAisleSlot, bool) {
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

func (c *CachedEndlessAisleSlotStore) Save(item *EndlessAisleSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleSlotStore) List() []*EndlessAisleSlot {
	return c.Inner.List()
}

func NewCachedEndlessAisleSlotStore(inner EndlessAisleSlotStore, ttl int, clockValue clock.Clock) EndlessAisleSlotStore {
	return &CachedEndlessAisleSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleSlotQuery selects endless aisle slots. Empty fields match all.
type EndlessAisleSlotQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (e *EndlessAisleSlotQuery) Matches(item *EndlessAisleSlot) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.Version < e.MinVersion {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleSlotQuery) Apply(items []*EndlessAisleSlot) []*EndlessAisleSlot {
	matched := collections.Filter(items, func(candidate *EndlessAisleSlot) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleSlots(store EndlessAisleSlotStore, query *EndlessAisleSlotQuery) []*EndlessAisleSlot {
	return query.Apply(store.List())
}

// EndlessAisleSlotView how screens and exports show a endless aisle slot.
type EndlessAisleSlotView struct {
	Code         string
	Title        string
	BrandText    string
	VisibleText  string
	Ceiling      string
	Version      string
	QuantityText string
	StatusLabel  string
}

func ToEndlessAisleSlotView(item *EndlessAisleSlot) *EndlessAisleSlotView {
	return &EndlessAisleSlotView{
		Code:         text.Truncate(item.Code, 120),
		Title:        item.Title,
		BrandText:    item.Brand,
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Version:      strconv.Itoa(item.Version),
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleSlotViews(items []*EndlessAisleSlot) []*EndlessAisleSlotView {
	views := []*EndlessAisleSlotView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleSlotView(item))
	}
	return views
}

func SumEndlessAisleSlotView(view *EndlessAisleSlotView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedCeiling + float64(parsedVersion) + float64(parsedQuantity), nil
}

// EndlessAisleSlotBudgetFit counts how many amounts fit in a budget of 63827.0, in order.
func EndlessAisleSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63827.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyEndlessAisleSlot names the band a endless aisle slot score falls in.
func ClassifyEndlessAisleSlot(score float64) string {
	if score < 15.5 {
		return "high"
	}
	if score < 22.7 {
		return "critical"
	}
	if score < 46.6 {
		return "low"
	}
	if score < 55.5 {
		return "watch"
	}
	return "medium"
}

// ProbeEndlessAisleSlot runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleSlot() int {
	policy := retry.DefaultPolicy("endless-aisle-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
