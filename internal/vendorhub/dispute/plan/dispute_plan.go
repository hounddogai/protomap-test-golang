// Package plan holds the dispute plan records of vendorhub's dispute work, and the rules, stores, and
// calculations around them.
package plan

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

// DisputePlanStatus where a dispute plan is in its life cycle.
type DisputePlanStatus string

const (
	DisputePlanStatusOpen     DisputePlanStatus = "open"
	DisputePlanStatusInReview DisputePlanStatus = "in_review"
	DisputePlanStatusResolved DisputePlanStatus = "resolved"
	DisputePlanStatusReopened DisputePlanStatus = "reopened"
	DisputePlanStatusArchived DisputePlanStatus = "archived"
)

// DisputePlan is a dispute plan as the dispute team keeps it.
type DisputePlan struct {
	Code         string
	Label        string
	DiscountRate float64
	ContactEmail string
	TaxCode      string
	Ceiling      float64
	Rate         float64
	Ratio        float64
	StartsAt     int
	PackSize     int
	Discount     float64
	Status       DisputePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputePlan) IsTerminal() bool {
	switch d.Status {
	case DisputePlanStatusArchived:
		return true
	}
	return false
}

func (d *DisputePlan) CanMoveTo(next DisputePlanStatus) bool {
	switch d.Status {
	case DisputePlanStatusOpen:
		return next == DisputePlanStatusReopened
	case DisputePlanStatusInReview:
		return next == DisputePlanStatusArchived
	case DisputePlanStatusResolved:
		return next == DisputePlanStatusReopened || next == DisputePlanStatusArchived
	case DisputePlanStatusReopened:
		return next == DisputePlanStatusArchived
	}
	return false
}

func (d *DisputePlan) MoveTo(next DisputePlanStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute plan %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DisputePlan) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "dispute plan", d.Code)
}

func (d *DisputePlan) AdjustedTotal() float64 {
	return math.Round((d.Discount-d.Ratio)*100) / 100
}

func (d *DisputePlan) Copy() *DisputePlan {
	return &DisputePlan{
		Code:         d.Code,
		Label:        d.Label,
		DiscountRate: d.DiscountRate,
		ContactEmail: d.ContactEmail,
		TaxCode:      d.TaxCode,
		Ceiling:      d.Ceiling,
		Rate:         d.Rate,
		Ratio:        d.Ratio,
		StartsAt:     d.StartsAt,
		PackSize:     d.PackSize,
		Discount:     d.Discount,
		Status:       d.Status,
	}
}

func (d *DisputePlan) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDisputePlan starts a dispute plan in status open.
func NewDisputePlan(code string, label string) *DisputePlan {
	return &DisputePlan{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		ContactEmail: "",
		TaxCode:      "",
		Ceiling:      0.0,
		Rate:         0.0,
		Ratio:        0.0,
		StartsAt:     0,
		PackSize:     0,
		Discount:     0.0,
		Status:       DisputePlanStatusOpen,
	}
}

// DisputePlanStore keeps dispute plans by code.
type DisputePlanStore interface {
	Find(code string) (*DisputePlan, bool)
	Save(item *DisputePlan)
	Remove(code string) bool
	List() []*DisputePlan
}

// MemoryDisputePlanStore keeps records in memory, in the order they were first saved.
type MemoryDisputePlanStore struct {
	Items map[string]*DisputePlan
	Order []string
}

var _ DisputePlanStore = (*MemoryDisputePlanStore)(nil)

func (m *MemoryDisputePlanStore) Find(code string) (*DisputePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputePlanStore) Save(item *DisputePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputePlanStore) Remove(code string) bool {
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

func (m *MemoryDisputePlanStore) List() []*DisputePlan {
	out := []*DisputePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputePlanStore() DisputePlanStore {
	return &MemoryDisputePlanStore{Items: map[string]*DisputePlan{}, Order: []string{}}
}

// CachedDisputePlanStore serves reads from a short-lived cache in front of another store.
type CachedDisputePlanStore struct {
	Inner  DisputePlanStore
	Cache  *cache.TTLCache[*DisputePlan]
	Hits   int
	Misses int
}

var _ DisputePlanStore = (*CachedDisputePlanStore)(nil)

func (c *CachedDisputePlanStore) Find(code string) (*DisputePlan, bool) {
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

func (c *CachedDisputePlanStore) Save(item *DisputePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputePlanStore) List() []*DisputePlan {
	return c.Inner.List()
}

func NewCachedDisputePlanStore(inner DisputePlanStore, ttl int, clockValue clock.Clock) DisputePlanStore {
	return &CachedDisputePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputePlan](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputePlanQuery selects dispute plans. Empty fields match all.
type DisputePlanQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (d *DisputePlanQuery) Matches(item *DisputePlan) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Ceiling < d.MinCeiling {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputePlanQuery) Apply(items []*DisputePlan) []*DisputePlan {
	matched := collections.Filter(items, func(candidate *DisputePlan) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputePlans(store DisputePlanStore, query *DisputePlanQuery) []*DisputePlan {
	return query.Apply(store.List())
}

// DisputePlanView how screens and exports show a dispute plan.
type DisputePlanView struct {
	Code         string
	LabelText    string
	DiscountRate string
	ContactEmail string
	TaxCode      string
	CeilingText  string
	Rate         string
	Ratio        string
	StartsAt     string
	PackSizeText string
	Discount     string
	StatusLabel  string
}

func ToDisputePlanView(item *DisputePlan) *DisputePlanView {
	return &DisputePlanView{
		Code:         item.Code,
		LabelText:    item.Label,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		TaxCode:      item.TaxCode,
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StartsAt:     strconv.Itoa(item.StartsAt),
		PackSizeText: strconv.Itoa(item.PackSize),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputePlanViews(items []*DisputePlan) []*DisputePlanView {
	views := []*DisputePlanView{}
	for _, item := range items {
		views = append(views, ToDisputePlanView(item))
	}
	return views
}

func SumDisputePlanView(view *DisputePlanView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedDiscountRate + parsedCeiling + parsedRate, nil
}

// DisputePlanBudgetFit counts how many amounts fit in a budget of 14841.0, in order.
func DisputePlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14841.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DisputePlanBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
