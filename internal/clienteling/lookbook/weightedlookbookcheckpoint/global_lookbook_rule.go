package weightedlookbookcheckpoint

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

// GlobalLookbookRuleStatus where a global lookbook rule is in its life cycle.
type GlobalLookbookRuleStatus string

const (
	GlobalLookbookRuleStatusCreated   GlobalLookbookRuleStatus = "created"
	GlobalLookbookRuleStatusValidated GlobalLookbookRuleStatus = "validated"
	GlobalLookbookRuleStatusPublished GlobalLookbookRuleStatus = "published"
	GlobalLookbookRuleStatusRetired   GlobalLookbookRuleStatus = "retired"
)

// GlobalLookbookRule is a global lookbook rule as the lookbook team keeps it.
type GlobalLookbookRule struct {
	Code       string
	Name       string
	Ratio      float64
	Attributes map[string]string
	Active     bool
	CreatedAt  int
	Version    int
	ShelfCode  string
	Aisle      string
	Notes      string
	EndsAt     int
	Status     GlobalLookbookRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalLookbookRule) IsTerminal() bool {
	switch g.Status {
	case GlobalLookbookRuleStatusRetired:
		return true
	}
	return false
}

func (g *GlobalLookbookRule) CanMoveTo(next GlobalLookbookRuleStatus) bool {
	switch g.Status {
	case GlobalLookbookRuleStatusCreated:
		switch next {
		case GlobalLookbookRuleStatusRetired:
			return true
		}
		return false
	case GlobalLookbookRuleStatusValidated:
		switch next {
		case GlobalLookbookRuleStatusPublished, GlobalLookbookRuleStatusRetired:
			return true
		}
		return false
	case GlobalLookbookRuleStatusPublished:
		return next == GlobalLookbookRuleStatusRetired
	}
	return false
}

func (g *GlobalLookbookRule) MoveTo(next GlobalLookbookRuleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global lookbook rule %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.CreatedAt = int(time.Now().Unix())
	g.Version += 1
	return nil
}

func (g *GlobalLookbookRule) Label() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Name)
}

