package threshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalSettlementTierStatus where a global settlement tier is in its life cycle.
type GlobalSettlementTierStatus string

const (
	GlobalSettlementTierStatusOpen     GlobalSettlementTierStatus = "open"
	GlobalSettlementTierStatusInReview GlobalSettlementTierStatus = "in_review"
	GlobalSettlementTierStatusResolved GlobalSettlementTierStatus = "resolved"
	GlobalSettlementTierStatusReopened GlobalSettlementTierStatus = "reopened"
	GlobalSettlementTierStatusArchived GlobalSettlementTierStatus = "archived"
)

// GlobalSettlementTier is a global settlement tier. Its code is unique within a tenant.
type GlobalSettlementTier struct {
	Code       string
	Name       string
	Active     bool
	Discount   float64
	Ratio      float64
	Category   string
	Notes      string
	MarginRate float64
	Retries    int
	Status     GlobalSettlementTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalSettlementTier) IsTerminal() bool {
	switch g.Status {
	case GlobalSettlementTierStatusArchived:
		return true
	}
	return false
}

func (g *GlobalSettlementTier) CanMoveTo(next GlobalSettlementTierStatus) bool {
	switch g.Status {
	case GlobalSettlementTierStatusOpen:
		switch next {
		case GlobalSettlementTierStatusResolved, GlobalSettlementTierStatusReopened:
			return true
		}
		return false
	case GlobalSettlementTierStatusInReview:
		switch next {
		case GlobalSettlementTierStatusResolved, GlobalSettlementTierStatusArchived:
			return true
		}
		return false
	case GlobalSettlementTierStatusResolved:
		switch next {
		case GlobalSettlementTierStatusReopened, GlobalSettlementTierStatusArchived:
			return true
		}
		return false
	case GlobalSettlementTierStatusReopened:
		switch next {
		case GlobalSettlementTierStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalSettlementTier) MoveTo(next GlobalSettlementTierStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global settlement tier %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalSettlementTier) Label() string {
	return fmt.Sprintf("%v %v", "global settlement tier", g.Code)
}

func (g *GlobalSettlementTier) ProjectedVolume() float64 {
	return math.Round(float64(g.Retries)*g.Ratio*100) / 100
}

func (g *GlobalSettlementTier) Copy() *GlobalSettlementTier {
	return &GlobalSettlementTier{
		Code:       g.Code,
		Name:       g.Name,
		Active:     g.Active,
		Discount:   g.Discount,
		Ratio:      g.Ratio,
		Category:   g.Category,
		Notes:      g.Notes,
		MarginRate: g.MarginRate,
		Retries:    g.Retries,
		Status:     g.Status,
	}
}

func (g *GlobalSettlementTier) GroupKey() string {
	return text.Normalize(g.Category)
}

// NewGlobalSettlementTier starts a global settlement tier in status open.
func NewGlobalSettlementTier(code string, name string) *GlobalSettlementTier {
	return &GlobalSettlementTier{
		Code:       code,
		Name:       name,
		Active:     false,
		Discount:   0.0,
		Ratio:      0.0,
		Category:   "",
		Notes:      "",
		MarginRate: 0.0,
		Retries:    0,
		Status:     GlobalSettlementTierStatusOpen,
	}
}

// GlobalSettlementTierStore keeps global settlement tiers by code.
type GlobalSettlementTierStore interface {
	Find(code string) (*GlobalSettlementTier, bool)
	Save(item *GlobalSettlementTier)
	Remove(code string) bool
	List() []*GlobalSettlementTier
}

// MemoryGlobalSettlementTierStore keeps records in memory, in the order they were first saved.
type MemoryGlobalSettlementTierStore struct {
	Items map[string]*GlobalSettlementTier
	Order []string
}

var _ GlobalSettlementTierStore = (*MemoryGlobalSettlementTierStore)(nil)

func (m *MemoryGlobalSettlementTierStore) Find(code string) (*GlobalSettlementTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalSettlementTierStore) Save(item *GlobalSettlementTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalSettlementTierStore) Remove(code string) bool {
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

func (m *MemoryGlobalSettlementTierStore) List() []*GlobalSettlementTier {
	out := []*GlobalSettlementTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalSettlementTierStore() GlobalSettlementTierStore {
	return &MemoryGlobalSettlementTierStore{Items: map[string]*GlobalSettlementTier{}, Order: []string{}}
}

// CachedGlobalSettlementTierStore serves reads from a short-lived cache in front of another store.
type CachedGlobalSettlementTierStore struct {
	Inner  GlobalSettlementTierStore
	Cache  *cache.TTLCache[*GlobalSettlementTier]
	Hits   int
	Misses int
}

var _ GlobalSettlementTierStore = (*CachedGlobalSettlementTierStore)(nil)

func (c *CachedGlobalSettlementTierStore) Find(code string) (*GlobalSettlementTier, bool) {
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

func (c *CachedGlobalSettlementTierStore) Save(item *GlobalSettlementTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalSettlementTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalSettlementTierStore) List() []*GlobalSettlementTier {
	return c.Inner.List()
}

func NewCachedGlobalSettlementTierStore(inner GlobalSettlementTierStore, ttl int, clockValue clock.Clock) GlobalSettlementTierStore {
	return &CachedGlobalSettlementTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalSettlementTier](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalSettlementTierQuery selects global settlement tiers. Empty fields match all.
type GlobalSettlementTierQuery struct {
	Category   string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (g *GlobalSettlementTierQuery) Matches(item *GlobalSettlementTier) bool {
	if g.Category != "" && text.Normalize(item.Category) != text.Normalize(g.Category) {
		return false
	}
	if item.Retries < g.MinRetries {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalSettlementTierQuery) Apply(items []*GlobalSettlementTier) []*GlobalSettlementTier {
	matched := collections.Filter(items, func(candidate *GlobalSettlementTier) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalSettlementTiers(store GlobalSettlementTierStore, query *GlobalSettlementTierQuery) []*GlobalSettlementTier {
	return query.Apply(store.List())
}

// GlobalSettlementTierAdjuster is one step of the global settlement tier calculation.
type GlobalSettlementTierAdjuster interface {
	Describe() string
	Adjust(item *GlobalSettlementTier, value float64) float64
}

type RoundingGlobalSettlementTierAdjuster struct {
	Step float64
}

var _ GlobalSettlementTierAdjuster = (*RoundingGlobalSettlementTierAdjuster)(nil)

func (r *RoundingGlobalSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalSettlementTierAdjuster) Adjust(item *GlobalSettlementTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumGlobalSettlementTierAdjuster struct {
	Minimum float64
}

var _ GlobalSettlementTierAdjuster = (*MinimumGlobalSettlementTierAdjuster)(nil)

func (m *MinimumGlobalSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalSettlementTierAdjuster) Adjust(item *GlobalSettlementTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryGlobalSettlementTierAdjuster struct {
	Factors map[string]float64
}

var _ GlobalSettlementTierAdjuster = (*CategoryGlobalSettlementTierAdjuster)(nil)

func (c *CategoryGlobalSettlementTierAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryGlobalSettlementTierAdjuster) Adjust(item *GlobalSettlementTier, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type GlobalSettlementTierRetriesOffsetAdjuster struct {
	Weight float64
}

var _ GlobalSettlementTierAdjuster = (*GlobalSettlementTierRetriesOffsetAdjuster)(nil)

func (g *GlobalSettlementTierRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", g.Weight)
}

func (g *GlobalSettlementTierRetriesOffsetAdjuster) Adjust(item *GlobalSettlementTier, value float64) float64 {
	return value + float64(item.Retries)*g.Weight
}

// GlobalSettlementTierEngine runs the global settlement tier steps in order and keeps a trace of each.
type GlobalSettlementTierEngine struct {
	Steps   []GlobalSettlementTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalSettlementTierEngine) Run(item *GlobalSettlementTier) float64 {
	current := item.ProjectedVolume()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalSettlementTierEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalSettlementTierEngine) EvaluateAll(items []*GlobalSettlementTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalSettlementTierEngine() *GlobalSettlementTierEngine {
	return &GlobalSettlementTierEngine{
		Steps: []GlobalSettlementTierAdjuster{
			&RoundingGlobalSettlementTierAdjuster{Step: 0.05},
			&MinimumGlobalSettlementTierAdjuster{Minimum: 38.6},
			&CategoryGlobalSettlementTierAdjuster{
				Factors: map[string]float64{"north": 1.06, "south": 0.99, "retail": 1.08},
			},
			&GlobalSettlementTierRetriesOffsetAdjuster{Weight: 0.85},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 24841.2,
	}
}

// GlobalSettlementTierView how screens and exports show a global settlement tier.
type GlobalSettlementTierView struct {
	Code         string
	Name         string
	Active       string
	DiscountText string
	Ratio        string
	Category     string
	Notes        string
	MarginRate   string
	Retries      string
	StatusLabel  string
}

func ToGlobalSettlementTierView(item *GlobalSettlementTier) *GlobalSettlementTierView {
	return &GlobalSettlementTierView{
		Code:         item.Code,
		Name:         item.Name,
		Active:       fmt.Sprintf("%v", item.Active),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Category:     text.Truncate(item.Category, 80),
		Notes:        item.Notes,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Retries:      strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalSettlementTierViews(items []*GlobalSettlementTier) []*GlobalSettlementTierView {
	views := []*GlobalSettlementTierView{}
	for _, item := range items {
		views = append(views, ToGlobalSettlementTierView(item))
	}
	return views
}

func SumGlobalSettlementTierView(view *GlobalSettlementTierView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedDiscount + parsedRatio + parsedMarginRate, nil
}

// GlobalSettlementTierReport totals of global settlement tiers by category.
type GlobalSettlementTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalSettlementTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalSettlementTierReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"category", "count", "total", "share"})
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

func BuildGlobalSettlementTierReport(title string, items []*GlobalSettlementTier, clockValue clock.Clock) *GlobalSettlementTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &GlobalSettlementTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeGlobalSettlementTierCode puts a global settlement tier code in its canonical GST- form.
func NormalizeGlobalSettlementTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GST-") {
		return clean
	}
	return fmt.Sprintf("GST-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeGlobalSettlementTier runs the default retry policy against a probe that succeeds late.
func ProbeGlobalSettlementTier() int {
	policy := retry.DefaultPolicy("global-settlement-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalSettlementTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
