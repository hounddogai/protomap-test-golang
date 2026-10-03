// Package rule holds the lenient commission rule records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package rule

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

// LenientCommissionRuleStatus where a lenient commission rule is in its life cycle.
type LenientCommissionRuleStatus string

const (
	LenientCommissionRuleStatusProposed  LenientCommissionRuleStatus = "proposed"
	LenientCommissionRuleStatusApproved  LenientCommissionRuleStatus = "approved"
	LenientCommissionRuleStatusRejected  LenientCommissionRuleStatus = "rejected"
	LenientCommissionRuleStatusWithdrawn LenientCommissionRuleStatus = "withdrawn"
)

// LenientCommissionRule is one lenient commission rule, with what the planners need to act on it.
type LenientCommissionRule struct {
	Code       string
	Label      string
	Threshold  float64
	Revision   int
	Attributes map[string]string
	Archived   bool
	Source     string
	SKU        string
	EndsAt     int
	Ceiling    float64
	Status     LenientCommissionRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientCommissionRule) IsTerminal() bool {
	switch l.Status {
	case LenientCommissionRuleStatusWithdrawn:
		return true
	}
	return false
}

func (l *LenientCommissionRule) CanMoveTo(next LenientCommissionRuleStatus) bool {
	switch l.Status {
	case LenientCommissionRuleStatusProposed:
		return next == LenientCommissionRuleStatusWithdrawn
	case LenientCommissionRuleStatusApproved:
		switch next {
		case LenientCommissionRuleStatusRejected:
			return true
		}
		return false
	case LenientCommissionRuleStatusRejected:
		return next == LenientCommissionRuleStatusWithdrawn
	}
	return false
}

func (l *LenientCommissionRule) MoveTo(next LenientCommissionRuleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient commission rule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	l.Revision += 1
	return nil
}

func (l *LenientCommissionRule) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LenientCommissionRule) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LenientCommissionRule) NetVolume() float64 {
	return math.Round((float64(l.Revision)-l.Threshold)*100) / 100
}

func (l *LenientCommissionRule) Copy() *LenientCommissionRule {
	return &LenientCommissionRule{
		Code:       l.Code,
		Label:      l.Label,
		Threshold:  l.Threshold,
		Revision:   l.Revision,
		Attributes: l.Attributes,
		Archived:   l.Archived,
		Source:     l.Source,
		SKU:        l.SKU,
		EndsAt:     l.EndsAt,
		Ceiling:    l.Ceiling,
		Status:     l.Status,
	}
}

func (l *LenientCommissionRule) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientCommissionRule starts a lenient commission rule in status proposed.
func NewLenientCommissionRule(code string, label string) *LenientCommissionRule {
	return &LenientCommissionRule{
		Code:       code,
		Label:      label,
		Threshold:  0.0,
		Revision:   0,
		Attributes: map[string]string{},
		Archived:   false,
		Source:     "",
		SKU:        "",
		EndsAt:     0,
		Ceiling:    0.0,
		Status:     LenientCommissionRuleStatusProposed,
	}
}

// LenientCommissionRuleRule is a rule a lenient commission rule must pass. Check returns its problems, or
// none.
type LenientCommissionRuleRule interface {
	Check(item *LenientCommissionRule) []string
}

type LenientCommissionRuleRequiredCodeRule struct {
	Message string
}

var _ LenientCommissionRuleRule = (*LenientCommissionRuleRequiredCodeRule)(nil)

