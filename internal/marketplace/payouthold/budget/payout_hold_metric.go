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

// PayoutHoldMetricStatus where a payout hold metric is in its life cycle.
type PayoutHoldMetricStatus string

const (
	PayoutHoldMetricStatusNew     PayoutHoldMetricStatus = "new"
	PayoutHoldMetricStatusQueued  PayoutHoldMetricStatus = "queued"
	PayoutHoldMetricStatusRunning PayoutHoldMetricStatus = "running"
	PayoutHoldMetricStatusDone    PayoutHoldMetricStatus = "done"
	PayoutHoldMetricStatusFailed  PayoutHoldMetricStatus = "failed"
)

// PayoutHoldMetric is a payout hold metric. Its code is unique within a tenant.
type PayoutHoldMetric struct {
	Code        string
	Name        string
	Active      bool
	ListPrice   float64
	Quantity    int
	Reviewer    string
	ExternalRef string
	Description string
	UnitPrice   float64
	SKU         string
	Status      PayoutHoldMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldMetric) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldMetricStatusFailed:
		return true
	}
	return false
}

func (p *PayoutHoldMetric) CanMoveTo(next PayoutHoldMetricStatus) bool {
	switch p.Status {
	case PayoutHoldMetricStatusNew:
		return next == PayoutHoldMetricStatusQueued
	case PayoutHoldMetricStatusQueued:
		switch next {
		case PayoutHoldMetricStatusFailed:
			return true
		}
		return false
	case PayoutHoldMetricStatusRunning:
		return next == PayoutHoldMetricStatusDone || next == PayoutHoldMetricStatusFailed
	case PayoutHoldMetricStatusDone:
		switch next {
		case PayoutHoldMetricStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldMetric) MoveTo(next PayoutHoldMetricStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold metric %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldMetric) Label() string {
	return fmt.Sprintf("%v %v", "payout hold metric", p.Code)
}

func (p *PayoutHoldMetric) ProjectedExposure() float64 {
	return math.Round((p.ListPrice+float64(p.Quantity))*100) / 100
}

func (p *PayoutHoldMetric) Copy() *PayoutHoldMetric {
	return &PayoutHoldMetric{
		Code:        p.Code,
		Name:        p.Name,
		Active:      p.Active,
		ListPrice:   p.ListPrice,
		Quantity:    p.Quantity,
		Reviewer:    p.Reviewer,
		ExternalRef: p.ExternalRef,
		Description: p.Description,
		UnitPrice:   p.UnitPrice,
		SKU:         p.SKU,
		Status:      p.Status,
	}
}

func (p *PayoutHoldMetric) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPayoutHoldMetric starts a payout hold metric in status new.
func NewPayoutHoldMetric(code string, name string) *PayoutHoldMetric {
	return &PayoutHoldMetric{
		Code:        code,
		Name:        name,
		Active:      false,
		ListPrice:   0.0,
		Quantity:    0,
		Reviewer:    "",
		ExternalRef: "",
		Description: "",
		UnitPrice:   0.0,
		SKU:         "",
		Status:      PayoutHoldMetricStatusNew,
	}
}

// PayoutHoldMetricStore keeps payout hold metrics by code.
type PayoutHoldMetricStore interface {
	Find(code string) (*PayoutHoldMetric, bool)
	Save(item *PayoutHoldMetric)
	Remove(code string) bool
	List() []*PayoutHoldMetric
}

// MemoryPayoutHoldMetricStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldMetricStore struct {
	Items map[string]*PayoutHoldMetric
	Order []string
}

var _ PayoutHoldMetricStore = (*MemoryPayoutHoldMetricStore)(nil)

func (m *MemoryPayoutHoldMetricStore) Find(code string) (*PayoutHoldMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldMetricStore) Save(item *PayoutHoldMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldMetricStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldMetricStore) List() []*PayoutHoldMetric {
	out := []*PayoutHoldMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldMetricStore() PayoutHoldMetricStore {
	return &MemoryPayoutHoldMetricStore{Items: map[string]*PayoutHoldMetric{}, Order: []string{}}
}

// CachedPayoutHoldMetricStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldMetricStore struct {
	Inner  PayoutHoldMetricStore
	Cache  *cache.TTLCache[*PayoutHoldMetric]
	Hits   int
	Misses int
}

var _ PayoutHoldMetricStore = (*CachedPayoutHoldMetricStore)(nil)

func (c *CachedPayoutHoldMetricStore) Find(code string) (*PayoutHoldMetric, bool) {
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

func (c *CachedPayoutHoldMetricStore) Save(item *PayoutHoldMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldMetricStore) List() []*PayoutHoldMetric {
	return c.Inner.List()
}

func NewCachedPayoutHoldMetricStore(inner PayoutHoldMetricStore, ttl int, clockValue clock.Clock) PayoutHoldMetricStore {
	return &CachedPayoutHoldMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldMetric](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldMetricQuery selects payout hold metrics. Empty fields match all.
type PayoutHoldMetricQuery struct {
	Name        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PayoutHoldMetricQuery) Matches(item *PayoutHoldMetric) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldMetricQuery) Apply(items []*PayoutHoldMetric) []*PayoutHoldMetric {
	matched := collections.Filter(items, func(candidate *PayoutHoldMetric) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldMetrics(store PayoutHoldMetricStore, query *PayoutHoldMetricQuery) []*PayoutHoldMetric {
	return query.Apply(store.List())
}

// PayoutHoldMetricView how screens and exports show a payout hold metric.
type PayoutHoldMetricView struct {
	Code            string
	Name            string
	ActiveText      string
	ListPriceText   string
	QuantityText    string
	ReviewerText    string
	ExternalRef     string
	DescriptionText string
	UnitPriceText   string
	SKU             string
	StatusLabel     string
}

func ToPayoutHoldMetricView(item *PayoutHoldMetric) *PayoutHoldMetricView {
	return &PayoutHoldMetricView{
		Code:            item.Code,
		Name:            item.Name,
		ActiveText:      fmt.Sprintf("%v", item.Active),
		ListPriceText:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		QuantityText:    strconv.Itoa(item.Quantity),
		ReviewerText:    item.Reviewer,
		ExternalRef:     item.ExternalRef,
		DescriptionText: item.Description,
		UnitPriceText:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		SKU:             item.SKU,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldMetricViews(items []*PayoutHoldMetric) []*PayoutHoldMetricView {
	views := []*PayoutHoldMetricView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldMetricView(item))
	}
	return views
}

func SumPayoutHoldMetricView(view *PayoutHoldMetricView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedListPrice + float64(parsedQuantity) + parsedUnitPrice, nil
}

// PayoutHoldMetricReport totals of payout hold metrics by name.
type PayoutHoldMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldMetricReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPayoutHoldMetricReport(title string, items []*PayoutHoldMetric, clockValue clock.Clock) *PayoutHoldMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &PayoutHoldMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyPayoutHoldMetric names the band a payout hold metric score falls in.
func ClassifyPayoutHoldMetric(score float64) string {
	if score < 43.9 {
		return "low"
	}
	if score < 49.0 {
		return "critical"
	}
	if score < 49.9 {
		return "high"
	}
	if score < 97.7 {
		return "medium"
	}
	return "elevated"
}

// ProbePayoutHoldMetric runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldMetric() int {
	policy := retry.DefaultPolicy("payout-hold-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePayoutHoldMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PayoutHoldMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
