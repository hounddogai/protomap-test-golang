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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeRecordStatus where a fee record is in its life cycle.
type FeeRecordStatus string

const (
	FeeRecordStatusIdle     FeeRecordStatus = "idle"
	FeeRecordStatusWarming  FeeRecordStatus = "warming"
	FeeRecordStatusReady    FeeRecordStatus = "ready"
	FeeRecordStatusDraining FeeRecordStatus = "draining"
	FeeRecordStatusStopped  FeeRecordStatus = "stopped"
)

// FeeRecord is one fee record, with what the planners need to act on it.
type FeeRecord struct {
	Code         string
	Name         string
	ListPrice    float64
	ExpiresAt    int
	LeadTimeDays int
	Segment      string
	Status       FeeRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeRecord) IsTerminal() bool {
	switch f.Status {
	case FeeRecordStatusStopped:
		return true
	}
	return false
}

func (f *FeeRecord) CanMoveTo(next FeeRecordStatus) bool {
	switch f.Status {
	case FeeRecordStatusIdle:
		switch next {
		case FeeRecordStatusReady, FeeRecordStatusStopped:
			return true
		}
		return false
	case FeeRecordStatusWarming:
		return next == FeeRecordStatusStopped
	case FeeRecordStatusReady:
		switch next {
		case FeeRecordStatusDraining, FeeRecordStatusStopped:
			return true
		}
		return false
	case FeeRecordStatusDraining:
		switch next {
		case FeeRecordStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FeeRecord) MoveTo(next FeeRecordStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee record %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FeeRecord) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FeeRecord) WeightedVolume() float64 {
	return math.Round((f.ListPrice+float64(f.LeadTimeDays))*100) / 100
}

func (f *FeeRecord) Copy() *FeeRecord {
	return &FeeRecord{
		Code:         f.Code,
		Name:         f.Name,
		ListPrice:    f.ListPrice,
		ExpiresAt:    f.ExpiresAt,
		LeadTimeDays: f.LeadTimeDays,
		Segment:      f.Segment,
		Status:       f.Status,
	}
}

func (f *FeeRecord) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFeeRecord starts a fee record in status idle.
func NewFeeRecord(code string, name string) *FeeRecord {
	return &FeeRecord{
		Code:         code,
		Name:         name,
		ListPrice:    0.0,
		ExpiresAt:    0,
		LeadTimeDays: 0,
		Segment:      "",
		Status:       FeeRecordStatusIdle,
	}
}

// FeeRecordRule is a rule a fee record must pass. Check returns its problems, or none.
type FeeRecordRule interface {
	Check(item *FeeRecord) []string
}

type FeeRecordAllowedNameRule struct {
	Allowed []string
}

var _ FeeRecordRule = (*FeeRecordAllowedNameRule)(nil)

func (f *FeeRecordAllowedNameRule) Check(item *FeeRecord) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is above maximum", item.Name)}
	}
	return []string{}
}

type FeeRecordNameLengthRule struct {
	MaxLength int
}

var _ FeeRecordRule = (*FeeRecordNameLengthRule)(nil)

func (f *FeeRecordNameLengthRule) Check(item *FeeRecord) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeRecordListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FeeRecordRule = (*FeeRecordListPriceRangeRule)(nil)

func (f *FeeRecordListPriceRangeRule) Check(item *FeeRecord) []string {
	value := item.ListPrice
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, f.Max))
	}
	return problems
}

// FeeRecordValidator runs every rule of a fee record.
type FeeRecordValidator struct {
	Rules []FeeRecordRule
}

