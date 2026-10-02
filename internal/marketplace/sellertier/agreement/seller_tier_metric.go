package agreement

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierMetricStatus where a seller tier metric is in its life cycle.
type SellerTierMetricStatus string

const (
	SellerTierMetricStatusNew     SellerTierMetricStatus = "new"
	SellerTierMetricStatusQueued  SellerTierMetricStatus = "queued"
	SellerTierMetricStatusRunning SellerTierMetricStatus = "running"
	SellerTierMetricStatusDone    SellerTierMetricStatus = "done"
	SellerTierMetricStatusFailed  SellerTierMetricStatus = "failed"
)

// SellerTierMetric is a seller tier metric as the seller tier team keeps it.
type SellerTierMetric struct {
	Code       string
	Name       string
	Ratio      float64
	Brand      string
	Quantity   int
	Approved   bool
	BasketSize int
	Locale     string
	Status     SellerTierMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierMetric) IsTerminal() bool {
	switch s.Status {
	case SellerTierMetricStatusFailed:
		return true
	}
	return false
}

func (s *SellerTierMetric) CanMoveTo(next SellerTierMetricStatus) bool {
	switch s.Status {
	case SellerTierMetricStatusNew:
		return next == SellerTierMetricStatusDone || next == SellerTierMetricStatusFailed
	case SellerTierMetricStatusQueued:
		return next == SellerTierMetricStatusFailed
	case SellerTierMetricStatusRunning:
		return next == SellerTierMetricStatusDone || next == SellerTierMetricStatusFailed
	case SellerTierMetricStatusDone:
		switch next {
		case SellerTierMetricStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierMetric) MoveTo(next SellerTierMetricStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier metric %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierMetric) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *SellerTierMetric) EffectiveExposure() float64 {
	return math.Round((float64(s.BasketSize)-float64(s.Quantity))*100) / 100
}

func (s *SellerTierMetric) Copy() *SellerTierMetric {
	return &SellerTierMetric{
		Code:       s.Code,
		Name:       s.Name,
		Ratio:      s.Ratio,
		Brand:      s.Brand,
		Quantity:   s.Quantity,
		Approved:   s.Approved,
		BasketSize: s.BasketSize,
		Locale:     s.Locale,
		Status:     s.Status,
	}
}

func (s *SellerTierMetric) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSellerTierMetric starts a seller tier metric in status new.
func NewSellerTierMetric(code string, name string) *SellerTierMetric {
	return &SellerTierMetric{
		Code:       code,
		Name:       name,
		Ratio:      0.0,
		Brand:      "",
		Quantity:   0,
		Approved:   false,
		BasketSize: 0,
		Locale:     "",
		Status:     SellerTierMetricStatusNew,
	}
}

// SellerTierMetricStore keeps seller tier metrics by code.
type SellerTierMetricStore interface {
	Find(code string) (*SellerTierMetric, bool)
	Save(item *SellerTierMetric)
	Remove(code string) bool
	List() []*SellerTierMetric
}

// MemorySellerTierMetricStore keeps records in memory, in the order they were first saved.
type MemorySellerTierMetricStore struct {
	Items map[string]*SellerTierMetric
	Order []string
}

var _ SellerTierMetricStore = (*MemorySellerTierMetricStore)(nil)

func (m *MemorySellerTierMetricStore) Find(code string) (*SellerTierMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierMetricStore) Save(item *SellerTierMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierMetricStore) Remove(code string) bool {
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

func (m *MemorySellerTierMetricStore) List() []*SellerTierMetric {
	out := []*SellerTierMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierMetricStore() SellerTierMetricStore {
	return &MemorySellerTierMetricStore{Items: map[string]*SellerTierMetric{}, Order: []string{}}
}

// CachedSellerTierMetricStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierMetricStore struct {
	Inner  SellerTierMetricStore
	Cache  *cache.TTLCache[*SellerTierMetric]
	Hits   int
	Misses int
}

var _ SellerTierMetricStore = (*CachedSellerTierMetricStore)(nil)

func (c *CachedSellerTierMetricStore) Find(code string) (*SellerTierMetric, bool) {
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

func (c *CachedSellerTierMetricStore) Save(item *SellerTierMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierMetricStore) List() []*SellerTierMetric {
	return c.Inner.List()
}

func NewCachedSellerTierMetricStore(inner SellerTierMetricStore, ttl int, clockValue clock.Clock) SellerTierMetricStore {
	return &CachedSellerTierMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierMetric](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierMetricQuery selects seller tier metrics. Empty fields match all.
type SellerTierMetricQuery struct {
	Locale        string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *SellerTierMetricQuery) Matches(item *SellerTierMetric) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.BasketSize < s.MinBasketSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierMetricQuery) Apply(items []*SellerTierMetric) []*SellerTierMetric {
	matched := collections.Filter(items, func(candidate *SellerTierMetric) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierMetrics(store SellerTierMetricStore, query *SellerTierMetricQuery) []*SellerTierMetric {
	return query.Apply(store.List())
}

// SellerTierMetricView how screens and exports show a seller tier metric.
type SellerTierMetricView struct {
	CodeText     string
	NameText     string
	Ratio        string
	Brand        string
	Quantity     string
	ApprovedText string
	BasketSize   string
	Locale       string
	StatusLabel  string
}

func ToSellerTierMetricView(item *SellerTierMetric) *SellerTierMetricView {
	return &SellerTierMetricView{
		CodeText:     item.Code,
		NameText:     item.Name,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Brand:        text.Truncate(item.Brand, 80),
		Quantity:     strconv.Itoa(item.Quantity),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Locale:       item.Locale,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierMetricViews(items []*SellerTierMetric) []*SellerTierMetricView {
	views := []*SellerTierMetricView{}
	for _, item := range items {
		views = append(views, ToSellerTierMetricView(item))
	}
	return views
}

func SumSellerTierMetricView(view *SellerTierMetricView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedRatio + float64(parsedQuantity) + float64(parsedBasketSize), nil
}

// SellerTierMetricReport totals of seller tier metrics by locale.
type SellerTierMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierMetricReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSellerTierMetricReport(title string, items []*SellerTierMetric, clockValue clock.Clock) *SellerTierMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &SellerTierMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func SellerTierMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeSellerTierMetricCode puts a seller tier metric code in its canonical STM- form.
func NormalizeSellerTierMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STM-") {
		return clean
	}
	return fmt.Sprintf("STM-%v", strings.ReplaceAll(clean, " ", "-"))
}
