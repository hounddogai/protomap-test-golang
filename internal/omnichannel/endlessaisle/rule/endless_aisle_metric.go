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

// EndlessAisleMetricStatus where a endless aisle metric is in its life cycle.
type EndlessAisleMetricStatus string

const (
	EndlessAisleMetricStatusIdle     EndlessAisleMetricStatus = "idle"
	EndlessAisleMetricStatusWarming  EndlessAisleMetricStatus = "warming"
	EndlessAisleMetricStatusReady    EndlessAisleMetricStatus = "ready"
	EndlessAisleMetricStatusDraining EndlessAisleMetricStatus = "draining"
	EndlessAisleMetricStatusStopped  EndlessAisleMetricStatus = "stopped"
)

// EndlessAisleMetric is a endless aisle metric. Its code is unique within a tenant.
type EndlessAisleMetric struct {
	Code      string
	Title     string
	Summary   string
	Ceiling   float64
	Currency  string
	PromoCode string
	Minimum   float64
	Unit      string
	Tags      []string
	Status    EndlessAisleMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleMetric) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleMetricStatusStopped:
		return true
	}
	return false
}

func (e *EndlessAisleMetric) CanMoveTo(next EndlessAisleMetricStatus) bool {
	switch e.Status {
	case EndlessAisleMetricStatusIdle:
		return next == EndlessAisleMetricStatusReady || next == EndlessAisleMetricStatusStopped
	case EndlessAisleMetricStatusWarming:
		return next == EndlessAisleMetricStatusReady || next == EndlessAisleMetricStatusStopped
	case EndlessAisleMetricStatusReady:
		return next == EndlessAisleMetricStatusDraining || next == EndlessAisleMetricStatusStopped
	case EndlessAisleMetricStatusDraining:
		switch next {
		case EndlessAisleMetricStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleMetric) MoveTo(next EndlessAisleMetricStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle metric %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleMetric) Label() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Title)
}

func (e *EndlessAisleMetric) HasTag(tag string) bool {
	for _, candidate := range e.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (e *EndlessAisleMetric) NetTotal() float64 {
	return math.Round((e.Minimum+e.Ceiling)*100) / 100
}

func (e *EndlessAisleMetric) Copy() *EndlessAisleMetric {
	return &EndlessAisleMetric{
		Code:      e.Code,
		Title:     e.Title,
		Summary:   e.Summary,
		Ceiling:   e.Ceiling,
		Currency:  e.Currency,
		PromoCode: e.PromoCode,
		Minimum:   e.Minimum,
		Unit:      e.Unit,
		Tags:      e.Tags,
		Status:    e.Status,
	}
}

func (e *EndlessAisleMetric) GroupKey() string {
	return text.Normalize(e.Unit)
}

// NewEndlessAisleMetric starts a endless aisle metric in status idle.
func NewEndlessAisleMetric(code string, title string) *EndlessAisleMetric {
	return &EndlessAisleMetric{
		Code:      code,
		Title:     title,
		Summary:   "",
		Ceiling:   0.0,
		Currency:  "",
		PromoCode: "",
		Minimum:   0.0,
		Unit:      "",
		Tags:      []string{},
		Status:    EndlessAisleMetricStatusIdle,
	}
}

// EndlessAisleMetricStore keeps endless aisle metrics by code.
type EndlessAisleMetricStore interface {
	Find(code string) (*EndlessAisleMetric, bool)
	Save(item *EndlessAisleMetric)
	Remove(code string) bool
	List() []*EndlessAisleMetric
}

// MemoryEndlessAisleMetricStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleMetricStore struct {
	Items map[string]*EndlessAisleMetric
	Order []string
}

var _ EndlessAisleMetricStore = (*MemoryEndlessAisleMetricStore)(nil)

func (m *MemoryEndlessAisleMetricStore) Find(code string) (*EndlessAisleMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleMetricStore) Save(item *EndlessAisleMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleMetricStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleMetricStore) List() []*EndlessAisleMetric {
	out := []*EndlessAisleMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleMetricStore() EndlessAisleMetricStore {
	return &MemoryEndlessAisleMetricStore{Items: map[string]*EndlessAisleMetric{}, Order: []string{}}
}

// CachedEndlessAisleMetricStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleMetricStore struct {
	Inner  EndlessAisleMetricStore
	Cache  *cache.TTLCache[*EndlessAisleMetric]
	Hits   int
	Misses int
}

var _ EndlessAisleMetricStore = (*CachedEndlessAisleMetricStore)(nil)

func (c *CachedEndlessAisleMetricStore) Find(code string) (*EndlessAisleMetric, bool) {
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

func (c *CachedEndlessAisleMetricStore) Save(item *EndlessAisleMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleMetricStore) List() []*EndlessAisleMetric {
	return c.Inner.List()
}

func NewCachedEndlessAisleMetricStore(inner EndlessAisleMetricStore, ttl int, clockValue clock.Clock) EndlessAisleMetricStore {
	return &CachedEndlessAisleMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleMetric](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleMetricQuery selects endless aisle metrics. Empty fields match all.
type EndlessAisleMetricQuery struct {
	Unit       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (e *EndlessAisleMetricQuery) Matches(item *EndlessAisleMetric) bool {
	if e.Unit != "" && text.Normalize(item.Unit) != text.Normalize(e.Unit) {
		return false
	}
	if item.Minimum < e.MinMinimum {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleMetricQuery) Apply(items []*EndlessAisleMetric) []*EndlessAisleMetric {
	matched := collections.Filter(items, func(candidate *EndlessAisleMetric) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleMetrics(store EndlessAisleMetricStore, query *EndlessAisleMetricQuery) []*EndlessAisleMetric {
	return query.Apply(store.List())
}

// EndlessAisleMetricView how screens and exports show a endless aisle metric.
type EndlessAisleMetricView struct {
	Code          string
	Title         string
	SummaryText   string
	CeilingText   string
	CurrencyText  string
	PromoCodeText string
	Minimum       string
	Unit          string
	StatusLabel   string
}

func ToEndlessAisleMetricView(item *EndlessAisleMetric) *EndlessAisleMetricView {
	return &EndlessAisleMetricView{
		Code:          item.Code,
		Title:         item.Title,
		SummaryText:   item.Summary,
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CurrencyText:  item.Currency,
		PromoCodeText: item.PromoCode,
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Unit:          text.Truncate(item.Unit, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleMetricViews(items []*EndlessAisleMetric) []*EndlessAisleMetricView {
	views := []*EndlessAisleMetricView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleMetricView(item))
	}
	return views
}

func SumEndlessAisleMetricView(view *EndlessAisleMetricView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedCeiling + parsedMinimum, nil
}

func EndlessAisleMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func EndlessAisleMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// EndlessAisleMetricBudgetFit counts how many amounts fit in a budget of 30475.0, in order.
func EndlessAisleMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30475.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyEndlessAisleMetric names the band a endless aisle metric score falls in.
func ClassifyEndlessAisleMetric(score float64) string {
	if score < 12.6 {
		return "minimal"
	}
	if score < 41.5 {
		return "critical"
	}
	if score < 58.3 {
		return "watch"
	}
	if score < 96.1 {
		return "low"
	}
	return "elevated"
}
