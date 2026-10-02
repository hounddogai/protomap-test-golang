// Package window holds the strict endless aisle window records of omnichannel's endless aisle work, and the
// rules, stores, and calculations around them.
package window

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

// StrictEndlessAisleWindowStatus where a strict endless aisle window is in its life cycle.
type StrictEndlessAisleWindowStatus string

const (
	StrictEndlessAisleWindowStatusIdle     StrictEndlessAisleWindowStatus = "idle"
	StrictEndlessAisleWindowStatusWarming  StrictEndlessAisleWindowStatus = "warming"
	StrictEndlessAisleWindowStatusReady    StrictEndlessAisleWindowStatus = "ready"
	StrictEndlessAisleWindowStatusDraining StrictEndlessAisleWindowStatus = "draining"
	StrictEndlessAisleWindowStatusStopped  StrictEndlessAisleWindowStatus = "stopped"
)

// StrictEndlessAisleWindow is a strict endless aisle window as the endless aisle team keeps it.
type StrictEndlessAisleWindow struct {
	Code         string
	Name         string
	Title        string
	Capacity     int
	Timezone     string
	Discount     float64
	BatchSize    int
	LeadTimeDays int
	TaxCode      string
	Status       StrictEndlessAisleWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictEndlessAisleWindow) IsTerminal() bool {
	switch s.Status {
	case StrictEndlessAisleWindowStatusStopped:
		return true
	}
	return false
}

func (s *StrictEndlessAisleWindow) CanMoveTo(next StrictEndlessAisleWindowStatus) bool {
	switch s.Status {
	case StrictEndlessAisleWindowStatusIdle:
		switch next {
		case StrictEndlessAisleWindowStatusWarming:
			return true
		}
		return false
	case StrictEndlessAisleWindowStatusWarming:
		return next == StrictEndlessAisleWindowStatusStopped
	case StrictEndlessAisleWindowStatusReady:
		return next == StrictEndlessAisleWindowStatusDraining || next == StrictEndlessAisleWindowStatusStopped
	case StrictEndlessAisleWindowStatusDraining:
		return next == StrictEndlessAisleWindowStatusStopped
	}
	return false
}

func (s *StrictEndlessAisleWindow) MoveTo(next StrictEndlessAisleWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict endless aisle window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictEndlessAisleWindow) Label() string {
	return fmt.Sprintf("%v %v", "strict endless aisle window", s.Code)
}

func (s *StrictEndlessAisleWindow) EffectiveValue() float64 {
	return math.Round((float64(s.BatchSize)-float64(s.LeadTimeDays))*100) / 100
}

func (s *StrictEndlessAisleWindow) Copy() *StrictEndlessAisleWindow {
	return &StrictEndlessAisleWindow{
		Code:         s.Code,
		Name:         s.Name,
		Title:        s.Title,
		Capacity:     s.Capacity,
		Timezone:     s.Timezone,
		Discount:     s.Discount,
		BatchSize:    s.BatchSize,
		LeadTimeDays: s.LeadTimeDays,
		TaxCode:      s.TaxCode,
		Status:       s.Status,
	}
}

func (s *StrictEndlessAisleWindow) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictEndlessAisleWindow starts a strict endless aisle window in status idle.
func NewStrictEndlessAisleWindow(code string, name string) *StrictEndlessAisleWindow {
	return &StrictEndlessAisleWindow{
		Code:         code,
		Name:         name,
		Title:        "",
		Capacity:     0,
		Timezone:     "",
		Discount:     0.0,
		BatchSize:    0,
		LeadTimeDays: 0,
		TaxCode:      "",
		Status:       StrictEndlessAisleWindowStatusIdle,
	}
}

// StrictEndlessAisleWindowStore keeps strict endless aisle windows by code.
type StrictEndlessAisleWindowStore interface {
	Find(code string) (*StrictEndlessAisleWindow, bool)
	Save(item *StrictEndlessAisleWindow)
	Remove(code string) bool
	List() []*StrictEndlessAisleWindow
}

// MemoryStrictEndlessAisleWindowStore keeps records in memory, in the order they were first saved.
type MemoryStrictEndlessAisleWindowStore struct {
	Items map[string]*StrictEndlessAisleWindow
	Order []string
}

