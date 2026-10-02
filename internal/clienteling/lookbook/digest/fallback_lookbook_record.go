package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackLookbookRecordStatus where a fallback lookbook record is in its life cycle.
type FallbackLookbookRecordStatus string

const (
	FallbackLookbookRecordStatusIdle     FallbackLookbookRecordStatus = "idle"
	FallbackLookbookRecordStatusWarming  FallbackLookbookRecordStatus = "warming"
	FallbackLookbookRecordStatusReady    FallbackLookbookRecordStatus = "ready"
	FallbackLookbookRecordStatusDraining FallbackLookbookRecordStatus = "draining"
	FallbackLookbookRecordStatusStopped  FallbackLookbookRecordStatus = "stopped"
)

// FallbackLookbookRecord is a fallback lookbook record. Its code is unique within a tenant.
type FallbackLookbookRecord struct {
	Code         string
	Title        string
	Attributes   map[string]string
	Archived     bool
	Limit        int
	Name         string
	Description  string
	Revision     int
	DiscountRate float64
	EndsAt       int
	Status       FallbackLookbookRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackLookbookRecord) IsTerminal() bool {
	switch f.Status {
	case FallbackLookbookRecordStatusStopped:
		return true
	}
	return false
}

func (f *FallbackLookbookRecord) CanMoveTo(next FallbackLookbookRecordStatus) bool {
	switch f.Status {
	case FallbackLookbookRecordStatusIdle:
		return next == FallbackLookbookRecordStatusReady || next == FallbackLookbookRecordStatusStopped
	case FallbackLookbookRecordStatusWarming:
		switch next {
		case FallbackLookbookRecordStatusReady, FallbackLookbookRecordStatusDraining:
			return true
		}
		return false
	case FallbackLookbookRecordStatusReady:
		return next == FallbackLookbookRecordStatusDraining
	case FallbackLookbookRecordStatusDraining:
		return next == FallbackLookbookRecordStatusStopped
	}
	return false
}

func (f *FallbackLookbookRecord) MoveTo(next FallbackLookbookRecordStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback lookbook record %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *FallbackLookbookRecord) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Title)
}

func (f *FallbackLookbookRecord) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FallbackLookbookRecord) WeightedTotal() float64 {
	return math.Round(f.DiscountRate*float64(f.Revision)*100) / 100
}

func (f *FallbackLookbookRecord) Copy() *FallbackLookbookRecord {
	return &FallbackLookbookRecord{
		Code:         f.Code,
		Title:        f.Title,
		Attributes:   f.Attributes,
		Archived:     f.Archived,
		Limit:        f.Limit,
		Name:         f.Name,
		Description:  f.Description,
		Revision:     f.Revision,
		DiscountRate: f.DiscountRate,
		EndsAt:       f.EndsAt,
		Status:       f.Status,
	}
}

func (f *FallbackLookbookRecord) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFallbackLookbookRecord starts a fallback lookbook record in status idle.
func NewFallbackLookbookRecord(code string, title string) *FallbackLookbookRecord {
	return &FallbackLookbookRecord{
		Code:         code,
		Title:        title,
		Attributes:   map[string]string{},
		Archived:     false,
		Limit:        0,
		Name:         "",
		Description:  "",
		Revision:     0,
		DiscountRate: 0.0,
		EndsAt:       0,
		Status:       FallbackLookbookRecordStatusIdle,
	}
}

// FallbackLookbookRecordStore keeps fallback lookbook records by code.
type FallbackLookbookRecordStore interface {
	Find(code string) (*FallbackLookbookRecord, bool)
	Save(item *FallbackLookbookRecord)
	Remove(code string) bool
	List() []*FallbackLookbookRecord
}

// MemoryFallbackLookbookRecordStore keeps records in memory, in the order they were first saved.
type MemoryFallbackLookbookRecordStore struct {
	Items map[string]*FallbackLookbookRecord
	Order []string
}

var _ FallbackLookbookRecordStore = (*MemoryFallbackLookbookRecordStore)(nil)