func (f *FeeRecordValidator) Validate(item *FeeRecord) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeRecordValidator) RequireValid(item *FeeRecord) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeRecordValidator) ValidateAll(items []*FeeRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeRecordValidator() *FeeRecordValidator {
	return &FeeRecordValidator{
		Rules: []FeeRecordRule{
			&FeeRecordAllowedNameRule{Allowed: []string{}},
			&FeeRecordNameLengthRule{MaxLength: 16},
			&FeeRecordListPriceRangeRule{Min: 8.7, Max: 547.6},
		},
	}
}

// FeeRecordStore keeps fee records by code.
type FeeRecordStore interface {
	Find(code string) (*FeeRecord, bool)
	Save(item *FeeRecord)
	Remove(code string) bool
	List() []*FeeRecord
}

// MemoryFeeRecordStore keeps records in memory, in the order they were first saved.
type MemoryFeeRecordStore struct {
	Items map[string]*FeeRecord
	Order []string
}

var _ FeeRecordStore = (*MemoryFeeRecordStore)(nil)

func (m *MemoryFeeRecordStore) Find(code string) (*FeeRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeRecordStore) Save(item *FeeRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeRecordStore) Remove(code string) bool {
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

func (m *MemoryFeeRecordStore) List() []*FeeRecord {
	out := []*FeeRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeRecordStore() FeeRecordStore {
	return &MemoryFeeRecordStore{Items: map[string]*FeeRecord{}, Order: []string{}}
}

// CachedFeeRecordStore serves reads from a short-lived cache in front of another store.
type CachedFeeRecordStore struct {
	Inner  FeeRecordStore
	Cache  *cache.TTLCache[*FeeRecord]
	Hits   int
	Misses int
}

var _ FeeRecordStore = (*CachedFeeRecordStore)(nil)

func (c *CachedFeeRecordStore) Find(code string) (*FeeRecord, bool) {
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

func (c *CachedFeeRecordStore) Save(item *FeeRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeRecordStore) List() []*FeeRecord {
	return c.Inner.List()
}

func NewCachedFeeRecordStore(inner FeeRecordStore, ttl int, clockValue clock.Clock) FeeRecordStore {
	return &CachedFeeRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeRecordQuery selects fee records. Empty fields match all.
type FeeRecordQuery struct {
	Segment      string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (f *FeeRecordQuery) Matches(item *FeeRecord) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.ExpiresAt < f.MinExpiresAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeRecordQuery) Apply(items []*FeeRecord) []*FeeRecord {
	matched := collections.Filter(items, func(candidate *FeeRecord) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeRecords(store FeeRecordStore, query *FeeRecordQuery) []*FeeRecord {
	return query.Apply(store.List())
}

// FeeRecordFactor is one step of the fee record calculation.
type FeeRecordFactor interface {
	Describe() string
	Adjust(item *FeeRecord, value float64) float64
}

type SegmentFeeRecordAdjuster struct {
	Factors map[string]float64
}

var _ FeeRecordFactor = (*SegmentFeeRecordAdjuster)(nil)

func (s *SegmentFeeRecordAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentFeeRecordAdjuster) Adjust(item *FeeRecord, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumFeeRecordAdjuster struct {
	Minimum float64
}

var _ FeeRecordFactor = (*MinimumFeeRecordAdjuster)(nil)

func (m *MinimumFeeRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeRecordAdjuster) Adjust(item *FeeRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredFeeRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeRecordFactor = (*TieredFeeRecordAdjuster)(nil)

func (tfra *TieredFeeRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfra.Bounds))
}

func (tfra *TieredFeeRecordAdjuster) Adjust(item *FeeRecord, value float64) float64 {
	for index := range len(tfra.Bounds) {
		if value <= tfra.Bounds[index] && index < len(tfra.Rates) {
			return value * tfra.Rates[index]
		}
	}
	return value
}

type PercentFeeRecordAdjuster struct {
	Percent float64
}

var _ FeeRecordFactor = (*PercentFeeRecordAdjuster)(nil)

func (p *PercentFeeRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeRecordAdjuster) Adjust(item *FeeRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FeeRecordEngine runs the fee record steps in order and keeps a trace of each.
type FeeRecordEngine struct {
	Steps   []FeeRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeRecordEngine) Compute(item *FeeRecord) float64 {
	current := item.WeightedVolume()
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

func (f *FeeRecordEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeRecordEngine) EvaluateAll(items []*FeeRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFeeRecordEngine() *FeeRecordEngine {
	return &FeeRecordEngine{
		Steps: []FeeRecordFactor{
			&SegmentFeeRecordAdjuster{Factors: map[string]float64{"online": 0.9, "north": 1.08, "retail": 1.3}},
			&MinimumFeeRecordAdjuster{Minimum: 5.3},
			&TieredFeeRecordAdjuster{Bounds: []float64{78.0, 9628.0}, Rates: []float64{1.01, 1.07}},
			&PercentFeeRecordAdjuster{Percent: 10.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 19906.8,
	}
}

// FeeRecordView how screens and exports show a fee record.
type FeeRecordView struct {
	CodeText         string
	NameText         string
	ListPrice        string
	ExpiresAtText    string
	LeadTimeDaysText string
	Segment          string
	StatusLabel      string
}

func ToFeeRecordView(item *FeeRecord) *FeeRecordView {
	return &FeeRecordView{
		CodeText:         item.Code,
		NameText:         item.Name,
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ExpiresAtText:    strconv.Itoa(item.ExpiresAt),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Segment:          text.Truncate(item.Segment, 80),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFeeRecordViews(items []*FeeRecord) []*FeeRecordView {
	views := []*FeeRecordView{}
	for _, item := range items {
		views = append(views, ToFeeRecordView(item))
	}
	return views
}

func SumFeeRecordView(view *FeeRecordView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedListPrice + float64(parsedExpiresAt) + float64(parsedLeadTimeDays), nil
}

// FeeRecordReport totals of fee records by segment.
type FeeRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeRecordReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"segment", "count", "total", "share"})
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

func BuildFeeRecordReport(title string, items []*FeeRecord, clockValue clock.Clock) *FeeRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &FeeRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeRecordBudgetFit counts how many amounts fit in a budget of 87359.0, in order.
func FeeRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87359.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FeeRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeFeeRecordCode puts a fee record code in its canonical FR- form.
func NormalizeFeeRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FR-") {
		return clean
	}
	return fmt.Sprintf("FR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FeeRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
