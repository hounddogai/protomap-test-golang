// Package snapshot holds the price ladder snapshot records of pricingops's price ladder work, and the rules,
// stores, and calculations around them.
package snapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderSnapshotStatus where a price ladder snapshot is in its life cycle.
type PriceLadderSnapshotStatus string

const (
	PriceLadderSnapshotStatusDraft     PriceLadderSnapshotStatus = "draft"
	PriceLadderSnapshotStatusPending   PriceLadderSnapshotStatus = "pending"
	PriceLadderSnapshotStatusActive    PriceLadderSnapshotStatus = "active"
	PriceLadderSnapshotStatusSuspended PriceLadderSnapshotStatus = "suspended"
	PriceLadderSnapshotStatusClosed    PriceLadderSnapshotStatus = "closed"
)

// PriceLadderSnapshot is the record of a price ladder snapshot and its current status.
type PriceLadderSnapshot struct {
	Code         string
	Title        string
	Tags         []string
	Rate         float64
	Quantity     int
	LeadTimeDays int
	ListPrice    float64
	Cost         float64
	Limit        int
	Country      string
	Ratio        float64
	Status       PriceLadderSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderSnapshot) IsTerminal() bool {
	switch p.Status {
	case PriceLadderSnapshotStatusClosed:
		return true
	}
	return false
}

func (p *PriceLadderSnapshot) CanMoveTo(next PriceLadderSnapshotStatus) bool {
	switch p.Status {
	case PriceLadderSnapshotStatusDraft:
		switch next {
		case PriceLadderSnapshotStatusPending, PriceLadderSnapshotStatusSuspended:
			return true
		}
		return false
	case PriceLadderSnapshotStatusPending:
		return next == PriceLadderSnapshotStatusClosed
	case PriceLadderSnapshotStatusActive:
		switch next {
		case PriceLadderSnapshotStatusSuspended:
			return true
		}
		return false
	case PriceLadderSnapshotStatusSuspended:
		return next == PriceLadderSnapshotStatusClosed
	}
	return false
}

func (p *PriceLadderSnapshot) MoveTo(next PriceLadderSnapshotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder snapshot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderSnapshot) Label() string {
	return fmt.Sprintf("%v %v", "price ladder snapshot", p.Code)
}

func (p *PriceLadderSnapshot) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PriceLadderSnapshot) WeightedLoad() float64 {
	return math.Round((float64(p.Quantity)+p.ListPrice)*100) / 100
}

func (p *PriceLadderSnapshot) Copy() *PriceLadderSnapshot {
	return &PriceLadderSnapshot{
		Code:         p.Code,
		Title:        p.Title,
		Tags:         p.Tags,
		Rate:         p.Rate,
		Quantity:     p.Quantity,
		LeadTimeDays: p.LeadTimeDays,
		ListPrice:    p.ListPrice,
		Cost:         p.Cost,
		Limit:        p.Limit,
		Country:      p.Country,
		Ratio:        p.Ratio,
		Status:       p.Status,
	}
}

func (p *PriceLadderSnapshot) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPriceLadderSnapshot starts a price ladder snapshot in status draft.
func NewPriceLadderSnapshot(code string, title string) *PriceLadderSnapshot {
	return &PriceLadderSnapshot{
		Code:         code,
		Title:        title,
		Tags:         []string{},
		Rate:         0.0,
		Quantity:     0,
		LeadTimeDays: 0,
		ListPrice:    0.0,
		Cost:         0.0,
		Limit:        0,
		Country:      "",
		Ratio:        0.0,
		Status:       PriceLadderSnapshotStatusDraft,
	}
}

// PriceLadderSnapshotRule is a rule a price ladder snapshot must pass. Check returns its problems, or none.
type PriceLadderSnapshotRule interface {
	Check(item *PriceLadderSnapshot) []string
}

type PriceLadderSnapshotRateRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderSnapshotRule = (*PriceLadderSnapshotRateRangeRule)(nil)

