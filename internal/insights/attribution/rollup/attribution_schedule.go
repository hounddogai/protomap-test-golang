package rollup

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

// AttributionScheduleStatus where a attribution schedule is in its life cycle.
type AttributionScheduleStatus string

const (
	AttributionScheduleStatusPlanned    AttributionScheduleStatus = "planned"
	AttributionScheduleStatusScheduled  AttributionScheduleStatus = "scheduled"
	AttributionScheduleStatusInProgress AttributionScheduleStatus = "in_progress"
	AttributionScheduleStatusCompleted  AttributionScheduleStatus = "completed"
	AttributionScheduleStatusCancelled  AttributionScheduleStatus = "cancelled"
)

// AttributionSchedule is the record of a attribution schedule and its current status.
type AttributionSchedule struct {
	Code         string
	Title        string
	Channel      string
	ReorderPoint int
	Score        float64
	Version      int
	Source       string
	BatchSize    int
	Country      string
	Cost         float64
	Status       AttributionScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionSchedule) IsTerminal() bool {
	switch a.Status {
	case AttributionScheduleStatusCancelled:
		return true
	}
	return false
}

func (a *AttributionSchedule) CanMoveTo(next AttributionScheduleStatus) bool {
	switch a.Status {
	case AttributionScheduleStatusPlanned:
		return next == AttributionScheduleStatusScheduled
	case AttributionScheduleStatusScheduled:
		return next == AttributionScheduleStatusCancelled
	case AttributionScheduleStatusInProgress:
		switch next {
		case AttributionScheduleStatusCancelled:
			return true
		}
		return false
	case AttributionScheduleStatusCompleted:
		return next == AttributionScheduleStatusCancelled
	}
	return false
}

func (a *AttributionSchedule) MoveTo(next AttributionScheduleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution schedule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AttributionSchedule) Label() string {
	return fmt.Sprintf("%v %v", "attribution schedule", a.Code)
}

func (a *AttributionSchedule) WeightedVolume() float64 {
	return math.Round((a.Score+a.Cost)*100) / 100
}

func (a *AttributionSchedule) Copy() *AttributionSchedule {
	return &AttributionSchedule{
		Code:         a.Code,
		Title:        a.Title,
		Channel:      a.Channel,
		ReorderPoint: a.ReorderPoint,
		Score:        a.Score,
		Version:      a.Version,
		Source:       a.Source,
		BatchSize:    a.BatchSize,
		Country:      a.Country,
		Cost:         a.Cost,
		Status:       a.Status,
	}
}

func (a *AttributionSchedule) GroupKey() string {
	return text.Normalize(a.Channel)
}

// NewAttributionSchedule starts a attribution schedule in status planned.
func NewAttributionSchedule(code string, title string) *AttributionSchedule {
	return &AttributionSchedule{
		Code:         code,
		Title:        title,
		Channel:      "",
		ReorderPoint: 0,
		Score:        0.0,
		Version:      0,
		Source:       "",
		BatchSize:    0,
		Country:      "",
		Cost:         0.0,
		Status:       AttributionScheduleStatusPlanned,
	}
}

// AttributionScheduleRule is a rule a attribution schedule must pass. Check returns its problems, or none.
type AttributionScheduleRule interface {
	Check(item *AttributionSchedule) []string
}

type AttributionScheduleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ AttributionScheduleRule = (*AttributionScheduleScoreRangeRule)(nil)

