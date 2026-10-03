package drawerschedule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerTemplateStatus where a cash drawer template is in its life cycle.
type CashDrawerTemplateStatus string

const (
	CashDrawerTemplateStatusRequested CashDrawerTemplateStatus = "requested"
	CashDrawerTemplateStatusGranted   CashDrawerTemplateStatus = "granted"
	CashDrawerTemplateStatusRevoked   CashDrawerTemplateStatus = "revoked"
	CashDrawerTemplateStatusExpired   CashDrawerTemplateStatus = "expired"
)

// CashDrawerTemplate is a cash drawer template. Its code is unique within a tenant.
type CashDrawerTemplate struct {
	Code         string
	Title        string
	Phone        string
	Tags         []string
	WindowDays   int
	VendorID     string
	Rate         float64
	LeadTimeDays int
	Status       CashDrawerTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerTemplate) IsTerminal() bool {
	switch c.Status {
	case CashDrawerTemplateStatusExpired:
		return true
	}
	return false
}

func (c *CashDrawerTemplate) CanMoveTo(next CashDrawerTemplateStatus) bool {
	switch c.Status {
	case CashDrawerTemplateStatusRequested:
		switch next {
		case CashDrawerTemplateStatusGranted:
			return true
		}
		return false
	case CashDrawerTemplateStatusGranted:
		return next == CashDrawerTemplateStatusRevoked
	case CashDrawerTemplateStatusRevoked:
		return next == CashDrawerTemplateStatusExpired
	}
	return false
}

func (c *CashDrawerTemplate) MoveTo(next CashDrawerTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerTemplate) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CashDrawerTemplate) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CashDrawerTemplate) ProjectedValue() float64 {
	return math.Round(float64(c.WindowDays)*float64(c.LeadTimeDays)*100) / 100
}

func (c *CashDrawerTemplate) Copy() *CashDrawerTemplate {
	return &CashDrawerTemplate{
		Code:         c.Code,
		Title:        c.Title,
		Phone:        c.Phone,
		Tags:         c.Tags,
		WindowDays:   c.WindowDays,
		VendorID:     c.VendorID,
		Rate:         c.Rate,
		LeadTimeDays: c.LeadTimeDays,
		Status:       c.Status,
	}
}

func (c *CashDrawerTemplate) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCashDrawerTemplate starts a cash drawer template in status requested.
func NewCashDrawerTemplate(code string, title string) *CashDrawerTemplate {
	return &CashDrawerTemplate{
		Code:         code,
		Title:        title,
		Phone:        "",
		Tags:         []string{},
		WindowDays:   0,
		VendorID:     "",
		Rate:         0.0,
		LeadTimeDays: 0,
		Status:       CashDrawerTemplateStatusRequested,
	}
}

// CashDrawerTemplateStore keeps cash drawer templates by code.
type CashDrawerTemplateStore interface {
	Find(code string) (*CashDrawerTemplate, bool)
	Save(item *CashDrawerTemplate)
	Remove(code string) bool
	List() []*CashDrawerTemplate
}

// MemoryCashDrawerTemplateStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerTemplateStore struct {
	Items map[string]*CashDrawerTemplate
	Order []string
}

var _ CashDrawerTemplateStore = (*MemoryCashDrawerTemplateStore)(nil)

func (m *MemoryCashDrawerTemplateStore) Find(code string) (*CashDrawerTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerTemplateStore) Save(item *CashDrawerTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerTemplateStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerTemplateStore) List() []*CashDrawerTemplate {
	out := []*CashDrawerTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerTemplateStore() CashDrawerTemplateStore {
	return &MemoryCashDrawerTemplateStore{Items: map[string]*CashDrawerTemplate{}, Order: []string{}}
}

// CachedCashDrawerTemplateStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerTemplateStore struct {
	Inner  CashDrawerTemplateStore
	Cache  *cache.TTLCache[*CashDrawerTemplate]
	Hits   int
	Misses int
}

var _ CashDrawerTemplateStore = (*CachedCashDrawerTemplateStore)(nil)

func (c *CachedCashDrawerTemplateStore) Find(code string) (*CashDrawerTemplate, bool) {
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

func (c *CachedCashDrawerTemplateStore) Save(item *CashDrawerTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerTemplateStore) List() []*CashDrawerTemplate {
	return c.Inner.List()
}

func NewCachedCashDrawerTemplateStore(inner CashDrawerTemplateStore, ttl int, clockValue clock.Clock) CashDrawerTemplateStore {
	return &CachedCashDrawerTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerTemplateQuery selects cash drawer templates. Empty fields match all.
type CashDrawerTemplateQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (c *CashDrawerTemplateQuery) Matches(item *CashDrawerTemplate) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Rate < c.MinRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerTemplateQuery) Apply(items []*CashDrawerTemplate) []*CashDrawerTemplate {
	matched := collections.Filter(items, func(candidate *CashDrawerTemplate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerTemplates(store CashDrawerTemplateStore, query *CashDrawerTemplateQuery) []*CashDrawerTemplate {
	return query.Apply(store.List())
}

// NormalizeCashDrawerTemplateCode puts a cash drawer template code in its canonical CDT- form.
func NormalizeCashDrawerTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDT-") {
		return clean
	}
	return fmt.Sprintf("CDT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyCashDrawerTemplate names the band a cash drawer template score falls in.
func ClassifyCashDrawerTemplate(score float64) string {
	if score < 27.5 {
		return "watch"
	}
	if score < 31.3 {
		return "high"
	}
	if score < 56.8 {
		return "ok"
	}
	return "low"
}
