// Package stockallocation holds the capped safety stock allocation records of replenishment's safety stock
// work, and the rules, stores, and calculations around them.
package stockallocation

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

// CappedSafetyStockAllocationStatus where a capped safety stock allocation is in its life cycle.
type CappedSafetyStockAllocationStatus string

const (
	CappedSafetyStockAllocationStatusNew     CappedSafetyStockAllocationStatus = "new"
	CappedSafetyStockAllocationStatusQueued  CappedSafetyStockAllocationStatus = "queued"
	CappedSafetyStockAllocationStatusRunning CappedSafetyStockAllocationStatus = "running"
	CappedSafetyStockAllocationStatusDone    CappedSafetyStockAllocationStatus = "done"
	CappedSafetyStockAllocationStatusFailed  CappedSafetyStockAllocationStatus = "failed"
)

// CappedSafetyStockAllocation is one capped safety stock allocation, with what the planners need to act on
// it.
type CappedSafetyStockAllocation struct {
	Code       string
	Title      string
	WindowDays int
	Retries    int
	Country    string
	ListPrice  float64
	UnitPrice  float64
	Unit       string
	Attempts   int
	Status     CappedSafetyStockAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedSafetyStockAllocation) IsTerminal() bool {
	switch c.Status {
	case CappedSafetyStockAllocationStatusFailed:
		return true
	}
	return false
}

func (c *CappedSafetyStockAllocation) CanMoveTo(next CappedSafetyStockAllocationStatus) bool {
	switch c.Status {
	case CappedSafetyStockAllocationStatusNew:
		switch next {
		case CappedSafetyStockAllocationStatusRunning, CappedSafetyStockAllocationStatusDone:
			return true
		}
		return false
	case CappedSafetyStockAllocationStatusQueued:
		switch next {
		case CappedSafetyStockAllocationStatusFailed:
			return true
		}
		return false
	case CappedSafetyStockAllocationStatusRunning:
		switch next {
		case CappedSafetyStockAllocationStatusFailed:
			return true
		}
		return false
	case CappedSafetyStockAllocationStatusDone:
		switch next {
		case CappedSafetyStockAllocationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedSafetyStockAllocation) MoveTo(next CappedSafetyStockAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped safety stock allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedSafetyStockAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CappedSafetyStockAllocation) NetValue() float64 {
	return math.Round((float64(c.Attempts)+c.ListPrice)*100) / 100
}

func (c *CappedSafetyStockAllocation) Copy() *CappedSafetyStockAllocation {
	return &CappedSafetyStockAllocation{
		Code:       c.Code,
		Title:      c.Title,
		WindowDays: c.WindowDays,
		Retries:    c.Retries,
		Country:    c.Country,
		ListPrice:  c.ListPrice,
		UnitPrice:  c.UnitPrice,
		Unit:       c.Unit,
		Attempts:   c.Attempts,
		Status:     c.Status,
	}
}

func (c *CappedSafetyStockAllocation) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCappedSafetyStockAllocation starts a capped safety stock allocation in status new.
func NewCappedSafetyStockAllocation(code string, title string) *CappedSafetyStockAllocation {
	return &CappedSafetyStockAllocation{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Retries:    0,
		Country:    "",
		ListPrice:  0.0,
		UnitPrice:  0.0,
		Unit:       "",
		Attempts:   0,
		Status:     CappedSafetyStockAllocationStatusNew,
	}
}

// CappedSafetyStockAllocationRule is a rule a capped safety stock allocation must pass. Check returns its
// problems, or none.
type CappedSafetyStockAllocationRule interface {
	Check(item *CappedSafetyStockAllocation) []string
}

type CappedSafetyStockAllocationUnitLengthRule struct {
	MaxLength int
}

var _ CappedSafetyStockAllocationRule = (*CappedSafetyStockAllocationUnitLengthRule)(nil)

func (c *CappedSafetyStockAllocationUnitLengthRule) Check(item *CappedSafetyStockAllocation) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedSafetyStockAllocationWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ CappedSafetyStockAllocationRule = (*CappedSafetyStockAllocationWindowDaysRangeRule)(nil)

func (c *CappedSafetyStockAllocationWindowDaysRangeRule) Check(item *CappedSafetyStockAllocation) []string {
	value := item.WindowDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, c.Max))
	}
	return problems
}

type CappedSafetyStockAllocationRequiredUnitRule struct {
	Message string
}

var _ CappedSafetyStockAllocationRule = (*CappedSafetyStockAllocationRequiredUnitRule)(nil)

func (c *CappedSafetyStockAllocationRequiredUnitRule) Check(item *CappedSafetyStockAllocation) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedSafetyStockAllocationCodeLengthRule struct {
	MaxLength int
}

var _ CappedSafetyStockAllocationRule = (*CappedSafetyStockAllocationCodeLengthRule)(nil)

func (c *CappedSafetyStockAllocationCodeLengthRule) Check(item *CappedSafetyStockAllocation) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedSafetyStockAllocationRequiredCodeRule struct {
	Message string
}

