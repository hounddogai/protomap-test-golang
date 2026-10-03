package reservation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookRuleStatus where a lookbook rule is in its life cycle.
type LookbookRuleStatus string

const (
	LookbookRuleStatusIdle     LookbookRuleStatus = "idle"
	LookbookRuleStatusWarming  LookbookRuleStatus = "warming"
	LookbookRuleStatusReady    LookbookRuleStatus = "ready"
	LookbookRuleStatusDraining LookbookRuleStatus = "draining"
	LookbookRuleStatusStopped  LookbookRuleStatus = "stopped"
)

// LookbookRule is one lookbook rule, with what the planners need to act on it.
type LookbookRule struct {
	Code        string
	Name        string
	VendorID    string
	ExternalRef string
	Capacity    int
	Currency    string
	Title       string
	CreatedAt   int
	Timezone    string
	Aisle       string
	Status      LookbookRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookRule) IsTerminal() bool {
	switch l.Status {
	case LookbookRuleStatusStopped:
		return true
	}
	return false
}

func (l *LookbookRule) CanMoveTo(next LookbookRuleStatus) bool {
	switch l.Status {
	case LookbookRuleStatusIdle:
		switch next {
		case LookbookRuleStatusDraining, LookbookRuleStatusStopped:
			return true
		}
		return false
	case LookbookRuleStatusWarming:
		switch next {
		case LookbookRuleStatusDraining:
			return true
		}
		return false
	case LookbookRuleStatusReady:
		switch next {
		case LookbookRuleStatusDraining, LookbookRuleStatusStopped:
			return true
		}
		return false
	case LookbookRuleStatusDraining:
		switch next {
		case LookbookRuleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookRule) MoveTo(next LookbookRuleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook rule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookRule) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LookbookRule) NetValue() float64 {
	return math.Round((float64(l.Capacity)-float64(l.CreatedAt))*100) / 100
}

func (l *LookbookRule) Copy() *LookbookRule {
	return &LookbookRule{
		Code:        l.Code,
		Name:        l.Name,
		VendorID:    l.VendorID,
		ExternalRef: l.ExternalRef,
		Capacity:    l.Capacity,
		Currency:    l.Currency,
		Title:       l.Title,
		CreatedAt:   l.CreatedAt,
		Timezone:    l.Timezone,
		Aisle:       l.Aisle,
		Status:      l.Status,
	}
}

func (l *LookbookRule) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLookbookRule starts a lookbook rule in status idle.
func NewLookbookRule(code string, name string) *LookbookRule {
	return &LookbookRule{
		Code:        code,
		Name:        name,
		VendorID:    "",
		ExternalRef: "",
		Capacity:    0,
		Currency:    "",
		Title:       "",
		CreatedAt:   0,
		Timezone:    "",
		Aisle:       "",
		Status:      LookbookRuleStatusIdle,
	}
}

// LookbookRuleRule is a rule a lookbook rule must pass. Check returns its problems, or none.
type LookbookRuleRule interface {
	Check(item *LookbookRule) []string
}

type LookbookRuleCodeLengthRule struct {
	MaxLength int
}

var _ LookbookRuleRule = (*LookbookRuleCodeLengthRule)(nil)

func (l *LookbookRuleCodeLengthRule) Check(item *LookbookRule) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookRuleCapacityRangeRule struct {
	Min int
	Max int
}

var _ LookbookRuleRule = (*LookbookRuleCapacityRangeRule)(nil)

func (l *LookbookRuleCapacityRangeRule) Check(item *LookbookRule) []string {
	value := item.Capacity
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookRuleAllowedCodeRule struct {
	Allowed []string
}

var _ LookbookRuleRule = (*LookbookRuleAllowedCodeRule)(nil)

func (l *LookbookRuleAllowedCodeRule) Check(item *LookbookRule) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type LookbookRuleCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ LookbookRuleRule = (*LookbookRuleCreatedAtRangeRule)(nil)

func (l *LookbookRuleCreatedAtRangeRule) Check(item *LookbookRule) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookRuleExternalRefLengthRule struct {
	MaxLength int
}

var _ LookbookRuleRule = (*LookbookRuleExternalRefLengthRule)(nil)

func (l *LookbookRuleExternalRefLengthRule) Check(item *LookbookRule) []string {
	size := len(item.ExternalRef)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookRuleVendorIDLengthRule struct {
	MaxLength int
}

var _ LookbookRuleRule = (*LookbookRuleVendorIDLengthRule)(nil)

func (l *LookbookRuleVendorIDLengthRule) Check(item *LookbookRule) []string {
	size := len(item.VendorID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LookbookRuleValidator runs every rule of a lookbook rule.
type LookbookRuleValidator struct {
	Rules []LookbookRuleRule
}

func (l *LookbookRuleValidator) Validate(item *LookbookRule) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookRuleValidator) RequireValid(item *LookbookRule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookRuleValidator) ValidateAll(items []*LookbookRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookRuleValidator() *LookbookRuleValidator {
	return &LookbookRuleValidator{
		Rules: []LookbookRuleRule{
			&LookbookRuleCodeLengthRule{MaxLength: 3600},
			&LookbookRuleCapacityRangeRule{Min: 86400, Max: 86400},
			&LookbookRuleAllowedCodeRule{Allowed: []string{"rolling"}},
			&LookbookRuleCreatedAtRangeRule{Min: 1000, Max: 3600},
			&LookbookRuleExternalRefLengthRule{MaxLength: 16},
			&LookbookRuleVendorIDLengthRule{MaxLength: 16},
		},
	}
}

// LookbookRuleStore keeps lookbook rules by code.
type LookbookRuleStore interface {
	Find(code string) (*LookbookRule, bool)
	Save(item *LookbookRule)
	Remove(code string) bool
	List() []*LookbookRule
}

// MemoryLookbookRuleStore keeps records in memory, in the order they were first saved.
type MemoryLookbookRuleStore struct {
	Items map[string]*LookbookRule
	Order []string
}

var _ LookbookRuleStore = (*MemoryLookbookRuleStore)(nil)

func (m *MemoryLookbookRuleStore) Find(code string) (*LookbookRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookRuleStore) Save(item *LookbookRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookRuleStore) Remove(code string) bool {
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

func (m *MemoryLookbookRuleStore) List() []*LookbookRule {
	out := []*LookbookRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookRuleStore() LookbookRuleStore {
	return &MemoryLookbookRuleStore{Items: map[string]*LookbookRule{}, Order: []string{}}
}

// CachedLookbookRuleStore serves reads from a short-lived cache in front of another store.
type CachedLookbookRuleStore struct {
	Inner  LookbookRuleStore
	Cache  *cache.TTLCache[*LookbookRule]
	Hits   int
	Misses int
}

var _ LookbookRuleStore = (*CachedLookbookRuleStore)(nil)

func (c *CachedLookbookRuleStore) Find(code string) (*LookbookRule, bool) {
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

func (c *CachedLookbookRuleStore) Save(item *LookbookRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookRuleStore) List() []*LookbookRule {
	return c.Inner.List()
}

func NewCachedLookbookRuleStore(inner LookbookRuleStore, ttl int, clockValue clock.Clock) LookbookRuleStore {
	return &CachedLookbookRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookRuleQuery selects lookbook rules. Empty fields match all.
type LookbookRuleQuery struct {
	Name        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (l *LookbookRuleQuery) Matches(item *LookbookRule) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Capacity < l.MinCapacity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookRuleQuery) Apply(items []*LookbookRule) []*LookbookRule {
	matched := collections.Filter(items, func(candidate *LookbookRule) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookRules(store LookbookRuleStore, query *LookbookRuleQuery) []*LookbookRule {
	return query.Apply(store.List())
}

// LookbookRuleAdjuster is one step of the lookbook rule calculation.
type LookbookRuleAdjuster interface {
	Describe() string
	Adjust(item *LookbookRule, value float64) float64
}

type RoundingLookbookRuleAdjuster struct {
	Step float64
}

var _ LookbookRuleAdjuster = (*RoundingLookbookRuleAdjuster)(nil)

func (r *RoundingLookbookRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookRuleAdjuster) Adjust(item *LookbookRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LookbookRuleCapacityOffsetAdjuster struct {
	Weight float64
}

var _ LookbookRuleAdjuster = (*LookbookRuleCapacityOffsetAdjuster)(nil)

func (l *LookbookRuleCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", l.Weight)
}

func (l *LookbookRuleCapacityOffsetAdjuster) Adjust(item *LookbookRule, value float64) float64 {
	return value + float64(item.Capacity)*l.Weight
}

type PercentLookbookRuleAdjuster struct {
	Percent float64
}

var _ LookbookRuleAdjuster = (*PercentLookbookRuleAdjuster)(nil)

func (p *PercentLookbookRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookRuleAdjuster) Adjust(item *LookbookRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLookbookRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookRuleAdjuster = (*FlaggedLookbookRuleAdjuster)(nil)

func (f *FlaggedLookbookRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookRuleAdjuster) Adjust(item *LookbookRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLookbookRuleAdjuster struct {
	Cap float64
}

var _ LookbookRuleAdjuster = (*CapLookbookRuleAdjuster)(nil)

func (c *CapLookbookRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookRuleAdjuster) Adjust(item *LookbookRule, value float64) float64 {
	return min(value, c.Cap)
}

type NameLookbookRuleAdjuster struct {
	Factors map[string]float64
}

var _ LookbookRuleAdjuster = (*NameLookbookRuleAdjuster)(nil)

func (n *NameLookbookRuleAdjuster) Describe() string {
	return "by name"
}

func (n *NameLookbookRuleAdjuster) Adjust(item *LookbookRule, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LookbookRuleEngine runs the lookbook rule steps in order and keeps a trace of each.
type LookbookRuleEngine struct {
	Steps   []LookbookRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookRuleEngine) Compute(item *LookbookRule) float64 {
	current := item.NetValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookRuleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookRuleEngine) EvaluateAll(items []*LookbookRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLookbookRuleEngine(flagsValue *flags.Registry) *LookbookRuleEngine {
	return &LookbookRuleEngine{
		Steps: []LookbookRuleAdjuster{
			&RoundingLookbookRuleAdjuster{Step: 0.05},
			&LookbookRuleCapacityOffsetAdjuster{Weight: 0.2},
			&PercentLookbookRuleAdjuster{Percent: -3.7},
			&FlaggedLookbookRuleAdjuster{Flags: flagsValue, Flag: "lookbook-rule-lenient", Percent: -1.5},
			&CapLookbookRuleAdjuster{Cap: 43151.0},
			&NameLookbookRuleAdjuster{Factors: map[string]float64{"east": 0.8}},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 93782.4,
	}
}

// LookbookRuleReport totals of lookbook rules by name.
type LookbookRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookRuleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildLookbookRuleReport(title string, items []*LookbookRule, clockValue clock.Clock) *LookbookRuleReport {
	groups := collections.GroupBy(items, func(entry *LookbookRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LookbookRule) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LookbookRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// LookbookRuleService moves lookbook rules through their life cycle and keeps a journal of what it did.
type LookbookRuleService struct {
	Store     LookbookRuleStore
	Validator *LookbookRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookRuleEngine
}

func (l *LookbookRuleService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookRuleService) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook rule %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookRuleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LookbookRuleService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook rule %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookRuleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LookbookRuleService) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook rule %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookRuleService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewLookbookRuleService(store LookbookRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *LookbookRuleService {
	return &LookbookRuleService{
		Store:     store,
		Validator: DefaultLookbookRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookRuleEngine(flagsValue),
	}
}

// ClassifyLookbookRule names the band a lookbook rule score falls in.
func ClassifyLookbookRule(score float64) string {
	if score < 31.5 {
		return "medium"
	}
	if score < 67.1 {
		return "minimal"
	}
	if score < 93.8 {
		return "low"
	}
	return "high"
}

func MergeLookbookRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLookbookRuleCode puts a lookbook rule code in its canonical LR- form.
func NormalizeLookbookRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LR-") {
		return clean
	}
	return fmt.Sprintf("LR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeLookbookRule runs the default retry policy against a probe that succeeds late.
func ProbeLookbookRule() int {
	policy := retry.DefaultPolicy("lookbook-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