func (p *PriceLadderSnapshotRateRangeRule) Check(item *PriceLadderSnapshot) []string {
	value := item.Rate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceLadderSnapshotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PriceLadderSnapshotRule = (*PriceLadderSnapshotTagsLimitRule)(nil)

func (p *PriceLadderSnapshotTagsLimitRule) Check(item *PriceLadderSnapshot) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PriceLadderSnapshotRequiredCountryRule struct {
	Message string
}

var _ PriceLadderSnapshotRule = (*PriceLadderSnapshotRequiredCountryRule)(nil)

func (p *PriceLadderSnapshotRequiredCountryRule) Check(item *PriceLadderSnapshot) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderSnapshotRequiredTitleRule struct {
	Message string
}

var _ PriceLadderSnapshotRule = (*PriceLadderSnapshotRequiredTitleRule)(nil)

func (p *PriceLadderSnapshotRequiredTitleRule) Check(item *PriceLadderSnapshot) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceLadderSnapshotValidator runs every rule of a price ladder snapshot.
type PriceLadderSnapshotValidator struct {
	Rules []PriceLadderSnapshotRule
}

func (p *PriceLadderSnapshotValidator) Validate(item *PriceLadderSnapshot) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderSnapshotValidator) RequireValid(item *PriceLadderSnapshot) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderSnapshotValidator) ValidateAll(items []*PriceLadderSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderSnapshotValidator() *PriceLadderSnapshotValidator {
	return &PriceLadderSnapshotValidator{
		Rules: []PriceLadderSnapshotRule{
			&PriceLadderSnapshotRateRangeRule{Min: 4.3, Max: 2379.6},
			&PriceLadderSnapshotTagsLimitRule{MaxCount: 80, Banned: []string{}},
			&PriceLadderSnapshotRequiredCountryRule{Message: "price ladder snapshot needs a value"},
			&PriceLadderSnapshotRequiredTitleRule{Message: "price ladder snapshot needs a value"},
		},
	}
}

// PriceLadderSnapshotStore keeps price ladder snapshots by code.
type PriceLadderSnapshotStore interface {
	Find(code string) (*PriceLadderSnapshot, bool)
	Save(item *PriceLadderSnapshot)
	Remove(code string) bool
	List() []*PriceLadderSnapshot
}

// MemoryPriceLadderSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderSnapshotStore struct {
	Items map[string]*PriceLadderSnapshot
	Order []string
}

var _ PriceLadderSnapshotStore = (*MemoryPriceLadderSnapshotStore)(nil)

func (m *MemoryPriceLadderSnapshotStore) Find(code string) (*PriceLadderSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderSnapshotStore) Save(item *PriceLadderSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderSnapshotStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderSnapshotStore) List() []*PriceLadderSnapshot {
	out := []*PriceLadderSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderSnapshotStore() PriceLadderSnapshotStore {
	return &MemoryPriceLadderSnapshotStore{Items: map[string]*PriceLadderSnapshot{}, Order: []string{}}
}

// CachedPriceLadderSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderSnapshotStore struct {
	Inner  PriceLadderSnapshotStore
	Cache  *cache.TTLCache[*PriceLadderSnapshot]
	Hits   int
	Misses int
}

var _ PriceLadderSnapshotStore = (*CachedPriceLadderSnapshotStore)(nil)

