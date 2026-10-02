package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalCommissionCycleStatus where a global commission cycle is in its life cycle.
type GlobalCommissionCycleStatus string

const (
	GlobalCommissionCycleStatusDraft     GlobalCommissionCycleStatus = "draft"
	GlobalCommissionCycleStatusPending   GlobalCommissionCycleStatus = "pending"
	GlobalCommissionCycleStatusActive    GlobalCommissionCycleStatus = "active"
	GlobalCommissionCycleStatusSuspended GlobalCommissionCycleStatus = "suspended"
	GlobalCommissionCycleStatusClosed    GlobalCommissionCycleStatus = "closed"
)

// GlobalCommissionCycle is a global commission cycle. Its code is unique within a tenant.
type GlobalCommissionCycle struct {
	Code         string
	Name         string
	ReorderPoint int
	Priority     int
	Source       string
	Amount       float64
	Cost         float64
	Status       GlobalCommissionCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCommissionCycle) IsTerminal() bool {
	switch g.Status {
	case GlobalCommissionCycleStatusClosed:
		return true
	}
	return false
}

func (g *GlobalCommissionCycle) CanMoveTo(next GlobalCommissionCycleStatus) bool {
	switch g.Status {
	case GlobalCommissionCycleStatusDraft:
		switch next {
		case GlobalCommissionCycleStatusPending:
			return true
		}
		return false
	case GlobalCommissionCycleStatusPending:
		switch next {
		case GlobalCommissionCycleStatusActive, GlobalCommissionCycleStatusClosed:
			return true
		}
		return false
	case GlobalCommissionCycleStatusActive:
		return next == GlobalCommissionCycleStatusSuspended || next == GlobalCommissionCycleStatusClosed
	case GlobalCommissionCycleStatusSuspended:
		switch next {
		case GlobalCommissionCycleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalCommissionCycle) MoveTo(next GlobalCommissionCycleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global commission cycle %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalCommissionCycle) Label() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Name)
}

func (g *GlobalCommissionCycle) EffectiveVolume() float64 {
	return math.Round((float64(g.Priority)-g.Amount)*100) / 100
}

func (g *GlobalCommissionCycle) Copy() *GlobalCommissionCycle {
	return &GlobalCommissionCycle{
		Code:         g.Code,
		Name:         g.Name,
		ReorderPoint: g.ReorderPoint,
		Priority:     g.Priority,
		Source:       g.Source,
		Amount:       g.Amount,
		Cost:         g.Cost,
		Status:       g.Status,
	}
}

func (g *GlobalCommissionCycle) GroupKey() string {
	return text.Normalize(g.Source)
}

// NewGlobalCommissionCycle starts a global commission cycle in status draft.
func NewGlobalCommissionCycle(code string, name string) *GlobalCommissionCycle {
	return &GlobalCommissionCycle{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Priority:     0,
		Source:       "",
		Amount:       0.0,
		Cost:         0.0,
		Status:       GlobalCommissionCycleStatusDraft,
	}
}

// GlobalCommissionCycleRule is a rule a global commission cycle must pass. Check returns its problems, or
// none.
type GlobalCommissionCycleRule interface {
	Check(item *GlobalCommissionCycle) []string
}

type GlobalCommissionCycleRequiredCodeRule struct {
	Message string
}

var _ GlobalCommissionCycleRule = (*GlobalCommissionCycleRequiredCodeRule)(nil)

