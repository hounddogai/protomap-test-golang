package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackPickupSlotSegmentStatus where a fallback pickup slot segment is in its life cycle.
type FallbackPickupSlotSegmentStatus string

const (
	FallbackPickupSlotSegmentStatusIdle     FallbackPickupSlotSegmentStatus = "idle"
	FallbackPickupSlotSegmentStatusWarming  FallbackPickupSlotSegmentStatus = "warming"
	FallbackPickupSlotSegmentStatusReady    FallbackPickupSlotSegmentStatus = "ready"
	FallbackPickupSlotSegmentStatusDraining FallbackPickupSlotSegmentStatus = "draining"
	FallbackPickupSlotSegmentStatusStopped  FallbackPickupSlotSegmentStatus = "stopped"
)

// FallbackPickupSlotSegment is the record of a fallback pickup slot segment and its current status.
type FallbackPickupSlotSegment struct {
	Code      string
	Title     string
	Timezone  string
	Active    bool
	Archived  bool
	UpdatedAt int
	Country   string
	Summary   string
	Priority  int
	Status    FallbackPickupSlotSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPickupSlotSegment) IsTerminal() bool {
	switch f.Status {
	case FallbackPickupSlotSegmentStatusStopped:
		return true
	}
	return false
}

func (f *FallbackPickupSlotSegment) CanMoveTo(next FallbackPickupSlotSegmentStatus) bool {
	switch f.Status {
	case FallbackPickupSlotSegmentStatusIdle:
		return next == FallbackPickupSlotSegmentStatusWarming || next == FallbackPickupSlotSegmentStatusDraining
	case FallbackPickupSlotSegmentStatusWarming:
		switch next {
		case FallbackPickupSlotSegmentStatusReady, FallbackPickupSlotSegmentStatusStopped:
			return true
		}
		return false
	case FallbackPickupSlotSegmentStatusReady:
		return next == FallbackPickupSlotSegmentStatusDraining || next == FallbackPickupSlotSegmentStatusStopped
	case FallbackPickupSlotSegmentStatusDraining:
		switch next {
		case FallbackPickupSlotSegmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackPickupSlotSegment) MoveTo(next FallbackPickupSlotSegmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback pickup slot segment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackPickupSlotSegment) Label() string {
	return fmt.Sprintf("%v %v", "fallback pickup slot segment", f.Code)
}

func (f *FallbackPickupSlotSegment) WeightedExposure() float64 {
	return math.Round((float64(f.Priority)-float64(f.UpdatedAt))*100) / 100
}

func (f *FallbackPickupSlotSegment) Copy() *FallbackPickupSlotSegment {
	return &FallbackPickupSlotSegment{
		Code:      f.Code,
		Title:     f.Title,
		Timezone:  f.Timezone,
		Active:    f.Active,
		Archived:  f.Archived,
		UpdatedAt: f.UpdatedAt,
		Country:   f.Country,
		Summary:   f.Summary,
		Priority:  f.Priority,
		Status:    f.Status,
	}
}

func (f *FallbackPickupSlotSegment) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFallbackPickupSlotSegment starts a fallback pickup slot segment in status idle.
func NewFallbackPickupSlotSegment(code string, title string) *FallbackPickupSlotSegment {
	return &FallbackPickupSlotSegment{
		Code:      code,
		Title:     title,
		Timezone:  "",
		Active:    false,
		Archived:  false,
		UpdatedAt: 0,
		Country:   "",
		Summary:   "",
		Priority:  0,
		Status:    FallbackPickupSlotSegmentStatusIdle,
	}
}

// FallbackPickupSlotSegmentRule is a rule a fallback pickup slot segment must pass. Check returns its
// problems, or none.
type FallbackPickupSlotSegmentRule interface {
	Check(item *FallbackPickupSlotSegment) []string
}

type FallbackPickupSlotSegmentRequiredCountryRule struct {
	Message string
}

var _ FallbackPickupSlotSegmentRule = (*FallbackPickupSlotSegmentRequiredCountryRule)(nil)

func (f *FallbackPickupSlotSegmentRequiredCountryRule) Check(item *FallbackPickupSlotSegment) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPickupSlotSegmentUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ FallbackPickupSlotSegmentRule = (*FallbackPickupSlotSegmentUpdatedAtRangeRule)(nil)

func (f *FallbackPickupSlotSegmentUpdatedAtRangeRule) Check(item *FallbackPickupSlotSegment) []string {
	value := item.UpdatedAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackPickupSlotSegmentRequiredTitleRule struct {
	Message string
}

var _ FallbackPickupSlotSegmentRule = (*FallbackPickupSlotSegmentRequiredTitleRule)(nil)

func (f *FallbackPickupSlotSegmentRequiredTitleRule) Check(item *FallbackPickupSlotSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPickupSlotSegmentPriorityRangeRule struct {
	Min int
	Max int
}

var _ FallbackPickupSlotSegmentRule = (*FallbackPickupSlotSegmentPriorityRangeRule)(nil)

func (f *FallbackPickupSlotSegmentPriorityRangeRule) Check(item *FallbackPickupSlotSegment) []string {
	value := item.Priority
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, f.Max))
	}
	return problems
}

// FallbackPickupSlotSegmentValidator runs every rule of a fallback pickup slot segment.
type FallbackPickupSlotSegmentValidator struct {
	Rules []FallbackPickupSlotSegmentRule
}

func (f *FallbackPickupSlotSegmentValidator) Validate(item *FallbackPickupSlotSegment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackPickupSlotSegmentValidator) RequireValid(item *FallbackPickupSlotSegment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPickupSlotSegmentValidator) ValidateAll(items []*FallbackPickupSlotSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPickupSlotSegmentValidator() *FallbackPickupSlotSegmentValidator {
	return &FallbackPickupSlotSegmentValidator{
		Rules: []FallbackPickupSlotSegmentRule{
			&FallbackPickupSlotSegmentRequiredCountryRule{
				Message: "fallback pickup slot segment needs an entry",
			},
			&FallbackPickupSlotSegmentUpdatedAtRangeRule{Min: 64, Max: 120},
			&FallbackPickupSlotSegmentRequiredTitleRule{Message: "fallback pickup slot segment needs an entry"},
			&FallbackPickupSlotSegmentPriorityRangeRule{Min: 64, Max: 80},
		},
	}
}

// FallbackPickupSlotSegmentStore keeps fallback pickup slot segments by code.
type FallbackPickupSlotSegmentStore interface {
	Find(code string) (*FallbackPickupSlotSegment, bool)
	Save(item *FallbackPickupSlotSegment)
	Remove(code string) bool
	List() []*FallbackPickupSlotSegment
}

// MemoryFallbackPickupSlotSegmentStore keeps records in memory, in the order they were first saved.
type MemoryFallbackPickupSlotSegmentStore struct {
	Items map[string]*FallbackPickupSlotSegment
	Order []string
}

var _ FallbackPickupSlotSegmentStore = (*MemoryFallbackPickupSlotSegmentStore)(nil)

func (m *MemoryFallbackPickupSlotSegmentStore) Find(code string) (*FallbackPickupSlotSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackPickupSlotSegmentStore) Save(item *FallbackPickupSlotSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackPickupSlotSegmentStore) Remove(code string) bool {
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

func (m *MemoryFallbackPickupSlotSegmentStore) List() []*FallbackPickupSlotSegment {
	out := []*FallbackPickupSlotSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackPickupSlotSegmentStore() FallbackPickupSlotSegmentStore {
	return &MemoryFallbackPickupSlotSegmentStore{
		Items: map[string]*FallbackPickupSlotSegment{},
		Order: []string{},
	}
}

// CachedFallbackPickupSlotSegmentStore serves reads from a short-lived cache in front of another store.
type CachedFallbackPickupSlotSegmentStore struct {
	Inner  FallbackPickupSlotSegmentStore
	Cache  *cache.TTLCache[*FallbackPickupSlotSegment]
	Hits   int
	Misses int
}

var _ FallbackPickupSlotSegmentStore = (*CachedFallbackPickupSlotSegmentStore)(nil)

func (c *CachedFallbackPickupSlotSegmentStore) Find(code string) (*FallbackPickupSlotSegment, bool) {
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

func (c *CachedFallbackPickupSlotSegmentStore) Save(item *FallbackPickupSlotSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackPickupSlotSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackPickupSlotSegmentStore) List() []*FallbackPickupSlotSegment {
	return c.Inner.List()
}

func NewCachedFallbackPickupSlotSegmentStore(inner FallbackPickupSlotSegmentStore, ttl int, clockValue clock.Clock) FallbackPickupSlotSegmentStore {
	return &CachedFallbackPickupSlotSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackPickupSlotSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackPickupSlotSegmentQuery selects fallback pickup slot segments. Empty fields match all.
type FallbackPickupSlotSegmentQuery struct {
	Country     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (f *FallbackPickupSlotSegmentQuery) Matches(item *FallbackPickupSlotSegment) bool {
	if f.Country != "" && text.Normalize(item.Country) != text.Normalize(f.Country) {
		return false
	}
	if item.Priority < f.MinPriority {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackPickupSlotSegmentQuery) Apply(items []*FallbackPickupSlotSegment) []*FallbackPickupSlotSegment {
	matched := collections.Filter(items, func(candidate *FallbackPickupSlotSegment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackPickupSlotSegments(store FallbackPickupSlotSegmentStore, query *FallbackPickupSlotSegmentQuery) []*FallbackPickupSlotSegment {
	return query.Apply(store.List())
}

// FallbackPickupSlotSegmentFactor is one step of the fallback pickup slot segment calculation.
type FallbackPickupSlotSegmentFactor interface {
	Describe() string
	Adjust(item *FallbackPickupSlotSegment, value float64) float64
}

type CapFallbackPickupSlotSegmentAdjuster struct {
	Cap float64
}

var _ FallbackPickupSlotSegmentFactor = (*CapFallbackPickupSlotSegmentAdjuster)(nil)

func (c *CapFallbackPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackPickupSlotSegmentAdjuster) Adjust(item *FallbackPickupSlotSegment, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedFallbackPickupSlotSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackPickupSlotSegmentFactor = (*FlaggedFallbackPickupSlotSegmentAdjuster)(nil)

func (f *FlaggedFallbackPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackPickupSlotSegmentAdjuster) Adjust(item *FallbackPickupSlotSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountryFallbackPickupSlotSegmentAdjuster struct {
	Factors map[string]float64
}

var _ FallbackPickupSlotSegmentFactor = (*CountryFallbackPickupSlotSegmentAdjuster)(nil)

func (c *CountryFallbackPickupSlotSegmentAdjuster) Describe() string {
	return "by country"
}

func (c *CountryFallbackPickupSlotSegmentAdjuster) Adjust(item *FallbackPickupSlotSegment, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFallbackPickupSlotSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackPickupSlotSegmentFactor = (*TieredFallbackPickupSlotSegmentAdjuster)(nil)

func (tfpssa *TieredFallbackPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfpssa.Bounds))
}

func (tfpssa *TieredFallbackPickupSlotSegmentAdjuster) Adjust(item *FallbackPickupSlotSegment, value float64) float64 {
	for index := range len(tfpssa.Bounds) {
		if value <= tfpssa.Bounds[index] && index < len(tfpssa.Rates) {
			return value * tfpssa.Rates[index]
		}
	}
	return value
}

type PercentFallbackPickupSlotSegmentAdjuster struct {
	Percent float64
}

var _ FallbackPickupSlotSegmentFactor = (*PercentFallbackPickupSlotSegmentAdjuster)(nil)

func (p *PercentFallbackPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackPickupSlotSegmentAdjuster) Adjust(item *FallbackPickupSlotSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingFallbackPickupSlotSegmentAdjuster struct {
	Step float64
}

var _ FallbackPickupSlotSegmentFactor = (*RoundingFallbackPickupSlotSegmentAdjuster)(nil)

func (r *RoundingFallbackPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackPickupSlotSegmentAdjuster) Adjust(item *FallbackPickupSlotSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FallbackPickupSlotSegmentEngine runs the fallback pickup slot segment steps in order and keeps a trace of
// each.
type FallbackPickupSlotSegmentEngine struct {
	Steps   []FallbackPickupSlotSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackPickupSlotSegmentEngine) Evaluate(item *FallbackPickupSlotSegment) float64 {
	current := item.WeightedExposure()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackPickupSlotSegmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackPickupSlotSegmentEngine) EvaluateAll(items []*FallbackPickupSlotSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFallbackPickupSlotSegmentEngine(flagsValue *flags.Registry) *FallbackPickupSlotSegmentEngine {
	return &FallbackPickupSlotSegmentEngine{
		Steps: []FallbackPickupSlotSegmentFactor{
			&CapFallbackPickupSlotSegmentAdjuster{Cap: 19863.0},
			&FlaggedFallbackPickupSlotSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-pickup-slot-segment-weighted",
				Percent: 7.1,
			},
			&CountryFallbackPickupSlotSegmentAdjuster{Factors: map[string]float64{"retail": 1.23}},
			&TieredFallbackPickupSlotSegmentAdjuster{
				Bounds: []float64{2973.0, 8757.0},
				Rates:  []float64{0.87, 1.12},
			},
			&PercentFallbackPickupSlotSegmentAdjuster{Percent: -10.9},
			&RoundingFallbackPickupSlotSegmentAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 18696.6,
	}
}

// FallbackPickupSlotSegmentReport totals of fallback pickup slot segments by country.
type FallbackPickupSlotSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackPickupSlotSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackPickupSlotSegmentReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackPickupSlotSegmentReport(title string, items []*FallbackPickupSlotSegment, clockValue clock.Clock) *FallbackPickupSlotSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &FallbackPickupSlotSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackPickupSlotSegmentManager moves fallback pickup slot segments through their life cycle and keeps a
// journal of what it did.
type FallbackPickupSlotSegmentManager struct {
	Store     FallbackPickupSlotSegmentStore
	Validator *FallbackPickupSlotSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackPickupSlotSegmentEngine
}

func (f *FallbackPickupSlotSegmentManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackPickupSlotSegmentManager) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback pickup slot segment %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackPickupSlotSegmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *FallbackPickupSlotSegmentManager) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback pickup slot segment %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackPickupSlotSegmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *FallbackPickupSlotSegmentManager) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback pickup slot segment %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackPickupSlotSegmentManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackPickupSlotSegmentManager(store FallbackPickupSlotSegmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackPickupSlotSegmentManager {
	return &FallbackPickupSlotSegmentManager{
		Store:     store,
		Validator: DefaultFallbackPickupSlotSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackPickupSlotSegmentEngine(flagsValue),
	}
}

func FallbackPickupSlotSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeFallbackPickupSlotSegmentCode puts a fallback pickup slot segment code in its canonical FPSS-
// form.
func NormalizeFallbackPickupSlotSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FPSS-") {
		return clean
	}
	return fmt.Sprintf("FPSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFallbackPickupSlotSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
