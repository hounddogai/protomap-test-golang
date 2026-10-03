// Package group holds the tiered scorecard group records of vendorhub's scorecard work, and the rules,
// stores, and calculations around them.
package group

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

// TieredScorecardGroupStatus where a tiered scorecard group is in its life cycle.
type TieredScorecardGroupStatus string

const (
	TieredScorecardGroupStatusOpen     TieredScorecardGroupStatus = "open"
	TieredScorecardGroupStatusInReview TieredScorecardGroupStatus = "in_review"
	TieredScorecardGroupStatusResolved TieredScorecardGroupStatus = "resolved"
	TieredScorecardGroupStatusReopened TieredScorecardGroupStatus = "reopened"
	TieredScorecardGroupStatusArchived TieredScorecardGroupStatus = "archived"
)

// TieredScorecardGroup is the record of a tiered scorecard group and its current status.
type TieredScorecardGroup struct {
	Code      string
	Title     string
	Brand     string
	Notes     string
	ListPrice float64
	Status    TieredScorecardGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tsg *TieredScorecardGroup) IsTerminal() bool {
	switch tsg.Status {
	case TieredScorecardGroupStatusArchived:
		return true
	}
	return false
}

func (tsg *TieredScorecardGroup) CanMoveTo(next TieredScorecardGroupStatus) bool {
	switch tsg.Status {
	case TieredScorecardGroupStatusOpen:
		switch next {
		case TieredScorecardGroupStatusReopened:
			return true
		}
		return false
	case TieredScorecardGroupStatusInReview:
		switch next {
		case TieredScorecardGroupStatusArchived:
			return true
		}
		return false
	case TieredScorecardGroupStatusResolved:
		switch next {
		case TieredScorecardGroupStatusReopened:
			return true
		}
		return false
	case TieredScorecardGroupStatusReopened:
		return next == TieredScorecardGroupStatusArchived
	}
	return false
}

func (tsg *TieredScorecardGroup) MoveTo(next TieredScorecardGroupStatus) error {
	if !tsg.CanMoveTo(next) {
		return fmt.Errorf("tiered scorecard group %v cannot move from %v to %v", tsg.Code, tsg.Status, next)
	}
	tsg.Status = next
	return nil
}

func (tsg *TieredScorecardGroup) Label() string {
	return fmt.Sprintf("%v: %v", tsg.Code, tsg.Title)
}

func (tsg *TieredScorecardGroup) MeasuredValue() float64 {
	return tsg.ListPrice
}

func (tsg *TieredScorecardGroup) Copy() *TieredScorecardGroup {
	return &TieredScorecardGroup{
		Code:      tsg.Code,
		Title:     tsg.Title,
		Brand:     tsg.Brand,
		Notes:     tsg.Notes,
		ListPrice: tsg.ListPrice,
		Status:    tsg.Status,
	}
}

func (tsg *TieredScorecardGroup) GroupKey() string {
	return text.Normalize(tsg.Title)
}

// NewTieredScorecardGroup starts a tiered scorecard group in status open.
func NewTieredScorecardGroup(code string, title string) *TieredScorecardGroup {
	return &TieredScorecardGroup{
		Code:      code,
		Title:     title,
		Brand:     "",
		Notes:     "",
		ListPrice: 0.0,
		Status:    TieredScorecardGroupStatusOpen,
	}
}

// TieredScorecardGroupStore keeps tiered scorecard groups by code.
type TieredScorecardGroupStore interface {
	Find(code string) (*TieredScorecardGroup, bool)
	Save(item *TieredScorecardGroup)
	Remove(code string) bool
	List() []*TieredScorecardGroup
}

// MemoryTieredScorecardGroupStore keeps records in memory, in the order they were first saved.
type MemoryTieredScorecardGroupStore struct {
	Items map[string]*TieredScorecardGroup
	Order []string
}

var _ TieredScorecardGroupStore = (*MemoryTieredScorecardGroupStore)(nil)

