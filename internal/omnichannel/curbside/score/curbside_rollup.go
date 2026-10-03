package score

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideRollupStatus where a curbside rollup is in its life cycle.
type CurbsideRollupStatus string

const (
	CurbsideRollupStatusCreated   CurbsideRollupStatus = "created"
	CurbsideRollupStatusValidated CurbsideRollupStatus = "validated"
	CurbsideRollupStatusPublished CurbsideRollupStatus = "published"
	CurbsideRollupStatusRetired   CurbsideRollupStatus = "retired"
)

// CurbsideRollup is one curbside rollup, with what the planners need to act on it.
type CurbsideRollup struct {
	Code            string
	Title           string
	StoreID         string
	DurationMinutes int
	UnitPrice       float64
	Margin          float64
	Amount          float64
	ShelfCode       string
	MarginRate      float64
	ContactEmail    string
	Ceiling         float64
	Status          CurbsideRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideRollup) IsTerminal() bool {
	switch c.Status {
	case CurbsideRollupStatusRetired:
		return true
	}
	return false
}

func (c *CurbsideRollup) CanMoveTo(next CurbsideRollupStatus) bool {
	switch c.Status {
	case CurbsideRollupStatusCreated:
		return next == CurbsideRollupStatusValidated || next == CurbsideRollupStatusPublished
	case CurbsideRollupStatusValidated:
		switch next {
		case CurbsideRollupStatusRetired:
			return true
		}
		return false
	case CurbsideRollupStatusPublished:
		switch next {
		case CurbsideRollupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideRollup) MoveTo(next CurbsideRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideRollup) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CurbsideRollup) WeightedVolume() float64 {
	return math.Round(c.UnitPrice*c.Margin*100) / 100
}

func (c *CurbsideRollup) Copy() *CurbsideRollup {
	return &CurbsideRollup{
		Code:            c.Code,
		Title:           c.Title,
		StoreID:         c.StoreID,
		DurationMinutes: c.DurationMinutes,
		UnitPrice:       c.UnitPrice,
		Margin:          c.Margin,
		Amount:          c.Amount,
		ShelfCode:       c.ShelfCode,
		MarginRate:      c.MarginRate,
		ContactEmail:    c.ContactEmail,
		Ceiling:         c.Ceiling,
		Status:          c.Status,
	}
}

func (c *CurbsideRollup) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCurbsideRollup starts a curbside rollup in status created.
func NewCurbsideRollup(code string, title string) *CurbsideRollup {
	return &CurbsideRollup{
		Code:            code,
		Title:           title,
		StoreID:         "",
		DurationMinutes: 0,
		UnitPrice:       0.0,
		Margin:          0.0,
		Amount:          0.0,
		ShelfCode:       "",
		MarginRate:      0.0,
		ContactEmail:    "",
		Ceiling:         0.0,
		Status:          CurbsideRollupStatusCreated,
	}
}

// CurbsideRollupRule is a rule a curbside rollup must pass. Check returns its problems, or none.
type CurbsideRollupRule interface {
	Check(item *CurbsideRollup) []string
}

type CurbsideRollupMarginRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideRollupRule = (*CurbsideRollupMarginRangeRule)(nil)

func (c *CurbsideRollupMarginRangeRule) Check(item *CurbsideRollup) []string {
	value := item.Margin
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideRollupAllowedStoreIDRule struct {
	Allowed []string
}

var _ CurbsideRollupRule = (*CurbsideRollupAllowedStoreIDRule)(nil)

func (c *CurbsideRollupAllowedStoreIDRule) Check(item *CurbsideRollup) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is expired", item.StoreID)}
	}
	return []string{}
}

type CurbsideRollupUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideRollupRule = (*CurbsideRollupUnitPriceRangeRule)(nil)

