// Package recorditem holds the price zone record records of pricingops's price zone work, and the rules,
// stores, and calculations around them.
package recorditem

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

// PriceZoneRecordStatus where a price zone record is in its life cycle.
type PriceZoneRecordStatus string

const (
	PriceZoneRecordStatusProposed  PriceZoneRecordStatus = "proposed"
	PriceZoneRecordStatusApproved  PriceZoneRecordStatus = "approved"
	PriceZoneRecordStatusRejected  PriceZoneRecordStatus = "rejected"
	PriceZoneRecordStatusWithdrawn PriceZoneRecordStatus = "withdrawn"
)

// PriceZoneRecord is a price zone record. Its code is unique within a tenant.
type PriceZoneRecord struct {
	Code       string
	Label      string
	BasketSize int
	Country    string
	Archived   bool
	Notes      string
	Status     PriceZoneRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneRecord) IsTerminal() bool {
	switch p.Status {
	case PriceZoneRecordStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceZoneRecord) CanMoveTo(next PriceZoneRecordStatus) bool {
	switch p.Status {
	case PriceZoneRecordStatusProposed:
		return next == PriceZoneRecordStatusApproved || next == PriceZoneRecordStatusRejected
	case PriceZoneRecordStatusApproved:
		return next == PriceZoneRecordStatusRejected
	case PriceZoneRecordStatusRejected:
		switch next {
		case PriceZoneRecordStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneRecord) MoveTo(next PriceZoneRecordStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone record %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneRecord) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PriceZoneRecord) MeasuredValue() float64 {
	return float64(p.BasketSize)
}

func (p *PriceZoneRecord) Copy() *PriceZoneRecord {
	return &PriceZoneRecord{
		Code:       p.Code,
		Label:      p.Label,
		BasketSize: p.BasketSize,
		Country:    p.Country,
		Archived:   p.Archived,
		Notes:      p.Notes,
		Status:     p.Status,
	}
}

func (p *PriceZoneRecord) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPriceZoneRecord starts a price zone record in status proposed.
func NewPriceZoneRecord(code string, label string) *PriceZoneRecord {
	return &PriceZoneRecord{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		Country:    "",
		Archived:   false,
		Notes:      "",
		Status:     PriceZoneRecordStatusProposed,
	}
}

// PriceZoneRecordStore keeps price zone records by code.
type PriceZoneRecordStore interface {
	Find(code string) (*PriceZoneRecord, bool)
	Save(item *PriceZoneRecord)
	Remove(code string) bool
	List() []*PriceZoneRecord
}

// MemoryPriceZoneRecordStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneRecordStore struct {
	Items map[string]*PriceZoneRecord
	Order []string
}

var _ PriceZoneRecordStore = (*MemoryPriceZoneRecordStore)(nil)

func (m *MemoryPriceZoneRecordStore) Find(code string) (*PriceZoneRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneRecordStore) Save(item *PriceZoneRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneRecordStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneRecordStore) List() []*PriceZoneRecord {
	out := []*PriceZoneRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneRecordStore() PriceZoneRecordStore {
	return &MemoryPriceZoneRecordStore{Items: map[string]*PriceZoneRecord{}, Order: []string{}}
}

// CachedPriceZoneRecordStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneRecordStore struct {
	Inner  PriceZoneRecordStore
	Cache  *cache.TTLCache[*PriceZoneRecord]
	Hits   int
	Misses int
}

var _ PriceZoneRecordStore = (*CachedPriceZoneRecordStore)(nil)

func (c *CachedPriceZoneRecordStore) Find(code string) (*PriceZoneRecord, bool) {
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

func (c *CachedPriceZoneRecordStore) Save(item *PriceZoneRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneRecordStore) List() []*PriceZoneRecord {
	return c.Inner.List()
}

func NewCachedPriceZoneRecordStore(inner PriceZoneRecordStore, ttl int, clockValue clock.Clock) PriceZoneRecordStore {
	return &CachedPriceZoneRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneRecordQuery selects price zone records. Empty fields match all.
type PriceZoneRecordQuery struct {
	Country       string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (p *PriceZoneRecordQuery) Matches(item *PriceZoneRecord) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.BasketSize < p.MinBasketSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneRecordQuery) Apply(items []*PriceZoneRecord) []*PriceZoneRecord {
	matched := collections.Filter(items, func(candidate *PriceZoneRecord) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneRecords(store PriceZoneRecordStore, query *PriceZoneRecordQuery) []*PriceZoneRecord {
	return query.Apply(store.List())
}

// PriceZoneRecordAdjuster is one step of the price zone record calculation.
type PriceZoneRecordAdjuster interface {
	Describe() string
	Adjust(item *PriceZoneRecord, value float64) float64
}

type PercentPriceZoneRecordAdjuster struct {
	Percent float64
}

var _ PriceZoneRecordAdjuster = (*PercentPriceZoneRecordAdjuster)(nil)

func (p *PercentPriceZoneRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneRecordAdjuster) Adjust(item *PriceZoneRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PriceZoneRecordBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneRecordAdjuster = (*PriceZoneRecordBasketSizeOffsetAdjuster)(nil)

func (p *PriceZoneRecordBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", p.Weight)
}

func (p *PriceZoneRecordBasketSizeOffsetAdjuster) Adjust(item *PriceZoneRecord, value float64) float64 {
	return value + float64(item.BasketSize)*p.Weight
}

type MinimumPriceZoneRecordAdjuster struct {
	Minimum float64
}

var _ PriceZoneRecordAdjuster = (*MinimumPriceZoneRecordAdjuster)(nil)

func (m *MinimumPriceZoneRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneRecordAdjuster) Adjust(item *PriceZoneRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CountryPriceZoneRecordAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneRecordAdjuster = (*CountryPriceZoneRecordAdjuster)(nil)

func (c *CountryPriceZoneRecordAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPriceZoneRecordAdjuster) Adjust(item *PriceZoneRecord, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PriceZoneRecordEngine runs the price zone record steps in order and keeps a trace of each.
type PriceZoneRecordEngine struct {
	Steps   []PriceZoneRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneRecordEngine) Price(item *PriceZoneRecord) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneRecordEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneRecordEngine) EvaluateAll(items []*PriceZoneRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneRecordEngine() *PriceZoneRecordEngine {
	return &PriceZoneRecordEngine{
		Steps: []PriceZoneRecordAdjuster{
			&PercentPriceZoneRecordAdjuster{Percent: 0.8},
			&PriceZoneRecordBasketSizeOffsetAdjuster{Weight: 1.16},
			&MinimumPriceZoneRecordAdjuster{Minimum: 9.5},
			&CountryPriceZoneRecordAdjuster{
				Factors: map[string]float64{"west": 0.75, "retail": 0.88, "central": 1.4},
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 37445.7,
	}
}

// PriceZoneRecordView how screens and exports show a price zone record.
type PriceZoneRecordView struct {
	CodeText    string
	Label       string
	BasketSize  string
	Country     string
	Archived    string
	NotesText   string
	StatusLabel string
}

func ToPriceZoneRecordView(item *PriceZoneRecord) *PriceZoneRecordView {
	return &PriceZoneRecordView{
		CodeText:    item.Code,
		Label:       item.Label,
		BasketSize:  strconv.Itoa(item.BasketSize),
		Country:     item.Country,
		Archived:    fmt.Sprintf("%v", item.Archived),
		NotesText:   text.Truncate(item.Notes, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneRecordViews(items []*PriceZoneRecord) []*PriceZoneRecordView {
	views := []*PriceZoneRecordView{}
	for _, item := range items {
		views = append(views, ToPriceZoneRecordView(item))
	}
	return views
}

func SumPriceZoneRecordView(view *PriceZoneRecordView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// PriceZoneRecordReport totals of price zone records by country.
type PriceZoneRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneRecordReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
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

func BuildPriceZoneRecordReport(title string, items []*PriceZoneRecord, clockValue clock.Clock) *PriceZoneRecordReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneRecord) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergePriceZoneRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizePriceZoneRecordCode puts a price zone record code in its canonical PZR- form.
func NormalizePriceZoneRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZR-") {
		return clean
	}
	return fmt.Sprintf("PZR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePriceZoneRecord runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneRecord() int {
	policy := retry.DefaultPolicy("price-zone-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceZoneRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
