// Package tier holds the click reserve tier records of omnichannel's click reserve work, and the rules,
// stores, and calculations around them.
package tier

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

// ClickReserveTierStatus where a click reserve tier is in its life cycle.
type ClickReserveTierStatus string

const (
	ClickReserveTierStatusCreated   ClickReserveTierStatus = "created"
	ClickReserveTierStatusValidated ClickReserveTierStatus = "validated"
	ClickReserveTierStatusPublished ClickReserveTierStatus = "published"
	ClickReserveTierStatusRetired   ClickReserveTierStatus = "retired"
)

// ClickReserveTier is one click reserve tier, with what the planners need to act on it.
type ClickReserveTier struct {
	Code      string
	Label     string
	Weight    float64
	Currency  string
	ExpiresAt int
	Country   string
	Margin    float64
	Channel   string
	OwnerID   string
	Status    ClickReserveTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveTier) IsTerminal() bool {
	switch c.Status {
	case ClickReserveTierStatusRetired:
		return true
	}
	return false
}

func (c *ClickReserveTier) CanMoveTo(next ClickReserveTierStatus) bool {
	switch c.Status {
	case ClickReserveTierStatusCreated:
		return next == ClickReserveTierStatusPublished
	case ClickReserveTierStatusValidated:
		return next == ClickReserveTierStatusPublished || next == ClickReserveTierStatusRetired
	case ClickReserveTierStatusPublished:
		switch next {
		case ClickReserveTierStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveTier) MoveTo(next ClickReserveTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveTier) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ClickReserveTier) AdjustedValue() float64 {
	return math.Round(c.Weight*c.Margin*100) / 100
}

func (c *ClickReserveTier) Copy() *ClickReserveTier {
	return &ClickReserveTier{
		Code:      c.Code,
		Label:     c.Label,
		Weight:    c.Weight,
		Currency:  c.Currency,
		ExpiresAt: c.ExpiresAt,
		Country:   c.Country,
		Margin:    c.Margin,
		Channel:   c.Channel,
		OwnerID:   c.OwnerID,
		Status:    c.Status,
	}
}

func (c *ClickReserveTier) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewClickReserveTier starts a click reserve tier in status created.
func NewClickReserveTier(code string, label string) *ClickReserveTier {
	return &ClickReserveTier{
		Code:      code,
		Label:     label,
		Weight:    0.0,
		Currency:  "",
		ExpiresAt: 0,
		Country:   "",
		Margin:    0.0,
		Channel:   "",
		OwnerID:   "",
		Status:    ClickReserveTierStatusCreated,
	}
}

// ClickReserveTierRule is a rule a click reserve tier must pass. Check returns its problems, or none.
type ClickReserveTierRule interface {
	Check(item *ClickReserveTier) []string
}

type ClickReserveTierAllowedCountryRule struct {
	Allowed []string
}

var _ ClickReserveTierRule = (*ClickReserveTierAllowedCountryRule)(nil)

func (c *ClickReserveTierAllowedCountryRule) Check(item *ClickReserveTier) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is duplicated", item.Country)}
	}
	return []string{}
}

type ClickReserveTierCountryLengthRule struct {
	MaxLength int
}

var _ ClickReserveTierRule = (*ClickReserveTierCountryLengthRule)(nil)

