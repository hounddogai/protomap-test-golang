package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalWishlistTargetStatus where a global wishlist target is in its life cycle.
type GlobalWishlistTargetStatus string

const (
	GlobalWishlistTargetStatusCreated   GlobalWishlistTargetStatus = "created"
	GlobalWishlistTargetStatusValidated GlobalWishlistTargetStatus = "validated"
	GlobalWishlistTargetStatusPublished GlobalWishlistTargetStatus = "published"
	GlobalWishlistTargetStatusRetired   GlobalWishlistTargetStatus = "retired"
)

// GlobalWishlistTarget is the record of a global wishlist target and its current status.
type GlobalWishlistTarget struct {
	Code         string
	Name         string
	Weight       float64
	Priority     int
	StoreID      string
	Pinned       bool
	LeadTimeDays int
	Status       GlobalWishlistTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalWishlistTarget) IsTerminal() bool {
	switch g.Status {
	case GlobalWishlistTargetStatusRetired:
		return true
	}
	return false
}

func (g *GlobalWishlistTarget) CanMoveTo(next GlobalWishlistTargetStatus) bool {
	switch g.Status {
	case GlobalWishlistTargetStatusCreated:
		return next == GlobalWishlistTargetStatusRetired
	case GlobalWishlistTargetStatusValidated:
		return next == GlobalWishlistTargetStatusPublished || next == GlobalWishlistTargetStatusRetired
	case GlobalWishlistTargetStatusPublished:
		return next == GlobalWishlistTargetStatusRetired
	}
	return false
}

func (g *GlobalWishlistTarget) MoveTo(next GlobalWishlistTargetStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global wishlist target %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalWishlistTarget) Label() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Name)
}

func (g *GlobalWishlistTarget) EffectiveLoad() float64 {
	return math.Round((float64(g.Priority)-g.Weight)*100) / 100
}

func (g *GlobalWishlistTarget) Copy() *GlobalWishlistTarget {
	return &GlobalWishlistTarget{
		Code:         g.Code,
		Name:         g.Name,
		Weight:       g.Weight,
		Priority:     g.Priority,
		StoreID:      g.StoreID,
		Pinned:       g.Pinned,
		LeadTimeDays: g.LeadTimeDays,
		Status:       g.Status,
	}
}

func (g *GlobalWishlistTarget) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalWishlistTarget starts a global wishlist target in status created.
func NewGlobalWishlistTarget(code string, name string) *GlobalWishlistTarget {
	return &GlobalWishlistTarget{
		Code:         code,
		Name:         name,
		Weight:       0.0,
		Priority:     0,
		StoreID:      "",
		Pinned:       false,
		LeadTimeDays: 0,
		Status:       GlobalWishlistTargetStatusCreated,
	}
}

// GlobalWishlistTargetRule is a rule a global wishlist target must pass. Check returns its problems, or none.
type GlobalWishlistTargetRule interface {
	Check(item *GlobalWishlistTarget) []string
}

type GlobalWishlistTargetRequiredNameRule struct {
	Message string
}

var _ GlobalWishlistTargetRule = (*GlobalWishlistTargetRequiredNameRule)(nil)

func (g *GlobalWishlistTargetRequiredNameRule) Check(item *GlobalWishlistTarget) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalWishlistTargetRequiredStoreIDRule struct {
	Message string
}

var _ GlobalWishlistTargetRule = (*GlobalWishlistTargetRequiredStoreIDRule)(nil)

func (g *GlobalWishlistTargetRequiredStoreIDRule) Check(item *GlobalWishlistTarget) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalWishlistTargetPinnedGuardRule struct {
	Limit float64
}

var _ GlobalWishlistTargetRule = (*GlobalWishlistTargetPinnedGuardRule)(nil)

func (g *GlobalWishlistTargetPinnedGuardRule) Check(item *GlobalWishlistTarget) []string {
	if item.Pinned && item.Weight > g.Limit {
		return []string{fmt.Sprintf("weight %v exceeds %v while pinned", item.Weight, g.Limit)}
	}
	return []string{}
}

type GlobalWishlistTargetRequiredCodeRule struct {
	Message string
}

var _ GlobalWishlistTargetRule = (*GlobalWishlistTargetRequiredCodeRule)(nil)