func (c *CurbsideRollupUnitPriceRangeRule) Check(item *CurbsideRollup) []string {
	value := item.UnitPrice
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CurbsideRollupValidator runs every rule of a curbside rollup.
type CurbsideRollupValidator struct {
	Rules []CurbsideRollupRule
}

func (c *CurbsideRollupValidator) Validate(item *CurbsideRollup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (c *CurbsideRollupValidator) RequireValid(item *CurbsideRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideRollupValidator) ValidateAll(items []*CurbsideRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideRollupValidator() *CurbsideRollupValidator {
	return &CurbsideRollupValidator{
		Rules: []CurbsideRollupRule{
			&CurbsideRollupMarginRangeRule{Min: 8.0, Max: 723.6},
			&CurbsideRollupAllowedStoreIDRule{Allowed: []string{"strict", "capped", "pending"}},
			&CurbsideRollupUnitPriceRangeRule{Min: 8.4, Max: 820.7},
		},
	}
}

// CurbsideRollupStore keeps curbside rollups by code.
type CurbsideRollupStore interface {
	Find(code string) (*CurbsideRollup, bool)
	Save(item *CurbsideRollup)
	Remove(code string) bool
	List() []*CurbsideRollup
}

// MemoryCurbsideRollupStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideRollupStore struct {
	Items map[string]*CurbsideRollup
	Order []string
}

var _ CurbsideRollupStore = (*MemoryCurbsideRollupStore)(nil)

func (m *MemoryCurbsideRollupStore) Find(code string) (*CurbsideRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideRollupStore) Save(item *CurbsideRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideRollupStore) Remove(code string) bool {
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

func (m *MemoryCurbsideRollupStore) List() []*CurbsideRollup {
	out := []*CurbsideRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideRollupStore() CurbsideRollupStore {
	return &MemoryCurbsideRollupStore{Items: map[string]*CurbsideRollup{}, Order: []string{}}
}

// CachedCurbsideRollupStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideRollupStore struct {
	Inner  CurbsideRollupStore
	Cache  *cache.TTLCache[*CurbsideRollup]
	Hits   int
	Misses int
}

var _ CurbsideRollupStore = (*CachedCurbsideRollupStore)(nil)

func (c *CachedCurbsideRollupStore) Find(code string) (*CurbsideRollup, bool) {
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

func (c *CachedCurbsideRollupStore) Save(item *CurbsideRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideRollupStore) List() []*CurbsideRollup {
	return c.Inner.List()
}

func NewCachedCurbsideRollupStore(inner CurbsideRollupStore, ttl int, clockValue clock.Clock) CurbsideRollupStore {
	return &CachedCurbsideRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideRollupQuery selects curbside rollups. Empty fields match all.
type CurbsideRollupQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CurbsideRollupQuery) Matches(item *CurbsideRollup) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideRollupQuery) Apply(items []*CurbsideRollup) []*CurbsideRollup {
	matched := collections.Filter(items, func(candidate *CurbsideRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideRollups(store CurbsideRollupStore, query *CurbsideRollupQuery) []*CurbsideRollup {
	return query.Apply(store.List())
}

// CurbsideRollupFactor is one step of the curbside rollup calculation.
type CurbsideRollupFactor interface {
	Describe() string
	Adjust(item *CurbsideRollup, value float64) float64
}

type MinimumCurbsideRollupAdjuster struct {
	Minimum float64
}

var _ CurbsideRollupFactor = (*MinimumCurbsideRollupAdjuster)(nil)

func (m *MinimumCurbsideRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideRollupAdjuster) Adjust(item *CurbsideRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredCurbsideRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideRollupFactor = (*TieredCurbsideRollupAdjuster)(nil)

func (tcra *TieredCurbsideRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcra.Bounds))
}

func (tcra *TieredCurbsideRollupAdjuster) Adjust(item *CurbsideRollup, value float64) float64 {
	for index := range len(tcra.Bounds) {
		if value <= tcra.Bounds[index] && index < len(tcra.Rates) {
			return value * tcra.Rates[index]
		}
	}
	return value
}

type TitleCurbsideRollupAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideRollupFactor = (*TitleCurbsideRollupAdjuster)(nil)

func (tcra *TitleCurbsideRollupAdjuster) Describe() string {
	return "by title"
}

func (tcra *TitleCurbsideRollupAdjuster) Adjust(item *CurbsideRollup, value float64) float64 {
	factor, ok := tcra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CurbsideRollupEngine runs the curbside rollup steps in order and keeps a trace of each.
type CurbsideRollupEngine struct {
	Steps   []CurbsideRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideRollupEngine) Price(item *CurbsideRollup) float64 {
	current := item.WeightedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideRollupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideRollupEngine) EvaluateAll(items []*CurbsideRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCurbsideRollupEngine() *CurbsideRollupEngine {
	return &CurbsideRollupEngine{
		Steps: []CurbsideRollupFactor{
			&MinimumCurbsideRollupAdjuster{Minimum: 49.1},
			&TieredCurbsideRollupAdjuster{
				Bounds: []float64{838.0, 2582.0, 6410.0, 6494.0},
				Rates:  []float64{1.03, 1.09, 0.87, 1.15},
			},
			&TitleCurbsideRollupAdjuster{Factors: map[string]float64{"retail": 0.95}},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 77522.2,
	}
}

func CurbsideRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeCurbsideRollup runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideRollup() int {
	policy := retry.DefaultPolicy("curbside-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