func (m *MemoryFallbackLookbookRecordStore) Find(code string) (*FallbackLookbookRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackLookbookRecordStore) Save(item *FallbackLookbookRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackLookbookRecordStore) Remove(code string) bool {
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

func (m *MemoryFallbackLookbookRecordStore) List() []*FallbackLookbookRecord {
	out := []*FallbackLookbookRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackLookbookRecordStore() FallbackLookbookRecordStore {
	return &MemoryFallbackLookbookRecordStore{Items: map[string]*FallbackLookbookRecord{}, Order: []string{}}
}

// CachedFallbackLookbookRecordStore serves reads from a short-lived cache in front of another store.
type CachedFallbackLookbookRecordStore struct {
	Inner  FallbackLookbookRecordStore
	Cache  *cache.TTLCache[*FallbackLookbookRecord]
	Hits   int
	Misses int
}

var _ FallbackLookbookRecordStore = (*CachedFallbackLookbookRecordStore)(nil)

func (c *CachedFallbackLookbookRecordStore) Find(code string) (*FallbackLookbookRecord, bool) {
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

func (c *CachedFallbackLookbookRecordStore) Save(item *FallbackLookbookRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackLookbookRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackLookbookRecordStore) List() []*FallbackLookbookRecord {
	return c.Inner.List()
}

func NewCachedFallbackLookbookRecordStore(inner FallbackLookbookRecordStore, ttl int, clockValue clock.Clock) FallbackLookbookRecordStore {
	return &CachedFallbackLookbookRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackLookbookRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackLookbookRecordQuery selects fallback lookbook records. Empty fields match all.
type FallbackLookbookRecordQuery struct {
	Title     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (f *FallbackLookbookRecordQuery) Matches(item *FallbackLookbookRecord) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.EndsAt < f.MinEndsAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackLookbookRecordQuery) Apply(items []*FallbackLookbookRecord) []*FallbackLookbookRecord {
	matched := collections.Filter(items, func(candidate *FallbackLookbookRecord) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackLookbookRecords(store FallbackLookbookRecordStore, query *FallbackLookbookRecordQuery) []*FallbackLookbookRecord {
	return query.Apply(store.List())
}

// FallbackLookbookRecordStep is one step of the fallback lookbook record calculation.
type FallbackLookbookRecordStep interface {
	Describe() string
	Adjust(item *FallbackLookbookRecord, value float64) float64
}

type TieredFallbackLookbookRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackLookbookRecordStep = (*TieredFallbackLookbookRecordAdjuster)(nil)

func (tflra *TieredFallbackLookbookRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tflra.Bounds))
}

func (tflra *TieredFallbackLookbookRecordAdjuster) Adjust(item *FallbackLookbookRecord, value float64) float64 {
	for index := range len(tflra.Bounds) {
		if value <= tflra.Bounds[index] && index < len(tflra.Rates) {
			return value * tflra.Rates[index]
		}
	}
	return value
}

type RoundingFallbackLookbookRecordAdjuster struct {
	Step float64
}

var _ FallbackLookbookRecordStep = (*RoundingFallbackLookbookRecordAdjuster)(nil)

func (r *RoundingFallbackLookbookRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackLookbookRecordAdjuster) Adjust(item *FallbackLookbookRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedFallbackLookbookRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackLookbookRecordStep = (*FlaggedFallbackLookbookRecordAdjuster)(nil)

func (f *FlaggedFallbackLookbookRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackLookbookRecordAdjuster) Adjust(item *FallbackLookbookRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FallbackLookbookRecordDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ FallbackLookbookRecordStep = (*FallbackLookbookRecordDiscountRateOffsetAdjuster)(nil)

func (f *FallbackLookbookRecordDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", f.Weight)
}

func (f *FallbackLookbookRecordDiscountRateOffsetAdjuster) Adjust(item *FallbackLookbookRecord, value float64) float64 {
	return value + item.DiscountRate*f.Weight
}

// FallbackLookbookRecordEngine runs the fallback lookbook record steps in order and keeps a trace of each.
type FallbackLookbookRecordEngine struct {
	Steps   []FallbackLookbookRecordStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackLookbookRecordEngine) Run(item *FallbackLookbookRecord) float64 {
	current := item.WeightedTotal()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackLookbookRecordEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackLookbookRecordEngine) EvaluateAll(items []*FallbackLookbookRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackLookbookRecordEngine(flagsValue *flags.Registry) *FallbackLookbookRecordEngine {
	return &FallbackLookbookRecordEngine{
		Steps: []FallbackLookbookRecordStep{
			&TieredFallbackLookbookRecordAdjuster{
				Bounds: []float64{2428.0, 4728.0, 7896.0, 9364.0},
				Rates:  []float64{1.0, 1.18, 1.03, 1.15},
			},
			&RoundingFallbackLookbookRecordAdjuster{Step: 0.25},
			&FlaggedFallbackLookbookRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-lookbook-record-strict",
				Percent: 4.6,
			},
			&FallbackLookbookRecordDiscountRateOffsetAdjuster{Weight: 0.56},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 73421.6,
	}
}

// FallbackLookbookRecordView how screens and exports show a fallback lookbook record.
type FallbackLookbookRecordView struct {
	CodeText        string
	Title           string
	Archived        string
	LimitText       string
	NameText        string
	DescriptionText string
	RevisionText    string
	DiscountRate    string
	EndsAt          string
	StatusLabel     string
}

func ToFallbackLookbookRecordView(item *FallbackLookbookRecord) *FallbackLookbookRecordView {
	return &FallbackLookbookRecordView{
		CodeText:        text.Truncate(item.Code, 80),
		Title:           item.Title,
		Archived:        fmt.Sprintf("%v", item.Archived),
		LimitText:       strconv.Itoa(item.Limit),
		NameText:        text.Truncate(item.Name, 80),
		DescriptionText: text.Truncate(item.Description, 120),
		RevisionText:    strconv.Itoa(item.Revision),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		EndsAt:          strconv.Itoa(item.EndsAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackLookbookRecordViews(items []*FallbackLookbookRecord) []*FallbackLookbookRecordView {
	views := []*FallbackLookbookRecordView{}
	for _, item := range items {
		views = append(views, ToFallbackLookbookRecordView(item))
	}
	return views
}

func SumFallbackLookbookRecordView(view *FallbackLookbookRecordView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedLimit) + float64(parsedRevision) + parsedDiscountRate, nil
}

// FallbackLookbookRecordReport totals of fallback lookbook records by title.
type FallbackLookbookRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackLookbookRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackLookbookRecordReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackLookbookRecordReport(title string, items []*FallbackLookbookRecord, clockValue clock.Clock) *FallbackLookbookRecordReport {
	groups := collections.GroupBy(items, func(entry *FallbackLookbookRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackLookbookRecord) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackLookbookRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func FallbackLookbookRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeFallbackLookbookRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFallbackLookbookRecordCode puts a fallback lookbook record code in its canonical FLR- form.
func NormalizeFallbackLookbookRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FLR-") {
		return clean
	}
	return fmt.Sprintf("FLR-%v", strings.ReplaceAll(clean, " ", "-"))
}
