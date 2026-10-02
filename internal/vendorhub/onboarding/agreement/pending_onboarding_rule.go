package agreement

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingOnboardingRuleStatus where a pending onboarding rule is in its life cycle.
type PendingOnboardingRuleStatus string

const (
	PendingOnboardingRuleStatusIdle     PendingOnboardingRuleStatus = "idle"
	PendingOnboardingRuleStatusWarming  PendingOnboardingRuleStatus = "warming"
	PendingOnboardingRuleStatusReady    PendingOnboardingRuleStatus = "ready"
	PendingOnboardingRuleStatusDraining PendingOnboardingRuleStatus = "draining"
	PendingOnboardingRuleStatusStopped  PendingOnboardingRuleStatus = "stopped"
)

// PendingOnboardingRule is the record of a pending onboarding rule and its current status.
type PendingOnboardingRule struct {
	Code      string
	Title     string
	GraceDays int
	TaxCode   string
	Retries   int
	Rate      float64
	Status    PendingOnboardingRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingOnboardingRule) IsTerminal() bool {
	switch p.Status {
	case PendingOnboardingRuleStatusStopped:
		return true
	}
	return false
}

func (p *PendingOnboardingRule) CanMoveTo(next PendingOnboardingRuleStatus) bool {
	switch p.Status {
	case PendingOnboardingRuleStatusIdle:
		switch next {
		case PendingOnboardingRuleStatusWarming, PendingOnboardingRuleStatusReady:
			return true
		}
		return false
	case PendingOnboardingRuleStatusWarming:
		switch next {
		case PendingOnboardingRuleStatusReady:
			return true
		}
		return false
	case PendingOnboardingRuleStatusReady:
		switch next {
		case PendingOnboardingRuleStatusDraining:
			return true
		}
		return false
	case PendingOnboardingRuleStatusDraining:
		return next == PendingOnboardingRuleStatusStopped
	}
	return false
}

func (p *PendingOnboardingRule) MoveTo(next PendingOnboardingRuleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending onboarding rule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingOnboardingRule) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PendingOnboardingRule) NetLoad() float64 {
	return math.Round(float64(p.Retries)*p.Rate*100) / 100
}

func (p *PendingOnboardingRule) Copy() *PendingOnboardingRule {
	return &PendingOnboardingRule{
		Code:      p.Code,
		Title:     p.Title,
		GraceDays: p.GraceDays,
		TaxCode:   p.TaxCode,
		Retries:   p.Retries,
		Rate:      p.Rate,
		Status:    p.Status,
	}
}

func (p *PendingOnboardingRule) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingOnboardingRule starts a pending onboarding rule in status idle.
func NewPendingOnboardingRule(code string, title string) *PendingOnboardingRule {
	return &PendingOnboardingRule{
		Code:      code,
		Title:     title,
		GraceDays: 0,
		TaxCode:   "",
		Retries:   0,
		Rate:      0.0,
		Status:    PendingOnboardingRuleStatusIdle,
	}
}

// PendingOnboardingRuleStore keeps pending onboarding rules by code.
type PendingOnboardingRuleStore interface {
	Find(code string) (*PendingOnboardingRule, bool)
	Save(item *PendingOnboardingRule)
	Remove(code string) bool
	List() []*PendingOnboardingRule
}

// MemoryPendingOnboardingRuleStore keeps records in memory, in the order they were first saved.
type MemoryPendingOnboardingRuleStore struct {
	Items map[string]*PendingOnboardingRule
	Order []string
}

var _ PendingOnboardingRuleStore = (*MemoryPendingOnboardingRuleStore)(nil)

