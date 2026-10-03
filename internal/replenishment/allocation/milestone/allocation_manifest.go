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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationManifestStatus where a allocation manifest is in its life cycle.
type AllocationManifestStatus string

const (
	AllocationManifestStatusDraft     AllocationManifestStatus = "draft"
	AllocationManifestStatusPending   AllocationManifestStatus = "pending"
	AllocationManifestStatusActive    AllocationManifestStatus = "active"
	AllocationManifestStatusSuspended AllocationManifestStatus = "suspended"
	AllocationManifestStatusClosed    AllocationManifestStatus = "closed"
)

// AllocationManifest is a allocation manifest. Its code is unique within a tenant.
type AllocationManifest struct {
	Code       string
	Label      string
	SKU        string
	StoreID    string
	MarginRate float64
	Status     AllocationManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationManifest) IsTerminal() bool {
	switch a.Status {
	case AllocationManifestStatusClosed:
		return true
	}
	return false
}

func (a *AllocationManifest) CanMoveTo(next AllocationManifestStatus) bool {
	switch a.Status {
	case AllocationManifestStatusDraft:
		switch next {
		case AllocationManifestStatusPending, AllocationManifestStatusSuspended:
			return true
		}
		return false
	case AllocationManifestStatusPending:
		return next == AllocationManifestStatusActive || next == AllocationManifestStatusSuspended
	case AllocationManifestStatusActive:
		switch next {
		case AllocationManifestStatusSuspended, AllocationManifestStatusClosed:
			return true
		}
		return false
	case AllocationManifestStatusSuspended:
		switch next {
		case AllocationManifestStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationManifest) MoveTo(next AllocationManifestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation manifest %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationManifest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AllocationManifest) MeasuredValue() float64 {
	return a.MarginRate
}

func (a *AllocationManifest) Copy() *AllocationManifest {
	return &AllocationManifest{
		Code:       a.Code,
		Label:      a.Label,
		SKU:        a.SKU,
		StoreID:    a.StoreID,
		MarginRate: a.MarginRate,
		Status:     a.Status,
	}
}

func (a *AllocationManifest) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationManifest starts a allocation manifest in status draft.
func NewAllocationManifest(code string, label string) *AllocationManifest {
	return &AllocationManifest{
		Code:       code,
		Label:      label,
		SKU:        "",
		StoreID:    "",
		MarginRate: 0.0,
		Status:     AllocationManifestStatusDraft,
	}
}

// AllocationManifestRule is a rule a allocation manifest must pass. Check returns its problems, or none.
type AllocationManifestRule interface {
	Check(item *AllocationManifest) []string
}

type AllocationManifestMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationManifestRule = (*AllocationManifestMarginRateRangeRule)(nil)

func (a *AllocationManifestMarginRateRangeRule) Check(item *AllocationManifest) []string {
	value := item.MarginRate
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationManifestCodePrefixRule struct {
	Prefix string
}

var _ AllocationManifestRule = (*AllocationManifestCodePrefixRule)(nil)

func (a *AllocationManifestCodePrefixRule) Check(item *AllocationManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationManifestRequiredSKURule struct {
	Message string
}

var _ AllocationManifestRule = (*AllocationManifestRequiredSKURule)(nil)

func (a *AllocationManifestRequiredSKURule) Check(item *AllocationManifest) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationManifestValidator runs every rule of a allocation manifest.
type AllocationManifestValidator struct {
	Rules []AllocationManifestRule
}

func (a *AllocationManifestValidator) Validate(item *AllocationManifest) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationManifestValidator) RequireValid(item *AllocationManifest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationManifestValidator) ValidateAll(items []*AllocationManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationManifestValidator() *AllocationManifestValidator {
	return &AllocationManifestValidator{
		Rules: []AllocationManifestRule{
			&AllocationManifestMarginRateRangeRule{Min: 3.4, Max: 613.5},
			&AllocationManifestCodePrefixRule{Prefix: "OPS"},
			&AllocationManifestRequiredSKURule{Message: "allocation manifest needs this field"},
		},
	}
}

// AllocationManifestStore keeps allocation manifests by code.
type AllocationManifestStore interface {
	Find(code string) (*AllocationManifest, bool)
	Save(item *AllocationManifest)
	Remove(code string) bool
	List() []*AllocationManifest
}

// MemoryAllocationManifestStore keeps records in memory, in the order they were first saved.
type MemoryAllocationManifestStore struct {
	Items map[string]*AllocationManifest
	Order []string
}

var _ AllocationManifestStore = (*MemoryAllocationManifestStore)(nil)

func (m *MemoryAllocationManifestStore) Find(code string) (*AllocationManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationManifestStore) Save(item *AllocationManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationManifestStore) Remove(code string) bool {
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

func (m *MemoryAllocationManifestStore) List() []*AllocationManifest {
	out := []*AllocationManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationManifestStore() AllocationManifestStore {
	return &MemoryAllocationManifestStore{Items: map[string]*AllocationManifest{}, Order: []string{}}
}

// CachedAllocationManifestStore serves reads from a short-lived cache in front of another store.
type CachedAllocationManifestStore struct {
	Inner  AllocationManifestStore
	Cache  *cache.TTLCache[*AllocationManifest]
	Hits   int
	Misses int
}

var _ AllocationManifestStore = (*CachedAllocationManifestStore)(nil)

func (c *CachedAllocationManifestStore) Find(code string) (*AllocationManifest, bool) {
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

func (c *CachedAllocationManifestStore) Save(item *AllocationManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationManifestStore) List() []*AllocationManifest {
	return c.Inner.List()
}

func NewCachedAllocationManifestStore(inner AllocationManifestStore, ttl int, clockValue clock.Clock) AllocationManifestStore {
	return &CachedAllocationManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationManifestQuery selects allocation manifests. Empty fields match all.
type AllocationManifestQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (a *AllocationManifestQuery) Matches(item *AllocationManifest) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.MarginRate < a.MinMarginRate {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationManifestQuery) Apply(items []*AllocationManifest) []*AllocationManifest {
	matched := collections.Filter(items, func(candidate *AllocationManifest) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationManifests(store AllocationManifestStore, query *AllocationManifestQuery) []*AllocationManifest {
	return query.Apply(store.List())
}

// AllocationManifestModifier is one step of the allocation manifest calculation.
type AllocationManifestModifier interface {
	Describe() string
	Adjust(item *AllocationManifest, value float64) float64
}

type LabelAllocationManifestAdjuster struct {
	Factors map[string]float64
}

var _ AllocationManifestModifier = (*LabelAllocationManifestAdjuster)(nil)

func (l *LabelAllocationManifestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAllocationManifestAdjuster) Adjust(item *AllocationManifest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredAllocationManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationManifestModifier = (*TieredAllocationManifestAdjuster)(nil)

func (tama *TieredAllocationManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tama.Bounds))
}

func (tama *TieredAllocationManifestAdjuster) Adjust(item *AllocationManifest, value float64) float64 {
	for index := range len(tama.Bounds) {
		if value <= tama.Bounds[index] && index < len(tama.Rates) {
			return value * tama.Rates[index]
		}
	}
	return value
}

type AllocationManifestMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ AllocationManifestModifier = (*AllocationManifestMarginRateOffsetAdjuster)(nil)

func (a *AllocationManifestMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", a.Weight)
}

func (a *AllocationManifestMarginRateOffsetAdjuster) Adjust(item *AllocationManifest, value float64) float64 {
	return value + item.MarginRate*a.Weight
}

// AllocationManifestEngine runs the allocation manifest steps in order and keeps a trace of each.
type AllocationManifestEngine struct {
	Steps   []AllocationManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationManifestEngine) Compute(item *AllocationManifest) float64 {
	current := item.MeasuredValue()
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

func (a *AllocationManifestEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationManifestEngine) EvaluateAll(items []*AllocationManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAllocationManifestEngine() *AllocationManifestEngine {
	return &AllocationManifestEngine{
		Steps: []AllocationManifestModifier{
			&LabelAllocationManifestAdjuster{
				Factors: map[string]float64{"east": 0.81, "retail": 0.85, "north": 0.75},
			},
			&TieredAllocationManifestAdjuster{
				Bounds: []float64{2711.0, 3547.0, 7607.0},
				Rates:  []float64{1.1, 0.81, 1.12},
			},
			&AllocationManifestMarginRateOffsetAdjuster{Weight: 1.2},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 79729.1,
	}
}

// AllocationManifestReport totals of allocation manifests by label.
type AllocationManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationManifestReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationManifestReport(title string, items []*AllocationManifest, clockValue clock.Clock) *AllocationManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AllocationManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AllocationManifestService moves allocation manifests through their life cycle and keeps a journal of what
// it did.
type AllocationManifestService struct {
	Store     AllocationManifestStore
	Validator *AllocationManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AllocationManifestEngine
}

func (a *AllocationManifestService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationManifestService) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation manifest %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationManifestStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AllocationManifestService) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation manifest %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationManifestStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AllocationManifestService) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("allocation manifest %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AllocationManifestService) Audit(cutoff int) int {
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

func NewAllocationManifestService(store AllocationManifestStore, clockValue clock.Clock) *AllocationManifestService {
	return &AllocationManifestService{
		Store:     store,
		Validator: DefaultAllocationManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAllocationManifestEngine(),
	}
}

// ClassifyAllocationManifest names the band a allocation manifest score falls in.
func ClassifyAllocationManifest(score float64) string {
	if score < 12.5 {
		return "elevated"
	}
	if score < 37.4 {
		return "medium"
	}
	if score < 46.9 {
		return "minimal"
	}
	if score < 94.1 {
		return "high"
	}
	return "low"
}

// AllocationManifestBudgetFit counts how many amounts fit in a budget of 75698.0, in order.
func AllocationManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75698.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AllocationManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func AllocationManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