var _ CappedSafetyStockAllocationRule = (*CappedSafetyStockAllocationRequiredCodeRule)(nil)

func (c *CappedSafetyStockAllocationRequiredCodeRule) Check(item *CappedSafetyStockAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedSafetyStockAllocationAllowedUnitRule struct {
	Allowed []string
}

var _ CappedSafetyStockAllocationRule = (*CappedSafetyStockAllocationAllowedUnitRule)(nil)

func (c *CappedSafetyStockAllocationAllowedUnitRule) Check(item *CappedSafetyStockAllocation) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is unknown", item.Unit)}
	}
	return []string{}
}

// CappedSafetyStockAllocationValidator runs every rule of a capped safety stock allocation.
type CappedSafetyStockAllocationValidator struct {
	Rules []CappedSafetyStockAllocationRule
}

func (c *CappedSafetyStockAllocationValidator) Validate(item *CappedSafetyStockAllocation) []string {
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

func (c *CappedSafetyStockAllocationValidator) RequireValid(item *CappedSafetyStockAllocation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedSafetyStockAllocationValidator) ValidateAll(items []*CappedSafetyStockAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedSafetyStockAllocationValidator() *CappedSafetyStockAllocationValidator {
	return &CappedSafetyStockAllocationValidator{
		Rules: []CappedSafetyStockAllocationRule{
			&CappedSafetyStockAllocationUnitLengthRule{MaxLength: 120},
			&CappedSafetyStockAllocationWindowDaysRangeRule{Min: 32, Max: 3600},
			&CappedSafetyStockAllocationRequiredUnitRule{
				Message: "capped safety stock allocation needs an entry",
			},
			&CappedSafetyStockAllocationCodeLengthRule{MaxLength: 32},
			&CappedSafetyStockAllocationRequiredCodeRule{
				Message: "capped safety stock allocation needs an entry",
			},
			&CappedSafetyStockAllocationAllowedUnitRule{Allowed: []string{"scheduled", "scheduled"}},
		},
	}
}

// CappedSafetyStockAllocationStore keeps capped safety stock allocations by code.
type CappedSafetyStockAllocationStore interface {
	Find(code string) (*CappedSafetyStockAllocation, bool)
	Save(item *CappedSafetyStockAllocation)
	Remove(code string) bool
	List() []*CappedSafetyStockAllocation
}

// MemoryCappedSafetyStockAllocationStore keeps records in memory, in the order they were first saved.
type MemoryCappedSafetyStockAllocationStore struct {
	Items map[string]*CappedSafetyStockAllocation
	Order []string
}

var _ CappedSafetyStockAllocationStore = (*MemoryCappedSafetyStockAllocationStore)(nil)

func (m *MemoryCappedSafetyStockAllocationStore) Find(code string) (*CappedSafetyStockAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedSafetyStockAllocationStore) Save(item *CappedSafetyStockAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedSafetyStockAllocationStore) Remove(code string) bool {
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

func (m *MemoryCappedSafetyStockAllocationStore) List() []*CappedSafetyStockAllocation {
	out := []*CappedSafetyStockAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedSafetyStockAllocationStore() CappedSafetyStockAllocationStore {
	return &MemoryCappedSafetyStockAllocationStore{
		Items: map[string]*CappedSafetyStockAllocation{},
		Order: []string{},
	}
}

// CachedCappedSafetyStockAllocationStore serves reads from a short-lived cache in front of another store.
type CachedCappedSafetyStockAllocationStore struct {
	Inner  CappedSafetyStockAllocationStore
	Cache  *cache.TTLCache[*CappedSafetyStockAllocation]
	Hits   int
	Misses int
}

var _ CappedSafetyStockAllocationStore = (*CachedCappedSafetyStockAllocationStore)(nil)

func (c *CachedCappedSafetyStockAllocationStore) Find(code string) (*CappedSafetyStockAllocation, bool) {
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

func (c *CachedCappedSafetyStockAllocationStore) Save(item *CappedSafetyStockAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedSafetyStockAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedSafetyStockAllocationStore) List() []*CappedSafetyStockAllocation {
	return c.Inner.List()
}

func NewCachedCappedSafetyStockAllocationStore(inner CappedSafetyStockAllocationStore, ttl int, clockValue clock.Clock) CappedSafetyStockAllocationStore {
	return &CachedCappedSafetyStockAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedSafetyStockAllocation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedSafetyStockAllocationQuery selects capped safety stock allocations. Empty fields match all.
type CappedSafetyStockAllocationQuery struct {
	Country     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (c *CappedSafetyStockAllocationQuery) Matches(item *CappedSafetyStockAllocation) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Attempts < c.MinAttempts {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedSafetyStockAllocationQuery) Apply(items []*CappedSafetyStockAllocation) []*CappedSafetyStockAllocation {
	matched := collections.Filter(items, func(candidate *CappedSafetyStockAllocation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedSafetyStockAllocations(store CappedSafetyStockAllocationStore, query *CappedSafetyStockAllocationQuery) []*CappedSafetyStockAllocation {
	return query.Apply(store.List())
}

// CappedSafetyStockAllocationStep is one step of the capped safety stock allocation calculation.
type CappedSafetyStockAllocationStep interface {
	Describe() string
	Adjust(item *CappedSafetyStockAllocation, value float64) float64
}

type MinimumCappedSafetyStockAllocationAdjuster struct {
	Minimum float64
}

var _ CappedSafetyStockAllocationStep = (*MinimumCappedSafetyStockAllocationAdjuster)(nil)

func (m *MinimumCappedSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedSafetyStockAllocationAdjuster) Adjust(item *CappedSafetyStockAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapCappedSafetyStockAllocationAdjuster struct {
	Cap float64
}

var _ CappedSafetyStockAllocationStep = (*CapCappedSafetyStockAllocationAdjuster)(nil)

func (c *CapCappedSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedSafetyStockAllocationAdjuster) Adjust(item *CappedSafetyStockAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type CountryCappedSafetyStockAllocationAdjuster struct {
	Factors map[string]float64
}

var _ CappedSafetyStockAllocationStep = (*CountryCappedSafetyStockAllocationAdjuster)(nil)

func (c *CountryCappedSafetyStockAllocationAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCappedSafetyStockAllocationAdjuster) Adjust(item *CappedSafetyStockAllocation, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentCappedSafetyStockAllocationAdjuster struct {
	Percent float64
}

var _ CappedSafetyStockAllocationStep = (*PercentCappedSafetyStockAllocationAdjuster)(nil)

func (p *PercentCappedSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedSafetyStockAllocationAdjuster) Adjust(item *CappedSafetyStockAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCappedSafetyStockAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedSafetyStockAllocationStep = (*TieredCappedSafetyStockAllocationAdjuster)(nil)

func (tcssaa *TieredCappedSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcssaa.Bounds))
}

func (tcssaa *TieredCappedSafetyStockAllocationAdjuster) Adjust(item *CappedSafetyStockAllocation, value float64) float64 {
	for index := range len(tcssaa.Bounds) {
		if value <= tcssaa.Bounds[index] && index < len(tcssaa.Rates) {
			return value * tcssaa.Rates[index]
		}
	}
	return value
}

// CappedSafetyStockAllocationEngine runs the capped safety stock allocation steps in order and keeps a trace
// of each.
type CappedSafetyStockAllocationEngine struct {
	Steps   []CappedSafetyStockAllocationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedSafetyStockAllocationEngine) Price(item *CappedSafetyStockAllocation) float64 {
	current := item.NetValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedSafetyStockAllocationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedSafetyStockAllocationEngine) EvaluateAll(items []*CappedSafetyStockAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedSafetyStockAllocationEngine() *CappedSafetyStockAllocationEngine {
	return &CappedSafetyStockAllocationEngine{
		Steps: []CappedSafetyStockAllocationStep{
			&MinimumCappedSafetyStockAllocationAdjuster{Minimum: 9.6},
			&CapCappedSafetyStockAllocationAdjuster{Cap: 36464.0},
			&CountryCappedSafetyStockAllocationAdjuster{Factors: map[string]float64{"south": 1.13}},
			&PercentCappedSafetyStockAllocationAdjuster{Percent: -9.5},
			&TieredCappedSafetyStockAllocationAdjuster{
				Bounds: []float64{3606.0, 5584.0, 8583.0},
				Rates:  []float64{1.17, 0.84, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 30778.9,
	}
}

// CappedSafetyStockAllocationReport totals of capped safety stock allocations by country.
type CappedSafetyStockAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedSafetyStockAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedSafetyStockAllocationReport) Render() string {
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

func BuildCappedSafetyStockAllocationReport(title string, items []*CappedSafetyStockAllocation, clockValue clock.Clock) *CappedSafetyStockAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &CappedSafetyStockAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedSafetyStockAllocationService moves capped safety stock allocations through their life cycle and keeps
// a journal of what it did.
type CappedSafetyStockAllocationService struct {
	Store     CappedSafetyStockAllocationStore
	Validator *CappedSafetyStockAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedSafetyStockAllocationEngine
}

func (c *CappedSafetyStockAllocationService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedSafetyStockAllocationService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped safety stock allocation %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedSafetyStockAllocationStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CappedSafetyStockAllocationService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped safety stock allocation %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedSafetyStockAllocationStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CappedSafetyStockAllocationService) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped safety stock allocation %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedSafetyStockAllocationService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedSafetyStockAllocationService(store CappedSafetyStockAllocationStore, clockValue clock.Clock) *CappedSafetyStockAllocationService {
	return &CappedSafetyStockAllocationService{
		Store:     store,
		Validator: DefaultCappedSafetyStockAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedSafetyStockAllocationEngine(),
	}
}

// CappedSafetyStockAllocationBudgetFit counts how many amounts fit in a budget of 81772.0, in order.
func CappedSafetyStockAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81772.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCappedSafetyStockAllocation runs the default retry policy against a probe that succeeds late.
func ProbeCappedSafetyStockAllocation() int {
	policy := retry.DefaultPolicy("capped-safety-stock-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
