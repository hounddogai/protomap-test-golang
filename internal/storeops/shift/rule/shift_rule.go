// Package rule holds the shift rule records of storeops's shift work, and the rules, stores, and calculations
// around them.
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

// ShiftRuleStatus where a shift rule is in its life cycle.
type ShiftRuleStatus string

const (
	ShiftRuleStatusCreated   ShiftRuleStatus = "created"
	ShiftRuleStatusValidated ShiftRuleStatus = "validated"
	ShiftRuleStatusPublished ShiftRuleStatus = "published"
	ShiftRuleStatusRetired   ShiftRuleStatus = "retired"
)

// ShiftRule is one shift rule, with what the planners need to act on it.
type ShiftRule struct {
	Code     string
	Name     string
	Limit    int
	Pinned   bool
	Title    string
	Amount   float64
	StartsAt int
	Attempts int
	Checksum string
	Version  int
	Status   ShiftRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftRule) IsTerminal() bool {
	switch s.Status {
	case ShiftRuleStatusRetired:
		return true
	}
	return false
}

func (s *ShiftRule) CanMoveTo(next ShiftRuleStatus) bool {
	switch s.Status {
	case ShiftRuleStatusCreated:
		switch next {
		case ShiftRuleStatusRetired:
			return true
		}
		return false
	case ShiftRuleStatusValidated:
		switch next {
		case ShiftRuleStatusRetired:
			return true
		}
		return false
	case ShiftRuleStatusPublished:
		switch next {
		case ShiftRuleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftRule) MoveTo(next ShiftRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *ShiftRule) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ShiftRule) NetTotal() float64 {
	return math.Round((s.Amount+float64(s.StartsAt))*100) / 100
}

func (s *ShiftRule) Copy() *ShiftRule {
	return &ShiftRule{
		Code:     s.Code,
		Name:     s.Name,
		Limit:    s.Limit,
		Pinned:   s.Pinned,
		Title:    s.Title,
		Amount:   s.Amount,
		StartsAt: s.StartsAt,
		Attempts: s.Attempts,
		Checksum: s.Checksum,
		Version:  s.Version,
		Status:   s.Status,
	}
}

func (s *ShiftRule) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftRule starts a shift rule in status created.
func NewShiftRule(code string, name string) *ShiftRule {
	return &ShiftRule{
		Code:     code,
		Name:     name,
		Limit:    0,
		Pinned:   false,
		Title:    "",
		Amount:   0.0,
		StartsAt: 0,
		Attempts: 0,
		Checksum: "",
		Version:  0,
		Status:   ShiftRuleStatusCreated,
	}
}

// ShiftRuleRule is a rule a shift rule must pass. Check returns its problems, or none.
type ShiftRuleRule interface {
	Check(item *ShiftRule) []string
}

type ShiftRuleTitleLengthRule struct {
	MaxLength int
}

var _ ShiftRuleRule = (*ShiftRuleTitleLengthRule)(nil)

func (s *ShiftRuleTitleLengthRule) Check(item *ShiftRule) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftRulePinnedGuardRule struct {
	Limit int
}

var _ ShiftRuleRule = (*ShiftRulePinnedGuardRule)(nil)

func (s *ShiftRulePinnedGuardRule) Check(item *ShiftRule) []string {
	if item.Pinned && item.Limit > s.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while pinned", item.Limit, s.Limit)}
	}
	return []string{}
}

type ShiftRuleAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ShiftRuleRule = (*ShiftRuleAttemptsRangeRule)(nil)

