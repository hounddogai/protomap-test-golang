package rule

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

// FunnelThresholdStatus where a funnel threshold is in its life cycle.
type FunnelThresholdStatus string

const (
	FunnelThresholdStatusOpen     FunnelThresholdStatus = "open"
	FunnelThresholdStatusInReview FunnelThresholdStatus = "in_review"
	FunnelThresholdStatusResolved FunnelThresholdStatus = "resolved"
	FunnelThresholdStatusReopened FunnelThresholdStatus = "reopened"
	FunnelThresholdStatusArchived FunnelThresholdStatus = "archived"
)

// FunnelThreshold is the record of a funnel threshold and its current status.
type FunnelThreshold struct {
	Code         string
	Title        string
	TaxCode      string
	GraceDays    int
	WindowDays   int
	Currency     string
	UnitPrice    float64
	ReorderPoint int
	Status       FunnelThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelThreshold) IsTerminal() bool {
	switch f.Status {
	case FunnelThresholdStatusArchived:
		return true
	}
	return false
}

func (f *FunnelThreshold) CanMoveTo(next FunnelThresholdStatus) bool {
	switch f.Status {
	case FunnelThresholdStatusOpen:
		return next == FunnelThresholdStatusResolved || next == FunnelThresholdStatusArchived
	case FunnelThresholdStatusInReview:
		return next == FunnelThresholdStatusReopened
	case FunnelThresholdStatusResolved:
		return next == FunnelThresholdStatusReopened || next == FunnelThresholdStatusArchived
	case FunnelThresholdStatusReopened:
		switch next {
		case FunnelThresholdStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelThreshold) MoveTo(next FunnelThresholdStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel threshold %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelThreshold) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FunnelThreshold) WeightedTotal() float64 {
	return math.Round((float64(f.WindowDays)+f.UnitPrice)*100) / 100
}

func (f *FunnelThreshold) Copy() *FunnelThreshold {
	return &FunnelThreshold{
		Code:         f.Code,
		Title:        f.Title,
		TaxCode:      f.TaxCode,
		GraceDays:    f.GraceDays,
		WindowDays:   f.WindowDays,
		Currency:     f.Currency,
		UnitPrice:    f.UnitPrice,
		ReorderPoint: f.ReorderPoint,
		Status:       f.Status,
	}
}

func (f *FunnelThreshold) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelThreshold starts a funnel threshold in status open.
func NewFunnelThreshold(code string, title string) *FunnelThreshold {
	return &FunnelThreshold{
		Code:         code,
		Title:        title,
		TaxCode:      "",
		GraceDays:    0,
		WindowDays:   0,
		Currency:     "",
		UnitPrice:    0.0,
		ReorderPoint: 0,
		Status:       FunnelThresholdStatusOpen,
	}
}

// FunnelThresholdStore keeps funnel thresholds by code.
type FunnelThresholdStore interface {
	Find(code string) (*FunnelThreshold, bool)
	Save(item *FunnelThreshold)
	Remove(code string) bool
	List() []*FunnelThreshold
}

// MemoryFunnelThresholdStore keeps records in memory, in the order they were first saved.
type MemoryFunnelThresholdStore struct {
	Items map[string]*FunnelThreshold
	Order []string
}

var _ FunnelThresholdStore = (*MemoryFunnelThresholdStore)(nil)

func (m *MemoryFunnelThresholdStore) Find(code string) (*FunnelThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelThresholdStore) Save(item *FunnelThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelThresholdStore) Remove(code string) bool {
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

func (m *MemoryFunnelThresholdStore) List() []*FunnelThreshold {
	out := []*FunnelThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelThresholdStore() FunnelThresholdStore {
	return &MemoryFunnelThresholdStore{Items: map[string]*FunnelThreshold{}, Order: []string{}}
}

// CachedFunnelThresholdStore serves reads from a short-lived cache in front of another store.
type CachedFunnelThresholdStore struct {
	Inner  FunnelThresholdStore
	Cache  *cache.TTLCache[*FunnelThreshold]
	Hits   int
	Misses int
}

var _ FunnelThresholdStore = (*CachedFunnelThresholdStore)(nil)

func (c *CachedFunnelThresholdStore) Find(code string) (*FunnelThreshold, bool) {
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

func (c *CachedFunnelThresholdStore) Save(item *FunnelThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelThresholdStore) List() []*FunnelThreshold {
	return c.Inner.List()
}

func NewCachedFunnelThresholdStore(inner FunnelThresholdStore, ttl int, clockValue clock.Clock) FunnelThresholdStore {
	return &CachedFunnelThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelThresholdQuery selects funnel thresholds. Empty fields match all.
type FunnelThresholdQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (f *FunnelThresholdQuery) Matches(item *FunnelThreshold) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.UnitPrice < f.MinUnitPrice {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelThresholdQuery) Apply(items []*FunnelThreshold) []*FunnelThreshold {
	matched := collections.Filter(items, func(candidate *FunnelThreshold) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelThresholds(store FunnelThresholdStore, query *FunnelThresholdQuery) []*FunnelThreshold {
	return query.Apply(store.List())
}

// FunnelThresholdView how screens and exports show a funnel threshold.
type FunnelThresholdView struct {
	Code          string
	Title         string
	TaxCode       string
	GraceDaysText string
	WindowDays    string
	Currency      string
	UnitPriceText string
	ReorderPoint  string
	StatusLabel   string
}

func ToFunnelThresholdView(item *FunnelThreshold) *FunnelThresholdView {
	return &FunnelThresholdView{
		Code:          item.Code,
		Title:         item.Title,
		TaxCode:       item.TaxCode,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		WindowDays:    strconv.Itoa(item.WindowDays),
		Currency:      text.Truncate(item.Currency, 40),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelThresholdViews(items []*FunnelThreshold) []*FunnelThresholdView {
	views := []*FunnelThresholdView{}
	for _, item := range items {
		views = append(views, ToFunnelThresholdView(item))
	}
	return views
}

func SumFunnelThresholdView(view *FunnelThresholdView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedWindowDays) + parsedUnitPrice, nil
}

func FunnelThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeFunnelThresholdCode puts a funnel threshold code in its canonical FT- form.
func NormalizeFunnelThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FT-") {
		return clean
	}
	return fmt.Sprintf("FT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FunnelThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
