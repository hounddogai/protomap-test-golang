package digest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanForecastStatus where a promo plan forecast is in its life cycle.
type PromoPlanForecastStatus string

const (
	PromoPlanForecastStatusDraft     PromoPlanForecastStatus = "draft"
	PromoPlanForecastStatusPending   PromoPlanForecastStatus = "pending"
	PromoPlanForecastStatusActive    PromoPlanForecastStatus = "active"
	PromoPlanForecastStatusSuspended PromoPlanForecastStatus = "suspended"
	PromoPlanForecastStatusClosed    PromoPlanForecastStatus = "closed"
)

// PromoPlanForecast is the record of a promo plan forecast and its current status.
type PromoPlanForecast struct {
	Code      string
	Name      string
	Channel   string
	Tags      []string
	EndsAt    int
	UpdatedAt int
	StoreID   string
	Priority  int
	Status    PromoPlanForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanForecast) IsTerminal() bool {
	switch p.Status {
	case PromoPlanForecastStatusClosed:
		return true
	}
	return false
}

func (p *PromoPlanForecast) CanMoveTo(next PromoPlanForecastStatus) bool {
	switch p.Status {
	case PromoPlanForecastStatusDraft:
		switch next {
		case PromoPlanForecastStatusClosed:
			return true
		}
		return false
	case PromoPlanForecastStatusPending:
		return next == PromoPlanForecastStatusSuspended
	case PromoPlanForecastStatusActive:
		return next == PromoPlanForecastStatusSuspended || next == PromoPlanForecastStatusClosed
	case PromoPlanForecastStatusSuspended:
		switch next {
		case PromoPlanForecastStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanForecast) MoveTo(next PromoPlanForecastStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan forecast %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanForecast) Label() string {
	return fmt.Sprintf("%v %v", "promo plan forecast", p.Code)
}

func (p *PromoPlanForecast) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PromoPlanForecast) WeightedTotal() float64 {
	return math.Round((float64(p.UpdatedAt)+float64(p.EndsAt))*100) / 100
}

func (p *PromoPlanForecast) Copy() *PromoPlanForecast {
	return &PromoPlanForecast{
		Code:      p.Code,
		Name:      p.Name,
		Channel:   p.Channel,
		Tags:      p.Tags,
		EndsAt:    p.EndsAt,
		UpdatedAt: p.UpdatedAt,
		StoreID:   p.StoreID,
		Priority:  p.Priority,
		Status:    p.Status,
	}
}

func (p *PromoPlanForecast) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPromoPlanForecast starts a promo plan forecast in status draft.
func NewPromoPlanForecast(code string, name string) *PromoPlanForecast {
	return &PromoPlanForecast{
		Code:      code,
		Name:      name,
		Channel:   "",
		Tags:      []string{},
		EndsAt:    0,
		UpdatedAt: 0,
		StoreID:   "",
		Priority:  0,
		Status:    PromoPlanForecastStatusDraft,
	}
}

// PromoPlanForecastRule is a rule a promo plan forecast must pass. Check returns its problems, or none.
type PromoPlanForecastRule interface {
	Check(item *PromoPlanForecast) []string
}

type PromoPlanForecastUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanForecastRule = (*PromoPlanForecastUpdatedAtRangeRule)(nil)

func (p *PromoPlanForecastUpdatedAtRangeRule) Check(item *PromoPlanForecast) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanForecastChannelLengthRule struct {
	MaxLength int
}

var _ PromoPlanForecastRule = (*PromoPlanForecastChannelLengthRule)(nil)

func (p *PromoPlanForecastChannelLengthRule) Check(item *PromoPlanForecast) []string {
	size := len(item.Channel)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanForecastNameLengthRule struct {
	MaxLength int
}

var _ PromoPlanForecastRule = (*PromoPlanForecastNameLengthRule)(nil)

func (p *PromoPlanForecastNameLengthRule) Check(item *PromoPlanForecast) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanForecastRequiredStoreIDRule struct {
	Message string
}

var _ PromoPlanForecastRule = (*PromoPlanForecastRequiredStoreIDRule)(nil)

func (p *PromoPlanForecastRequiredStoreIDRule) Check(item *PromoPlanForecast) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanForecastValidator runs every rule of a promo plan forecast.
type PromoPlanForecastValidator struct {
	Rules []PromoPlanForecastRule
}

func (p *PromoPlanForecastValidator) Validate(item *PromoPlanForecast) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PromoPlanForecastValidator) RequireValid(item *PromoPlanForecast) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanForecastValidator) ValidateAll(items []*PromoPlanForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanForecastValidator() *PromoPlanForecastValidator {
	return &PromoPlanForecastValidator{
		Rules: []PromoPlanForecastRule{
			&PromoPlanForecastUpdatedAtRangeRule{Min: 80, Max: 120},
			&PromoPlanForecastChannelLengthRule{MaxLength: 255},
			&PromoPlanForecastNameLengthRule{MaxLength: 255},
			&PromoPlanForecastRequiredStoreIDRule{Message: "promo plan forecast needs a value"},
		},
	}
}

// PromoPlanForecastStore keeps promo plan forecasts by code.
type PromoPlanForecastStore interface {
	Find(code string) (*PromoPlanForecast, bool)
	Save(item *PromoPlanForecast)
	Remove(code string) bool
	List() []*PromoPlanForecast
}

// MemoryPromoPlanForecastStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanForecastStore struct {
	Items map[string]*PromoPlanForecast
	Order []string
}

