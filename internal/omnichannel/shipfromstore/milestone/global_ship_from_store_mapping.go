package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalShipFromStoreMappingStatus where a global ship from store mapping is in its life cycle.
type GlobalShipFromStoreMappingStatus string

const (
	GlobalShipFromStoreMappingStatusNew     GlobalShipFromStoreMappingStatus = "new"
	GlobalShipFromStoreMappingStatusQueued  GlobalShipFromStoreMappingStatus = "queued"
	GlobalShipFromStoreMappingStatusRunning GlobalShipFromStoreMappingStatus = "running"
	GlobalShipFromStoreMappingStatusDone    GlobalShipFromStoreMappingStatus = "done"
	GlobalShipFromStoreMappingStatusFailed  GlobalShipFromStoreMappingStatus = "failed"
)

// GlobalShipFromStoreMapping is one global ship from store mapping, with what the planners need to act on it.
type GlobalShipFromStoreMapping struct {
	Code       string
	Title      string
	ShelfCode  string
	BasketSize int
	Source     string
	Minimum    float64
	Status     GlobalShipFromStoreMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalShipFromStoreMapping) IsTerminal() bool {
	switch g.Status {
	case GlobalShipFromStoreMappingStatusFailed:
		return true
	}
	return false
}

func (g *GlobalShipFromStoreMapping) CanMoveTo(next GlobalShipFromStoreMappingStatus) bool {
	switch g.Status {
	case GlobalShipFromStoreMappingStatusNew:
		return next == GlobalShipFromStoreMappingStatusRunning
	case GlobalShipFromStoreMappingStatusQueued:
		switch next {
		case GlobalShipFromStoreMappingStatusRunning, GlobalShipFromStoreMappingStatusDone:
			return true
		}
		return false
	case GlobalShipFromStoreMappingStatusRunning:
		switch next {
		case GlobalShipFromStoreMappingStatusDone:
			return true
		}
		return false
	case GlobalShipFromStoreMappingStatusDone:
		return next == GlobalShipFromStoreMappingStatusFailed
	}
	return false
}

func (g *GlobalShipFromStoreMapping) MoveTo(next GlobalShipFromStoreMappingStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global ship from store mapping %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalShipFromStoreMapping) Label() string {
	return fmt.Sprintf("%v %v", "global ship from store mapping", g.Code)
}

func (g *GlobalShipFromStoreMapping) AdjustedTotal() float64 {
	return math.Round((float64(g.BasketSize)-g.Minimum)*100) / 100
}

func (g *GlobalShipFromStoreMapping) Copy() *GlobalShipFromStoreMapping {
	return &GlobalShipFromStoreMapping{
		Code:       g.Code,
		Title:      g.Title,
		ShelfCode:  g.ShelfCode,
		BasketSize: g.BasketSize,
		Source:     g.Source,
		Minimum:    g.Minimum,
		Status:     g.Status,
	}
}

func (g *GlobalShipFromStoreMapping) GroupKey() string {
	return text.Normalize(g.Source)
}

// NewGlobalShipFromStoreMapping starts a global ship from store mapping in status new.
func NewGlobalShipFromStoreMapping(code string, title string) *GlobalShipFromStoreMapping {
	return &GlobalShipFromStoreMapping{
		Code:       code,
		Title:      title,
		ShelfCode:  "",
		BasketSize: 0,
		Source:     "",
		Minimum:    0.0,
		Status:     GlobalShipFromStoreMappingStatusNew,
	}
}

// GlobalShipFromStoreMappingRule is a rule a global ship from store mapping must pass. Check returns its
// problems, or none.
type GlobalShipFromStoreMappingRule interface {
	Check(item *GlobalShipFromStoreMapping) []string
}

type GlobalShipFromStoreMappingRequiredCodeRule struct {
	Message string
}

var _ GlobalShipFromStoreMappingRule = (*GlobalShipFromStoreMappingRequiredCodeRule)(nil)

