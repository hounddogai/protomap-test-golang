// Package remittanceforecast holds the weighted remittance forecast records of ledgerops's remittance work,
// and the rules, stores, and calculations around them.
package remittanceforecast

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

// WeightedRemittanceForecastStatus where a weighted remittance forecast is in its life cycle.
type WeightedRemittanceForecastStatus string

const (
	WeightedRemittanceForecastStatusOpen     WeightedRemittanceForecastStatus = "open"
	WeightedRemittanceForecastStatusInReview WeightedRemittanceForecastStatus = "in_review"
	WeightedRemittanceForecastStatusResolved WeightedRemittanceForecastStatus = "resolved"
	WeightedRemittanceForecastStatusReopened WeightedRemittanceForecastStatus = "reopened"
	WeightedRemittanceForecastStatusArchived WeightedRemittanceForecastStatus = "archived"
)

// WeightedRemittanceForecast is a weighted remittance forecast as the remittance team keeps it.
type WeightedRemittanceForecast struct {
	Code         string
	Name         string
	ContactEmail string
	Cost         float64
	Archived     bool
	LeadTimeDays int
	OwnerID      string
	Status       WeightedRemittanceForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedRemittanceForecast) IsTerminal() bool {
	switch w.Status {
	case WeightedRemittanceForecastStatusArchived:
		return true
	}
	return false
}

func (w *WeightedRemittanceForecast) CanMoveTo(next WeightedRemittanceForecastStatus) bool {
	switch w.Status {
	case WeightedRemittanceForecastStatusOpen:
		return next == WeightedRemittanceForecastStatusResolved
	case WeightedRemittanceForecastStatusInReview:
		return next == WeightedRemittanceForecastStatusResolved || next == WeightedRemittanceForecastStatusArchived
	case WeightedRemittanceForecastStatusResolved:
		return next == WeightedRemittanceForecastStatusReopened || next == WeightedRemittanceForecastStatusArchived
	case WeightedRemittanceForecastStatusReopened:
		switch next {
		case WeightedRemittanceForecastStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedRemittanceForecast) MoveTo(next WeightedRemittanceForecastStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted remittance forecast %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedRemittanceForecast) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Name)
}

func (w *WeightedRemittanceForecast) WeightedVolume() float64 {
	return math.Round(w.Cost*float64(w.LeadTimeDays)*100) / 100
}

func (w *WeightedRemittanceForecast) Copy() *WeightedRemittanceForecast {
	return &WeightedRemittanceForecast{
		Code:         w.Code,
		Name:         w.Name,
		ContactEmail: w.ContactEmail,
		Cost:         w.Cost,
		Archived:     w.Archived,
		LeadTimeDays: w.LeadTimeDays,
		OwnerID:      w.OwnerID,
		Status:       w.Status,
	}
}

func (w *WeightedRemittanceForecast) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedRemittanceForecast starts a weighted remittance forecast in status open.
func NewWeightedRemittanceForecast(code string, name string) *WeightedRemittanceForecast {
	return &WeightedRemittanceForecast{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		Cost:         0.0,
		Archived:     false,
		LeadTimeDays: 0,
		OwnerID:      "",
		Status:       WeightedRemittanceForecastStatusOpen,
	}
}

// WeightedRemittanceForecastStore keeps weighted remittance forecasts by code.
type WeightedRemittanceForecastStore interface {
	Find(code string) (*WeightedRemittanceForecast, bool)
	Save(item *WeightedRemittanceForecast)
	Remove(code string) bool
	List() []*WeightedRemittanceForecast
}

// MemoryWeightedRemittanceForecastStore keeps records in memory, in the order they were first saved.
type MemoryWeightedRemittanceForecastStore struct {
	Items map[string]*WeightedRemittanceForecast
	Order []string
}

var _ WeightedRemittanceForecastStore = (*MemoryWeightedRemittanceForecastStore)(nil)

func (m *MemoryWeightedRemittanceForecastStore) Find(code string) (*WeightedRemittanceForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedRemittanceForecastStore) Save(item *WeightedRemittanceForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedRemittanceForecastStore) Remove(code string) bool {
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

func (m *MemoryWeightedRemittanceForecastStore) List() []*WeightedRemittanceForecast {
	out := []*WeightedRemittanceForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedRemittanceForecastStore() WeightedRemittanceForecastStore {
	return &MemoryWeightedRemittanceForecastStore{
		Items: map[string]*WeightedRemittanceForecast{},
		Order: []string{},
	}
}

// CachedWeightedRemittanceForecastStore serves reads from a short-lived cache in front of another store.
type CachedWeightedRemittanceForecastStore struct {
	Inner  WeightedRemittanceForecastStore
	Cache  *cache.TTLCache[*WeightedRemittanceForecast]
	Hits   int
	Misses int
}

var _ WeightedRemittanceForecastStore = (*CachedWeightedRemittanceForecastStore)(nil)

func (c *CachedWeightedRemittanceForecastStore) Find(code string) (*WeightedRemittanceForecast, bool) {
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

func (c *CachedWeightedRemittanceForecastStore) Save(item *WeightedRemittanceForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedRemittanceForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedRemittanceForecastStore) List() []*WeightedRemittanceForecast {
	return c.Inner.List()
}

func NewCachedWeightedRemittanceForecastStore(inner WeightedRemittanceForecastStore, ttl int, clockValue clock.Clock) WeightedRemittanceForecastStore {
	return &CachedWeightedRemittanceForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedRemittanceForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedRemittanceForecastQuery selects weighted remittance forecasts. Empty fields match all.
type WeightedRemittanceForecastQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (w *WeightedRemittanceForecastQuery) Matches(item *WeightedRemittanceForecast) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.Cost < w.MinCost {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedRemittanceForecastQuery) Apply(items []*WeightedRemittanceForecast) []*WeightedRemittanceForecast {
	matched := collections.Filter(items, func(candidate *WeightedRemittanceForecast) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedRemittanceForecasts(store WeightedRemittanceForecastStore, query *WeightedRemittanceForecastQuery) []*WeightedRemittanceForecast {
	return query.Apply(store.List())
}

// WeightedRemittanceForecastView how screens and exports show a weighted remittance forecast.
type WeightedRemittanceForecastView struct {
	Code             string
	Name             string
	ContactEmail     string
	Cost             string
	Archived         string
	LeadTimeDaysText string
	OwnerID          string
	StatusLabel      string
}

func ToWeightedRemittanceForecastView(item *WeightedRemittanceForecast) *WeightedRemittanceForecastView {
	return &WeightedRemittanceForecastView{
		Code:             text.Truncate(item.Code, 64),
		Name:             item.Name,
		ContactEmail:     item.ContactEmail,
		Cost:             strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Archived:         fmt.Sprintf("%v", item.Archived),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		OwnerID:          item.OwnerID,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedRemittanceForecastViews(items []*WeightedRemittanceForecast) []*WeightedRemittanceForecastView {
	views := []*WeightedRemittanceForecastView{}
	for _, item := range items {
		views = append(views, ToWeightedRemittanceForecastView(item))
	}
	return views
}

func SumWeightedRemittanceForecastView(view *WeightedRemittanceForecastView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedCost + float64(parsedLeadTimeDays), nil
}

func WeightedRemittanceForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func WeightedRemittanceForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// WeightedRemittanceForecastBudgetFit counts how many amounts fit in a budget of 47775.0, in order.
func WeightedRemittanceForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47775.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeWeightedRemittanceForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
