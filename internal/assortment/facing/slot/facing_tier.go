package slot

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

// FacingTierStatus where a facing tier is in its life cycle.
type FacingTierStatus string

const (
	FacingTierStatusOpen     FacingTierStatus = "open"
	FacingTierStatusInReview FacingTierStatus = "in_review"
	FacingTierStatusResolved FacingTierStatus = "resolved"
	FacingTierStatusReopened FacingTierStatus = "reopened"
	FacingTierStatusArchived FacingTierStatus = "archived"
)

// FacingTier is a facing tier as the facing team keeps it.
type FacingTier struct {
	Code            string
	Name            string
	Archived        bool
	DurationMinutes int
	Amount          float64
	CreatedAt       int
	Locale          string
	Sequence        int
	Revision        int
	Status          FacingTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingTier) IsTerminal() bool {
	switch f.Status {
	case FacingTierStatusArchived:
		return true
	}
	return false
}

func (f *FacingTier) CanMoveTo(next FacingTierStatus) bool {
	switch f.Status {
	case FacingTierStatusOpen:
		return next == FacingTierStatusResolved || next == FacingTierStatusArchived
	case FacingTierStatusInReview:
		switch next {
		case FacingTierStatusReopened:
			return true
		}
		return false
	case FacingTierStatusResolved:
		return next == FacingTierStatusReopened
	case FacingTierStatusReopened:
		return next == FacingTierStatusArchived
	}
	return false
}

func (f *FacingTier) MoveTo(next FacingTierStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing tier %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *FacingTier) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FacingTier) ProjectedLoad() float64 {
	return math.Round((float64(f.Sequence)-f.Amount)*100) / 100
}

func (f *FacingTier) Copy() *FacingTier {
	return &FacingTier{
		Code:            f.Code,
		Name:            f.Name,
		Archived:        f.Archived,
		DurationMinutes: f.DurationMinutes,
		Amount:          f.Amount,
		CreatedAt:       f.CreatedAt,
		Locale:          f.Locale,
		Sequence:        f.Sequence,
		Revision:        f.Revision,
		Status:          f.Status,
	}
}

func (f *FacingTier) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFacingTier starts a facing tier in status open.
func NewFacingTier(code string, name string) *FacingTier {
	return &FacingTier{
		Code:            code,
		Name:            name,
		Archived:        false,
		DurationMinutes: 0,
		Amount:          0.0,
		CreatedAt:       0,
		Locale:          "",
		Sequence:        0,
		Revision:        0,
		Status:          FacingTierStatusOpen,
	}
}

// FacingTierStore keeps facing tiers by code.
type FacingTierStore interface {
	Find(code string) (*FacingTier, bool)
	Save(item *FacingTier)
	Remove(code string) bool
	List() []*FacingTier
}

// MemoryFacingTierStore keeps records in memory, in the order they were first saved.
type MemoryFacingTierStore struct {
	Items map[string]*FacingTier
	Order []string
}

var _ FacingTierStore = (*MemoryFacingTierStore)(nil)