func (g *GlobalShipFromStoreMappingRequiredCodeRule) Check(item *GlobalShipFromStoreMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalShipFromStoreMappingShelfCodeLengthRule struct {
	MaxLength int
}

var _ GlobalShipFromStoreMappingRule = (*GlobalShipFromStoreMappingShelfCodeLengthRule)(nil)

func (g *GlobalShipFromStoreMappingShelfCodeLengthRule) Check(item *GlobalShipFromStoreMapping) []string {
	size := len(item.ShelfCode)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalShipFromStoreMappingCodePrefixRule struct {
	Prefix string
}

var _ GlobalShipFromStoreMappingRule = (*GlobalShipFromStoreMappingCodePrefixRule)(nil)

func (g *GlobalShipFromStoreMappingCodePrefixRule) Check(item *GlobalShipFromStoreMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalShipFromStoreMappingTitleLengthRule struct {
	MaxLength int
}

var _ GlobalShipFromStoreMappingRule = (*GlobalShipFromStoreMappingTitleLengthRule)(nil)

func (g *GlobalShipFromStoreMappingTitleLengthRule) Check(item *GlobalShipFromStoreMapping) []string {
	size := len(item.Title)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalShipFromStoreMappingValidator runs every rule of a global ship from store mapping.
type GlobalShipFromStoreMappingValidator struct {
	Rules []GlobalShipFromStoreMappingRule
}

func (g *GlobalShipFromStoreMappingValidator) Validate(item *GlobalShipFromStoreMapping) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalShipFromStoreMappingValidator) RequireValid(item *GlobalShipFromStoreMapping) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalShipFromStoreMappingValidator) ValidateAll(items []*GlobalShipFromStoreMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalShipFromStoreMappingValidator() *GlobalShipFromStoreMappingValidator {
	return &GlobalShipFromStoreMappingValidator{
		Rules: []GlobalShipFromStoreMappingRule{
			&GlobalShipFromStoreMappingRequiredCodeRule{
				Message: "global ship from store mapping needs an entry",
			},
			&GlobalShipFromStoreMappingShelfCodeLengthRule{MaxLength: 120},
			&GlobalShipFromStoreMappingCodePrefixRule{Prefix: "Q"},
			&GlobalShipFromStoreMappingTitleLengthRule{MaxLength: 80},
		},
	}
}

// GlobalShipFromStoreMappingStore keeps global ship from store mappings by code.
type GlobalShipFromStoreMappingStore interface {
	Find(code string) (*GlobalShipFromStoreMapping, bool)
	Save(item *GlobalShipFromStoreMapping)
	Remove(code string) bool
	List() []*GlobalShipFromStoreMapping
}

// MemoryGlobalShipFromStoreMappingStore keeps records in memory, in the order they were first saved.
type MemoryGlobalShipFromStoreMappingStore struct {
	Items map[string]*GlobalShipFromStoreMapping
	Order []string
}

var _ GlobalShipFromStoreMappingStore = (*MemoryGlobalShipFromStoreMappingStore)(nil)

func (m *MemoryGlobalShipFromStoreMappingStore) Find(code string) (*GlobalShipFromStoreMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalShipFromStoreMappingStore) Save(item *GlobalShipFromStoreMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalShipFromStoreMappingStore) Remove(code string) bool {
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

func (m *MemoryGlobalShipFromStoreMappingStore) List() []*GlobalShipFromStoreMapping {
	out := []*GlobalShipFromStoreMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalShipFromStoreMappingStore() GlobalShipFromStoreMappingStore {
	return &MemoryGlobalShipFromStoreMappingStore{
		Items: map[string]*GlobalShipFromStoreMapping{},
		Order: []string{},
	}
}

// CachedGlobalShipFromStoreMappingStore serves reads from a short-lived cache in front of another store.
type CachedGlobalShipFromStoreMappingStore struct {
	Inner  GlobalShipFromStoreMappingStore
	Cache  *cache.TTLCache[*GlobalShipFromStoreMapping]
	Hits   int
	Misses int
}

var _ GlobalShipFromStoreMappingStore = (*CachedGlobalShipFromStoreMappingStore)(nil)

func (c *CachedGlobalShipFromStoreMappingStore) Find(code string) (*GlobalShipFromStoreMapping, bool) {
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

func (c *CachedGlobalShipFromStoreMappingStore) Save(item *GlobalShipFromStoreMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalShipFromStoreMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalShipFromStoreMappingStore) List() []*GlobalShipFromStoreMapping {
	return c.Inner.List()
}

func NewCachedGlobalShipFromStoreMappingStore(inner GlobalShipFromStoreMappingStore, ttl int, clockValue clock.Clock) GlobalShipFromStoreMappingStore {
	return &CachedGlobalShipFromStoreMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalShipFromStoreMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalShipFromStoreMappingQuery selects global ship from store mappings. Empty fields match all.
type GlobalShipFromStoreMappingQuery struct {
	Source        string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (g *GlobalShipFromStoreMappingQuery) Matches(item *GlobalShipFromStoreMapping) bool {
	if g.Source != "" && text.Normalize(item.Source) != text.Normalize(g.Source) {
		return false
	}
	if item.BasketSize < g.MinBasketSize {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalShipFromStoreMappingQuery) Apply(items []*GlobalShipFromStoreMapping) []*GlobalShipFromStoreMapping {
	matched := collections.Filter(items, func(candidate *GlobalShipFromStoreMapping) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalShipFromStoreMappings(store GlobalShipFromStoreMappingStore, query *GlobalShipFromStoreMappingQuery) []*GlobalShipFromStoreMapping {
	return query.Apply(store.List())
}

// GlobalShipFromStoreMappingAdjuster is one step of the global ship from store mapping calculation.
type GlobalShipFromStoreMappingAdjuster interface {
	Describe() string
	Adjust(item *GlobalShipFromStoreMapping, value float64) float64
}

type SourceGlobalShipFromStoreMappingAdjuster struct {
	Factors map[string]float64
}

var _ GlobalShipFromStoreMappingAdjuster = (*SourceGlobalShipFromStoreMappingAdjuster)(nil)

func (s *SourceGlobalShipFromStoreMappingAdjuster) Describe() string {
	return "by source"
}

func (s *SourceGlobalShipFromStoreMappingAdjuster) Adjust(item *GlobalShipFromStoreMapping, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumGlobalShipFromStoreMappingAdjuster struct {
	Minimum float64
}

var _ GlobalShipFromStoreMappingAdjuster = (*MinimumGlobalShipFromStoreMappingAdjuster)(nil)

func (m *MinimumGlobalShipFromStoreMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalShipFromStoreMappingAdjuster) Adjust(item *GlobalShipFromStoreMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapGlobalShipFromStoreMappingAdjuster struct {
	Cap float64
}

var _ GlobalShipFromStoreMappingAdjuster = (*CapGlobalShipFromStoreMappingAdjuster)(nil)

func (c *CapGlobalShipFromStoreMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalShipFromStoreMappingAdjuster) Adjust(item *GlobalShipFromStoreMapping, value float64) float64 {
	return min(value, c.Cap)
}

type TieredGlobalShipFromStoreMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalShipFromStoreMappingAdjuster = (*TieredGlobalShipFromStoreMappingAdjuster)(nil)

func (tgsfsma *TieredGlobalShipFromStoreMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgsfsma.Bounds))
}

func (tgsfsma *TieredGlobalShipFromStoreMappingAdjuster) Adjust(item *GlobalShipFromStoreMapping, value float64) float64 {
	for index := range len(tgsfsma.Bounds) {
		if value <= tgsfsma.Bounds[index] && index < len(tgsfsma.Rates) {
			return value * tgsfsma.Rates[index]
		}
	}
	return value
}

// GlobalShipFromStoreMappingEngine runs the global ship from store mapping steps in order and keeps a trace
// of each.
type GlobalShipFromStoreMappingEngine struct {
	Steps   []GlobalShipFromStoreMappingAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalShipFromStoreMappingEngine) Evaluate(item *GlobalShipFromStoreMapping) float64 {
	current := item.AdjustedTotal()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalShipFromStoreMappingEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalShipFromStoreMappingEngine) EvaluateAll(items []*GlobalShipFromStoreMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalShipFromStoreMappingEngine() *GlobalShipFromStoreMappingEngine {
	return &GlobalShipFromStoreMappingEngine{
		Steps: []GlobalShipFromStoreMappingAdjuster{
			&SourceGlobalShipFromStoreMappingAdjuster{Factors: map[string]float64{"south": 0.74}},
			&MinimumGlobalShipFromStoreMappingAdjuster{Minimum: 27.7},
			&CapGlobalShipFromStoreMappingAdjuster{Cap: 5088.0},
			&TieredGlobalShipFromStoreMappingAdjuster{
				Bounds: []float64{5087.0, 5675.0, 8838.0},
				Rates:  []float64{0.93, 1.13, 0.87},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 17303.1,
	}
}

// GlobalShipFromStoreMappingReport totals of global ship from store mappings by source.
type GlobalShipFromStoreMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalShipFromStoreMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalShipFromStoreMappingReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"source", "count", "total", "share"})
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

func BuildGlobalShipFromStoreMappingReport(title string, items []*GlobalShipFromStoreMapping, clockValue clock.Clock) *GlobalShipFromStoreMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &GlobalShipFromStoreMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalShipFromStoreMappingCoordinator moves global ship from store mappings through their life cycle and
// keeps a journal of what it did.
type GlobalShipFromStoreMappingCoordinator struct {
	Store     GlobalShipFromStoreMappingStore
	Validator *GlobalShipFromStoreMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalShipFromStoreMappingEngine
}

func (g *GlobalShipFromStoreMappingCoordinator) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalShipFromStoreMappingCoordinator) Start(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global ship from store mapping %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalShipFromStoreMappingStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (g *GlobalShipFromStoreMappingCoordinator) Settle(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global ship from store mapping %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalShipFromStoreMappingStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (g *GlobalShipFromStoreMappingCoordinator) Evaluate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global ship from store mapping %v not found", code)
	}
	result := g.Engine.Evaluate(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalShipFromStoreMappingCoordinator) ReviewStale(cutoff int) int {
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

func NewGlobalShipFromStoreMappingCoordinator(store GlobalShipFromStoreMappingStore, clockValue clock.Clock) *GlobalShipFromStoreMappingCoordinator {
	return &GlobalShipFromStoreMappingCoordinator{
		Store:     store,
		Validator: DefaultGlobalShipFromStoreMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalShipFromStoreMappingEngine(),
	}
}

// ProbeGlobalShipFromStoreMapping runs the default retry policy against a probe that succeeds late.
func ProbeGlobalShipFromStoreMapping() int {
	policy := retry.DefaultPolicy("global-ship-from-store-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalShipFromStoreMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func GlobalShipFromStoreMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
