package review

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

// PromoPlanScheduleStatus where a promo plan schedule is in its life cycle.
type PromoPlanScheduleStatus string

const (
	PromoPlanScheduleStatusPlanned    PromoPlanScheduleStatus = "planned"
	PromoPlanScheduleStatusScheduled  PromoPlanScheduleStatus = "scheduled"
	PromoPlanScheduleStatusInProgress PromoPlanScheduleStatus = "in_progress"
	PromoPlanScheduleStatusCompleted  PromoPlanScheduleStatus = "completed"
	PromoPlanScheduleStatusCancelled  PromoPlanScheduleStatus = "cancelled"
)

// PromoPlanSchedule is a promo plan schedule as the promo plan team keeps it.
type PromoPlanSchedule struct {
	Code       string
	Name       string
	MarginRate float64
	FloorValue float64
	Country    string
	UpdatedAt  int
	Ratio      float64
	Budget     float64
	ShelfCode  string
	Priority   int
	Status     PromoPlanScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanSchedule) IsTerminal() bool {
	switch p.Status {
	case PromoPlanScheduleStatusCancelled:
		return true
	}
	return false
}

func (p *PromoPlanSchedule) CanMoveTo(next PromoPlanScheduleStatus) bool {
	switch p.Status {
	case PromoPlanScheduleStatusPlanned:
		return next == PromoPlanScheduleStatusInProgress || next == PromoPlanScheduleStatusCancelled
	case PromoPlanScheduleStatusScheduled:
		return next == PromoPlanScheduleStatusInProgress || next == PromoPlanScheduleStatusCancelled
	case PromoPlanScheduleStatusInProgress:
		switch next {
		case PromoPlanScheduleStatusCompleted, PromoPlanScheduleStatusCancelled:
			return true
		}
		return false
	case PromoPlanScheduleStatusCompleted:
		return next == PromoPlanScheduleStatusCancelled
	}
	return false
}

func (p *PromoPlanSchedule) MoveTo(next PromoPlanScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanSchedule) Label() string {
	return fmt.Sprintf("%v %v", "promo plan schedule", p.Code)
}

func (p *PromoPlanSchedule) EffectiveTotal() float64 {
	return math.Round((float64(p.Priority)+p.Budget)*100) / 100
}

func (p *PromoPlanSchedule) Copy() *PromoPlanSchedule {
	return &PromoPlanSchedule{
		Code:       p.Code,
		Name:       p.Name,
		MarginRate: p.MarginRate,
		FloorValue: p.FloorValue,
		Country:    p.Country,
		UpdatedAt:  p.UpdatedAt,
		Ratio:      p.Ratio,
		Budget:     p.Budget,
		ShelfCode:  p.ShelfCode,
		Priority:   p.Priority,
		Status:     p.Status,
	}
}

func (p *PromoPlanSchedule) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPromoPlanSchedule starts a promo plan schedule in status planned.
func NewPromoPlanSchedule(code string, name string) *PromoPlanSchedule {
	return &PromoPlanSchedule{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		FloorValue: 0.0,
		Country:    "",
		UpdatedAt:  0,
		Ratio:      0.0,
		Budget:     0.0,
		ShelfCode:  "",
		Priority:   0,
		Status:     PromoPlanScheduleStatusPlanned,
	}
}

// PromoPlanScheduleRule is a rule a promo plan schedule must pass. Check returns its problems, or none.
type PromoPlanScheduleRule interface {
	Check(item *PromoPlanSchedule) []string
}

type PromoPlanScheduleRequiredShelfCodeRule struct {
	Message string
}

var _ PromoPlanScheduleRule = (*PromoPlanScheduleRequiredShelfCodeRule)(nil)

func (p *PromoPlanScheduleRequiredShelfCodeRule) Check(item *PromoPlanSchedule) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanScheduleCountryLengthRule struct {
	MaxLength int
}

var _ PromoPlanScheduleRule = (*PromoPlanScheduleCountryLengthRule)(nil)

func (p *PromoPlanScheduleCountryLengthRule) Check(item *PromoPlanSchedule) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanScheduleRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanScheduleRule = (*PromoPlanScheduleRatioRangeRule)(nil)

