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

// GlobalCommissionThresholdStatus where a global commission threshold is in its life cycle.
type GlobalCommissionThresholdStatus string

const (
	GlobalCommissionThresholdStatusOpen     GlobalCommissionThresholdStatus = "open"
	GlobalCommissionThresholdStatusInReview GlobalCommissionThresholdStatus = "in_review"
	GlobalCommissionThresholdStatusResolved GlobalCommissionThresholdStatus = "resolved"
	GlobalCommissionThresholdStatusReopened GlobalCommissionThresholdStatus = "reopened"
	GlobalCommissionThresholdStatusArchived GlobalCommissionThresholdStatus = "archived"
)

// GlobalCommissionThreshold is one global commission threshold, with what the planners need to act on it.
type GlobalCommissionThreshold struct {
	Code      string
	Title     string
	Pinned    bool
	StartsAt  int
	Visible   bool
	ListPrice float64
	Score     float64
	PackSize  int
	Status    GlobalCommissionThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCommissionThreshold) IsTerminal() bool {
	switch g.Status {
	case GlobalCommissionThresholdStatusArchived:
		return true
	}
	return false
}

func (g *GlobalCommissionThreshold) CanMoveTo(next GlobalCommissionThresholdStatus) bool {
	switch g.Status {
	case GlobalCommissionThresholdStatusOpen:
		switch next {
		case GlobalCommissionThresholdStatusInReview, GlobalCommissionThresholdStatusResolved:
			return true
		}
		return false
	case GlobalCommissionThresholdStatusInReview:
		return next == GlobalCommissionThresholdStatusArchived
	case GlobalCommissionThresholdStatusResolved:
		switch next {
		case GlobalCommissionThresholdStatusReopened, GlobalCommissionThresholdStatusArchived:
			return true
		}
		return false
	case GlobalCommissionThresholdStatusReopened:
		return next == GlobalCommissionThresholdStatusArchived
	}
	return false
}

func (g *GlobalCommissionThreshold) MoveTo(next GlobalCommissionThresholdStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global commission threshold %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.StartsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalCommissionThreshold) Label() string {
	return fmt.Sprintf("%v %v", "global commission threshold", g.Code)
}

func (g *GlobalCommissionThreshold) EffectiveValue() float64 {
	return math.Round(g.Score*g.ListPrice*100) / 100
}

func (g *GlobalCommissionThreshold) Copy() *GlobalCommissionThreshold {
	return &GlobalCommissionThreshold{
		Code:      g.Code,
		Title:     g.Title,
		Pinned:    g.Pinned,
		StartsAt:  g.StartsAt,
		Visible:   g.Visible,
		ListPrice: g.ListPrice,
		Score:     g.Score,
		PackSize:  g.PackSize,
		Status:    g.Status,
	}
}

func (g *GlobalCommissionThreshold) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalCommissionThreshold starts a global commission threshold in status open.
func NewGlobalCommissionThreshold(code string, title string) *GlobalCommissionThreshold {
	return &GlobalCommissionThreshold{
		Code:      code,
		Title:     title,
		Pinned:    false,
		StartsAt:  0,
		Visible:   false,
		ListPrice: 0.0,
		Score:     0.0,
		PackSize:  0,
		Status:    GlobalCommissionThresholdStatusOpen,
	}
}

// GlobalCommissionThresholdStore keeps global commission thresholds by code.
type GlobalCommissionThresholdStore interface {
	Find(code string) (*GlobalCommissionThreshold, bool)
	Save(item *GlobalCommissionThreshold)
	Remove(code string) bool
	List() []*GlobalCommissionThreshold
}

// MemoryGlobalCommissionThresholdStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCommissionThresholdStore struct {
	Items map[string]*GlobalCommissionThreshold
	Order []string
}

var _ GlobalCommissionThresholdStore = (*MemoryGlobalCommissionThresholdStore)(nil)

