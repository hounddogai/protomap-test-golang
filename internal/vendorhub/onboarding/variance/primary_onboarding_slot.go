package variance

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

// PrimaryOnboardingSlotStatus where a primary onboarding slot is in its life cycle.
type PrimaryOnboardingSlotStatus string

const (
	PrimaryOnboardingSlotStatusCreated   PrimaryOnboardingSlotStatus = "created"
	PrimaryOnboardingSlotStatusValidated PrimaryOnboardingSlotStatus = "validated"
	PrimaryOnboardingSlotStatusPublished PrimaryOnboardingSlotStatus = "published"
	PrimaryOnboardingSlotStatusRetired   PrimaryOnboardingSlotStatus = "retired"
)

// PrimaryOnboardingSlot is a primary onboarding slot as the onboarding team keeps it.
type PrimaryOnboardingSlot struct {
	Code            string
	Name            string
	Country         string
	Locale          string
	DurationMinutes int
	Capacity        int
	Timezone        string
	Amount          float64
	Attempts        int
	Status          PrimaryOnboardingSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryOnboardingSlot) IsTerminal() bool {
	switch p.Status {
	case PrimaryOnboardingSlotStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryOnboardingSlot) CanMoveTo(next PrimaryOnboardingSlotStatus) bool {
	switch p.Status {
	case PrimaryOnboardingSlotStatusCreated:
		return next == PrimaryOnboardingSlotStatusPublished
	case PrimaryOnboardingSlotStatusValidated:
		switch next {
		case PrimaryOnboardingSlotStatusPublished:
			return true
		}
		return false
	case PrimaryOnboardingSlotStatusPublished:
		switch next {
		case PrimaryOnboardingSlotStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryOnboardingSlot) MoveTo(next PrimaryOnboardingSlotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary onboarding slot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryOnboardingSlot) Label() string {
	return fmt.Sprintf("%v %v", "primary onboarding slot", p.Code)
}

func (p *PrimaryOnboardingSlot) EffectiveLoad() float64 {
	return math.Round((float64(p.DurationMinutes)+float64(p.Attempts))*100) / 100
}

func (p *PrimaryOnboardingSlot) Copy() *PrimaryOnboardingSlot {
	return &PrimaryOnboardingSlot{
		Code:            p.Code,
		Name:            p.Name,
		Country:         p.Country,
		Locale:          p.Locale,
		DurationMinutes: p.DurationMinutes,
		Capacity:        p.Capacity,
		Timezone:        p.Timezone,
		Amount:          p.Amount,
		Attempts:        p.Attempts,
		Status:          p.Status,
	}
}

func (p *PrimaryOnboardingSlot) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPrimaryOnboardingSlot starts a primary onboarding slot in status created.
func NewPrimaryOnboardingSlot(code string, name string) *PrimaryOnboardingSlot {
	return &PrimaryOnboardingSlot{
		Code:            code,
		Name:            name,
		Country:         "",
		Locale:          "",
		DurationMinutes: 0,
		Capacity:        0,
		Timezone:        "",
		Amount:          0.0,
		Attempts:        0,
		Status:          PrimaryOnboardingSlotStatusCreated,
	}
}

// PrimaryOnboardingSlotRule is a rule a primary onboarding slot must pass. Check returns its problems, or
// none.
type PrimaryOnboardingSlotRule interface {
	Check(item *PrimaryOnboardingSlot) []string
}

type PrimaryOnboardingSlotRequiredNameRule struct {
	Message string
}

var _ PrimaryOnboardingSlotRule = (*PrimaryOnboardingSlotRequiredNameRule)(nil)

func (p *PrimaryOnboardingSlotRequiredNameRule) Check(item *PrimaryOnboardingSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryOnboardingSlotDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PrimaryOnboardingSlotRule = (*PrimaryOnboardingSlotDurationMinutesRangeRule)(nil)

func (p *PrimaryOnboardingSlotDurationMinutesRangeRule) Check(item *PrimaryOnboardingSlot) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryOnboardingSlotCapacityRangeRule struct {
	Min int
	Max int
}

var _ PrimaryOnboardingSlotRule = (*PrimaryOnboardingSlotCapacityRangeRule)(nil)

func (p *PrimaryOnboardingSlotCapacityRangeRule) Check(item *PrimaryOnboardingSlot) []string {
	value := item.Capacity
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, p.Max))
	}
	return problems
}

// PrimaryOnboardingSlotValidator runs every rule of a primary onboarding slot.
type PrimaryOnboardingSlotValidator struct {
	Rules []PrimaryOnboardingSlotRule
}

func (p *PrimaryOnboardingSlotValidator) Validate(item *PrimaryOnboardingSlot) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryOnboardingSlotValidator) RequireValid(item *PrimaryOnboardingSlot) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryOnboardingSlotValidator) ValidateAll(items []*PrimaryOnboardingSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryOnboardingSlotValidator() *PrimaryOnboardingSlotValidator {
	return &PrimaryOnboardingSlotValidator{
		Rules: []PrimaryOnboardingSlotRule{
			&PrimaryOnboardingSlotRequiredNameRule{Message: "primary onboarding slot needs a value"},
			&PrimaryOnboardingSlotDurationMinutesRangeRule{Min: 16, Max: 80},
			&PrimaryOnboardingSlotCapacityRangeRule{Min: 64, Max: 3600},
		},
	}
}

// PrimaryOnboardingSlotStore keeps primary onboarding slots by code.
type PrimaryOnboardingSlotStore interface {
	Find(code string) (*PrimaryOnboardingSlot, bool)
	Save(item *PrimaryOnboardingSlot)
	Remove(code string) bool
	List() []*PrimaryOnboardingSlot
}

// MemoryPrimaryOnboardingSlotStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryOnboardingSlotStore struct {
	Items map[string]*PrimaryOnboardingSlot
	Order []string
}