func (l *LenientCommissionRuleRequiredCodeRule) Check(item *LenientCommissionRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCommissionRuleCodePrefixRule struct {
	Prefix string
}

var _ LenientCommissionRuleRule = (*LenientCommissionRuleCodePrefixRule)(nil)

func (l *LenientCommissionRuleCodePrefixRule) Check(item *LenientCommissionRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientCommissionRuleRequiredLabelRule struct {
	Message string
}

var _ LenientCommissionRuleRule = (*LenientCommissionRuleRequiredLabelRule)(nil)

func (l *LenientCommissionRuleRequiredLabelRule) Check(item *LenientCommissionRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCommissionRuleSourceLengthRule struct {
	MaxLength int
}

var _ LenientCommissionRuleRule = (*LenientCommissionRuleSourceLengthRule)(nil)

func (l *LenientCommissionRuleSourceLengthRule) Check(item *LenientCommissionRule) []string {
	size := len(item.Source)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientCommissionRuleArchivedGuardRule struct {
	Limit float64
}

var _ LenientCommissionRuleRule = (*LenientCommissionRuleArchivedGuardRule)(nil)

func (l *LenientCommissionRuleArchivedGuardRule) Check(item *LenientCommissionRule) []string {
	if item.Archived && item.Threshold > l.Limit {
		return []string{fmt.Sprintf("threshold %v exceeds %v while archived", item.Threshold, l.Limit)}
	}
	return []string{}
}

// LenientCommissionRuleValidator runs every rule of a lenient commission rule.
type LenientCommissionRuleValidator struct {
	Rules []LenientCommissionRuleRule
}

func (l *LenientCommissionRuleValidator) Validate(item *LenientCommissionRule) []string {
	problems := []string{}
	for _, ruleValue := range l.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (l *LenientCommissionRuleValidator) RequireValid(item *LenientCommissionRule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientCommissionRuleValidator) ValidateAll(items []*LenientCommissionRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientCommissionRuleValidator() *LenientCommissionRuleValidator {
	return &LenientCommissionRuleValidator{
		Rules: []LenientCommissionRuleRule{
			&LenientCommissionRuleRequiredCodeRule{Message: "lenient commission rule needs a value"},
			&LenientCommissionRuleCodePrefixRule{Prefix: "ACM"},
			&LenientCommissionRuleRequiredLabelRule{Message: "lenient commission rule needs a value"},
			&LenientCommissionRuleSourceLengthRule{MaxLength: 1000},
			&LenientCommissionRuleArchivedGuardRule{Limit: 8.4},
		},
	}
}

// LenientCommissionRuleStore keeps lenient commission rules by code.
type LenientCommissionRuleStore interface {
	Find(code string) (*LenientCommissionRule, bool)
	Save(item *LenientCommissionRule)
	Remove(code string) bool
	List() []*LenientCommissionRule
}

// MemoryLenientCommissionRuleStore keeps records in memory, in the order they were first saved.
type MemoryLenientCommissionRuleStore struct {
	Items map[string]*LenientCommissionRule
	Order []string
}

var _ LenientCommissionRuleStore = (*MemoryLenientCommissionRuleStore)(nil)

func (m *MemoryLenientCommissionRuleStore) Find(code string) (*LenientCommissionRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientCommissionRuleStore) Save(item *LenientCommissionRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientCommissionRuleStore) Remove(code string) bool {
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

func (m *MemoryLenientCommissionRuleStore) List() []*LenientCommissionRule {
	out := []*LenientCommissionRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientCommissionRuleStore() LenientCommissionRuleStore {
	return &MemoryLenientCommissionRuleStore{Items: map[string]*LenientCommissionRule{}, Order: []string{}}
}

// CachedLenientCommissionRuleStore serves reads from a short-lived cache in front of another store.
type CachedLenientCommissionRuleStore struct {
	Inner  LenientCommissionRuleStore
	Cache  *cache.TTLCache[*LenientCommissionRule]
	Hits   int
	Misses int
}

var _ LenientCommissionRuleStore = (*CachedLenientCommissionRuleStore)(nil)

func (c *CachedLenientCommissionRuleStore) Find(code string) (*LenientCommissionRule, bool) {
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

func (c *CachedLenientCommissionRuleStore) Save(item *LenientCommissionRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientCommissionRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientCommissionRuleStore) List() []*LenientCommissionRule {
	return c.Inner.List()
}

func NewCachedLenientCommissionRuleStore(inner LenientCommissionRuleStore, ttl int, clockValue clock.Clock) LenientCommissionRuleStore {
	return &CachedLenientCommissionRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientCommissionRule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientCommissionRuleQuery selects lenient commission rules. Empty fields match all.
type LenientCommissionRuleQuery struct {
	Source     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (l *LenientCommissionRuleQuery) Matches(item *LenientCommissionRule) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.Ceiling < l.MinCeiling {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientCommissionRuleQuery) Apply(items []*LenientCommissionRule) []*LenientCommissionRule {
	matched := collections.Filter(items, func(candidate *LenientCommissionRule) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientCommissionRules(store LenientCommissionRuleStore, query *LenientCommissionRuleQuery) []*LenientCommissionRule {
	return query.Apply(store.List())
}

// LenientCommissionRuleFactor is one step of the lenient commission rule calculation.
type LenientCommissionRuleFactor interface {
	Describe() string
	Adjust(item *LenientCommissionRule, value float64) float64
}

type TieredLenientCommissionRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientCommissionRuleFactor = (*TieredLenientCommissionRuleAdjuster)(nil)

func (tlcra *TieredLenientCommissionRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcra.Bounds))
}

func (tlcra *TieredLenientCommissionRuleAdjuster) Adjust(item *LenientCommissionRule, value float64) float64 {
	for index := range len(tlcra.Bounds) {
		if value <= tlcra.Bounds[index] && index < len(tlcra.Rates) {
			return value * tlcra.Rates[index]
		}
	}
	return value
}

type PercentLenientCommissionRuleAdjuster struct {
	Percent float64
}

var _ LenientCommissionRuleFactor = (*PercentLenientCommissionRuleAdjuster)(nil)

func (p *PercentLenientCommissionRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientCommissionRuleAdjuster) Adjust(item *LenientCommissionRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLenientCommissionRuleAdjuster struct {
	Minimum float64
}

var _ LenientCommissionRuleFactor = (*MinimumLenientCommissionRuleAdjuster)(nil)

func (m *MinimumLenientCommissionRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientCommissionRuleAdjuster) Adjust(item *LenientCommissionRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingLenientCommissionRuleAdjuster struct {
	Step float64
}

var _ LenientCommissionRuleFactor = (*RoundingLenientCommissionRuleAdjuster)(nil)

func (r *RoundingLenientCommissionRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientCommissionRuleAdjuster) Adjust(item *LenientCommissionRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SourceLenientCommissionRuleAdjuster struct {
	Factors map[string]float64
}

var _ LenientCommissionRuleFactor = (*SourceLenientCommissionRuleAdjuster)(nil)

func (s *SourceLenientCommissionRuleAdjuster) Describe() string {
	return "by source"
}

func (s *SourceLenientCommissionRuleAdjuster) Adjust(item *LenientCommissionRule, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLenientCommissionRuleAdjuster struct {
	Cap float64
}

var _ LenientCommissionRuleFactor = (*CapLenientCommissionRuleAdjuster)(nil)

func (c *CapLenientCommissionRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientCommissionRuleAdjuster) Adjust(item *LenientCommissionRule, value float64) float64 {
	return min(value, c.Cap)
}

// LenientCommissionRuleEngine runs the lenient commission rule steps in order and keeps a trace of each.
type LenientCommissionRuleEngine struct {
	Steps   []LenientCommissionRuleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientCommissionRuleEngine) Run(item *LenientCommissionRule) float64 {
	current := item.NetVolume()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientCommissionRuleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientCommissionRuleEngine) EvaluateAll(items []*LenientCommissionRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientCommissionRuleEngine() *LenientCommissionRuleEngine {
	return &LenientCommissionRuleEngine{
		Steps: []LenientCommissionRuleFactor{
			&TieredLenientCommissionRuleAdjuster{
				Bounds: []float64{2604.0, 5251.0, 7089.0, 7637.0},
				Rates:  []float64{0.99, 1.1, 0.91, 1.09},
			},
			&PercentLenientCommissionRuleAdjuster{Percent: 5.2},
			&MinimumLenientCommissionRuleAdjuster{Minimum: 18.8},
			&RoundingLenientCommissionRuleAdjuster{Step: 0.25},
			&SourceLenientCommissionRuleAdjuster{Factors: map[string]float64{"retail": 0.81, "online": 1.29}},
			&CapLenientCommissionRuleAdjuster{Cap: 21138.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 31589.4,
	}
}

// LenientCommissionRuleReport totals of lenient commission rules by source.
type LenientCommissionRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientCommissionRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientCommissionRuleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientCommissionRuleReport(title string, items []*LenientCommissionRule, clockValue clock.Clock) *LenientCommissionRuleReport {
	groups := collections.GroupBy(items, func(entry *LenientCommissionRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientCommissionRule) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientCommissionRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientCommissionRuleDesk moves lenient commission rules through their life cycle and keeps a journal of
// what it did.
type LenientCommissionRuleDesk struct {
	Store     LenientCommissionRuleStore
	Validator *LenientCommissionRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientCommissionRuleEngine
}

func (l *LenientCommissionRuleDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientCommissionRuleDesk) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient commission rule %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientCommissionRuleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LenientCommissionRuleDesk) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient commission rule %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientCommissionRuleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LenientCommissionRuleDesk) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient commission rule %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientCommissionRuleDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientCommissionRuleDesk(store LenientCommissionRuleStore, clockValue clock.Clock) *LenientCommissionRuleDesk {
	return &LenientCommissionRuleDesk{
		Store:     store,
		Validator: DefaultLenientCommissionRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientCommissionRuleEngine(),
	}
}

func MergeLenientCommissionRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientCommissionRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func LenientCommissionRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