func (c *ClickReserveTierCountryLengthRule) Check(item *ClickReserveTier) []string {
	size := len(item.Country)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveTierWeightRangeRule struct {
	Min float64
	Max float64
}

var _ ClickReserveTierRule = (*ClickReserveTierWeightRangeRule)(nil)

func (c *ClickReserveTierWeightRangeRule) Check(item *ClickReserveTier) []string {
	value := item.Weight
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ClickReserveTierValidator runs every rule of a click reserve tier.
type ClickReserveTierValidator struct {
	Rules []ClickReserveTierRule
}

func (c *ClickReserveTierValidator) Validate(item *ClickReserveTier) []string {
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

func (c *ClickReserveTierValidator) RequireValid(item *ClickReserveTier) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveTierValidator) ValidateAll(items []*ClickReserveTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveTierValidator() *ClickReserveTierValidator {
	return &ClickReserveTierValidator{
		Rules: []ClickReserveTierRule{
			&ClickReserveTierAllowedCountryRule{Allowed: []string{"default", "scheduled", "global"}},
			&ClickReserveTierCountryLengthRule{MaxLength: 16},
			&ClickReserveTierWeightRangeRule{Min: 0.6, Max: 760.1},
		},
	}
}

// ClickReserveTierStore keeps click reserve tiers by code.
type ClickReserveTierStore interface {
	Find(code string) (*ClickReserveTier, bool)
	Save(item *ClickReserveTier)
	Remove(code string) bool
	List() []*ClickReserveTier
}

// MemoryClickReserveTierStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveTierStore struct {
	Items map[string]*ClickReserveTier
	Order []string
}

var _ ClickReserveTierStore = (*MemoryClickReserveTierStore)(nil)

func (m *MemoryClickReserveTierStore) Find(code string) (*ClickReserveTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveTierStore) Save(item *ClickReserveTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveTierStore) Remove(code string) bool {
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

func (m *MemoryClickReserveTierStore) List() []*ClickReserveTier {
	out := []*ClickReserveTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveTierStore() ClickReserveTierStore {
	return &MemoryClickReserveTierStore{Items: map[string]*ClickReserveTier{}, Order: []string{}}
}

// CachedClickReserveTierStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveTierStore struct {
	Inner  ClickReserveTierStore
	Cache  *cache.TTLCache[*ClickReserveTier]
	Hits   int
	Misses int
}

var _ ClickReserveTierStore = (*CachedClickReserveTierStore)(nil)

func (c *CachedClickReserveTierStore) Find(code string) (*ClickReserveTier, bool) {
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

func (c *CachedClickReserveTierStore) Save(item *ClickReserveTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveTierStore) List() []*ClickReserveTier {
	return c.Inner.List()
}

func NewCachedClickReserveTierStore(inner ClickReserveTierStore, ttl int, clockValue clock.Clock) ClickReserveTierStore {
	return &CachedClickReserveTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveTierQuery selects click reserve tiers. Empty fields match all.
type ClickReserveTierQuery struct {
	Country   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *ClickReserveTierQuery) Matches(item *ClickReserveTier) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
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

func (c *ClickReserveTierQuery) Apply(items []*ClickReserveTier) []*ClickReserveTier {
	matched := collections.Filter(items, func(candidate *ClickReserveTier) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveTiers(store ClickReserveTierStore, query *ClickReserveTierQuery) []*ClickReserveTier {
	return query.Apply(store.List())
}

// ClickReserveTierModifier is one step of the click reserve tier calculation.
type ClickReserveTierModifier interface {
	Describe() string
	Adjust(item *ClickReserveTier, value float64) float64
}

type MinimumClickReserveTierAdjuster struct {
	Minimum float64
}

var _ ClickReserveTierModifier = (*MinimumClickReserveTierAdjuster)(nil)

func (m *MinimumClickReserveTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveTierAdjuster) Adjust(item *ClickReserveTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ClickReserveTierExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveTierModifier = (*ClickReserveTierExpiresAtOffsetAdjuster)(nil)

func (c *ClickReserveTierExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", c.Weight)
}

func (c *ClickReserveTierExpiresAtOffsetAdjuster) Adjust(item *ClickReserveTier, value float64) float64 {
	return value + float64(item.ExpiresAt)*c.Weight
}

type PercentClickReserveTierAdjuster struct {
	Percent float64
}

var _ ClickReserveTierModifier = (*PercentClickReserveTierAdjuster)(nil)

func (p *PercentClickReserveTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveTierAdjuster) Adjust(item *ClickReserveTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredClickReserveTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveTierModifier = (*TieredClickReserveTierAdjuster)(nil)

func (tcrta *TieredClickReserveTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrta.Bounds))
}

func (tcrta *TieredClickReserveTierAdjuster) Adjust(item *ClickReserveTier, value float64) float64 {
	for index := range len(tcrta.Bounds) {
		if value <= tcrta.Bounds[index] && index < len(tcrta.Rates) {
			return value * tcrta.Rates[index]
		}
	}
	return value
}

type RoundingClickReserveTierAdjuster struct {
	Step float64
}

var _ ClickReserveTierModifier = (*RoundingClickReserveTierAdjuster)(nil)

func (r *RoundingClickReserveTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveTierAdjuster) Adjust(item *ClickReserveTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapClickReserveTierAdjuster struct {
	Cap float64
}

var _ ClickReserveTierModifier = (*CapClickReserveTierAdjuster)(nil)

func (c *CapClickReserveTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveTierAdjuster) Adjust(item *ClickReserveTier, value float64) float64 {
	return min(value, c.Cap)
}

// ClickReserveTierEngine runs the click reserve tier steps in order and keeps a trace of each.
type ClickReserveTierEngine struct {
	Steps   []ClickReserveTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveTierEngine) Run(item *ClickReserveTier) float64 {
	current := item.AdjustedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClickReserveTierEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveTierEngine) EvaluateAll(items []*ClickReserveTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClickReserveTierEngine() *ClickReserveTierEngine {
	return &ClickReserveTierEngine{
		Steps: []ClickReserveTierModifier{
			&MinimumClickReserveTierAdjuster{Minimum: 39.4},
			&ClickReserveTierExpiresAtOffsetAdjuster{Weight: 1.87},
			&PercentClickReserveTierAdjuster{Percent: 22.5},
			&TieredClickReserveTierAdjuster{
				Bounds: []float64{5047.0, 7413.0, 7901.0, 9145.0},
				Rates:  []float64{0.96, 1.1, 0.89, 0.9},
			},
			&RoundingClickReserveTierAdjuster{Step: 5.0},
			&CapClickReserveTierAdjuster{Cap: 14659.0},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 24998.0,
	}
}

// ClickReserveTierReport totals of click reserve tiers by country.
type ClickReserveTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveTierReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClickReserveTierReport(title string, items []*ClickReserveTier, clockValue clock.Clock) *ClickReserveTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ClickReserveTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeClickReserveTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyClickReserveTier names the band a click reserve tier score falls in.
func ClassifyClickReserveTier(score float64) string {
	if score < 55.1 {
		return "critical"
	}
	if score < 64.6 {
		return "minimal"
	}
	return "low"
}