func (g *GlobalWishlistTargetRequiredCodeRule) Check(item *GlobalWishlistTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalWishlistTargetValidator runs every rule of a global wishlist target.
type GlobalWishlistTargetValidator struct {
	Rules []GlobalWishlistTargetRule
}

func (g *GlobalWishlistTargetValidator) Validate(item *GlobalWishlistTarget) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalWishlistTargetValidator) RequireValid(item *GlobalWishlistTarget) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalWishlistTargetValidator) ValidateAll(items []*GlobalWishlistTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalWishlistTargetValidator() *GlobalWishlistTargetValidator {
	return &GlobalWishlistTargetValidator{
		Rules: []GlobalWishlistTargetRule{
			&GlobalWishlistTargetRequiredNameRule{Message: "global wishlist target needs this field"},
			&GlobalWishlistTargetRequiredStoreIDRule{Message: "global wishlist target needs a value"},
			&GlobalWishlistTargetPinnedGuardRule{Limit: 0.5},
			&GlobalWishlistTargetRequiredCodeRule{Message: "global wishlist target needs this field"},
		},
	}
}

// GlobalWishlistTargetStore keeps global wishlist targets by code.
type GlobalWishlistTargetStore interface {
	Find(code string) (*GlobalWishlistTarget, bool)
	Save(item *GlobalWishlistTarget)
	Remove(code string) bool
	List() []*GlobalWishlistTarget
}

// MemoryGlobalWishlistTargetStore keeps records in memory, in the order they were first saved.
type MemoryGlobalWishlistTargetStore struct {
	Items map[string]*GlobalWishlistTarget
	Order []string
}

var _ GlobalWishlistTargetStore = (*MemoryGlobalWishlistTargetStore)(nil)

func (m *MemoryGlobalWishlistTargetStore) Find(code string) (*GlobalWishlistTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalWishlistTargetStore) Save(item *GlobalWishlistTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalWishlistTargetStore) Remove(code string) bool {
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

func (m *MemoryGlobalWishlistTargetStore) List() []*GlobalWishlistTarget {
	out := []*GlobalWishlistTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalWishlistTargetStore() GlobalWishlistTargetStore {
	return &MemoryGlobalWishlistTargetStore{Items: map[string]*GlobalWishlistTarget{}, Order: []string{}}
}

// CachedGlobalWishlistTargetStore serves reads from a short-lived cache in front of another store.
type CachedGlobalWishlistTargetStore struct {
	Inner  GlobalWishlistTargetStore
	Cache  *cache.TTLCache[*GlobalWishlistTarget]
	Hits   int
	Misses int
}

var _ GlobalWishlistTargetStore = (*CachedGlobalWishlistTargetStore)(nil)

func (c *CachedGlobalWishlistTargetStore) Find(code string) (*GlobalWishlistTarget, bool) {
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

func (c *CachedGlobalWishlistTargetStore) Save(item *GlobalWishlistTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalWishlistTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalWishlistTargetStore) List() []*GlobalWishlistTarget {
	return c.Inner.List()
}

func NewCachedGlobalWishlistTargetStore(inner GlobalWishlistTargetStore, ttl int, clockValue clock.Clock) GlobalWishlistTargetStore {
	return &CachedGlobalWishlistTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalWishlistTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalWishlistTargetQuery selects global wishlist targets. Empty fields match all.
type GlobalWishlistTargetQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (g *GlobalWishlistTargetQuery) Matches(item *GlobalWishlistTarget) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Weight < g.MinWeight {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalWishlistTargetQuery) Apply(items []*GlobalWishlistTarget) []*GlobalWishlistTarget {
	matched := collections.Filter(items, func(candidate *GlobalWishlistTarget) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalWishlistTargets(store GlobalWishlistTargetStore, query *GlobalWishlistTargetQuery) []*GlobalWishlistTarget {
	return query.Apply(store.List())
}

// GlobalWishlistTargetStep is one step of the global wishlist target calculation.
type GlobalWishlistTargetStep interface {
	Describe() string
	Adjust(item *GlobalWishlistTarget, value float64) float64
}

type CapGlobalWishlistTargetAdjuster struct {
	Cap float64
}

var _ GlobalWishlistTargetStep = (*CapGlobalWishlistTargetAdjuster)(nil)

func (c *CapGlobalWishlistTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalWishlistTargetAdjuster) Adjust(item *GlobalWishlistTarget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentGlobalWishlistTargetAdjuster struct {
	Percent float64
}

var _ GlobalWishlistTargetStep = (*PercentGlobalWishlistTargetAdjuster)(nil)

func (p *PercentGlobalWishlistTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalWishlistTargetAdjuster) Adjust(item *GlobalWishlistTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type GlobalWishlistTargetWeightOffsetAdjuster struct {
	Weight float64
}

var _ GlobalWishlistTargetStep = (*GlobalWishlistTargetWeightOffsetAdjuster)(nil)

func (g *GlobalWishlistTargetWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", g.Weight)
}

func (g *GlobalWishlistTargetWeightOffsetAdjuster) Adjust(item *GlobalWishlistTarget, value float64) float64 {
	return value + item.Weight*g.Weight
}

type MinimumGlobalWishlistTargetAdjuster struct {
	Minimum float64
}

var _ GlobalWishlistTargetStep = (*MinimumGlobalWishlistTargetAdjuster)(nil)

func (m *MinimumGlobalWishlistTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalWishlistTargetAdjuster) Adjust(item *GlobalWishlistTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameGlobalWishlistTargetAdjuster struct {
	Factors map[string]float64
}

var _ GlobalWishlistTargetStep = (*NameGlobalWishlistTargetAdjuster)(nil)

func (n *NameGlobalWishlistTargetAdjuster) Describe() string {
	return "by name"
}

func (n *NameGlobalWishlistTargetAdjuster) Adjust(item *GlobalWishlistTarget, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// GlobalWishlistTargetEngine runs the global wishlist target steps in order and keeps a trace of each.
type GlobalWishlistTargetEngine struct {
	Steps   []GlobalWishlistTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalWishlistTargetEngine) Run(item *GlobalWishlistTarget) float64 {
	current := item.EffectiveLoad()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalWishlistTargetEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalWishlistTargetEngine) EvaluateAll(items []*GlobalWishlistTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalWishlistTargetEngine() *GlobalWishlistTargetEngine {
	return &GlobalWishlistTargetEngine{
		Steps: []GlobalWishlistTargetStep{
			&CapGlobalWishlistTargetAdjuster{Cap: 26412.0},
			&PercentGlobalWishlistTargetAdjuster{Percent: -10.5},
			&GlobalWishlistTargetWeightOffsetAdjuster{Weight: 0.54},
			&MinimumGlobalWishlistTargetAdjuster{Minimum: 0.1},
			&NameGlobalWishlistTargetAdjuster{
				Factors: map[string]float64{"south": 0.73, "online": 1.1, "east": 1.25},
			},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 49568.7,
	}
}

// GlobalWishlistTargetReport totals of global wishlist targets by name.
type GlobalWishlistTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalWishlistTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalWishlistTargetReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"name", "count", "total", "share"})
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

func BuildGlobalWishlistTargetReport(title string, items []*GlobalWishlistTarget, clockValue clock.Clock) *GlobalWishlistTargetReport {
	groups := collections.GroupBy(items, func(entry *GlobalWishlistTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalWishlistTarget) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalWishlistTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalWishlistTargetService moves global wishlist targets through their life cycle and keeps a journal of
// what it did.
type GlobalWishlistTargetService struct {
	Store     GlobalWishlistTargetStore
	Validator *GlobalWishlistTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalWishlistTargetEngine
}

func (g *GlobalWishlistTargetService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalWishlistTargetService) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global wishlist target %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalWishlistTargetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (g *GlobalWishlistTargetService) Complete(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global wishlist target %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalWishlistTargetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (g *GlobalWishlistTargetService) Quote(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global wishlist target %v not found", code)
	}
	result := g.Engine.Run(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalWishlistTargetService) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalWishlistTargetService(store GlobalWishlistTargetStore, clockValue clock.Clock) *GlobalWishlistTargetService {
	return &GlobalWishlistTargetService{
		Store:     store,
		Validator: DefaultGlobalWishlistTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalWishlistTargetEngine(),
	}
}

// GlobalWishlistTargetBudgetFit counts how many amounts fit in a budget of 38505.0, in order.
func GlobalWishlistTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38505.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func GlobalWishlistTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
