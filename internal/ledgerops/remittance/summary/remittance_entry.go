package summary

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceEntryStatus where a remittance entry is in its life cycle.
type RemittanceEntryStatus string

const (
	RemittanceEntryStatusRequested RemittanceEntryStatus = "requested"
	RemittanceEntryStatusGranted   RemittanceEntryStatus = "granted"
	RemittanceEntryStatusRevoked   RemittanceEntryStatus = "revoked"
	RemittanceEntryStatusExpired   RemittanceEntryStatus = "expired"
)

// RemittanceEntry is one remittance entry, with what the planners need to act on it.
type RemittanceEntry struct {
	Code      string
	Title     string
	Quantity  int
	Limit     int
	GraceDays int
	UpdatedAt int
	Status    RemittanceEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceEntry) IsTerminal() bool {
	switch r.Status {
	case RemittanceEntryStatusExpired:
		return true
	}
	return false
}

func (r *RemittanceEntry) CanMoveTo(next RemittanceEntryStatus) bool {
	switch r.Status {
	case RemittanceEntryStatusRequested:
		return next == RemittanceEntryStatusGranted || next == RemittanceEntryStatusRevoked
	case RemittanceEntryStatusGranted:
		switch next {
		case RemittanceEntryStatusRevoked, RemittanceEntryStatusExpired:
			return true
		}
		return false
	case RemittanceEntryStatusRevoked:
		return next == RemittanceEntryStatusExpired
	}
	return false
}

func (r *RemittanceEntry) MoveTo(next RemittanceEntryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance entry %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RemittanceEntry) Label() string {
	return fmt.Sprintf("%v %v", "remittance entry", r.Code)
}

func (r *RemittanceEntry) NetTotal() float64 {
	return math.Round(float64(r.Limit)*float64(r.Quantity)*100) / 100
}

func (r *RemittanceEntry) Copy() *RemittanceEntry {
	return &RemittanceEntry{
		Code:      r.Code,
		Title:     r.Title,
		Quantity:  r.Quantity,
		Limit:     r.Limit,
		GraceDays: r.GraceDays,
		UpdatedAt: r.UpdatedAt,
		Status:    r.Status,
	}
}

func (r *RemittanceEntry) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRemittanceEntry starts a remittance entry in status requested.
func NewRemittanceEntry(code string, title string) *RemittanceEntry {
	return &RemittanceEntry{
		Code:      code,
		Title:     title,
		Quantity:  0,
		Limit:     0,
		GraceDays: 0,
		UpdatedAt: 0,
		Status:    RemittanceEntryStatusRequested,
	}
}

// RemittanceEntryStore keeps remittance entries by code.
type RemittanceEntryStore interface {
	Find(code string) (*RemittanceEntry, bool)
	Save(item *RemittanceEntry)
	Remove(code string) bool
	List() []*RemittanceEntry
}

// MemoryRemittanceEntryStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceEntryStore struct {
	Items map[string]*RemittanceEntry
	Order []string
}

var _ RemittanceEntryStore = (*MemoryRemittanceEntryStore)(nil)

