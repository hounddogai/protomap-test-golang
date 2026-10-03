package proposal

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

// EndlessAisleNoticeStatus where a endless aisle notice is in its life cycle.
type EndlessAisleNoticeStatus string

const (
	EndlessAisleNoticeStatusIdle     EndlessAisleNoticeStatus = "idle"
	EndlessAisleNoticeStatusWarming  EndlessAisleNoticeStatus = "warming"
	EndlessAisleNoticeStatusReady    EndlessAisleNoticeStatus = "ready"
	EndlessAisleNoticeStatusDraining EndlessAisleNoticeStatus = "draining"
	EndlessAisleNoticeStatusStopped  EndlessAisleNoticeStatus = "stopped"
)

// EndlessAisleNotice is the record of a endless aisle notice and its current status.
type EndlessAisleNotice struct {
	Code         string
	Title        string
	EndsAt       int
	Pinned       bool
	Ceiling      float64
	LeadTimeDays int
	Archived     bool
	Timezone     string
	Ratio        float64
	TaxCode      string
	Rate         float64
	Status       EndlessAisleNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleNotice) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleNoticeStatusStopped:
		return true
	}
	return false
}

func (e *EndlessAisleNotice) CanMoveTo(next EndlessAisleNoticeStatus) bool {
	switch e.Status {
	case EndlessAisleNoticeStatusIdle:
		return next == EndlessAisleNoticeStatusDraining
	case EndlessAisleNoticeStatusWarming:
		return next == EndlessAisleNoticeStatusReady || next == EndlessAisleNoticeStatusStopped
	case EndlessAisleNoticeStatusReady:
		switch next {
		case EndlessAisleNoticeStatusStopped:
			return true
		}
		return false
	case EndlessAisleNoticeStatusDraining:
		return next == EndlessAisleNoticeStatusStopped
	}
	return false
}

func (e *EndlessAisleNotice) MoveTo(next EndlessAisleNoticeStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle notice %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.EndsAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleNotice) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Title)
}

func (e *EndlessAisleNotice) WeightedExposure() float64 {
	return math.Round((e.Ratio+e.Rate)*100) / 100
}

func (e *EndlessAisleNotice) Copy() *EndlessAisleNotice {
	return &EndlessAisleNotice{
		Code:         e.Code,
		Title:        e.Title,
		EndsAt:       e.EndsAt,
		Pinned:       e.Pinned,
		Ceiling:      e.Ceiling,
		LeadTimeDays: e.LeadTimeDays,
		Archived:     e.Archived,
		Timezone:     e.Timezone,
		Ratio:        e.Ratio,
		TaxCode:      e.TaxCode,
		Rate:         e.Rate,
		Status:       e.Status,
	}
}

func (e *EndlessAisleNotice) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleNotice starts a endless aisle notice in status idle.
func NewEndlessAisleNotice(code string, title string) *EndlessAisleNotice {
	return &EndlessAisleNotice{
		Code:         code,
		Title:        title,
		EndsAt:       0,
		Pinned:       false,
		Ceiling:      0.0,
		LeadTimeDays: 0,
		Archived:     false,
		Timezone:     "",
		Ratio:        0.0,
		TaxCode:      "",
		Rate:         0.0,
		Status:       EndlessAisleNoticeStatusIdle,
	}
}

// EndlessAisleNoticeStore keeps endless aisle notices by code.
type EndlessAisleNoticeStore interface {
	Find(code string) (*EndlessAisleNotice, bool)
	Save(item *EndlessAisleNotice)
	Remove(code string) bool
	List() []*EndlessAisleNotice
}

// MemoryEndlessAisleNoticeStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleNoticeStore struct {
	Items map[string]*EndlessAisleNotice
	Order []string
}

var _ EndlessAisleNoticeStore = (*MemoryEndlessAisleNoticeStore)(nil)

func (m *MemoryEndlessAisleNoticeStore) Find(code string) (*EndlessAisleNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleNoticeStore) Save(item *EndlessAisleNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleNoticeStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleNoticeStore) List() []*EndlessAisleNotice {
	out := []*EndlessAisleNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleNoticeStore() EndlessAisleNoticeStore {
	return &MemoryEndlessAisleNoticeStore{Items: map[string]*EndlessAisleNotice{}, Order: []string{}}
}

// CachedEndlessAisleNoticeStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleNoticeStore struct {
	Inner  EndlessAisleNoticeStore
	Cache  *cache.TTLCache[*EndlessAisleNotice]
	Hits   int
	Misses int
}

var _ EndlessAisleNoticeStore = (*CachedEndlessAisleNoticeStore)(nil)

