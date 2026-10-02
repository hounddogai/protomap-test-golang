package shrinktarget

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

// ShrinkPolicyRule is a rule a shrink policy must pass. Check returns its problems, or none.
type ShrinkPolicyRule interface {
	Check(item *ShrinkPolicy) []string
}

type ShrinkPolicyNameLengthRule struct {
	MaxLength int
}

var _ ShrinkPolicyRule = (*ShrinkPolicyNameLengthRule)(nil)

func (s *ShrinkPolicyNameLengthRule) Check(item *ShrinkPolicy) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkPolicyRequiredNameRule struct {
	Message string
}

var _ ShrinkPolicyRule = (*ShrinkPolicyRequiredNameRule)(nil)

func (s *ShrinkPolicyRequiredNameRule) Check(item *ShrinkPolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkPolicyStoreIDLengthRule struct {
	MaxLength int
}

var _ ShrinkPolicyRule = (*ShrinkPolicyStoreIDLengthRule)(nil)

func (s *ShrinkPolicyStoreIDLengthRule) Check(item *ShrinkPolicy) []string {
	size := len(item.StoreID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkPolicyValidator runs every rule of a shrink policy.
type ShrinkPolicyValidator struct {
	Rules []ShrinkPolicyRule
}

func (s *ShrinkPolicyValidator) Validate(item *ShrinkPolicy) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShrinkPolicyValidator) RequireValid(item *ShrinkPolicy) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkPolicyValidator) ValidateAll(items []*ShrinkPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkPolicyValidator() *ShrinkPolicyValidator {
	return &ShrinkPolicyValidator{
		Rules: []ShrinkPolicyRule{
			&ShrinkPolicyNameLengthRule{MaxLength: 16},
			&ShrinkPolicyRequiredNameRule{Message: "shrink policy needs this field"},
			&ShrinkPolicyStoreIDLengthRule{MaxLength: 32},
		},
	}
}

// ShrinkPolicyStore keeps shrink policies by code.
type ShrinkPolicyStore interface {
	Find(code string) (*ShrinkPolicy, bool)
	Save(item *ShrinkPolicy)
	Remove(code string) bool
	List() []*ShrinkPolicy
}

// MemoryShrinkPolicyStore keeps records in memory, in the order they were first saved.
type MemoryShrinkPolicyStore struct {
	Items map[string]*ShrinkPolicy
	Order []string
}

var _ ShrinkPolicyStore = (*MemoryShrinkPolicyStore)(nil)

func (m *MemoryShrinkPolicyStore) Find(code string) (*ShrinkPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkPolicyStore) Save(item *ShrinkPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkPolicyStore) Remove(code string) bool {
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

func (m *MemoryShrinkPolicyStore) List() []*ShrinkPolicy {
	out := []*ShrinkPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkPolicyStore() ShrinkPolicyStore {
	return &MemoryShrinkPolicyStore{Items: map[string]*ShrinkPolicy{}, Order: []string{}}
}

// CachedShrinkPolicyStore serves reads from a short-lived cache in front of another store.
type CachedShrinkPolicyStore struct {
	Inner  ShrinkPolicyStore
	Cache  *cache.TTLCache[*ShrinkPolicy]
	Hits   int
	Misses int
}

var _ ShrinkPolicyStore = (*CachedShrinkPolicyStore)(nil)

func (c *CachedShrinkPolicyStore) Find(code string) (*ShrinkPolicy, bool) {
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

func (c *CachedShrinkPolicyStore) Save(item *ShrinkPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkPolicyStore) List() []*ShrinkPolicy {
	return c.Inner.List()
}

func NewCachedShrinkPolicyStore(inner ShrinkPolicyStore, ttl int, clockValue clock.Clock) ShrinkPolicyStore {
	return &CachedShrinkPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkPolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkPolicyQuery selects shrink policies. Empty fields match all.
type ShrinkPolicyQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *ShrinkPolicyQuery) Matches(item *ShrinkPolicy) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Retries < s.MinRetries {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkPolicyQuery) Apply(items []*ShrinkPolicy) []*ShrinkPolicy {
	matched := collections.Filter(items, func(candidate *ShrinkPolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkPolicies(store ShrinkPolicyStore, query *ShrinkPolicyQuery) []*ShrinkPolicy {
	return query.Apply(store.List())
}

// ShrinkPolicyStep is one step of the shrink policy calculation.
type ShrinkPolicyStep interface {
	Describe() string
	Adjust(item *ShrinkPolicy, value float64) float64
}

type TieredShrinkPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkPolicyStep = (*TieredShrinkPolicyAdjuster)(nil)

func (tspa *TieredShrinkPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredShrinkPolicyAdjuster) Adjust(item *ShrinkPolicy, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

type FlaggedShrinkPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkPolicyStep = (*FlaggedShrinkPolicyAdjuster)(nil)

func (f *FlaggedShrinkPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkPolicyAdjuster) Adjust(item *ShrinkPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentShrinkPolicyAdjuster struct {
	Percent float64
}

var _ ShrinkPolicyStep = (*PercentShrinkPolicyAdjuster)(nil)

func (p *PercentShrinkPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkPolicyAdjuster) Adjust(item *ShrinkPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumShrinkPolicyAdjuster struct {
	Minimum float64
}

var _ ShrinkPolicyStep = (*MinimumShrinkPolicyAdjuster)(nil)

func (m *MinimumShrinkPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShrinkPolicyAdjuster) Adjust(item *ShrinkPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingShrinkPolicyAdjuster struct {
	Step float64
}

var _ ShrinkPolicyStep = (*RoundingShrinkPolicyAdjuster)(nil)

func (r *RoundingShrinkPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkPolicyAdjuster) Adjust(item *ShrinkPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ShrinkPolicyEngine runs the shrink policy steps in order and keeps a trace of each.
type ShrinkPolicyEngine struct {
	Steps   []ShrinkPolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkPolicyEngine) Evaluate(item *ShrinkPolicy) float64 {
	current := item.AdjustedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkPolicyEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkPolicyEngine) EvaluateAll(items []*ShrinkPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShrinkPolicyEngine(flagsValue *flags.Registry) *ShrinkPolicyEngine {
	return &ShrinkPolicyEngine{
		Steps: []ShrinkPolicyStep{
			&TieredShrinkPolicyAdjuster{Bounds: []float64{997.0, 1635.0}, Rates: []float64{1.02, 1.03}},
			&FlaggedShrinkPolicyAdjuster{Flags: flagsValue, Flag: "shrink-policy-strict", Percent: -7.8},
			&PercentShrinkPolicyAdjuster{Percent: 22.9},
			&MinimumShrinkPolicyAdjuster{Minimum: 43.3},
			&RoundingShrinkPolicyAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 85019.6,
	}
}

// ShrinkPolicyReport totals of shrink policies by name.
type ShrinkPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkPolicyReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShrinkPolicyReport(title string, items []*ShrinkPolicy, clockValue clock.Clock) *ShrinkPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &ShrinkPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkPolicyWorkflow moves shrink policies through their life cycle and keeps a journal of what it did.
type ShrinkPolicyWorkflow struct {
	Store     ShrinkPolicyStore
	Validator *ShrinkPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkPolicyEngine
}

func (s *ShrinkPolicyWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkPolicyWorkflow) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink policy %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkPolicyStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShrinkPolicyWorkflow) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink policy %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkPolicyStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShrinkPolicyWorkflow) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink policy %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkPolicyWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewShrinkPolicyWorkflow(store ShrinkPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShrinkPolicyWorkflow {
	return &ShrinkPolicyWorkflow{
		Store:     store,
		Validator: DefaultShrinkPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkPolicyEngine(flagsValue),
	}
}

func ShrinkPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyShrinkPolicy names the band a shrink policy score falls in.
func ClassifyShrinkPolicy(score float64) string {
	if score < 23.5 {
		return "watch"
	}
	if score < 72.8 {
		return "minimal"
	}
	if score < 75.9 {
		return "ok"
	}
	return "medium"
}
