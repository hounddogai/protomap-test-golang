package checkpoint

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalBuyBoxOverrideStatus where a global buy box override is in its life cycle.
type GlobalBuyBoxOverrideStatus string

const (
	GlobalBuyBoxOverrideStatusDraft     GlobalBuyBoxOverrideStatus = "draft"
	GlobalBuyBoxOverrideStatusPending   GlobalBuyBoxOverrideStatus = "pending"
	GlobalBuyBoxOverrideStatusActive    GlobalBuyBoxOverrideStatus = "active"
	GlobalBuyBoxOverrideStatusSuspended GlobalBuyBoxOverrideStatus = "suspended"
	GlobalBuyBoxOverrideStatusClosed    GlobalBuyBoxOverrideStatus = "closed"
)

// GlobalBuyBoxOverride is the record of a global buy box override and its current status.
type GlobalBuyBoxOverride struct {
	Code       string
	Label      string
	Visible    bool
	GraceDays  int
	BasketSize int
	BatchSize  int
	UpdatedAt  int
	Status     GlobalBuyBoxOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalBuyBoxOverride) IsTerminal() bool {
	switch g.Status {
	case GlobalBuyBoxOverrideStatusClosed:
		return true
	}
	return false
}

func (g *GlobalBuyBoxOverride) CanMoveTo(next GlobalBuyBoxOverrideStatus) bool {
	switch g.Status {
	case GlobalBuyBoxOverrideStatusDraft:
		switch next {
		case GlobalBuyBoxOverrideStatusPending, GlobalBuyBoxOverrideStatusSuspended:
			return true
		}
		return false
	case GlobalBuyBoxOverrideStatusPending:
		switch next {
		case GlobalBuyBoxOverrideStatusActive, GlobalBuyBoxOverrideStatusSuspended:
			return true
		}
		return false
	case GlobalBuyBoxOverrideStatusActive:
		switch next {
		case GlobalBuyBoxOverrideStatusClosed:
			return true
		}
		return false
	case GlobalBuyBoxOverrideStatusSuspended:
		return next == GlobalBuyBoxOverrideStatusClosed
	}
	return false
}

func (g *GlobalBuyBoxOverride) MoveTo(next GlobalBuyBoxOverrideStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global buy box override %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalBuyBoxOverride) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global buy box override", g.Code)
}

func (g *GlobalBuyBoxOverride) WeightedTotal() float64 {
	return math.Round((float64(g.UpdatedAt)+float64(g.BatchSize))*100) / 100
}

func (g *GlobalBuyBoxOverride) Copy() *GlobalBuyBoxOverride {
	return &GlobalBuyBoxOverride{
		Code:       g.Code,
		Label:      g.Label,
		Visible:    g.Visible,
		GraceDays:  g.GraceDays,
		BasketSize: g.BasketSize,
		BatchSize:  g.BatchSize,
		UpdatedAt:  g.UpdatedAt,
		Status:     g.Status,
	}
}

func (g *GlobalBuyBoxOverride) GroupKey() string {
	return text.Normalize(g.Label)
}

// NewGlobalBuyBoxOverride starts a global buy box override in status draft.
func NewGlobalBuyBoxOverride(code string, label string) *GlobalBuyBoxOverride {
	return &GlobalBuyBoxOverride{
		Code:       code,
		Label:      label,
		Visible:    false,
		GraceDays:  0,
		BasketSize: 0,
		BatchSize:  0,
		UpdatedAt:  0,
		Status:     GlobalBuyBoxOverrideStatusDraft,
	}
}

// GlobalBuyBoxOverrideStore keeps global buy box overrides by code.
type GlobalBuyBoxOverrideStore interface {
	Find(code string) (*GlobalBuyBoxOverride, bool)
	Save(item *GlobalBuyBoxOverride)
	Remove(code string) bool
	List() []*GlobalBuyBoxOverride
}

// MemoryGlobalBuyBoxOverrideStore keeps records in memory, in the order they were first saved.
type MemoryGlobalBuyBoxOverrideStore struct {
	Items map[string]*GlobalBuyBoxOverride
	Order []string
}

var _ GlobalBuyBoxOverrideStore = (*MemoryGlobalBuyBoxOverrideStore)(nil)