func (a *AttributionScheduleScoreRangeRule) Check(item *AttributionSchedule) []string {
	value := item.Score
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionScheduleTitleLengthRule struct {
	MaxLength int
}

var _ AttributionScheduleRule = (*AttributionScheduleTitleLengthRule)(nil)

func (a *AttributionScheduleTitleLengthRule) Check(item *AttributionSchedule) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionScheduleCodeLengthRule struct {
	MaxLength int
}

var _ AttributionScheduleRule = (*AttributionScheduleCodeLengthRule)(nil)

func (a *AttributionScheduleCodeLengthRule) Check(item *AttributionSchedule) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionScheduleCodePrefixRule struct {
	Prefix string
}

var _ AttributionScheduleRule = (*AttributionScheduleCodePrefixRule)(nil)

func (a *AttributionScheduleCodePrefixRule) Check(item *AttributionSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AttributionScheduleValidator runs every rule of a attribution schedule.
type AttributionScheduleValidator struct {
	Rules []AttributionScheduleRule
}

func (a *AttributionScheduleValidator) Validate(item *AttributionSchedule) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionScheduleValidator) RequireValid(item *AttributionSchedule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionScheduleValidator) ValidateAll(items []*AttributionSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionScheduleValidator() *AttributionScheduleValidator {
	return &AttributionScheduleValidator{
		Rules: []AttributionScheduleRule{
			&AttributionScheduleScoreRangeRule{Min: 5.2, Max: 4095.4},
			&AttributionScheduleTitleLengthRule{MaxLength: 3600},
			&AttributionScheduleCodeLengthRule{MaxLength: 120},
			&AttributionScheduleCodePrefixRule{Prefix: "X"},
		},
	}
}

// AttributionScheduleStore keeps attribution schedules by code.
type AttributionScheduleStore interface {
	Find(code string) (*AttributionSchedule, bool)
	Save(item *AttributionSchedule)
	Remove(code string) bool
	List() []*AttributionSchedule
}

// MemoryAttributionScheduleStore keeps records in memory, in the order they were first saved.
type MemoryAttributionScheduleStore struct {
	Items map[string]*AttributionSchedule
	Order []string
}

var _ AttributionScheduleStore = (*MemoryAttributionScheduleStore)(nil)

func (m *MemoryAttributionScheduleStore) Find(code string) (*AttributionSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionScheduleStore) Save(item *AttributionSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionScheduleStore) Remove(code string) bool {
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

func (m *MemoryAttributionScheduleStore) List() []*AttributionSchedule {
	out := []*AttributionSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionScheduleStore() AttributionScheduleStore {
	return &MemoryAttributionScheduleStore{Items: map[string]*AttributionSchedule{}, Order: []string{}}
}

// CachedAttributionScheduleStore serves reads from a short-lived cache in front of another store.
type CachedAttributionScheduleStore struct {
	Inner  AttributionScheduleStore
	Cache  *cache.TTLCache[*AttributionSchedule]
	Hits   int
	Misses int
}

var _ AttributionScheduleStore = (*CachedAttributionScheduleStore)(nil)

func (c *CachedAttributionScheduleStore) Find(code string) (*AttributionSchedule, bool) {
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

func (c *CachedAttributionScheduleStore) Save(item *AttributionSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionScheduleStore) List() []*AttributionSchedule {
	return c.Inner.List()
}

func NewCachedAttributionScheduleStore(inner AttributionScheduleStore, ttl int, clockValue clock.Clock) AttributionScheduleStore {
	return &CachedAttributionScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionScheduleQuery selects attribution schedules. Empty fields match all.
type AttributionScheduleQuery struct {
	Channel  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (a *AttributionScheduleQuery) Matches(item *AttributionSchedule) bool {
	if a.Channel != "" && text.Normalize(item.Channel) != text.Normalize(a.Channel) {
		return false
	}
	if item.Cost < a.MinCost {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionScheduleQuery) Apply(items []*AttributionSchedule) []*AttributionSchedule {
	matched := collections.Filter(items, func(candidate *AttributionSchedule) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionSchedules(store AttributionScheduleStore, query *AttributionScheduleQuery) []*AttributionSchedule {
	return query.Apply(store.List())
}

// AttributionScheduleAdjuster is one step of the attribution schedule calculation.
type AttributionScheduleAdjuster interface {
	Describe() string
	Adjust(item *AttributionSchedule, value float64) float64
}

type PercentAttributionScheduleAdjuster struct {
	Percent float64
}

var _ AttributionScheduleAdjuster = (*PercentAttributionScheduleAdjuster)(nil)

func (p *PercentAttributionScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionScheduleAdjuster) Adjust(item *AttributionSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelAttributionScheduleAdjuster struct {
	Factors map[string]float64
}

var _ AttributionScheduleAdjuster = (*ChannelAttributionScheduleAdjuster)(nil)

func (c *ChannelAttributionScheduleAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelAttributionScheduleAdjuster) Adjust(item *AttributionSchedule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapAttributionScheduleAdjuster struct {
	Cap float64
}

var _ AttributionScheduleAdjuster = (*CapAttributionScheduleAdjuster)(nil)

func (c *CapAttributionScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionScheduleAdjuster) Adjust(item *AttributionSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAttributionScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionScheduleAdjuster = (*TieredAttributionScheduleAdjuster)(nil)

func (tasa *TieredAttributionScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAttributionScheduleAdjuster) Adjust(item *AttributionSchedule, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

// AttributionScheduleEngine runs the attribution schedule steps in order and keeps a trace of each.
type AttributionScheduleEngine struct {
	Steps   []AttributionScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionScheduleEngine) Price(item *AttributionSchedule) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionScheduleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionScheduleEngine) EvaluateAll(items []*AttributionSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAttributionScheduleEngine() *AttributionScheduleEngine {
	return &AttributionScheduleEngine{
		Steps: []AttributionScheduleAdjuster{
			&PercentAttributionScheduleAdjuster{Percent: 19.1},
			&ChannelAttributionScheduleAdjuster{Factors: map[string]float64{"south": 0.87, "east": 1.06}},
			&CapAttributionScheduleAdjuster{Cap: 4961.0},
			&TieredAttributionScheduleAdjuster{
				Bounds: []float64{162.0, 1789.0, 1826.0},
				Rates:  []float64{1.16, 1.16, 1.18},
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 71789.4,
	}
}

// AttributionScheduleWorkflow moves attribution schedules through their life cycle and keeps a journal of
// what it did.
type AttributionScheduleWorkflow struct {
	Store     AttributionScheduleStore
	Validator *AttributionScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionScheduleEngine
}

func (a *AttributionScheduleWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionScheduleWorkflow) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution schedule %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionScheduleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AttributionScheduleWorkflow) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution schedule %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionScheduleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AttributionScheduleWorkflow) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution schedule %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionScheduleWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAttributionScheduleWorkflow(store AttributionScheduleStore, clockValue clock.Clock) *AttributionScheduleWorkflow {
	return &AttributionScheduleWorkflow{
		Store:     store,
		Validator: DefaultAttributionScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionScheduleEngine(),
	}
}

func AttributionScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AttributionScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func AttributionScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
