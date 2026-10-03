package entry

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftBatchStatus where a uplift batch is in its life cycle.
type UpliftBatchStatus string

const (
	UpliftBatchStatusDraft     UpliftBatchStatus = "draft"
	UpliftBatchStatusPending   UpliftBatchStatus = "pending"
	UpliftBatchStatusActive    UpliftBatchStatus = "active"
	UpliftBatchStatusSuspended UpliftBatchStatus = "suspended"
	UpliftBatchStatusClosed    UpliftBatchStatus = "closed"
)

// UpliftBatch is one uplift batch, with what the planners need to act on it.
type UpliftBatch struct {
	Code         string
	Name         string
	GraceDays    int
	Archived     bool
	LeadTimeDays int
	MarginRate   float64
	Notes        string
	Limit        int
	Rate         float64
	Status       UpliftBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftBatch) IsTerminal() bool {
	switch u.Status {
	case UpliftBatchStatusClosed:
		return true
	}
	return false
}

func (u *UpliftBatch) CanMoveTo(next UpliftBatchStatus) bool {
	switch u.Status {
	case UpliftBatchStatusDraft:
		switch next {
		case UpliftBatchStatusSuspended, UpliftBatchStatusClosed:
			return true
		}
		return false
	case UpliftBatchStatusPending:
		return next == UpliftBatchStatusActive || next == UpliftBatchStatusClosed
	case UpliftBatchStatusActive:
		switch next {
		case UpliftBatchStatusClosed:
			return true
		}
		return false
	case UpliftBatchStatusSuspended:
		return next == UpliftBatchStatusClosed
	}
	return false
}

func (u *UpliftBatch) MoveTo(next UpliftBatchStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift batch %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftBatch) Label() string {
	return fmt.Sprintf("%v %v", "uplift batch", u.Code)
}

func (u *UpliftBatch) ProjectedTotal() float64 {
	return math.Round(float64(u.GraceDays)*float64(u.Limit)*100) / 100
}

func (u *UpliftBatch) Copy() *UpliftBatch {
	return &UpliftBatch{
		Code:         u.Code,
		Name:         u.Name,
		GraceDays:    u.GraceDays,
		Archived:     u.Archived,
		LeadTimeDays: u.LeadTimeDays,
		MarginRate:   u.MarginRate,
		Notes:        u.Notes,
		Limit:        u.Limit,
		Rate:         u.Rate,
		Status:       u.Status,
	}
}

func (u *UpliftBatch) GroupKey() string {
	return text.Normalize(u.Name)
}

// NewUpliftBatch starts a uplift batch in status draft.
func NewUpliftBatch(code string, name string) *UpliftBatch {
	return &UpliftBatch{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		Archived:     false,
		LeadTimeDays: 0,
		MarginRate:   0.0,
		Notes:        "",
		Limit:        0,
		Rate:         0.0,
		Status:       UpliftBatchStatusDraft,
	}
}

// UpliftBatchStore keeps uplift batches by code.
type UpliftBatchStore interface {
	Find(code string) (*UpliftBatch, bool)
	Save(item *UpliftBatch)
	Remove(code string) bool
	List() []*UpliftBatch
}

// MemoryUpliftBatchStore keeps records in memory, in the order they were first saved.
type MemoryUpliftBatchStore struct {
	Items map[string]*UpliftBatch
	Order []string
}

var _ UpliftBatchStore = (*MemoryUpliftBatchStore)(nil)

func (m *MemoryUpliftBatchStore) Find(code string) (*UpliftBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftBatchStore) Save(item *UpliftBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftBatchStore) Remove(code string) bool {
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

func (m *MemoryUpliftBatchStore) List() []*UpliftBatch {
	out := []*UpliftBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftBatchStore() UpliftBatchStore {
	return &MemoryUpliftBatchStore{Items: map[string]*UpliftBatch{}, Order: []string{}}
}

// CachedUpliftBatchStore serves reads from a short-lived cache in front of another store.
type CachedUpliftBatchStore struct {
	Inner  UpliftBatchStore
	Cache  *cache.TTLCache[*UpliftBatch]
	Hits   int
	Misses int
}

var _ UpliftBatchStore = (*CachedUpliftBatchStore)(nil)

func (c *CachedUpliftBatchStore) Find(code string) (*UpliftBatch, bool) {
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

func (c *CachedUpliftBatchStore) Save(item *UpliftBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftBatchStore) List() []*UpliftBatch {
	return c.Inner.List()
}

func NewCachedUpliftBatchStore(inner UpliftBatchStore, ttl int, clockValue clock.Clock) UpliftBatchStore {
	return &CachedUpliftBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftBatchQuery selects uplift batches. Empty fields match all.
type UpliftBatchQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (u *UpliftBatchQuery) Matches(item *UpliftBatch) bool {
	if u.Name != "" && text.Normalize(item.Name) != text.Normalize(u.Name) {
		return false
	}
	if item.LeadTimeDays < u.MinLeadTimeDays {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftBatchQuery) Apply(items []*UpliftBatch) []*UpliftBatch {
	matched := collections.Filter(items, func(candidate *UpliftBatch) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftBatches(store UpliftBatchStore, query *UpliftBatchQuery) []*UpliftBatch {
	return query.Apply(store.List())
}

// UpliftBatchView how screens and exports show a uplift batch.
type UpliftBatchView struct {
	Code             string
	NameText         string
	GraceDays        string
	Archived         string
	LeadTimeDaysText string
	MarginRate       string
	Notes            string
	LimitText        string
	RateText         string
	StatusLabel      string
}

func ToUpliftBatchView(item *UpliftBatch) *UpliftBatchView {
	return &UpliftBatchView{
		Code:             item.Code,
		NameText:         item.Name,
		GraceDays:        strconv.Itoa(item.GraceDays),
		Archived:         fmt.Sprintf("%v", item.Archived),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Notes:            item.Notes,
		LimitText:        strconv.Itoa(item.Limit),
		RateText:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftBatchViews(items []*UpliftBatch) []*UpliftBatchView {
	views := []*UpliftBatchView{}
	for _, item := range items {
		views = append(views, ToUpliftBatchView(item))
	}
	return views
}

func SumUpliftBatchView(view *UpliftBatchView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedLeadTimeDays) + parsedMarginRate, nil
}

// UpliftBatchBudgetFit counts how many amounts fit in a budget of 25864.0, in order.
func UpliftBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25864.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyUpliftBatch names the band a uplift batch score falls in.
func ClassifyUpliftBatch(score float64) string {
	if score < 23.4 {
		return "ok"
	}
	if score < 51.0 {
		return "high"
	}
	if score < 61.6 {
		return "minimal"
	}
	return "elevated"
}