func (m *MemoryGlobalBuyBoxOverrideStore) Find(code string) (*GlobalBuyBoxOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalBuyBoxOverrideStore) Save(item *GlobalBuyBoxOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalBuyBoxOverrideStore) Remove(code string) bool {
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

func (m *MemoryGlobalBuyBoxOverrideStore) List() []*GlobalBuyBoxOverride {
	out := []*GlobalBuyBoxOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalBuyBoxOverrideStore() GlobalBuyBoxOverrideStore {
	return &MemoryGlobalBuyBoxOverrideStore{Items: map[string]*GlobalBuyBoxOverride{}, Order: []string{}}
}

// CachedGlobalBuyBoxOverrideStore serves reads from a short-lived cache in front of another store.
type CachedGlobalBuyBoxOverrideStore struct {
	Inner  GlobalBuyBoxOverrideStore
	Cache  *cache.TTLCache[*GlobalBuyBoxOverride]
	Hits   int
	Misses int
}

var _ GlobalBuyBoxOverrideStore = (*CachedGlobalBuyBoxOverrideStore)(nil)

func (c *CachedGlobalBuyBoxOverrideStore) Find(code string) (*GlobalBuyBoxOverride, bool) {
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

func (c *CachedGlobalBuyBoxOverrideStore) Save(item *GlobalBuyBoxOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalBuyBoxOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalBuyBoxOverrideStore) List() []*GlobalBuyBoxOverride {
	return c.Inner.List()
}

func NewCachedGlobalBuyBoxOverrideStore(inner GlobalBuyBoxOverrideStore, ttl int, clockValue clock.Clock) GlobalBuyBoxOverrideStore {
	return &CachedGlobalBuyBoxOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalBuyBoxOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalBuyBoxOverrideQuery selects global buy box overrides. Empty fields match all.
type GlobalBuyBoxOverrideQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (g *GlobalBuyBoxOverrideQuery) Matches(item *GlobalBuyBoxOverride) bool {
	if g.Label != "" && text.Normalize(item.Label) != text.Normalize(g.Label) {
		return false
	}
	if item.GraceDays < g.MinGraceDays {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalBuyBoxOverrideQuery) Apply(items []*GlobalBuyBoxOverride) []*GlobalBuyBoxOverride {
	matched := collections.Filter(items, func(candidate *GlobalBuyBoxOverride) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalBuyBoxOverrides(store GlobalBuyBoxOverrideStore, query *GlobalBuyBoxOverrideQuery) []*GlobalBuyBoxOverride {
	return query.Apply(store.List())
}

// GlobalBuyBoxOverrideAdjuster is one step of the global buy box override calculation.
type GlobalBuyBoxOverrideAdjuster interface {
	Describe() string
	Adjust(item *GlobalBuyBoxOverride, value float64) float64
}

type MinimumGlobalBuyBoxOverrideAdjuster struct {
	Minimum float64
}

var _ GlobalBuyBoxOverrideAdjuster = (*MinimumGlobalBuyBoxOverrideAdjuster)(nil)

func (m *MinimumGlobalBuyBoxOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalBuyBoxOverrideAdjuster) Adjust(item *GlobalBuyBoxOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedGlobalBuyBoxOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalBuyBoxOverrideAdjuster = (*FlaggedGlobalBuyBoxOverrideAdjuster)(nil)

func (f *FlaggedGlobalBuyBoxOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalBuyBoxOverrideAdjuster) Adjust(item *GlobalBuyBoxOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentGlobalBuyBoxOverrideAdjuster struct {
	Percent float64
}

var _ GlobalBuyBoxOverrideAdjuster = (*PercentGlobalBuyBoxOverrideAdjuster)(nil)

func (p *PercentGlobalBuyBoxOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalBuyBoxOverrideAdjuster) Adjust(item *GlobalBuyBoxOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// GlobalBuyBoxOverrideEngine runs the global buy box override steps in order and keeps a trace of each.
type GlobalBuyBoxOverrideEngine struct {
	Steps   []GlobalBuyBoxOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalBuyBoxOverrideEngine) Evaluate(item *GlobalBuyBoxOverride) float64 {
	current := item.WeightedTotal()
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

func (g *GlobalBuyBoxOverrideEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalBuyBoxOverrideEngine) EvaluateAll(items []*GlobalBuyBoxOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalBuyBoxOverrideEngine(flagsValue *flags.Registry) *GlobalBuyBoxOverrideEngine {
	return &GlobalBuyBoxOverrideEngine{
		Steps: []GlobalBuyBoxOverrideAdjuster{
			&MinimumGlobalBuyBoxOverrideAdjuster{Minimum: 44.0},
			&FlaggedGlobalBuyBoxOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "global-buy-box-override-legacy",
				Percent: 6.4,
			},
			&PercentGlobalBuyBoxOverrideAdjuster{Percent: 15.7},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 10665.8,
	}
}

// GlobalBuyBoxOverrideView how screens and exports show a global buy box override.
type GlobalBuyBoxOverrideView struct {
	Code          string
	LabelText     string
	Visible       string
	GraceDaysText string
	BasketSize    string
	BatchSize     string
	UpdatedAtText string
	StatusLabel   string
}

func ToGlobalBuyBoxOverrideView(item *GlobalBuyBoxOverride) *GlobalBuyBoxOverrideView {
	return &GlobalBuyBoxOverrideView{
		Code:          text.Truncate(item.Code, 40),
		LabelText:     item.Label,
		Visible:       fmt.Sprintf("%v", item.Visible),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		BasketSize:    strconv.Itoa(item.BasketSize),
		BatchSize:     strconv.Itoa(item.BatchSize),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalBuyBoxOverrideViews(items []*GlobalBuyBoxOverride) []*GlobalBuyBoxOverrideView {
	views := []*GlobalBuyBoxOverrideView{}
	for _, item := range items {
		views = append(views, ToGlobalBuyBoxOverrideView(item))
	}
	return views
}

func SumGlobalBuyBoxOverrideView(view *GlobalBuyBoxOverrideView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedBasketSize) + float64(parsedBatchSize), nil
}

func GlobalBuyBoxOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyGlobalBuyBoxOverride names the band a global buy box override score falls in.
func ClassifyGlobalBuyBoxOverride(score float64) string {
	if score < 5.7 {
		return "elevated"
	}
	if score < 5.8 {
		return "minimal"
	}
	return "high"
}

// GlobalBuyBoxOverrideBudgetFit counts how many amounts fit in a budget of 42589.0, in order.
func GlobalBuyBoxOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42589.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func GlobalBuyBoxOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