func (c *CachedEndlessAisleNoticeStore) Find(code string) (*EndlessAisleNotice, bool) {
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

func (c *CachedEndlessAisleNoticeStore) Save(item *EndlessAisleNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleNoticeStore) List() []*EndlessAisleNotice {
	return c.Inner.List()
}

func NewCachedEndlessAisleNoticeStore(inner EndlessAisleNoticeStore, ttl int, clockValue clock.Clock) EndlessAisleNoticeStore {
	return &CachedEndlessAisleNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleNotice](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleNoticeQuery selects endless aisle notices. Empty fields match all.
type EndlessAisleNoticeQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (e *EndlessAisleNoticeQuery) Matches(item *EndlessAisleNotice) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.Ratio < e.MinRatio {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleNoticeQuery) Apply(items []*EndlessAisleNotice) []*EndlessAisleNotice {
	matched := collections.Filter(items, func(candidate *EndlessAisleNotice) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleNotices(store EndlessAisleNoticeStore, query *EndlessAisleNoticeQuery) []*EndlessAisleNotice {
	return query.Apply(store.List())
}

// EndlessAisleNoticeModifier is one step of the endless aisle notice calculation.
type EndlessAisleNoticeModifier interface {
	Describe() string
	Adjust(item *EndlessAisleNotice, value float64) float64
}

type PercentEndlessAisleNoticeAdjuster struct {
	Percent float64
}

var _ EndlessAisleNoticeModifier = (*PercentEndlessAisleNoticeAdjuster)(nil)

func (p *PercentEndlessAisleNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleNoticeAdjuster) Adjust(item *EndlessAisleNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleEndlessAisleNoticeAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleNoticeModifier = (*TitleEndlessAisleNoticeAdjuster)(nil)

func (teana *TitleEndlessAisleNoticeAdjuster) Describe() string {
	return "by title"
}

func (teana *TitleEndlessAisleNoticeAdjuster) Adjust(item *EndlessAisleNotice, value float64) float64 {
	factor, ok := teana.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedEndlessAisleNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleNoticeModifier = (*FlaggedEndlessAisleNoticeAdjuster)(nil)

func (f *FlaggedEndlessAisleNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleNoticeAdjuster) Adjust(item *EndlessAisleNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type EndlessAisleNoticeLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleNoticeModifier = (*EndlessAisleNoticeLeadTimeDaysOffsetAdjuster)(nil)

func (e *EndlessAisleNoticeLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", e.Weight)
}

func (e *EndlessAisleNoticeLeadTimeDaysOffsetAdjuster) Adjust(item *EndlessAisleNotice, value float64) float64 {
	return value + float64(item.LeadTimeDays)*e.Weight
}

type TieredEndlessAisleNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleNoticeModifier = (*TieredEndlessAisleNoticeAdjuster)(nil)

func (teana *TieredEndlessAisleNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teana.Bounds))
}

func (teana *TieredEndlessAisleNoticeAdjuster) Adjust(item *EndlessAisleNotice, value float64) float64 {
	for index := range len(teana.Bounds) {
		if value <= teana.Bounds[index] && index < len(teana.Rates) {
			return value * teana.Rates[index]
		}
	}
	return value
}

// EndlessAisleNoticeEngine runs the endless aisle notice steps in order and keeps a trace of each.
type EndlessAisleNoticeEngine struct {
	Steps   []EndlessAisleNoticeModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleNoticeEngine) Price(item *EndlessAisleNotice) float64 {
	current := item.WeightedExposure()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleNoticeEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleNoticeEngine) EvaluateAll(items []*EndlessAisleNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultEndlessAisleNoticeEngine(flagsValue *flags.Registry) *EndlessAisleNoticeEngine {
	return &EndlessAisleNoticeEngine{
		Steps: []EndlessAisleNoticeModifier{
			&PercentEndlessAisleNoticeAdjuster{Percent: 7.9},
			&TitleEndlessAisleNoticeAdjuster{Factors: map[string]float64{"west": 0.71}},
			&FlaggedEndlessAisleNoticeAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-notice-capped",
				Percent: -4.2,
			},
			&EndlessAisleNoticeLeadTimeDaysOffsetAdjuster{Weight: 1.32},
			&TieredEndlessAisleNoticeAdjuster{
				Bounds: []float64{2269.0, 4454.0, 4548.0},
				Rates:  []float64{1.03, 0.89, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 71257.8,
	}
}

// EndlessAisleNoticeView how screens and exports show a endless aisle notice.
type EndlessAisleNoticeView struct {
	Code             string
	Title            string
	EndsAt           string
	Pinned           string
	Ceiling          string
	LeadTimeDaysText string
	Archived         string
	TimezoneText     string
	Ratio            string
	TaxCode          string
	RateText         string
	StatusLabel      string
}

func ToEndlessAisleNoticeView(item *EndlessAisleNotice) *EndlessAisleNoticeView {
	return &EndlessAisleNoticeView{
		Code:             item.Code,
		Title:            item.Title,
		EndsAt:           strconv.Itoa(item.EndsAt),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Archived:         fmt.Sprintf("%v", item.Archived),
		TimezoneText:     item.Timezone,
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		TaxCode:          item.TaxCode,
		RateText:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleNoticeViews(items []*EndlessAisleNotice) []*EndlessAisleNoticeView {
	views := []*EndlessAisleNoticeView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleNoticeView(item))
	}
	return views
}

func SumEndlessAisleNoticeView(view *EndlessAisleNoticeView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedEndsAt) + parsedCeiling + float64(parsedLeadTimeDays), nil
}

// EndlessAisleNoticeReport totals of endless aisle notices by title.
type EndlessAisleNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleNoticeReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleNoticeReport(title string, items []*EndlessAisleNotice, clockValue clock.Clock) *EndlessAisleNoticeReport {
	groups := collections.GroupBy(items, func(entry *EndlessAisleNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *EndlessAisleNotice) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &EndlessAisleNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeEndlessAisleNotice runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleNotice() int {
	policy := retry.DefaultPolicy("endless-aisle-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func EndlessAisleNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