func (c *CachedPriceLadderSnapshotStore) Find(code string) (*PriceLadderSnapshot, bool) {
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

func (c *CachedPriceLadderSnapshotStore) Save(item *PriceLadderSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderSnapshotStore) List() []*PriceLadderSnapshot {
	return c.Inner.List()
}

func NewCachedPriceLadderSnapshotStore(inner PriceLadderSnapshotStore, ttl int, clockValue clock.Clock) PriceLadderSnapshotStore {
	return &CachedPriceLadderSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderSnapshotQuery selects price ladder snapshots. Empty fields match all.
type PriceLadderSnapshotQuery struct {
	Country  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PriceLadderSnapshotQuery) Matches(item *PriceLadderSnapshot) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderSnapshotQuery) Apply(items []*PriceLadderSnapshot) []*PriceLadderSnapshot {
	matched := collections.Filter(items, func(candidate *PriceLadderSnapshot) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderSnapshots(store PriceLadderSnapshotStore, query *PriceLadderSnapshotQuery) []*PriceLadderSnapshot {
	return query.Apply(store.List())
}

// PriceLadderSnapshotModifier is one step of the price ladder snapshot calculation.
type PriceLadderSnapshotModifier interface {
	Describe() string
	Adjust(item *PriceLadderSnapshot, value float64) float64
}

type MinimumPriceLadderSnapshotAdjuster struct {
	Minimum float64
}

var _ PriceLadderSnapshotModifier = (*MinimumPriceLadderSnapshotAdjuster)(nil)

func (m *MinimumPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderSnapshotAdjuster) Adjust(item *PriceLadderSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPriceLadderSnapshotAdjuster struct {
	Step float64
}

var _ PriceLadderSnapshotModifier = (*RoundingPriceLadderSnapshotAdjuster)(nil)

func (r *RoundingPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderSnapshotAdjuster) Adjust(item *PriceLadderSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryPriceLadderSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ PriceLadderSnapshotModifier = (*CountryPriceLadderSnapshotAdjuster)(nil)

func (c *CountryPriceLadderSnapshotAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPriceLadderSnapshotAdjuster) Adjust(item *PriceLadderSnapshot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPriceLadderSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderSnapshotModifier = (*TieredPriceLadderSnapshotAdjuster)(nil)

func (tplsa *TieredPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplsa.Bounds))
}

func (tplsa *TieredPriceLadderSnapshotAdjuster) Adjust(item *PriceLadderSnapshot, value float64) float64 {
	for index := range len(tplsa.Bounds) {
		if value <= tplsa.Bounds[index] && index < len(tplsa.Rates) {
			return value * tplsa.Rates[index]
		}
	}
	return value
}

type PercentPriceLadderSnapshotAdjuster struct {
	Percent float64
}

var _ PriceLadderSnapshotModifier = (*PercentPriceLadderSnapshotAdjuster)(nil)

func (p *PercentPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderSnapshotAdjuster) Adjust(item *PriceLadderSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPriceLadderSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderSnapshotModifier = (*FlaggedPriceLadderSnapshotAdjuster)(nil)

func (f *FlaggedPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderSnapshotAdjuster) Adjust(item *PriceLadderSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PriceLadderSnapshotEngine runs the price ladder snapshot steps in order and keeps a trace of each.
type PriceLadderSnapshotEngine struct {
	Steps   []PriceLadderSnapshotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderSnapshotEngine) Price(item *PriceLadderSnapshot) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderSnapshotEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderSnapshotEngine) EvaluateAll(items []*PriceLadderSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceLadderSnapshotEngine(flagsValue *flags.Registry) *PriceLadderSnapshotEngine {
	return &PriceLadderSnapshotEngine{
		Steps: []PriceLadderSnapshotModifier{
			&MinimumPriceLadderSnapshotAdjuster{Minimum: 3.0},
			&RoundingPriceLadderSnapshotAdjuster{Step: 1.0},
			&CountryPriceLadderSnapshotAdjuster{
				Factors: map[string]float64{"south": 1.29, "online": 0.95, "central": 0.89},
			},
			&TieredPriceLadderSnapshotAdjuster{
				Bounds: []float64{2016.0, 8717.0, 8876.0},
				Rates:  []float64{1.02, 1.1, 1.03},
			},
			&PercentPriceLadderSnapshotAdjuster{Percent: 15.7},
			&FlaggedPriceLadderSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-snapshot-default",
				Percent: 0.4,
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 56213.7,
	}
}

// PriceLadderSnapshotView how screens and exports show a price ladder snapshot.
type PriceLadderSnapshotView struct {
	CodeText         string
	TitleText        string
	Rate             string
	Quantity         string
	LeadTimeDaysText string
	ListPriceText    string
	Cost             string
	Limit            string
	Country          string
	Ratio            string
	StatusLabel      string
}

func ToPriceLadderSnapshotView(item *PriceLadderSnapshot) *PriceLadderSnapshotView {
	return &PriceLadderSnapshotView{
		CodeText:         item.Code,
		TitleText:        item.Title,
		Rate:             strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Quantity:         strconv.Itoa(item.Quantity),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		ListPriceText:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Cost:             strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Limit:            strconv.Itoa(item.Limit),
		Country:          text.Truncate(item.Country, 80),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderSnapshotViews(items []*PriceLadderSnapshot) []*PriceLadderSnapshotView {
	views := []*PriceLadderSnapshotView{}
	for _, item := range items {
		views = append(views, ToPriceLadderSnapshotView(item))
	}
	return views
}

func SumPriceLadderSnapshotView(view *PriceLadderSnapshotView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedRate + float64(parsedQuantity) + float64(parsedLeadTimeDays), nil
}

// PriceLadderSnapshotReport totals of price ladder snapshots by country.
type PriceLadderSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderSnapshotReport) Render() string {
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

func BuildPriceLadderSnapshotReport(title string, items []*PriceLadderSnapshot, clockValue clock.Clock) *PriceLadderSnapshotReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderSnapshot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderSnapshot) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PriceLadderSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func PriceLadderSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergePriceLadderSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceLadderSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