func (m *MemoryRemittanceEntryStore) Find(code string) (*RemittanceEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceEntryStore) Save(item *RemittanceEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceEntryStore) Remove(code string) bool {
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

func (m *MemoryRemittanceEntryStore) List() []*RemittanceEntry {
	out := []*RemittanceEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceEntryStore() RemittanceEntryStore {
	return &MemoryRemittanceEntryStore{Items: map[string]*RemittanceEntry{}, Order: []string{}}
}

// CachedRemittanceEntryStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceEntryStore struct {
	Inner  RemittanceEntryStore
	Cache  *cache.TTLCache[*RemittanceEntry]
	Hits   int
	Misses int
}

var _ RemittanceEntryStore = (*CachedRemittanceEntryStore)(nil)

func (c *CachedRemittanceEntryStore) Find(code string) (*RemittanceEntry, bool) {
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

func (c *CachedRemittanceEntryStore) Save(item *RemittanceEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceEntryStore) List() []*RemittanceEntry {
	return c.Inner.List()
}

func NewCachedRemittanceEntryStore(inner RemittanceEntryStore, ttl int, clockValue clock.Clock) RemittanceEntryStore {
	return &CachedRemittanceEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceEntryQuery selects remittance entries. Empty fields match all.
type RemittanceEntryQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (r *RemittanceEntryQuery) Matches(item *RemittanceEntry) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Quantity < r.MinQuantity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceEntryQuery) Apply(items []*RemittanceEntry) []*RemittanceEntry {
	matched := collections.Filter(items, func(candidate *RemittanceEntry) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceEntries(store RemittanceEntryStore, query *RemittanceEntryQuery) []*RemittanceEntry {
	return query.Apply(store.List())
}

// RemittanceEntryModifier is one step of the remittance entry calculation.
type RemittanceEntryModifier interface {
	Describe() string
	Adjust(item *RemittanceEntry, value float64) float64
}

type TieredRemittanceEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceEntryModifier = (*TieredRemittanceEntryAdjuster)(nil)

func (trea *TieredRemittanceEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trea.Bounds))
}

func (trea *TieredRemittanceEntryAdjuster) Adjust(item *RemittanceEntry, value float64) float64 {
	for index := range len(trea.Bounds) {
		if value <= trea.Bounds[index] && index < len(trea.Rates) {
			return value * trea.Rates[index]
		}
	}
	return value
}

type RemittanceEntryUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceEntryModifier = (*RemittanceEntryUpdatedAtOffsetAdjuster)(nil)

func (r *RemittanceEntryUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", r.Weight)
}

func (r *RemittanceEntryUpdatedAtOffsetAdjuster) Adjust(item *RemittanceEntry, value float64) float64 {
	return value + float64(item.UpdatedAt)*r.Weight
}

type MinimumRemittanceEntryAdjuster struct {
	Minimum float64
}

var _ RemittanceEntryModifier = (*MinimumRemittanceEntryAdjuster)(nil)

func (m *MinimumRemittanceEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceEntryAdjuster) Adjust(item *RemittanceEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RemittanceEntryEngine runs the remittance entry steps in order and keeps a trace of each.
type RemittanceEntryEngine struct {
	Steps   []RemittanceEntryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceEntryEngine) Evaluate(item *RemittanceEntry) float64 {
	current := item.NetTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RemittanceEntryEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceEntryEngine) EvaluateAll(items []*RemittanceEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceEntryEngine() *RemittanceEntryEngine {
	return &RemittanceEntryEngine{
		Steps: []RemittanceEntryModifier{
			&TieredRemittanceEntryAdjuster{Bounds: []float64{4104.0, 6182.0}, Rates: []float64{0.84, 0.81}},
			&RemittanceEntryUpdatedAtOffsetAdjuster{Weight: 1.76},
			&MinimumRemittanceEntryAdjuster{Minimum: 35.2},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 61625.9,
	}
}

// RemittanceEntryView how screens and exports show a remittance entry.
type RemittanceEntryView struct {
	Code        string
	Title       string
	Quantity    string
	LimitText   string
	GraceDays   string
	UpdatedAt   string
	StatusLabel string
}

func ToRemittanceEntryView(item *RemittanceEntry) *RemittanceEntryView {
	return &RemittanceEntryView{
		Code:        item.Code,
		Title:       item.Title,
		Quantity:    strconv.Itoa(item.Quantity),
		LimitText:   strconv.Itoa(item.Limit),
		GraceDays:   strconv.Itoa(item.GraceDays),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceEntryViews(items []*RemittanceEntry) []*RemittanceEntryView {
	views := []*RemittanceEntryView{}
	for _, item := range items {
		views = append(views, ToRemittanceEntryView(item))
	}
	return views
}

func SumRemittanceEntryView(view *RemittanceEntryView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedLimit) + float64(parsedGraceDays), nil
}

// RemittanceEntryReport totals of remittance entries by title.
type RemittanceEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceEntryReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceEntryReport(title string, items []*RemittanceEntry, clockValue clock.Clock) *RemittanceEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &RemittanceEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeRemittanceEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RemittanceEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func RemittanceEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