var _ StrictEndlessAisleWindowStore = (*MemoryStrictEndlessAisleWindowStore)(nil)

func (m *MemoryStrictEndlessAisleWindowStore) Find(code string) (*StrictEndlessAisleWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictEndlessAisleWindowStore) Save(item *StrictEndlessAisleWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictEndlessAisleWindowStore) Remove(code string) bool {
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

func (m *MemoryStrictEndlessAisleWindowStore) List() []*StrictEndlessAisleWindow {
	out := []*StrictEndlessAisleWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictEndlessAisleWindowStore() StrictEndlessAisleWindowStore {
	return &MemoryStrictEndlessAisleWindowStore{
		Items: map[string]*StrictEndlessAisleWindow{},
		Order: []string{},
	}
}

// CachedStrictEndlessAisleWindowStore serves reads from a short-lived cache in front of another store.
type CachedStrictEndlessAisleWindowStore struct {
	Inner  StrictEndlessAisleWindowStore
	Cache  *cache.TTLCache[*StrictEndlessAisleWindow]
	Hits   int
	Misses int
}

var _ StrictEndlessAisleWindowStore = (*CachedStrictEndlessAisleWindowStore)(nil)

func (c *CachedStrictEndlessAisleWindowStore) Find(code string) (*StrictEndlessAisleWindow, bool) {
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

func (c *CachedStrictEndlessAisleWindowStore) Save(item *StrictEndlessAisleWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictEndlessAisleWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictEndlessAisleWindowStore) List() []*StrictEndlessAisleWindow {
	return c.Inner.List()
}

func NewCachedStrictEndlessAisleWindowStore(inner StrictEndlessAisleWindowStore, ttl int, clockValue clock.Clock) StrictEndlessAisleWindowStore {
	return &CachedStrictEndlessAisleWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictEndlessAisleWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictEndlessAisleWindowQuery selects strict endless aisle windows. Empty fields match all.
type StrictEndlessAisleWindowQuery struct {
	Name        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *StrictEndlessAisleWindowQuery) Matches(item *StrictEndlessAisleWindow) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Capacity < s.MinCapacity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictEndlessAisleWindowQuery) Apply(items []*StrictEndlessAisleWindow) []*StrictEndlessAisleWindow {
	matched := collections.Filter(items, func(candidate *StrictEndlessAisleWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictEndlessAisleWindows(store StrictEndlessAisleWindowStore, query *StrictEndlessAisleWindowQuery) []*StrictEndlessAisleWindow {
	return query.Apply(store.List())
}

// StrictEndlessAisleWindowView how screens and exports show a strict endless aisle window.
type StrictEndlessAisleWindowView struct {
	Code         string
	Name         string
	Title        string
	Capacity     string
	TimezoneText string
	Discount     string
	BatchSize    string
	LeadTimeDays string
	TaxCodeText  string
	StatusLabel  string
}

func ToStrictEndlessAisleWindowView(item *StrictEndlessAisleWindow) *StrictEndlessAisleWindowView {
	return &StrictEndlessAisleWindowView{
		Code:         item.Code,
		Name:         item.Name,
		Title:        item.Title,
		Capacity:     strconv.Itoa(item.Capacity),
		TimezoneText: text.Truncate(item.Timezone, 120),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		TaxCodeText:  text.Truncate(item.TaxCode, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictEndlessAisleWindowViews(items []*StrictEndlessAisleWindow) []*StrictEndlessAisleWindowView {
	views := []*StrictEndlessAisleWindowView{}
	for _, item := range items {
		views = append(views, ToStrictEndlessAisleWindowView(item))
	}
	return views
}

func SumStrictEndlessAisleWindowView(view *StrictEndlessAisleWindowView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedCapacity) + parsedDiscount + float64(parsedBatchSize), nil
}

// ProbeStrictEndlessAisleWindow runs the default retry policy against a probe that succeeds late.
func ProbeStrictEndlessAisleWindow() int {
	policy := retry.DefaultPolicy("strict-endless-aisle-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// StrictEndlessAisleWindowBudgetFit counts how many amounts fit in a budget of 16428.0, in order.
func StrictEndlessAisleWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16428.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