func (m *MemoryFacingTierStore) Find(code string) (*FacingTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingTierStore) Save(item *FacingTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingTierStore) Remove(code string) bool {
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

func (m *MemoryFacingTierStore) List() []*FacingTier {
	out := []*FacingTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingTierStore() FacingTierStore {
	return &MemoryFacingTierStore{Items: map[string]*FacingTier{}, Order: []string{}}
}

// CachedFacingTierStore serves reads from a short-lived cache in front of another store.
type CachedFacingTierStore struct {
	Inner  FacingTierStore
	Cache  *cache.TTLCache[*FacingTier]
	Hits   int
	Misses int
}

var _ FacingTierStore = (*CachedFacingTierStore)(nil)

func (c *CachedFacingTierStore) Find(code string) (*FacingTier, bool) {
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

func (c *CachedFacingTierStore) Save(item *FacingTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingTierStore) List() []*FacingTier {
	return c.Inner.List()
}

func NewCachedFacingTierStore(inner FacingTierStore, ttl int, clockValue clock.Clock) FacingTierStore {
	return &CachedFacingTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingTierQuery selects facing tiers. Empty fields match all.
type FacingTierQuery struct {
	Locale      string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (f *FacingTierQuery) Matches(item *FacingTier) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.Revision < f.MinRevision {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingTierQuery) Apply(items []*FacingTier) []*FacingTier {
	matched := collections.Filter(items, func(candidate *FacingTier) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingTiers(store FacingTierStore, query *FacingTierQuery) []*FacingTier {
	return query.Apply(store.List())
}

// FacingTierAdjuster is one step of the facing tier calculation.
type FacingTierAdjuster interface {
	Describe() string
	Adjust(item *FacingTier, value float64) float64
}

type TieredFacingTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingTierAdjuster = (*TieredFacingTierAdjuster)(nil)

func (tfta *TieredFacingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfta.Bounds))
}

func (tfta *TieredFacingTierAdjuster) Adjust(item *FacingTier, value float64) float64 {
	for index := range len(tfta.Bounds) {
		if value <= tfta.Bounds[index] && index < len(tfta.Rates) {
			return value * tfta.Rates[index]
		}
	}
	return value
}

type LocaleFacingTierAdjuster struct {
	Factors map[string]float64
}

var _ FacingTierAdjuster = (*LocaleFacingTierAdjuster)(nil)

func (l *LocaleFacingTierAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleFacingTierAdjuster) Adjust(item *FacingTier, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingFacingTierAdjuster struct {
	Step float64
}

var _ FacingTierAdjuster = (*RoundingFacingTierAdjuster)(nil)

func (r *RoundingFacingTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingTierAdjuster) Adjust(item *FacingTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFacingTierAdjuster struct {
	Minimum float64
}

var _ FacingTierAdjuster = (*MinimumFacingTierAdjuster)(nil)

func (m *MinimumFacingTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingTierAdjuster) Adjust(item *FacingTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedFacingTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingTierAdjuster = (*FlaggedFacingTierAdjuster)(nil)

func (f *FlaggedFacingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingTierAdjuster) Adjust(item *FacingTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FacingTierEngine runs the facing tier steps in order and keeps a trace of each.
type FacingTierEngine struct {
	Steps   []FacingTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingTierEngine) Price(item *FacingTier) float64 {
	current := item.ProjectedLoad()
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

func (f *FacingTierEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingTierEngine) EvaluateAll(items []*FacingTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFacingTierEngine(flagsValue *flags.Registry) *FacingTierEngine {
	return &FacingTierEngine{
		Steps: []FacingTierAdjuster{
			&TieredFacingTierAdjuster{Bounds: []float64{3947.0, 6613.0}, Rates: []float64{0.89, 1.2}},
			&LocaleFacingTierAdjuster{
				Factors: map[string]float64{"online": 1.03, "north": 0.86, "central": 0.86},
			},
			&RoundingFacingTierAdjuster{Step: 1.0},
			&MinimumFacingTierAdjuster{Minimum: 44.4},
			&FlaggedFacingTierAdjuster{Flags: flagsValue, Flag: "facing-tier-capped", Percent: 4.7},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 79279.7,
	}
}

// FacingTierView how screens and exports show a facing tier.
type FacingTierView struct {
	Code            string
	NameText        string
	Archived        string
	DurationMinutes string
	AmountText      string
	CreatedAtText   string
	LocaleText      string
	Sequence        string
	Revision        string
	StatusLabel     string
}

func ToFacingTierView(item *FacingTier) *FacingTierView {
	return &FacingTierView{
		Code:            text.Truncate(item.Code, 40),
		NameText:        text.Truncate(item.Name, 80),
		Archived:        fmt.Sprintf("%v", item.Archived),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		AmountText:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CreatedAtText:   strconv.Itoa(item.CreatedAt),
		LocaleText:      text.Truncate(item.Locale, 64),
		Sequence:        strconv.Itoa(item.Sequence),
		Revision:        strconv.Itoa(item.Revision),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFacingTierViews(items []*FacingTier) []*FacingTierView {
	views := []*FacingTierView{}
	for _, item := range items {
		views = append(views, ToFacingTierView(item))
	}
	return views
}

func SumFacingTierView(view *FacingTierView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedAmount + float64(parsedCreatedAt), nil
}

// FacingTierReport totals of facing tiers by locale.
type FacingTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingTierReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"locale", "count", "total", "share"})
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

func BuildFacingTierReport(title string, items []*FacingTier, clockValue clock.Clock) *FacingTierReport {
	groups := collections.GroupBy(items, func(entry *FacingTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingTier) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeFacingTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FacingTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// FacingTierBudgetFit counts how many amounts fit in a budget of 17166.0, in order.
func FacingTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17166.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
