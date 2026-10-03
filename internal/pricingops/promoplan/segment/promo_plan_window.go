package segment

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

// PromoPlanWindowStatus where a promo plan window is in its life cycle.
type PromoPlanWindowStatus string

const (
	PromoPlanWindowStatusOpen     PromoPlanWindowStatus = "open"
	PromoPlanWindowStatusInReview PromoPlanWindowStatus = "in_review"
	PromoPlanWindowStatusResolved PromoPlanWindowStatus = "resolved"
	PromoPlanWindowStatusReopened PromoPlanWindowStatus = "reopened"
	PromoPlanWindowStatusArchived PromoPlanWindowStatus = "archived"
)

// PromoPlanWindow is a promo plan window as the promo plan team keeps it.
type PromoPlanWindow struct {
	Code        string
	Label       string
	Retries     int
	Checksum    string
	StartsAt    int
	GraceDays   int
	Description string
	Discount    float64
	Source      string
	Status      PromoPlanWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanWindow) IsTerminal() bool {
	switch p.Status {
	case PromoPlanWindowStatusArchived:
		return true
	}
	return false
}

func (p *PromoPlanWindow) CanMoveTo(next PromoPlanWindowStatus) bool {
	switch p.Status {
	case PromoPlanWindowStatusOpen:
		return next == PromoPlanWindowStatusInReview || next == PromoPlanWindowStatusReopened
	case PromoPlanWindowStatusInReview:
		switch next {
		case PromoPlanWindowStatusResolved, PromoPlanWindowStatusReopened:
			return true
		}
		return false
	case PromoPlanWindowStatusResolved:
		switch next {
		case PromoPlanWindowStatusArchived:
			return true
		}
		return false
	case PromoPlanWindowStatusReopened:
		return next == PromoPlanWindowStatusArchived
	}
	return false
}

func (p *PromoPlanWindow) MoveTo(next PromoPlanWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanWindow) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PromoPlanWindow) EffectiveLoad() float64 {
	return math.Round((float64(p.Retries)-float64(p.GraceDays))*100) / 100
}

func (p *PromoPlanWindow) Copy() *PromoPlanWindow {
	return &PromoPlanWindow{
		Code:        p.Code,
		Label:       p.Label,
		Retries:     p.Retries,
		Checksum:    p.Checksum,
		StartsAt:    p.StartsAt,
		GraceDays:   p.GraceDays,
		Description: p.Description,
		Discount:    p.Discount,
		Source:      p.Source,
		Status:      p.Status,
	}
}

func (p *PromoPlanWindow) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPromoPlanWindow starts a promo plan window in status open.
func NewPromoPlanWindow(code string, label string) *PromoPlanWindow {
	return &PromoPlanWindow{
		Code:        code,
		Label:       label,
		Retries:     0,
		Checksum:    "",
		StartsAt:    0,
		GraceDays:   0,
		Description: "",
		Discount:    0.0,
		Source:      "",
		Status:      PromoPlanWindowStatusOpen,
	}
}

// PromoPlanWindowStore keeps promo plan windows by code.
type PromoPlanWindowStore interface {
	Find(code string) (*PromoPlanWindow, bool)
	Save(item *PromoPlanWindow)
	Remove(code string) bool
	List() []*PromoPlanWindow
}

// MemoryPromoPlanWindowStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanWindowStore struct {
	Items map[string]*PromoPlanWindow
	Order []string
}

var _ PromoPlanWindowStore = (*MemoryPromoPlanWindowStore)(nil)

func (m *MemoryPromoPlanWindowStore) Find(code string) (*PromoPlanWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanWindowStore) Save(item *PromoPlanWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanWindowStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanWindowStore) List() []*PromoPlanWindow {
	out := []*PromoPlanWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanWindowStore() PromoPlanWindowStore {
	return &MemoryPromoPlanWindowStore{Items: map[string]*PromoPlanWindow{}, Order: []string{}}
}

// CachedPromoPlanWindowStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanWindowStore struct {
	Inner  PromoPlanWindowStore
	Cache  *cache.TTLCache[*PromoPlanWindow]
	Hits   int
	Misses int
}

var _ PromoPlanWindowStore = (*CachedPromoPlanWindowStore)(nil)

func (c *CachedPromoPlanWindowStore) Find(code string) (*PromoPlanWindow, bool) {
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

func (c *CachedPromoPlanWindowStore) Save(item *PromoPlanWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanWindowStore) List() []*PromoPlanWindow {
	return c.Inner.List()
}

func NewCachedPromoPlanWindowStore(inner PromoPlanWindowStore, ttl int, clockValue clock.Clock) PromoPlanWindowStore {
	return &CachedPromoPlanWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanWindowQuery selects promo plan windows. Empty fields match all.
type PromoPlanWindowQuery struct {
	Source      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (p *PromoPlanWindowQuery) Matches(item *PromoPlanWindow) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.Discount < p.MinDiscount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanWindowQuery) Apply(items []*PromoPlanWindow) []*PromoPlanWindow {
	matched := collections.Filter(items, func(candidate *PromoPlanWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanWindows(store PromoPlanWindowStore, query *PromoPlanWindowQuery) []*PromoPlanWindow {
	return query.Apply(store.List())
}

// PromoPlanWindowView how screens and exports show a promo plan window.
type PromoPlanWindowView struct {
	CodeText     string
	Label        string
	RetriesText  string
	Checksum     string
	StartsAtText string
	GraceDays    string
	Description  string
	DiscountText string
	Source       string
	StatusLabel  string
}

func ToPromoPlanWindowView(item *PromoPlanWindow) *PromoPlanWindowView {
	return &PromoPlanWindowView{
		CodeText:     item.Code,
		Label:        item.Label,
		RetriesText:  strconv.Itoa(item.Retries),
		Checksum:     item.Checksum,
		StartsAtText: strconv.Itoa(item.StartsAt),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Description:  item.Description,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Source:       text.Truncate(item.Source, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanWindowViews(items []*PromoPlanWindow) []*PromoPlanWindowView {
	views := []*PromoPlanWindowView{}
	for _, item := range items {
		views = append(views, ToPromoPlanWindowView(item))
	}
	return views
}

func SumPromoPlanWindowView(view *PromoPlanWindowView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedRetries) + float64(parsedStartsAt) + float64(parsedGraceDays), nil
}

// NormalizePromoPlanWindowCode puts a promo plan window code in its canonical PPW- form.
func NormalizePromoPlanWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPW-") {
		return clean
	}
	return fmt.Sprintf("PPW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PromoPlanWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyPromoPlanWindow names the band a promo plan window score falls in.
func ClassifyPromoPlanWindow(score float64) string {
	if score < 24.4 {
		return "critical"
	}
	if score < 61.3 {
		return "elevated"
	}
	if score < 83.6 {
		return "ok"
	}
	return "minimal"
}