func (p *PromoPlanScheduleRatioRangeRule) Check(item *PromoPlanSchedule) []string {
	value := item.Ratio
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PromoPlanScheduleValidator runs every rule of a promo plan schedule.
type PromoPlanScheduleValidator struct {
	Rules []PromoPlanScheduleRule
}

func (p *PromoPlanScheduleValidator) Validate(item *PromoPlanSchedule) []string {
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

func (p *PromoPlanScheduleValidator) RequireValid(item *PromoPlanSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanScheduleValidator) ValidateAll(items []*PromoPlanSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanScheduleValidator() *PromoPlanScheduleValidator {
	return &PromoPlanScheduleValidator{
		Rules: []PromoPlanScheduleRule{
			&PromoPlanScheduleRequiredShelfCodeRule{Message: "promo plan schedule needs this field"},
			&PromoPlanScheduleCountryLengthRule{MaxLength: 16},
			&PromoPlanScheduleRatioRangeRule{Min: 5.3, Max: 4782.3},
		},
	}
}

// PromoPlanScheduleStore keeps promo plan schedules by code.
type PromoPlanScheduleStore interface {
	Find(code string) (*PromoPlanSchedule, bool)
	Save(item *PromoPlanSchedule)
	Remove(code string) bool
	List() []*PromoPlanSchedule
}

// MemoryPromoPlanScheduleStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanScheduleStore struct {
	Items map[string]*PromoPlanSchedule
	Order []string
}

var _ PromoPlanScheduleStore = (*MemoryPromoPlanScheduleStore)(nil)

func (m *MemoryPromoPlanScheduleStore) Find(code string) (*PromoPlanSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanScheduleStore) Save(item *PromoPlanSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanScheduleStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanScheduleStore) List() []*PromoPlanSchedule {
	out := []*PromoPlanSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanScheduleStore() PromoPlanScheduleStore {
	return &MemoryPromoPlanScheduleStore{Items: map[string]*PromoPlanSchedule{}, Order: []string{}}
}

// CachedPromoPlanScheduleStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanScheduleStore struct {
	Inner  PromoPlanScheduleStore
	Cache  *cache.TTLCache[*PromoPlanSchedule]
	Hits   int
	Misses int
}

var _ PromoPlanScheduleStore = (*CachedPromoPlanScheduleStore)(nil)

func (c *CachedPromoPlanScheduleStore) Find(code string) (*PromoPlanSchedule, bool) {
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

func (c *CachedPromoPlanScheduleStore) Save(item *PromoPlanSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanScheduleStore) List() []*PromoPlanSchedule {
	return c.Inner.List()
}

func NewCachedPromoPlanScheduleStore(inner PromoPlanScheduleStore, ttl int, clockValue clock.Clock) PromoPlanScheduleStore {
	return &CachedPromoPlanScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanSchedule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanScheduleQuery selects promo plan schedules. Empty fields match all.
type PromoPlanScheduleQuery struct {
	Country       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PromoPlanScheduleQuery) Matches(item *PromoPlanSchedule) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanScheduleQuery) Apply(items []*PromoPlanSchedule) []*PromoPlanSchedule {
	matched := collections.Filter(items, func(candidate *PromoPlanSchedule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanSchedules(store PromoPlanScheduleStore, query *PromoPlanScheduleQuery) []*PromoPlanSchedule {
	return query.Apply(store.List())
}

// PromoPlanScheduleAdjuster is one step of the promo plan schedule calculation.
type PromoPlanScheduleAdjuster interface {
	Describe() string
	Adjust(item *PromoPlanSchedule, value float64) float64
}

type TieredPromoPlanScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanScheduleAdjuster = (*TieredPromoPlanScheduleAdjuster)(nil)

func (tppsa *TieredPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppsa.Bounds))
}

func (tppsa *TieredPromoPlanScheduleAdjuster) Adjust(item *PromoPlanSchedule, value float64) float64 {
	for index := range len(tppsa.Bounds) {
		if value <= tppsa.Bounds[index] && index < len(tppsa.Rates) {
			return value * tppsa.Rates[index]
		}
	}
	return value
}

type PercentPromoPlanScheduleAdjuster struct {
	Percent float64
}

var _ PromoPlanScheduleAdjuster = (*PercentPromoPlanScheduleAdjuster)(nil)

func (p *PercentPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanScheduleAdjuster) Adjust(item *PromoPlanSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPromoPlanScheduleAdjuster struct {
	Minimum float64
}

var _ PromoPlanScheduleAdjuster = (*MinimumPromoPlanScheduleAdjuster)(nil)

func (m *MinimumPromoPlanScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanScheduleAdjuster) Adjust(item *PromoPlanSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PromoPlanScheduleEngine runs the promo plan schedule steps in order and keeps a trace of each.
type PromoPlanScheduleEngine struct {
	Steps   []PromoPlanScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanScheduleEngine) Run(item *PromoPlanSchedule) float64 {
	current := item.EffectiveTotal()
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

func (p *PromoPlanScheduleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanScheduleEngine) EvaluateAll(items []*PromoPlanSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPromoPlanScheduleEngine() *PromoPlanScheduleEngine {
	return &PromoPlanScheduleEngine{
		Steps: []PromoPlanScheduleAdjuster{
			&TieredPromoPlanScheduleAdjuster{
				Bounds: []float64{1488.0, 2968.0, 7096.0, 8025.0},
				Rates:  []float64{1.15, 1.02, 1.07, 0.85},
			},
			&PercentPromoPlanScheduleAdjuster{Percent: -8.8},
			&MinimumPromoPlanScheduleAdjuster{Minimum: 46.8},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 45420.5,
	}
}

// PromoPlanScheduleReport totals of promo plan schedules by country.
type PromoPlanScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanScheduleReport) Render() string {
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

func BuildPromoPlanScheduleReport(title string, items []*PromoPlanSchedule, clockValue clock.Clock) *PromoPlanScheduleReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanSchedule) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PromoPlanScheduleService moves promo plan schedules through their life cycle and keeps a journal of what it
// did.
type PromoPlanScheduleService struct {
	Store     PromoPlanScheduleStore
	Validator *PromoPlanScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PromoPlanScheduleEngine
}

func (p *PromoPlanScheduleService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanScheduleService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan schedule %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanScheduleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PromoPlanScheduleService) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan schedule %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanScheduleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PromoPlanScheduleService) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("promo plan schedule %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PromoPlanScheduleService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPromoPlanScheduleService(store PromoPlanScheduleStore, clockValue clock.Clock) *PromoPlanScheduleService {
	return &PromoPlanScheduleService{
		Store:     store,
		Validator: DefaultPromoPlanScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPromoPlanScheduleEngine(),
	}
}

func PromoPlanScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// PromoPlanScheduleBudgetFit counts how many amounts fit in a budget of 66382.0, in order.
func PromoPlanScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66382.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
