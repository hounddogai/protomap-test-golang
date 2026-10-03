package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceRecordStatus where a variance record is in its life cycle.
type VarianceRecordStatus string

const (
	VarianceRecordStatusIdle     VarianceRecordStatus = "idle"
	VarianceRecordStatusWarming  VarianceRecordStatus = "warming"
	VarianceRecordStatusReady    VarianceRecordStatus = "ready"
	VarianceRecordStatusDraining VarianceRecordStatus = "draining"
	VarianceRecordStatusStopped  VarianceRecordStatus = "stopped"
)

// VarianceRecord is a variance record. Its code is unique within a tenant.
type VarianceRecord struct {
	Code      string
	Title     string
	ExpiresAt int
	Weight    float64
	StoreID   string
	Budget    float64
	ListPrice float64
	ShelfCode string
	Currency  string
	Label     string
	Status    VarianceRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceRecord) IsTerminal() bool {
	switch v.Status {
	case VarianceRecordStatusStopped:
		return true
	}
	return false
}

func (v *VarianceRecord) CanMoveTo(next VarianceRecordStatus) bool {
	switch v.Status {
	case VarianceRecordStatusIdle:
		return next == VarianceRecordStatusDraining
	case VarianceRecordStatusWarming:
		return next == VarianceRecordStatusDraining || next == VarianceRecordStatusStopped
	case VarianceRecordStatusReady:
		switch next {
		case VarianceRecordStatusDraining:
			return true
		}
		return false
	case VarianceRecordStatusDraining:
		return next == VarianceRecordStatusStopped
	}
	return false
}

func (v *VarianceRecord) MoveTo(next VarianceRecordStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance record %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (v *VarianceRecord) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", v.Code, v.Title)
}

func (v *VarianceRecord) AdjustedExposure() float64 {
	return math.Round((v.Budget+v.Weight)*100) / 100
}

func (v *VarianceRecord) Copy() *VarianceRecord {
	return &VarianceRecord{
		Code:      v.Code,
		Title:     v.Title,
		ExpiresAt: v.ExpiresAt,
		Weight:    v.Weight,
		StoreID:   v.StoreID,
		Budget:    v.Budget,
		ListPrice: v.ListPrice,
		ShelfCode: v.ShelfCode,
		Currency:  v.Currency,
		Label:     v.Label,
		Status:    v.Status,
	}
}

func (v *VarianceRecord) GroupKey() string {
	return text.Normalize(v.Title)
}

// NewVarianceRecord starts a variance record in status idle.
func NewVarianceRecord(code string, title string) *VarianceRecord {
	return &VarianceRecord{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		Weight:    0.0,
		StoreID:   "",
		Budget:    0.0,
		ListPrice: 0.0,
		ShelfCode: "",
		Currency:  "",
		Label:     "",
		Status:    VarianceRecordStatusIdle,
	}
}

// VarianceRecordStore keeps variance records by code.
type VarianceRecordStore interface {
	Find(code string) (*VarianceRecord, bool)
	Save(item *VarianceRecord)
	Remove(code string) bool
	List() []*VarianceRecord
}

// MemoryVarianceRecordStore keeps records in memory, in the order they were first saved.
type MemoryVarianceRecordStore struct {
	Items map[string]*VarianceRecord
	Order []string
}

var _ VarianceRecordStore = (*MemoryVarianceRecordStore)(nil)