var _ PrimaryOnboardingSlotStore = (*MemoryPrimaryOnboardingSlotStore)(nil)

func (m *MemoryPrimaryOnboardingSlotStore) Find(code string) (*PrimaryOnboardingSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryOnboardingSlotStore) Save(item *PrimaryOnboardingSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryOnboardingSlotStore) Remove(code string) bool {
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

func (m *MemoryPrimaryOnboardingSlotStore) List() []*PrimaryOnboardingSlot {
	out := []*PrimaryOnboardingSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryOnboardingSlotStore() PrimaryOnboardingSlotStore {
	return &MemoryPrimaryOnboardingSlotStore{Items: map[string]*PrimaryOnboardingSlot{}, Order: []string{}}
}

// CachedPrimaryOnboardingSlotStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryOnboardingSlotStore struct {
	Inner  PrimaryOnboardingSlotStore
	Cache  *cache.TTLCache[*PrimaryOnboardingSlot]
	Hits   int
	Misses int
}

var _ PrimaryOnboardingSlotStore = (*CachedPrimaryOnboardingSlotStore)(nil)

func (c *CachedPrimaryOnboardingSlotStore) Find(code string) (*PrimaryOnboardingSlot, bool) {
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

func (c *CachedPrimaryOnboardingSlotStore) Save(item *PrimaryOnboardingSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryOnboardingSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryOnboardingSlotStore) List() []*PrimaryOnboardingSlot {
	return c.Inner.List()
}

func NewCachedPrimaryOnboardingSlotStore(inner PrimaryOnboardingSlotStore, ttl int, clockValue clock.Clock) PrimaryOnboardingSlotStore {
	return &CachedPrimaryOnboardingSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryOnboardingSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryOnboardingSlotQuery selects primary onboarding slots. Empty fields match all.
type PrimaryOnboardingSlotQuery struct {
	Country            string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (p *PrimaryOnboardingSlotQuery) Matches(item *PrimaryOnboardingSlot) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.DurationMinutes < p.MinDurationMinutes {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryOnboardingSlotQuery) Apply(items []*PrimaryOnboardingSlot) []*PrimaryOnboardingSlot {
	matched := collections.Filter(items, func(candidate *PrimaryOnboardingSlot) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryOnboardingSlots(store PrimaryOnboardingSlotStore, query *PrimaryOnboardingSlotQuery) []*PrimaryOnboardingSlot {
	return query.Apply(store.List())
}

// PrimaryOnboardingSlotStep is one step of the primary onboarding slot calculation.
type PrimaryOnboardingSlotStep interface {
	Describe() string
	Adjust(item *PrimaryOnboardingSlot, value float64) float64
}

type PercentPrimaryOnboardingSlotAdjuster struct {
	Percent float64
}

var _ PrimaryOnboardingSlotStep = (*PercentPrimaryOnboardingSlotAdjuster)(nil)

func (p *PercentPrimaryOnboardingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryOnboardingSlotAdjuster) Adjust(item *PrimaryOnboardingSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPrimaryOnboardingSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryOnboardingSlotStep = (*FlaggedPrimaryOnboardingSlotAdjuster)(nil)

func (f *FlaggedPrimaryOnboardingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryOnboardingSlotAdjuster) Adjust(item *PrimaryOnboardingSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPrimaryOnboardingSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryOnboardingSlotStep = (*TieredPrimaryOnboardingSlotAdjuster)(nil)

func (tposa *TieredPrimaryOnboardingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tposa.Bounds))
}

func (tposa *TieredPrimaryOnboardingSlotAdjuster) Adjust(item *PrimaryOnboardingSlot, value float64) float64 {
	for index := range len(tposa.Bounds) {
		if value <= tposa.Bounds[index] && index < len(tposa.Rates) {
			return value * tposa.Rates[index]
		}
	}
	return value
}

// PrimaryOnboardingSlotEngine runs the primary onboarding slot steps in order and keeps a trace of each.
type PrimaryOnboardingSlotEngine struct {
	Steps   []PrimaryOnboardingSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryOnboardingSlotEngine) Price(item *PrimaryOnboardingSlot) float64 {
	current := item.EffectiveLoad()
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

func (p *PrimaryOnboardingSlotEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryOnboardingSlotEngine) EvaluateAll(items []*PrimaryOnboardingSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryOnboardingSlotEngine(flagsValue *flags.Registry) *PrimaryOnboardingSlotEngine {
	return &PrimaryOnboardingSlotEngine{
		Steps: []PrimaryOnboardingSlotStep{
			&PercentPrimaryOnboardingSlotAdjuster{Percent: 24.7},
			&FlaggedPrimaryOnboardingSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-onboarding-slot-adaptive",
				Percent: -8.4,
			},
			&TieredPrimaryOnboardingSlotAdjuster{
				Bounds: []float64{1377.0, 5970.0},
				Rates:  []float64{1.01, 0.98},
			},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 3662.3,
	}
}

// PrimaryOnboardingSlotReport totals of primary onboarding slots by country.
type PrimaryOnboardingSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryOnboardingSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryOnboardingSlotReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryOnboardingSlotReport(title string, items []*PrimaryOnboardingSlot, clockValue clock.Clock) *PrimaryOnboardingSlotReport {
	groups := collections.GroupBy(items, func(entry *PrimaryOnboardingSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryOnboardingSlot) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryOnboardingSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PrimaryOnboardingSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// PrimaryOnboardingSlotBudgetFit counts how many amounts fit in a budget of 70218.0, in order.
func PrimaryOnboardingSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70218.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