func (m *MemoryTieredScorecardGroupStore) Find(code string) (*TieredScorecardGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredScorecardGroupStore) Save(item *TieredScorecardGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredScorecardGroupStore) Remove(code string) bool {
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

func (m *MemoryTieredScorecardGroupStore) List() []*TieredScorecardGroup {
	out := []*TieredScorecardGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredScorecardGroupStore() TieredScorecardGroupStore {
	return &MemoryTieredScorecardGroupStore{Items: map[string]*TieredScorecardGroup{}, Order: []string{}}
}

// CachedTieredScorecardGroupStore serves reads from a short-lived cache in front of another store.
type CachedTieredScorecardGroupStore struct {
	Inner  TieredScorecardGroupStore
	Cache  *cache.TTLCache[*TieredScorecardGroup]
	Hits   int
	Misses int
}

var _ TieredScorecardGroupStore = (*CachedTieredScorecardGroupStore)(nil)

func (c *CachedTieredScorecardGroupStore) Find(code string) (*TieredScorecardGroup, bool) {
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

func (c *CachedTieredScorecardGroupStore) Save(item *TieredScorecardGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredScorecardGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredScorecardGroupStore) List() []*TieredScorecardGroup {
	return c.Inner.List()
}

func NewCachedTieredScorecardGroupStore(inner TieredScorecardGroupStore, ttl int, clockValue clock.Clock) TieredScorecardGroupStore {
	return &CachedTieredScorecardGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredScorecardGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredScorecardGroupQuery selects tiered scorecard groups. Empty fields match all.
type TieredScorecardGroupQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (tsgq *TieredScorecardGroupQuery) Matches(item *TieredScorecardGroup) bool {
	if tsgq.Title != "" && text.Normalize(item.Title) != text.Normalize(tsgq.Title) {
		return false
	}
	if item.ListPrice < tsgq.MinListPrice {
		return false
	}
	if len(tsgq.Statuses) > 0 && !slices.Contains(tsgq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsgq *TieredScorecardGroupQuery) Apply(items []*TieredScorecardGroup) []*TieredScorecardGroup {
	matched := collections.Filter(items, func(candidate *TieredScorecardGroup) bool { return tsgq.Matches(candidate) })
	if tsgq.Limit > 0 && len(matched) > tsgq.Limit {
		return collections.Take(matched, tsgq.Limit)
	}
	return matched
}

func FindTieredScorecardGroups(store TieredScorecardGroupStore, query *TieredScorecardGroupQuery) []*TieredScorecardGroup {
	return query.Apply(store.List())
}

// TieredScorecardGroupModifier is one step of the tiered scorecard group calculation.
type TieredScorecardGroupModifier interface {
	Describe() string
	Adjust(item *TieredScorecardGroup, value float64) float64
}

type MinimumTieredScorecardGroupAdjuster struct {
	Minimum float64
}

var _ TieredScorecardGroupModifier = (*MinimumTieredScorecardGroupAdjuster)(nil)

func (m *MinimumTieredScorecardGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredScorecardGroupAdjuster) Adjust(item *TieredScorecardGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredTieredScorecardGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredScorecardGroupModifier = (*TieredTieredScorecardGroupAdjuster)(nil)

func (ttsga *TieredTieredScorecardGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttsga.Bounds))
}

func (ttsga *TieredTieredScorecardGroupAdjuster) Adjust(item *TieredScorecardGroup, value float64) float64 {
	for index := range len(ttsga.Bounds) {
		if value <= ttsga.Bounds[index] && index < len(ttsga.Rates) {
			return value * ttsga.Rates[index]
		}
	}
	return value
}

type RoundingTieredScorecardGroupAdjuster struct {
	Step float64
}

var _ TieredScorecardGroupModifier = (*RoundingTieredScorecardGroupAdjuster)(nil)

func (r *RoundingTieredScorecardGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredScorecardGroupAdjuster) Adjust(item *TieredScorecardGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedTieredScorecardGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredScorecardGroupModifier = (*FlaggedTieredScorecardGroupAdjuster)(nil)

func (f *FlaggedTieredScorecardGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredScorecardGroupAdjuster) Adjust(item *TieredScorecardGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// TieredScorecardGroupEngine runs the tiered scorecard group steps in order and keeps a trace of each.
type TieredScorecardGroupEngine struct {
	Steps   []TieredScorecardGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tsge *TieredScorecardGroupEngine) Evaluate(item *TieredScorecardGroup) float64 {
	current := item.MeasuredValue()
	tsge.Trace = []string{}
	for index := range len(tsge.Steps) {
		step := tsge.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tsge.Trace = append(tsge.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tsge.Floor {
		return tsge.Floor
	}
	if current > tsge.Ceiling {
		return tsge.Ceiling
	}
	return current
}

func (tsge *TieredScorecardGroupEngine) Explain() string {
	return strings.Join(tsge.Trace, "\n")
}

func (tsge *TieredScorecardGroupEngine) EvaluateAll(items []*TieredScorecardGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tsge.Evaluate(item)
	}
	return results
}

func DefaultTieredScorecardGroupEngine(flagsValue *flags.Registry) *TieredScorecardGroupEngine {
	return &TieredScorecardGroupEngine{
		Steps: []TieredScorecardGroupModifier{
			&MinimumTieredScorecardGroupAdjuster{Minimum: 25.1},
			&TieredTieredScorecardGroupAdjuster{Bounds: []float64{638.0, 5121.0}, Rates: []float64{0.93, 0.98}},
			&RoundingTieredScorecardGroupAdjuster{Step: 0.25},
			&FlaggedTieredScorecardGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-scorecard-group-seasonal",
				Percent: -3.2,
			},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 2564.4,
	}
}

// TieredScorecardGroupView how screens and exports show a tiered scorecard group.
type TieredScorecardGroupView struct {
	Code        string
	Title       string
	Brand       string
	Notes       string
	ListPrice   string
	StatusLabel string
}

func ToTieredScorecardGroupView(item *TieredScorecardGroup) *TieredScorecardGroupView {
	return &TieredScorecardGroupView{
		Code:        text.Truncate(item.Code, 120),
		Title:       item.Title,
		Brand:       text.Truncate(item.Brand, 80),
		Notes:       item.Notes,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTieredScorecardGroupViews(items []*TieredScorecardGroup) []*TieredScorecardGroupView {
	views := []*TieredScorecardGroupView{}
	for _, item := range items {
		views = append(views, ToTieredScorecardGroupView(item))
	}
	return views
}

func SumTieredScorecardGroupView(view *TieredScorecardGroupView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// TieredScorecardGroupReport totals of tiered scorecard groups by title.
type TieredScorecardGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tsgr *TieredScorecardGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tsgr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tsgr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tsgr *TieredScorecardGroupReport) Render() string {
	tableValue := table.NewTable(tsgr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tsgr.Totals)) {
		total := tsgr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tsgr.Totals)) {
		total := tsgr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tsgr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredScorecardGroupReport(title string, items []*TieredScorecardGroup, clockValue clock.Clock) *TieredScorecardGroupReport {
	groups := collections.GroupBy(items, func(entry *TieredScorecardGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredScorecardGroup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredScorecardGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func TieredScorecardGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// TieredScorecardGroupBudgetFit counts how many amounts fit in a budget of 48131.0, in order.
func TieredScorecardGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48131.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