var _ PromoPlanForecastStore = (*MemoryPromoPlanForecastStore)(nil)

func (m *MemoryPromoPlanForecastStore) Find(code string) (*PromoPlanForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanForecastStore) Save(item *PromoPlanForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanForecastStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanForecastStore) List() []*PromoPlanForecast {
	out := []*PromoPlanForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanForecastStore() PromoPlanForecastStore {
	return &MemoryPromoPlanForecastStore{Items: map[string]*PromoPlanForecast{}, Order: []string{}}
}

// CachedPromoPlanForecastStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanForecastStore struct {
	Inner  PromoPlanForecastStore
	Cache  *cache.TTLCache[*PromoPlanForecast]
	Hits   int
	Misses int
}

var _ PromoPlanForecastStore = (*CachedPromoPlanForecastStore)(nil)

func (c *CachedPromoPlanForecastStore) Find(code string) (*PromoPlanForecast, bool) {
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

func (c *CachedPromoPlanForecastStore) Save(item *PromoPlanForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanForecastStore) List() []*PromoPlanForecast {
	return c.Inner.List()
}

func NewCachedPromoPlanForecastStore(inner PromoPlanForecastStore, ttl int, clockValue clock.Clock) PromoPlanForecastStore {
	return &CachedPromoPlanForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanForecastQuery selects promo plan forecasts. Empty fields match all.
type PromoPlanForecastQuery struct {
	Channel      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (p *PromoPlanForecastQuery) Matches(item *PromoPlanForecast) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.UpdatedAt < p.MinUpdatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanForecastQuery) Apply(items []*PromoPlanForecast) []*PromoPlanForecast {
	matched := collections.Filter(items, func(candidate *PromoPlanForecast) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanForecasts(store PromoPlanForecastStore, query *PromoPlanForecastQuery) []*PromoPlanForecast {
	return query.Apply(store.List())
}

// PromoPlanForecastFactor is one step of the promo plan forecast calculation.
type PromoPlanForecastFactor interface {
	Describe() string
	Adjust(item *PromoPlanForecast, value float64) float64
}

type TieredPromoPlanForecastAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanForecastFactor = (*TieredPromoPlanForecastAdjuster)(nil)

func (tppfa *TieredPromoPlanForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppfa.Bounds))
}

func (tppfa *TieredPromoPlanForecastAdjuster) Adjust(item *PromoPlanForecast, value float64) float64 {
	for index := range len(tppfa.Bounds) {
		if value <= tppfa.Bounds[index] && index < len(tppfa.Rates) {
			return value * tppfa.Rates[index]
		}
	}
	return value
}

type MinimumPromoPlanForecastAdjuster struct {
	Minimum float64
}

var _ PromoPlanForecastFactor = (*MinimumPromoPlanForecastAdjuster)(nil)

func (m *MinimumPromoPlanForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanForecastAdjuster) Adjust(item *PromoPlanForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PromoPlanForecastPriorityOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanForecastFactor = (*PromoPlanForecastPriorityOffsetAdjuster)(nil)

func (p *PromoPlanForecastPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", p.Weight)
}

func (p *PromoPlanForecastPriorityOffsetAdjuster) Adjust(item *PromoPlanForecast, value float64) float64 {
	return value + float64(item.Priority)*p.Weight
}

// PromoPlanForecastEngine runs the promo plan forecast steps in order and keeps a trace of each.
type PromoPlanForecastEngine struct {
	Steps   []PromoPlanForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanForecastEngine) Run(item *PromoPlanForecast) float64 {
	current := item.WeightedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PromoPlanForecastEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanForecastEngine) EvaluateAll(items []*PromoPlanForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPromoPlanForecastEngine() *PromoPlanForecastEngine {
	return &PromoPlanForecastEngine{
		Steps: []PromoPlanForecastFactor{
			&TieredPromoPlanForecastAdjuster{
				Bounds: []float64{1159.0, 3686.0, 8580.0},
				Rates:  []float64{0.84, 0.98, 1.1},
			},
			&MinimumPromoPlanForecastAdjuster{Minimum: 0.0},
			&PromoPlanForecastPriorityOffsetAdjuster{Weight: 1.67},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 58204.5,
	}
}

func PromoPlanForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func PromoPlanForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPromoPlanForecast names the band a promo plan forecast score falls in.
func ClassifyPromoPlanForecast(score float64) string {
	if score < 21.3 {
		return "minimal"
	}
	if score < 84.6 {
		return "ok"
	}
	return "critical"
}

func MergePromoPlanForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