func (g *GlobalCommissionCycleRequiredCodeRule) Check(item *GlobalCommissionCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCommissionCycleRequiredSourceRule struct {
	Message string
}

var _ GlobalCommissionCycleRule = (*GlobalCommissionCycleRequiredSourceRule)(nil)

func (g *GlobalCommissionCycleRequiredSourceRule) Check(item *GlobalCommissionCycle) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCommissionCycleCodeLengthRule struct {
	MaxLength int
}

var _ GlobalCommissionCycleRule = (*GlobalCommissionCycleCodeLengthRule)(nil)

func (g *GlobalCommissionCycleCodeLengthRule) Check(item *GlobalCommissionCycle) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCommissionCycleSourceLengthRule struct {
	MaxLength int
}

var _ GlobalCommissionCycleRule = (*GlobalCommissionCycleSourceLengthRule)(nil)

func (g *GlobalCommissionCycleSourceLengthRule) Check(item *GlobalCommissionCycle) []string {
	size := len(item.Source)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCommissionCycleReorderPointRangeRule struct {
	Min int
	Max int
}

var _ GlobalCommissionCycleRule = (*GlobalCommissionCycleReorderPointRangeRule)(nil)

func (g *GlobalCommissionCycleReorderPointRangeRule) Check(item *GlobalCommissionCycle) []string {
	value := item.ReorderPoint
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalCommissionCycleValidator runs every rule of a global commission cycle.
type GlobalCommissionCycleValidator struct {
	Rules []GlobalCommissionCycleRule
}

func (g *GlobalCommissionCycleValidator) Validate(item *GlobalCommissionCycle) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalCommissionCycleValidator) RequireValid(item *GlobalCommissionCycle) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCommissionCycleValidator) ValidateAll(items []*GlobalCommissionCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCommissionCycleValidator() *GlobalCommissionCycleValidator {
	return &GlobalCommissionCycleValidator{
		Rules: []GlobalCommissionCycleRule{
			&GlobalCommissionCycleRequiredCodeRule{Message: "global commission cycle needs an entry"},
			&GlobalCommissionCycleRequiredSourceRule{Message: "global commission cycle needs a value"},
			&GlobalCommissionCycleCodeLengthRule{MaxLength: 1000},
			&GlobalCommissionCycleSourceLengthRule{MaxLength: 255},
			&GlobalCommissionCycleReorderPointRangeRule{Min: 1000, Max: 3600},
		},
	}
}

// GlobalCommissionCycleStore keeps global commission cycles by code.
type GlobalCommissionCycleStore interface {
	Find(code string) (*GlobalCommissionCycle, bool)
	Save(item *GlobalCommissionCycle)
	Remove(code string) bool
	List() []*GlobalCommissionCycle
}

// MemoryGlobalCommissionCycleStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCommissionCycleStore struct {
	Items map[string]*GlobalCommissionCycle
	Order []string
}

var _ GlobalCommissionCycleStore = (*MemoryGlobalCommissionCycleStore)(nil)

func (m *MemoryGlobalCommissionCycleStore) Find(code string) (*GlobalCommissionCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCommissionCycleStore) Save(item *GlobalCommissionCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCommissionCycleStore) Remove(code string) bool {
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

func (m *MemoryGlobalCommissionCycleStore) List() []*GlobalCommissionCycle {
	out := []*GlobalCommissionCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCommissionCycleStore() GlobalCommissionCycleStore {
	return &MemoryGlobalCommissionCycleStore{Items: map[string]*GlobalCommissionCycle{}, Order: []string{}}
}

// CachedGlobalCommissionCycleStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCommissionCycleStore struct {
	Inner  GlobalCommissionCycleStore
	Cache  *cache.TTLCache[*GlobalCommissionCycle]
	Hits   int
	Misses int
}

var _ GlobalCommissionCycleStore = (*CachedGlobalCommissionCycleStore)(nil)

func (c *CachedGlobalCommissionCycleStore) Find(code string) (*GlobalCommissionCycle, bool) {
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

func (c *CachedGlobalCommissionCycleStore) Save(item *GlobalCommissionCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCommissionCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCommissionCycleStore) List() []*GlobalCommissionCycle {
	return c.Inner.List()
}

func NewCachedGlobalCommissionCycleStore(inner GlobalCommissionCycleStore, ttl int, clockValue clock.Clock) GlobalCommissionCycleStore {
	return &CachedGlobalCommissionCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCommissionCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCommissionCycleQuery selects global commission cycles. Empty fields match all.
type GlobalCommissionCycleQuery struct {
	Source    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (g *GlobalCommissionCycleQuery) Matches(item *GlobalCommissionCycle) bool {
	if g.Source != "" && text.Normalize(item.Source) != text.Normalize(g.Source) {
		return false
	}
	if item.Amount < g.MinAmount {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCommissionCycleQuery) Apply(items []*GlobalCommissionCycle) []*GlobalCommissionCycle {
	matched := collections.Filter(items, func(candidate *GlobalCommissionCycle) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCommissionCycles(store GlobalCommissionCycleStore, query *GlobalCommissionCycleQuery) []*GlobalCommissionCycle {
	return query.Apply(store.List())
}

// GlobalCommissionCycleFactor is one step of the global commission cycle calculation.
type GlobalCommissionCycleFactor interface {
	Describe() string
	Adjust(item *GlobalCommissionCycle, value float64) float64
}

type RoundingGlobalCommissionCycleAdjuster struct {
	Step float64
}

var _ GlobalCommissionCycleFactor = (*RoundingGlobalCommissionCycleAdjuster)(nil)

func (r *RoundingGlobalCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalCommissionCycleAdjuster) Adjust(item *GlobalCommissionCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedGlobalCommissionCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalCommissionCycleFactor = (*FlaggedGlobalCommissionCycleAdjuster)(nil)

func (f *FlaggedGlobalCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalCommissionCycleAdjuster) Adjust(item *GlobalCommissionCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumGlobalCommissionCycleAdjuster struct {
	Minimum float64
}

var _ GlobalCommissionCycleFactor = (*MinimumGlobalCommissionCycleAdjuster)(nil)

func (m *MinimumGlobalCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalCommissionCycleAdjuster) Adjust(item *GlobalCommissionCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentGlobalCommissionCycleAdjuster struct {
	Percent float64
}

var _ GlobalCommissionCycleFactor = (*PercentGlobalCommissionCycleAdjuster)(nil)

func (p *PercentGlobalCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalCommissionCycleAdjuster) Adjust(item *GlobalCommissionCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredGlobalCommissionCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalCommissionCycleFactor = (*TieredGlobalCommissionCycleAdjuster)(nil)

func (tgcca *TieredGlobalCommissionCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgcca.Bounds))
}

func (tgcca *TieredGlobalCommissionCycleAdjuster) Adjust(item *GlobalCommissionCycle, value float64) float64 {
	for index := range len(tgcca.Bounds) {
		if value <= tgcca.Bounds[index] && index < len(tgcca.Rates) {
			return value * tgcca.Rates[index]
		}
	}
	return value
}

// GlobalCommissionCycleEngine runs the global commission cycle steps in order and keeps a trace of each.
type GlobalCommissionCycleEngine struct {
	Steps   []GlobalCommissionCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalCommissionCycleEngine) Evaluate(item *GlobalCommissionCycle) float64 {
	current := item.EffectiveVolume()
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

func (g *GlobalCommissionCycleEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalCommissionCycleEngine) EvaluateAll(items []*GlobalCommissionCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalCommissionCycleEngine(flagsValue *flags.Registry) *GlobalCommissionCycleEngine {
	return &GlobalCommissionCycleEngine{
		Steps: []GlobalCommissionCycleFactor{
			&RoundingGlobalCommissionCycleAdjuster{Step: 0.1},
			&FlaggedGlobalCommissionCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "global-commission-cycle-primary",
				Percent: -4.8,
			},
			&MinimumGlobalCommissionCycleAdjuster{Minimum: 27.2},
			&PercentGlobalCommissionCycleAdjuster{Percent: -20.2},
			&TieredGlobalCommissionCycleAdjuster{
				Bounds: []float64{2291.0, 5879.0, 6325.0, 7690.0},
				Rates:  []float64{0.99, 1.06, 1.1, 0.87},
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 85090.1,
	}
}

// GlobalCommissionCycleView how screens and exports show a global commission cycle.
type GlobalCommissionCycleView struct {
	Code         string
	Name         string
	ReorderPoint string
	Priority     string
	Source       string
	AmountText   string
	Cost         string
	StatusLabel  string
}

func ToGlobalCommissionCycleView(item *GlobalCommissionCycle) *GlobalCommissionCycleView {
	return &GlobalCommissionCycleView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Priority:     strconv.Itoa(item.Priority),
		Source:       item.Source,
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCommissionCycleViews(items []*GlobalCommissionCycle) []*GlobalCommissionCycleView {
	views := []*GlobalCommissionCycleView{}
	for _, item := range items {
		views = append(views, ToGlobalCommissionCycleView(item))
	}
	return views
}

func SumGlobalCommissionCycleView(view *GlobalCommissionCycleView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedPriority) + parsedAmount, nil
}

// GlobalCommissionCycleBudgetFit counts how many amounts fit in a budget of 10951.0, in order.
func GlobalCommissionCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 10951.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func GlobalCommissionCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeGlobalCommissionCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func GlobalCommissionCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