func (m *MemoryGlobalCommissionThresholdStore) Find(code string) (*GlobalCommissionThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCommissionThresholdStore) Save(item *GlobalCommissionThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCommissionThresholdStore) Remove(code string) bool {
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

func (m *MemoryGlobalCommissionThresholdStore) List() []*GlobalCommissionThreshold {
	out := []*GlobalCommissionThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCommissionThresholdStore() GlobalCommissionThresholdStore {
	return &MemoryGlobalCommissionThresholdStore{
		Items: map[string]*GlobalCommissionThreshold{},
		Order: []string{},
	}
}

// CachedGlobalCommissionThresholdStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCommissionThresholdStore struct {
	Inner  GlobalCommissionThresholdStore
	Cache  *cache.TTLCache[*GlobalCommissionThreshold]
	Hits   int
	Misses int
}

var _ GlobalCommissionThresholdStore = (*CachedGlobalCommissionThresholdStore)(nil)

func (c *CachedGlobalCommissionThresholdStore) Find(code string) (*GlobalCommissionThreshold, bool) {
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

func (c *CachedGlobalCommissionThresholdStore) Save(item *GlobalCommissionThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCommissionThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCommissionThresholdStore) List() []*GlobalCommissionThreshold {
	return c.Inner.List()
}

func NewCachedGlobalCommissionThresholdStore(inner GlobalCommissionThresholdStore, ttl int, clockValue clock.Clock) GlobalCommissionThresholdStore {
	return &CachedGlobalCommissionThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCommissionThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCommissionThresholdQuery selects global commission thresholds. Empty fields match all.
type GlobalCommissionThresholdQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (g *GlobalCommissionThresholdQuery) Matches(item *GlobalCommissionThreshold) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.PackSize < g.MinPackSize {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCommissionThresholdQuery) Apply(items []*GlobalCommissionThreshold) []*GlobalCommissionThreshold {
	matched := collections.Filter(items, func(candidate *GlobalCommissionThreshold) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCommissionThresholds(store GlobalCommissionThresholdStore, query *GlobalCommissionThresholdQuery) []*GlobalCommissionThreshold {
	return query.Apply(store.List())
}

// GlobalCommissionThresholdStep is one step of the global commission threshold calculation.
type GlobalCommissionThresholdStep interface {
	Describe() string
	Adjust(item *GlobalCommissionThreshold, value float64) float64
}

type GlobalCommissionThresholdStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ GlobalCommissionThresholdStep = (*GlobalCommissionThresholdStartsAtOffsetAdjuster)(nil)

func (g *GlobalCommissionThresholdStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", g.Weight)
}

func (g *GlobalCommissionThresholdStartsAtOffsetAdjuster) Adjust(item *GlobalCommissionThreshold, value float64) float64 {
	return value + float64(item.StartsAt)*g.Weight
}

type PercentGlobalCommissionThresholdAdjuster struct {
	Percent float64
}

var _ GlobalCommissionThresholdStep = (*PercentGlobalCommissionThresholdAdjuster)(nil)

func (p *PercentGlobalCommissionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalCommissionThresholdAdjuster) Adjust(item *GlobalCommissionThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedGlobalCommissionThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalCommissionThresholdStep = (*FlaggedGlobalCommissionThresholdAdjuster)(nil)

func (f *FlaggedGlobalCommissionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalCommissionThresholdAdjuster) Adjust(item *GlobalCommissionThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumGlobalCommissionThresholdAdjuster struct {
	Minimum float64
}

var _ GlobalCommissionThresholdStep = (*MinimumGlobalCommissionThresholdAdjuster)(nil)

func (m *MinimumGlobalCommissionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalCommissionThresholdAdjuster) Adjust(item *GlobalCommissionThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// GlobalCommissionThresholdEngine runs the global commission threshold steps in order and keeps a trace of
// each.
type GlobalCommissionThresholdEngine struct {
	Steps   []GlobalCommissionThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalCommissionThresholdEngine) Compute(item *GlobalCommissionThreshold) float64 {
	current := item.EffectiveValue()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalCommissionThresholdEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalCommissionThresholdEngine) EvaluateAll(items []*GlobalCommissionThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalCommissionThresholdEngine(flagsValue *flags.Registry) *GlobalCommissionThresholdEngine {
	return &GlobalCommissionThresholdEngine{
		Steps: []GlobalCommissionThresholdStep{
			&GlobalCommissionThresholdStartsAtOffsetAdjuster{Weight: 1.77},
			&PercentGlobalCommissionThresholdAdjuster{Percent: -24.8},
			&FlaggedGlobalCommissionThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "global-commission-threshold-capped",
				Percent: -8.6,
			},
			&MinimumGlobalCommissionThresholdAdjuster{Minimum: 22.7},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 59202.5,
	}
}

// GlobalCommissionThresholdView how screens and exports show a global commission threshold.
type GlobalCommissionThresholdView struct {
	Code         string
	TitleText    string
	PinnedText   string
	StartsAt     string
	VisibleText  string
	ListPrice    string
	Score        string
	PackSizeText string
	StatusLabel  string
}

func ToGlobalCommissionThresholdView(item *GlobalCommissionThreshold) *GlobalCommissionThresholdView {
	return &GlobalCommissionThresholdView{
		Code:         text.Truncate(item.Code, 80),
		TitleText:    text.Truncate(item.Title, 40),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		StartsAt:     strconv.Itoa(item.StartsAt),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		PackSizeText: strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCommissionThresholdViews(items []*GlobalCommissionThreshold) []*GlobalCommissionThresholdView {
	views := []*GlobalCommissionThresholdView{}
	for _, item := range items {
		views = append(views, ToGlobalCommissionThresholdView(item))
	}
	return views
}

func SumGlobalCommissionThresholdView(view *GlobalCommissionThresholdView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedStartsAt) + parsedListPrice + parsedScore, nil
}

// GlobalCommissionThresholdReport totals of global commission thresholds by title.
type GlobalCommissionThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalCommissionThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalCommissionThresholdReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalCommissionThresholdReport(title string, items []*GlobalCommissionThreshold, clockValue clock.Clock) *GlobalCommissionThresholdReport {
	groups := collections.GroupBy(items, func(entry *GlobalCommissionThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalCommissionThreshold) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalCommissionThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeGlobalCommissionThresholdCode puts a global commission threshold code in its canonical GCT- form.
func NormalizeGlobalCommissionThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GCT-") {
		return clean
	}
	return fmt.Sprintf("GCT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeGlobalCommissionThreshold runs the default retry policy against a probe that succeeds late.
func ProbeGlobalCommissionThreshold() int {
	policy := retry.DefaultPolicy("global-commission-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeGlobalCommissionThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
