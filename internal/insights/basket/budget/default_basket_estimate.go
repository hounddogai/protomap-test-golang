package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultBasketEstimateStatus where a default basket estimate is in its life cycle.
type DefaultBasketEstimateStatus string

const (
	DefaultBasketEstimateStatusRequested DefaultBasketEstimateStatus = "requested"
	DefaultBasketEstimateStatusGranted   DefaultBasketEstimateStatus = "granted"
	DefaultBasketEstimateStatusRevoked   DefaultBasketEstimateStatus = "revoked"
	DefaultBasketEstimateStatusExpired   DefaultBasketEstimateStatus = "expired"
)

// DefaultBasketEstimate is the record of a default basket estimate and its current status.
type DefaultBasketEstimate struct {
	Code         string
	Title        string
	Maximum      float64
	PackSize     int
	DiscountRate float64
	Category     string
	BasketSize   int
	Status       DefaultBasketEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultBasketEstimate) IsTerminal() bool {
	switch d.Status {
	case DefaultBasketEstimateStatusExpired:
		return true
	}
	return false
}

func (d *DefaultBasketEstimate) CanMoveTo(next DefaultBasketEstimateStatus) bool {
	switch d.Status {
	case DefaultBasketEstimateStatusRequested:
		return next == DefaultBasketEstimateStatusExpired
	case DefaultBasketEstimateStatusGranted:
		return next == DefaultBasketEstimateStatusExpired
	case DefaultBasketEstimateStatusRevoked:
		switch next {
		case DefaultBasketEstimateStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultBasketEstimate) MoveTo(next DefaultBasketEstimateStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default basket estimate %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultBasketEstimate) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DefaultBasketEstimate) AdjustedValue() float64 {
	return math.Round((d.Maximum-float64(d.PackSize))*100) / 100
}

func (d *DefaultBasketEstimate) Copy() *DefaultBasketEstimate {
	return &DefaultBasketEstimate{
		Code:         d.Code,
		Title:        d.Title,
		Maximum:      d.Maximum,
		PackSize:     d.PackSize,
		DiscountRate: d.DiscountRate,
		Category:     d.Category,
		BasketSize:   d.BasketSize,
		Status:       d.Status,
	}
}

func (d *DefaultBasketEstimate) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDefaultBasketEstimate starts a default basket estimate in status requested.
func NewDefaultBasketEstimate(code string, title string) *DefaultBasketEstimate {
	return &DefaultBasketEstimate{
		Code:         code,
		Title:        title,
		Maximum:      0.0,
		PackSize:     0,
		DiscountRate: 0.0,
		Category:     "",
		BasketSize:   0,
		Status:       DefaultBasketEstimateStatusRequested,
	}
}

// DefaultBasketEstimateStore keeps default basket estimates by code.
type DefaultBasketEstimateStore interface {
	Find(code string) (*DefaultBasketEstimate, bool)
	Save(item *DefaultBasketEstimate)
	Remove(code string) bool
	List() []*DefaultBasketEstimate
}

// MemoryDefaultBasketEstimateStore keeps records in memory, in the order they were first saved.
type MemoryDefaultBasketEstimateStore struct {
	Items map[string]*DefaultBasketEstimate
	Order []string
}

var _ DefaultBasketEstimateStore = (*MemoryDefaultBasketEstimateStore)(nil)

func (m *MemoryDefaultBasketEstimateStore) Find(code string) (*DefaultBasketEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultBasketEstimateStore) Save(item *DefaultBasketEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultBasketEstimateStore) Remove(code string) bool {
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

func (m *MemoryDefaultBasketEstimateStore) List() []*DefaultBasketEstimate {
	out := []*DefaultBasketEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultBasketEstimateStore() DefaultBasketEstimateStore {
	return &MemoryDefaultBasketEstimateStore{Items: map[string]*DefaultBasketEstimate{}, Order: []string{}}
}

// CachedDefaultBasketEstimateStore serves reads from a short-lived cache in front of another store.
type CachedDefaultBasketEstimateStore struct {
	Inner  DefaultBasketEstimateStore
	Cache  *cache.TTLCache[*DefaultBasketEstimate]
	Hits   int
	Misses int
}

var _ DefaultBasketEstimateStore = (*CachedDefaultBasketEstimateStore)(nil)

func (c *CachedDefaultBasketEstimateStore) Find(code string) (*DefaultBasketEstimate, bool) {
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

func (c *CachedDefaultBasketEstimateStore) Save(item *DefaultBasketEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultBasketEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultBasketEstimateStore) List() []*DefaultBasketEstimate {
	return c.Inner.List()
}

func NewCachedDefaultBasketEstimateStore(inner DefaultBasketEstimateStore, ttl int, clockValue clock.Clock) DefaultBasketEstimateStore {
	return &CachedDefaultBasketEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultBasketEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultBasketEstimateQuery selects default basket estimates. Empty fields match all.
type DefaultBasketEstimateQuery struct {
	Category   string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (d *DefaultBasketEstimateQuery) Matches(item *DefaultBasketEstimate) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.Maximum < d.MinMaximum {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultBasketEstimateQuery) Apply(items []*DefaultBasketEstimate) []*DefaultBasketEstimate {
	matched := collections.Filter(items, func(candidate *DefaultBasketEstimate) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultBasketEstimates(store DefaultBasketEstimateStore, query *DefaultBasketEstimateQuery) []*DefaultBasketEstimate {
	return query.Apply(store.List())
}

// DefaultBasketEstimateView how screens and exports show a default basket estimate.
type DefaultBasketEstimateView struct {
	CodeText     string
	Title        string
	Maximum      string
	PackSize     string
	DiscountRate string
	Category     string
	BasketSize   string
	StatusLabel  string
}

func ToDefaultBasketEstimateView(item *DefaultBasketEstimate) *DefaultBasketEstimateView {
	return &DefaultBasketEstimateView{
		CodeText:     item.Code,
		Title:        text.Truncate(item.Title, 120),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		PackSize:     strconv.Itoa(item.PackSize),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Category:     text.Truncate(item.Category, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultBasketEstimateViews(items []*DefaultBasketEstimate) []*DefaultBasketEstimateView {
	views := []*DefaultBasketEstimateView{}
	for _, item := range items {
		views = append(views, ToDefaultBasketEstimateView(item))
	}
	return views
}

func SumDefaultBasketEstimateView(view *DefaultBasketEstimateView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedMaximum + float64(parsedPackSize) + parsedDiscountRate, nil
}

// DefaultBasketEstimateReport totals of default basket estimates by category.
type DefaultBasketEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultBasketEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultBasketEstimateReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultBasketEstimateReport(title string, items []*DefaultBasketEstimate, clockValue clock.Clock) *DefaultBasketEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &DefaultBasketEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDefaultBasketEstimateCode puts a default basket estimate code in its canonical DBE- form.
func NormalizeDefaultBasketEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DBE-") {
		return clean
	}
	return fmt.Sprintf("DBE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeDefaultBasketEstimate runs the default retry policy against a probe that succeeds late.
func ProbeDefaultBasketEstimate() int {
	policy := retry.DefaultPolicy("default-basket-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