func (g *GlobalLookbookRule) Attribute(key string, fallback string) string {
	found, ok := g.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (g *GlobalLookbookRule) EffectiveVolume() float64 {
	return math.Round((float64(g.EndsAt)+float64(g.CreatedAt))*100) / 100
}

func (g *GlobalLookbookRule) Copy() *GlobalLookbookRule {
	return &GlobalLookbookRule{
		Code:       g.Code,
		Name:       g.Name,
		Ratio:      g.Ratio,
		Attributes: g.Attributes,
		Active:     g.Active,
		CreatedAt:  g.CreatedAt,
		Version:    g.Version,
		ShelfCode:  g.ShelfCode,
		Aisle:      g.Aisle,
		Notes:      g.Notes,
		EndsAt:     g.EndsAt,
		Status:     g.Status,
	}
}

func (g *GlobalLookbookRule) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalLookbookRule starts a global lookbook rule in status created.
func NewGlobalLookbookRule(code string, name string) *GlobalLookbookRule {
	return &GlobalLookbookRule{
		Code:       code,
		Name:       name,
		Ratio:      0.0,
		Attributes: map[string]string{},
		Active:     false,
		CreatedAt:  0,
		Version:    0,
		ShelfCode:  "",
		Aisle:      "",
		Notes:      "",
		EndsAt:     0,
		Status:     GlobalLookbookRuleStatusCreated,
	}
}

// GlobalLookbookRuleStore keeps global lookbook rules by code.
type GlobalLookbookRuleStore interface {
	Find(code string) (*GlobalLookbookRule, bool)
	Save(item *GlobalLookbookRule)
	Remove(code string) bool
	List() []*GlobalLookbookRule
}

// MemoryGlobalLookbookRuleStore keeps records in memory, in the order they were first saved.
type MemoryGlobalLookbookRuleStore struct {
	Items map[string]*GlobalLookbookRule
	Order []string
}

var _ GlobalLookbookRuleStore = (*MemoryGlobalLookbookRuleStore)(nil)

func (m *MemoryGlobalLookbookRuleStore) Find(code string) (*GlobalLookbookRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalLookbookRuleStore) Save(item *GlobalLookbookRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalLookbookRuleStore) Remove(code string) bool {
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

func (m *MemoryGlobalLookbookRuleStore) List() []*GlobalLookbookRule {
	out := []*GlobalLookbookRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalLookbookRuleStore() GlobalLookbookRuleStore {
	return &MemoryGlobalLookbookRuleStore{Items: map[string]*GlobalLookbookRule{}, Order: []string{}}
}

// CachedGlobalLookbookRuleStore serves reads from a short-lived cache in front of another store.
type CachedGlobalLookbookRuleStore struct {
	Inner  GlobalLookbookRuleStore
	Cache  *cache.TTLCache[*GlobalLookbookRule]
	Hits   int
	Misses int
}

var _ GlobalLookbookRuleStore = (*CachedGlobalLookbookRuleStore)(nil)

func (c *CachedGlobalLookbookRuleStore) Find(code string) (*GlobalLookbookRule, bool) {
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

func (c *CachedGlobalLookbookRuleStore) Save(item *GlobalLookbookRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalLookbookRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalLookbookRuleStore) List() []*GlobalLookbookRule {
	return c.Inner.List()
}

func NewCachedGlobalLookbookRuleStore(inner GlobalLookbookRuleStore, ttl int, clockValue clock.Clock) GlobalLookbookRuleStore {
	return &CachedGlobalLookbookRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalLookbookRule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalLookbookRuleQuery selects global lookbook rules. Empty fields match all.
type GlobalLookbookRuleQuery struct {
	Name         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (g *GlobalLookbookRuleQuery) Matches(item *GlobalLookbookRule) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.CreatedAt < g.MinCreatedAt {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalLookbookRuleQuery) Apply(items []*GlobalLookbookRule) []*GlobalLookbookRule {
	matched := collections.Filter(items, func(candidate *GlobalLookbookRule) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalLookbookRules(store GlobalLookbookRuleStore, query *GlobalLookbookRuleQuery) []*GlobalLookbookRule {
	return query.Apply(store.List())
}

// GlobalLookbookRuleAdjuster is one step of the global lookbook rule calculation.
type GlobalLookbookRuleAdjuster interface {
	Describe() string
	Adjust(item *GlobalLookbookRule, value float64) float64
}

type TieredGlobalLookbookRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalLookbookRuleAdjuster = (*TieredGlobalLookbookRuleAdjuster)(nil)

func (tglra *TieredGlobalLookbookRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tglra.Bounds))
}

func (tglra *TieredGlobalLookbookRuleAdjuster) Adjust(item *GlobalLookbookRule, value float64) float64 {
	for index := range len(tglra.Bounds) {
		if value <= tglra.Bounds[index] && index < len(tglra.Rates) {
			return value * tglra.Rates[index]
		}
	}
	return value
}

type CapGlobalLookbookRuleAdjuster struct {
	Cap float64
}

var _ GlobalLookbookRuleAdjuster = (*CapGlobalLookbookRuleAdjuster)(nil)

func (c *CapGlobalLookbookRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalLookbookRuleAdjuster) Adjust(item *GlobalLookbookRule, value float64) float64 {
	return min(value, c.Cap)
}

type GlobalLookbookRuleEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ GlobalLookbookRuleAdjuster = (*GlobalLookbookRuleEndsAtOffsetAdjuster)(nil)

func (g *GlobalLookbookRuleEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", g.Weight)
}

func (g *GlobalLookbookRuleEndsAtOffsetAdjuster) Adjust(item *GlobalLookbookRule, value float64) float64 {
	return value + float64(item.EndsAt)*g.Weight
}

type FlaggedGlobalLookbookRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalLookbookRuleAdjuster = (*FlaggedGlobalLookbookRuleAdjuster)(nil)

func (f *FlaggedGlobalLookbookRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalLookbookRuleAdjuster) Adjust(item *GlobalLookbookRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalLookbookRuleEngine runs the global lookbook rule steps in order and keeps a trace of each.
type GlobalLookbookRuleEngine struct {
	Steps   []GlobalLookbookRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalLookbookRuleEngine) Compute(item *GlobalLookbookRule) float64 {
	current := item.EffectiveVolume()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalLookbookRuleEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalLookbookRuleEngine) EvaluateAll(items []*GlobalLookbookRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalLookbookRuleEngine(flagsValue *flags.Registry) *GlobalLookbookRuleEngine {
	return &GlobalLookbookRuleEngine{
		Steps: []GlobalLookbookRuleAdjuster{
			&TieredGlobalLookbookRuleAdjuster{
				Bounds: []float64{2225.0, 2880.0, 4392.0, 9687.0},
				Rates:  []float64{1.13, 0.85, 1.17, 0.81},
			},
			&CapGlobalLookbookRuleAdjuster{Cap: 20171.0},
			&GlobalLookbookRuleEndsAtOffsetAdjuster{Weight: 0.23},
			&FlaggedGlobalLookbookRuleAdjuster{
				Flags:   flagsValue,
				Flag:    "global-lookbook-rule-tiered",
				Percent: -6.1,
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 3429.2,
	}
}

// GlobalLookbookRuleReport totals of global lookbook rules by name.
type GlobalLookbookRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalLookbookRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalLookbookRuleReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"name", "count", "total", "share"})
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

func BuildGlobalLookbookRuleReport(title string, items []*GlobalLookbookRule, clockValue clock.Clock) *GlobalLookbookRuleReport {
	groups := collections.GroupBy(items, func(entry *GlobalLookbookRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalLookbookRule) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalLookbookRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyGlobalLookbookRule names the band a global lookbook rule score falls in.
func ClassifyGlobalLookbookRule(score float64) string {
	if score < 2.0 {
		return "high"
	}
	if score < 7.3 {
		return "minimal"
	}
	if score < 72.9 {
		return "critical"
	}
	if score < 94.1 {
		return "watch"
	}
	return "medium"
}

func GlobalLookbookRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