func (m *MemoryVarianceRecordStore) Find(code string) (*VarianceRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceRecordStore) Save(item *VarianceRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceRecordStore) Remove(code string) bool {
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

func (m *MemoryVarianceRecordStore) List() []*VarianceRecord {
	out := []*VarianceRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceRecordStore() VarianceRecordStore {
	return &MemoryVarianceRecordStore{Items: map[string]*VarianceRecord{}, Order: []string{}}
}

// CachedVarianceRecordStore serves reads from a short-lived cache in front of another store.
type CachedVarianceRecordStore struct {
	Inner  VarianceRecordStore
	Cache  *cache.TTLCache[*VarianceRecord]
	Hits   int
	Misses int
}

var _ VarianceRecordStore = (*CachedVarianceRecordStore)(nil)

func (c *CachedVarianceRecordStore) Find(code string) (*VarianceRecord, bool) {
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

func (c *CachedVarianceRecordStore) Save(item *VarianceRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceRecordStore) List() []*VarianceRecord {
	return c.Inner.List()
}

func NewCachedVarianceRecordStore(inner VarianceRecordStore, ttl int, clockValue clock.Clock) VarianceRecordStore {
	return &CachedVarianceRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceRecordQuery selects variance records. Empty fields match all.
type VarianceRecordQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (v *VarianceRecordQuery) Matches(item *VarianceRecord) bool {
	if v.Title != "" && text.Normalize(item.Title) != text.Normalize(v.Title) {
		return false
	}
	if item.ListPrice < v.MinListPrice {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceRecordQuery) Apply(items []*VarianceRecord) []*VarianceRecord {
	matched := collections.Filter(items, func(candidate *VarianceRecord) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceRecords(store VarianceRecordStore, query *VarianceRecordQuery) []*VarianceRecord {
	return query.Apply(store.List())
}

// VarianceRecordStep is one step of the variance record calculation.
type VarianceRecordStep interface {
	Describe() string
	Adjust(item *VarianceRecord, value float64) float64
}

type VarianceRecordWeightOffsetAdjuster struct {
	Weight float64
}

var _ VarianceRecordStep = (*VarianceRecordWeightOffsetAdjuster)(nil)

func (v *VarianceRecordWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", v.Weight)
}

func (v *VarianceRecordWeightOffsetAdjuster) Adjust(item *VarianceRecord, value float64) float64 {
	return value + item.Weight*v.Weight
}

type FlaggedVarianceRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceRecordStep = (*FlaggedVarianceRecordAdjuster)(nil)

func (f *FlaggedVarianceRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceRecordAdjuster) Adjust(item *VarianceRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredVarianceRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ VarianceRecordStep = (*TieredVarianceRecordAdjuster)(nil)

func (tvra *TieredVarianceRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tvra.Bounds))
}

func (tvra *TieredVarianceRecordAdjuster) Adjust(item *VarianceRecord, value float64) float64 {
	for index := range len(tvra.Bounds) {
		if value <= tvra.Bounds[index] && index < len(tvra.Rates) {
			return value * tvra.Rates[index]
		}
	}
	return value
}

type RoundingVarianceRecordAdjuster struct {
	Step float64
}

var _ VarianceRecordStep = (*RoundingVarianceRecordAdjuster)(nil)

func (r *RoundingVarianceRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVarianceRecordAdjuster) Adjust(item *VarianceRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// VarianceRecordEngine runs the variance record steps in order and keeps a trace of each.
type VarianceRecordEngine struct {
	Steps   []VarianceRecordStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceRecordEngine) Compute(item *VarianceRecord) float64 {
	current := item.AdjustedExposure()
	v.Trace = []string{}
	for index := range len(v.Steps) {
		step := v.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			v.Trace = append(v.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < v.Floor {
		return v.Floor
	}
	if current > v.Ceiling {
		return v.Ceiling
	}
	return current
}

func (v *VarianceRecordEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceRecordEngine) EvaluateAll(items []*VarianceRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Compute(item)
	}
	return results
}

func DefaultVarianceRecordEngine(flagsValue *flags.Registry) *VarianceRecordEngine {
	return &VarianceRecordEngine{
		Steps: []VarianceRecordStep{
			&VarianceRecordWeightOffsetAdjuster{Weight: 0.31},
			&FlaggedVarianceRecordAdjuster{Flags: flagsValue, Flag: "variance-record-fallback", Percent: -4.6},
			&TieredVarianceRecordAdjuster{
				Bounds: []float64{1409.0, 3787.0, 4245.0, 7388.0},
				Rates:  []float64{0.8, 1.1, 0.98, 0.87},
			},
			&RoundingVarianceRecordAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 2993.7,
	}
}

// VarianceRecordView how screens and exports show a variance record.
type VarianceRecordView struct {
	CodeText      string
	Title         string
	ExpiresAt     string
	Weight        string
	StoreID       string
	BudgetText    string
	ListPrice     string
	ShelfCodeText string
	Currency      string
	Label         string
	StatusLabel   string
}

func ToVarianceRecordView(item *VarianceRecord) *VarianceRecordView {
	return &VarianceRecordView{
		CodeText:      item.Code,
		Title:         text.Truncate(item.Title, 40),
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StoreID:       item.StoreID,
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ShelfCodeText: text.Truncate(item.ShelfCode, 64),
		Currency:      text.Truncate(item.Currency, 80),
		Label:         item.Label,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceRecordViews(items []*VarianceRecord) []*VarianceRecordView {
	views := []*VarianceRecordView{}
	for _, item := range items {
		views = append(views, ToVarianceRecordView(item))
	}
	return views
}

func SumVarianceRecordView(view *VarianceRecordView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedExpiresAt) + parsedWeight + parsedBudget, nil
}

// VarianceRecordReport totals of variance records by title.
type VarianceRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceRecordReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceRecordReport(title string, items []*VarianceRecord, clockValue clock.Clock) *VarianceRecordReport {
	groups := collections.GroupBy(items, func(entry *VarianceRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceRecord) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceRecordBudgetFit counts how many amounts fit in a budget of 13918.0, in order.
func VarianceRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13918.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeVarianceRecord runs the default retry policy against a probe that succeeds late.
func ProbeVarianceRecord() int {
	policy := retry.DefaultPolicy("variance-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func VarianceRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergeVarianceRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
