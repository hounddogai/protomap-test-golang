package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeBundleStatus where a dispute bundle is in its life cycle.
type DisputeBundleStatus string

const (
	DisputeBundleStatusOpen     DisputeBundleStatus = "open"
	DisputeBundleStatusInReview DisputeBundleStatus = "in_review"
	DisputeBundleStatusResolved DisputeBundleStatus = "resolved"
	DisputeBundleStatusReopened DisputeBundleStatus = "reopened"
	DisputeBundleStatusArchived DisputeBundleStatus = "archived"
)

// DisputeBundle is a dispute bundle as the dispute team keeps it.
type DisputeBundle struct {
	Code         string
	Name         string
	Source       string
	ContactEmail string
	Timezone     string
	BasketSize   int
	Approved     bool
	OwnerID      string
	Archived     bool
	ListPrice    float64
	Status       DisputeBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeBundle) IsTerminal() bool {
	switch d.Status {
	case DisputeBundleStatusArchived:
		return true
	}
	return false
}

func (d *DisputeBundle) CanMoveTo(next DisputeBundleStatus) bool {
	switch d.Status {
	case DisputeBundleStatusOpen:
		switch next {
		case DisputeBundleStatusReopened:
			return true
		}
		return false
	case DisputeBundleStatusInReview:
		switch next {
		case DisputeBundleStatusResolved:
			return true
		}
		return false
	case DisputeBundleStatusResolved:
		switch next {
		case DisputeBundleStatusReopened:
			return true
		}
		return false
	case DisputeBundleStatusReopened:
		switch next {
		case DisputeBundleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeBundle) MoveTo(next DisputeBundleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute bundle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeBundle) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DisputeBundle) WeightedTotal() float64 {
	return math.Round(d.ListPrice*float64(d.BasketSize)*100) / 100
}

func (d *DisputeBundle) Copy() *DisputeBundle {
	return &DisputeBundle{
		Code:         d.Code,
		Name:         d.Name,
		Source:       d.Source,
		ContactEmail: d.ContactEmail,
		Timezone:     d.Timezone,
		BasketSize:   d.BasketSize,
		Approved:     d.Approved,
		OwnerID:      d.OwnerID,
		Archived:     d.Archived,
		ListPrice:    d.ListPrice,
		Status:       d.Status,
	}
}

func (d *DisputeBundle) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDisputeBundle starts a dispute bundle in status open.
func NewDisputeBundle(code string, name string) *DisputeBundle {
	return &DisputeBundle{
		Code:         code,
		Name:         name,
		Source:       "",
		ContactEmail: "",
		Timezone:     "",
		BasketSize:   0,
		Approved:     false,
		OwnerID:      "",
		Archived:     false,
		ListPrice:    0.0,
		Status:       DisputeBundleStatusOpen,
	}
}

// DisputeBundleStore keeps dispute bundles by code.
type DisputeBundleStore interface {
	Find(code string) (*DisputeBundle, bool)
	Save(item *DisputeBundle)
	Remove(code string) bool
	List() []*DisputeBundle
}

// MemoryDisputeBundleStore keeps records in memory, in the order they were first saved.
type MemoryDisputeBundleStore struct {
	Items map[string]*DisputeBundle
	Order []string
}

var _ DisputeBundleStore = (*MemoryDisputeBundleStore)(nil)

func (m *MemoryDisputeBundleStore) Find(code string) (*DisputeBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeBundleStore) Save(item *DisputeBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeBundleStore) Remove(code string) bool {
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

func (m *MemoryDisputeBundleStore) List() []*DisputeBundle {
	out := []*DisputeBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeBundleStore() DisputeBundleStore {
	return &MemoryDisputeBundleStore{Items: map[string]*DisputeBundle{}, Order: []string{}}
}

// CachedDisputeBundleStore serves reads from a short-lived cache in front of another store.
type CachedDisputeBundleStore struct {
	Inner  DisputeBundleStore
	Cache  *cache.TTLCache[*DisputeBundle]
	Hits   int
	Misses int
}

var _ DisputeBundleStore = (*CachedDisputeBundleStore)(nil)

func (c *CachedDisputeBundleStore) Find(code string) (*DisputeBundle, bool) {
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

func (c *CachedDisputeBundleStore) Save(item *DisputeBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeBundleStore) List() []*DisputeBundle {
	return c.Inner.List()
}

func NewCachedDisputeBundleStore(inner DisputeBundleStore, ttl int, clockValue clock.Clock) DisputeBundleStore {
	return &CachedDisputeBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeBundleQuery selects dispute bundles. Empty fields match all.
type DisputeBundleQuery struct {
	Source       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (d *DisputeBundleQuery) Matches(item *DisputeBundle) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
		return false
	}
	if item.ListPrice < d.MinListPrice {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeBundleQuery) Apply(items []*DisputeBundle) []*DisputeBundle {
	matched := collections.Filter(items, func(candidate *DisputeBundle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeBundles(store DisputeBundleStore, query *DisputeBundleQuery) []*DisputeBundle {
	return query.Apply(store.List())
}

// DisputeBundleView how screens and exports show a dispute bundle.
type DisputeBundleView struct {
	Code           string
	Name           string
	SourceText     string
	ContactEmail   string
	Timezone       string
	BasketSizeText string
	Approved       string
	OwnerID        string
	Archived       string
	ListPrice      string
	StatusLabel    string
}

func ToDisputeBundleView(item *DisputeBundle) *DisputeBundleView {
	return &DisputeBundleView{
		Code:           item.Code,
		Name:           item.Name,
		SourceText:     item.Source,
		ContactEmail:   item.ContactEmail,
		Timezone:       text.Truncate(item.Timezone, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Approved:       fmt.Sprintf("%v", item.Approved),
		OwnerID:        text.Truncate(item.OwnerID, 80),
		Archived:       fmt.Sprintf("%v", item.Archived),
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeBundleViews(items []*DisputeBundle) []*DisputeBundleView {
	views := []*DisputeBundleView{}
	for _, item := range items {
		views = append(views, ToDisputeBundleView(item))
	}
	return views
}

func SumDisputeBundleView(view *DisputeBundleView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedBasketSize) + parsedListPrice, nil
}

func DisputeBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.06
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeDisputeBundle runs the default retry policy against a probe that succeeds late.
func ProbeDisputeBundle() int {
	policy := retry.DefaultPolicy("dispute-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyDisputeBundle names the band a dispute bundle score falls in.
func ClassifyDisputeBundle(score float64) string {
	if score < 57.5 {
		return "medium"
	}
	if score < 87.5 {
		return "ok"
	}
	return "minimal"
}