func (m *MemoryPendingOnboardingRuleStore) Find(code string) (*PendingOnboardingRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingOnboardingRuleStore) Save(item *PendingOnboardingRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingOnboardingRuleStore) Remove(code string) bool {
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

func (m *MemoryPendingOnboardingRuleStore) List() []*PendingOnboardingRule {
	out := []*PendingOnboardingRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingOnboardingRuleStore() PendingOnboardingRuleStore {
	return &MemoryPendingOnboardingRuleStore{Items: map[string]*PendingOnboardingRule{}, Order: []string{}}
}

// CachedPendingOnboardingRuleStore serves reads from a short-lived cache in front of another store.
type CachedPendingOnboardingRuleStore struct {
	Inner  PendingOnboardingRuleStore
	Cache  *cache.TTLCache[*PendingOnboardingRule]
	Hits   int
	Misses int
}

var _ PendingOnboardingRuleStore = (*CachedPendingOnboardingRuleStore)(nil)

func (c *CachedPendingOnboardingRuleStore) Find(code string) (*PendingOnboardingRule, bool) {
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

func (c *CachedPendingOnboardingRuleStore) Save(item *PendingOnboardingRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingOnboardingRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingOnboardingRuleStore) List() []*PendingOnboardingRule {
	return c.Inner.List()
}

func NewCachedPendingOnboardingRuleStore(inner PendingOnboardingRuleStore, ttl int, clockValue clock.Clock) PendingOnboardingRuleStore {
	return &CachedPendingOnboardingRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingOnboardingRule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingOnboardingRuleQuery selects pending onboarding rules. Empty fields match all.
type PendingOnboardingRuleQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PendingOnboardingRuleQuery) Matches(item *PendingOnboardingRule) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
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

func (p *PendingOnboardingRuleQuery) Apply(items []*PendingOnboardingRule) []*PendingOnboardingRule {
	matched := collections.Filter(items, func(candidate *PendingOnboardingRule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingOnboardingRules(store PendingOnboardingRuleStore, query *PendingOnboardingRuleQuery) []*PendingOnboardingRule {
	return query.Apply(store.List())
}

// PendingOnboardingRuleAdjuster is one step of the pending onboarding rule calculation.
type PendingOnboardingRuleAdjuster interface {
	Describe() string
	Adjust(item *PendingOnboardingRule, value float64) float64
}

type CapPendingOnboardingRuleAdjuster struct {
	Cap float64
}

var _ PendingOnboardingRuleAdjuster = (*CapPendingOnboardingRuleAdjuster)(nil)

func (c *CapPendingOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingOnboardingRuleAdjuster) Adjust(item *PendingOnboardingRule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPendingOnboardingRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingOnboardingRuleAdjuster = (*TieredPendingOnboardingRuleAdjuster)(nil)

func (tpora *TieredPendingOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpora.Bounds))
}

func (tpora *TieredPendingOnboardingRuleAdjuster) Adjust(item *PendingOnboardingRule, value float64) float64 {
	for index := range len(tpora.Bounds) {
		if value <= tpora.Bounds[index] && index < len(tpora.Rates) {
			return value * tpora.Rates[index]
		}
	}
	return value
}

type MinimumPendingOnboardingRuleAdjuster struct {
	Minimum float64
}

var _ PendingOnboardingRuleAdjuster = (*MinimumPendingOnboardingRuleAdjuster)(nil)

func (m *MinimumPendingOnboardingRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingOnboardingRuleAdjuster) Adjust(item *PendingOnboardingRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingOnboardingRuleEngine runs the pending onboarding rule steps in order and keeps a trace of each.
type PendingOnboardingRuleEngine struct {
	Steps   []PendingOnboardingRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingOnboardingRuleEngine) Evaluate(item *PendingOnboardingRule) float64 {
	current := item.NetLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PendingOnboardingRuleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingOnboardingRuleEngine) EvaluateAll(items []*PendingOnboardingRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingOnboardingRuleEngine() *PendingOnboardingRuleEngine {
	return &PendingOnboardingRuleEngine{
		Steps: []PendingOnboardingRuleAdjuster{
			&CapPendingOnboardingRuleAdjuster{Cap: 31473.0},
			&TieredPendingOnboardingRuleAdjuster{
				Bounds: []float64{6455.0, 9035.0},
				Rates:  []float64{0.86, 0.92},
			},
			&MinimumPendingOnboardingRuleAdjuster{Minimum: 5.3},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 39868.1,
	}
}

func PendingOnboardingRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPendingOnboardingRule names the band a pending onboarding rule score falls in.
func ClassifyPendingOnboardingRule(score float64) string {
	if score < 39.4 {
		return "watch"
	}
	if score < 68.3 {
		return "medium"
	}
	if score < 72.3 {
		return "critical"
	}
	if score < 86.6 {
		return "low"
	}
	return "ok"
}

// NormalizePendingOnboardingRuleCode puts a pending onboarding rule code in its canonical POR- form.
func NormalizePendingOnboardingRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "POR-") {
		return clean
	}
	return fmt.Sprintf("POR-%v", strings.ReplaceAll(clean, " ", "-"))
}
