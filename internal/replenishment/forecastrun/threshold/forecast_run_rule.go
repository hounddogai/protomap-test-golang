package threshold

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

// ForecastRunRuleStatus where a forecast run rule is in its life cycle.
type ForecastRunRuleStatus string

const (
	ForecastRunRuleStatusIdle     ForecastRunRuleStatus = "idle"
	ForecastRunRuleStatusWarming  ForecastRunRuleStatus = "warming"
	ForecastRunRuleStatusReady    ForecastRunRuleStatus = "ready"
	ForecastRunRuleStatusDraining ForecastRunRuleStatus = "draining"
	ForecastRunRuleStatusStopped  ForecastRunRuleStatus = "stopped"
)

// ForecastRunRule is a forecast run rule. Its code is unique within a tenant.
type ForecastRunRule struct {
	Code      string
	Title     string
	Category  string
	Phone     string
	Maximum   float64
	Discount  float64
	Aisle     string
	ExpiresAt int
	Revision  int
	Channel   string
	Status    ForecastRunRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunRule) IsTerminal() bool {
	switch f.Status {
	case ForecastRunRuleStatusStopped:
		return true
	}
	return false
}

func (f *ForecastRunRule) CanMoveTo(next ForecastRunRuleStatus) bool {
	switch f.Status {
	case ForecastRunRuleStatusIdle:
		switch next {
		case ForecastRunRuleStatusReady, ForecastRunRuleStatusDraining:
			return true
		}
		return false
	case ForecastRunRuleStatusWarming:
		switch next {
		case ForecastRunRuleStatusDraining, ForecastRunRuleStatusStopped:
			return true
		}
		return false
	case ForecastRunRuleStatusReady:
		return next == ForecastRunRuleStatusDraining || next == ForecastRunRuleStatusStopped
	case ForecastRunRuleStatusDraining:
		return next == ForecastRunRuleStatusStopped
	}
	return false
}

func (f *ForecastRunRule) MoveTo(next ForecastRunRuleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run rule %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *ForecastRunRule) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *ForecastRunRule) NetExposure() float64 {
	return math.Round(f.Discount*float64(f.Revision)*100) / 100
}

func (f *ForecastRunRule) Copy() *ForecastRunRule {
	return &ForecastRunRule{
		Code:      f.Code,
		Title:     f.Title,
		Category:  f.Category,
		Phone:     f.Phone,
		Maximum:   f.Maximum,
		Discount:  f.Discount,
		Aisle:     f.Aisle,
		ExpiresAt: f.ExpiresAt,
		Revision:  f.Revision,
		Channel:   f.Channel,
		Status:    f.Status,
	}
}

func (f *ForecastRunRule) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewForecastRunRule starts a forecast run rule in status idle.
func NewForecastRunRule(code string, title string) *ForecastRunRule {
	return &ForecastRunRule{
		Code:      code,
		Title:     title,
		Category:  "",
		Phone:     "",
		Maximum:   0.0,
		Discount:  0.0,
		Aisle:     "",
		ExpiresAt: 0,
		Revision:  0,
		Channel:   "",
		Status:    ForecastRunRuleStatusIdle,
	}
}

// ForecastRunRuleStore keeps forecast run rules by code.
type ForecastRunRuleStore interface {
	Find(code string) (*ForecastRunRule, bool)
	Save(item *ForecastRunRule)
	Remove(code string) bool
	List() []*ForecastRunRule
}

// MemoryForecastRunRuleStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunRuleStore struct {
	Items map[string]*ForecastRunRule
	Order []string
}

var _ ForecastRunRuleStore = (*MemoryForecastRunRuleStore)(nil)

func (m *MemoryForecastRunRuleStore) Find(code string) (*ForecastRunRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunRuleStore) Save(item *ForecastRunRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunRuleStore) Remove(code string) bool {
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

func (m *MemoryForecastRunRuleStore) List() []*ForecastRunRule {
	out := []*ForecastRunRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunRuleStore() ForecastRunRuleStore {
	return &MemoryForecastRunRuleStore{Items: map[string]*ForecastRunRule{}, Order: []string{}}
}

// CachedForecastRunRuleStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunRuleStore struct {
	Inner  ForecastRunRuleStore
	Cache  *cache.TTLCache[*ForecastRunRule]
	Hits   int
	Misses int
}

var _ ForecastRunRuleStore = (*CachedForecastRunRuleStore)(nil)

func (c *CachedForecastRunRuleStore) Find(code string) (*ForecastRunRule, bool) {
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

func (c *CachedForecastRunRuleStore) Save(item *ForecastRunRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunRuleStore) List() []*ForecastRunRule {
	return c.Inner.List()
}

func NewCachedForecastRunRuleStore(inner ForecastRunRuleStore, ttl int, clockValue clock.Clock) ForecastRunRuleStore {
	return &CachedForecastRunRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunRule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunRuleQuery selects forecast run rules. Empty fields match all.
type ForecastRunRuleQuery struct {
	Category    string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (f *ForecastRunRuleQuery) Matches(item *ForecastRunRule) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.Discount < f.MinDiscount {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunRuleQuery) Apply(items []*ForecastRunRule) []*ForecastRunRule {
	matched := collections.Filter(items, func(candidate *ForecastRunRule) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunRules(store ForecastRunRuleStore, query *ForecastRunRuleQuery) []*ForecastRunRule {
	return query.Apply(store.List())
}

// ForecastRunRuleView how screens and exports show a forecast run rule.
type ForecastRunRuleView struct {
	Code         string
	Title        string
	CategoryText string
	Phone        string
	Maximum      string
	DiscountText string
	Aisle        string
	ExpiresAt    string
	Revision     string
	Channel      string
	StatusLabel  string
}

func ToForecastRunRuleView(item *ForecastRunRule) *ForecastRunRuleView {
	return &ForecastRunRuleView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 40),
		CategoryText: item.Category,
		Phone:        text.Truncate(item.Phone, 120),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Aisle:        item.Aisle,
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		Revision:     strconv.Itoa(item.Revision),
		Channel:      item.Channel,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunRuleViews(items []*ForecastRunRule) []*ForecastRunRuleView {
	views := []*ForecastRunRuleView{}
	for _, item := range items {
		views = append(views, ToForecastRunRuleView(item))
	}
	return views
}

func SumForecastRunRuleView(view *ForecastRunRuleView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedMaximum + parsedDiscount + float64(parsedExpiresAt), nil
}

func ForecastRunRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ForecastRunRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