func (s *ShiftRuleAttemptsRangeRule) Check(item *ShiftRule) []string {
	value := item.Attempts
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftRuleNameLengthRule struct {
	MaxLength int
}

var _ ShiftRuleRule = (*ShiftRuleNameLengthRule)(nil)

func (s *ShiftRuleNameLengthRule) Check(item *ShiftRule) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftRuleValidator runs every rule of a shift rule.
type ShiftRuleValidator struct {
	Rules []ShiftRuleRule
}

func (s *ShiftRuleValidator) Validate(item *ShiftRule) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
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

func (s *ShiftRuleValidator) RequireValid(item *ShiftRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftRuleValidator) ValidateAll(items []*ShiftRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftRuleValidator() *ShiftRuleValidator {
	return &ShiftRuleValidator{
		Rules: []ShiftRuleRule{
			&ShiftRuleTitleLengthRule{MaxLength: 255},
			&ShiftRulePinnedGuardRule{Limit: 32},
			&ShiftRuleAttemptsRangeRule{Min: 3600, Max: 3600},
			&ShiftRuleNameLengthRule{MaxLength: 3600},
		},
	}
}

// ShiftRuleStore keeps shift rules by code.
type ShiftRuleStore interface {
	Find(code string) (*ShiftRule, bool)
	Save(item *ShiftRule)
	Remove(code string) bool
	List() []*ShiftRule
}

// MemoryShiftRuleStore keeps records in memory, in the order they were first saved.
type MemoryShiftRuleStore struct {
	Items map[string]*ShiftRule
	Order []string
}

var _ ShiftRuleStore = (*MemoryShiftRuleStore)(nil)

func (m *MemoryShiftRuleStore) Find(code string) (*ShiftRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftRuleStore) Save(item *ShiftRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftRuleStore) Remove(code string) bool {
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

func (m *MemoryShiftRuleStore) List() []*ShiftRule {
	out := []*ShiftRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftRuleStore() ShiftRuleStore {
	return &MemoryShiftRuleStore{Items: map[string]*ShiftRule{}, Order: []string{}}
}

// CachedShiftRuleStore serves reads from a short-lived cache in front of another store.
type CachedShiftRuleStore struct {
	Inner  ShiftRuleStore
	Cache  *cache.TTLCache[*ShiftRule]
	Hits   int
	Misses int
}

var _ ShiftRuleStore = (*CachedShiftRuleStore)(nil)

func (c *CachedShiftRuleStore) Find(code string) (*ShiftRule, bool) {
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

func (c *CachedShiftRuleStore) Save(item *ShiftRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftRuleStore) List() []*ShiftRule {
	return c.Inner.List()
}

func NewCachedShiftRuleStore(inner ShiftRuleStore, ttl int, clockValue clock.Clock) ShiftRuleStore {
	return &CachedShiftRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftRule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftRuleQuery selects shift rules. Empty fields match all.
type ShiftRuleQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *ShiftRuleQuery) Matches(item *ShiftRule) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftRuleQuery) Apply(items []*ShiftRule) []*ShiftRule {
	matched := collections.Filter(items, func(candidate *ShiftRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftRules(store ShiftRuleStore, query *ShiftRuleQuery) []*ShiftRule {
	return query.Apply(store.List())
}

// ShiftRuleAdjuster is one step of the shift rule calculation.
type ShiftRuleAdjuster interface {
	Describe() string
	Adjust(item *ShiftRule, value float64) float64
}

type MinimumShiftRuleAdjuster struct {
	Minimum float64
}

var _ ShiftRuleAdjuster = (*MinimumShiftRuleAdjuster)(nil)

func (m *MinimumShiftRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftRuleAdjuster) Adjust(item *ShiftRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ShiftRuleStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ ShiftRuleAdjuster = (*ShiftRuleStartsAtOffsetAdjuster)(nil)

func (s *ShiftRuleStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", s.Weight)
}

func (s *ShiftRuleStartsAtOffsetAdjuster) Adjust(item *ShiftRule, value float64) float64 {
	return value + float64(item.StartsAt)*s.Weight
}

type TieredShiftRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftRuleAdjuster = (*TieredShiftRuleAdjuster)(nil)

func (tsra *TieredShiftRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsra.Bounds))
}

func (tsra *TieredShiftRuleAdjuster) Adjust(item *ShiftRule, value float64) float64 {
	for index := range len(tsra.Bounds) {
		if value <= tsra.Bounds[index] && index < len(tsra.Rates) {
			return value * tsra.Rates[index]
		}
	}
	return value
}

// ShiftRuleEngine runs the shift rule steps in order and keeps a trace of each.
type ShiftRuleEngine struct {
	Steps   []ShiftRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftRuleEngine) Evaluate(item *ShiftRule) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShiftRuleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftRuleEngine) EvaluateAll(items []*ShiftRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShiftRuleEngine() *ShiftRuleEngine {
	return &ShiftRuleEngine{
		Steps: []ShiftRuleAdjuster{
			&MinimumShiftRuleAdjuster{Minimum: 34.7},
			&ShiftRuleStartsAtOffsetAdjuster{Weight: 0.31},
			&TieredShiftRuleAdjuster{Bounds: []float64{5222.0, 6697.0}, Rates: []float64{0.98, 0.99}},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 51130.9,
	}
}

// ShiftRuleReport totals of shift rules by name.
type ShiftRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftRuleReport) Render() string {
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

func BuildShiftRuleReport(title string, items []*ShiftRule, clockValue clock.Clock) *ShiftRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ShiftRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftRuleManager moves shift rules through their life cycle and keeps a journal of what it did.
type ShiftRuleManager struct {
	Store     ShiftRuleStore
	Validator *ShiftRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftRuleEngine
}

func (s *ShiftRuleManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftRuleManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift rule %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftRuleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ShiftRuleManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift rule %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftRuleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ShiftRuleManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift rule %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftRuleManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewShiftRuleManager(store ShiftRuleStore, clockValue clock.Clock) *ShiftRuleManager {
	return &ShiftRuleManager{
		Store:     store,
		Validator: DefaultShiftRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftRuleEngine(),
	}
}

func ShiftRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizeShiftRuleCode puts a shift rule code in its canonical SR- form.
func NormalizeShiftRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}
