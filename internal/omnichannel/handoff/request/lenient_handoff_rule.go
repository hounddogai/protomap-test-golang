package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientHandoffRuleStatus where a lenient handoff rule is in its life cycle.
type LenientHandoffRuleStatus string

const (
	LenientHandoffRuleStatusPlanned    LenientHandoffRuleStatus = "planned"
	LenientHandoffRuleStatusScheduled  LenientHandoffRuleStatus = "scheduled"
	LenientHandoffRuleStatusInProgress LenientHandoffRuleStatus = "in_progress"
	LenientHandoffRuleStatusCompleted  LenientHandoffRuleStatus = "completed"
	LenientHandoffRuleStatusCancelled  LenientHandoffRuleStatus = "cancelled"
)

// LenientHandoffRule is one lenient handoff rule, with what the planners need to act on it.
type LenientHandoffRule struct {
	Code         string
	Name         string
	Threshold    float64
	Version      int
	Attributes   map[string]string
	Active       bool
	OwnerID      string
	WindowDays   int
	ContactEmail string
	Category     string
	Status       LenientHandoffRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientHandoffRule) IsTerminal() bool {
	switch l.Status {
	case LenientHandoffRuleStatusCancelled:
		return true
	}
	return false
}

func (l *LenientHandoffRule) CanMoveTo(next LenientHandoffRuleStatus) bool {
	switch l.Status {
	case LenientHandoffRuleStatusPlanned:
		switch next {
		case LenientHandoffRuleStatusCancelled:
			return true
		}
		return false
	case LenientHandoffRuleStatusScheduled:
		switch next {
		case LenientHandoffRuleStatusCompleted, LenientHandoffRuleStatusCancelled:
			return true
		}
		return false
	case LenientHandoffRuleStatusInProgress:
		return next == LenientHandoffRuleStatusCompleted
	case LenientHandoffRuleStatusCompleted:
		switch next {
		case LenientHandoffRuleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *LenientHandoffRule) MoveTo(next LenientHandoffRuleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient handoff rule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *LenientHandoffRule) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LenientHandoffRule) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LenientHandoffRule) NetTotal() float64 {
	return math.Round(l.Threshold*float64(l.WindowDays)*100) / 100
}

func (l *LenientHandoffRule) Copy() *LenientHandoffRule {
	return &LenientHandoffRule{
		Code:         l.Code,
		Name:         l.Name,
		Threshold:    l.Threshold,
		Version:      l.Version,
		Attributes:   l.Attributes,
		Active:       l.Active,
		OwnerID:      l.OwnerID,
		WindowDays:   l.WindowDays,
		ContactEmail: l.ContactEmail,
		Category:     l.Category,
		Status:       l.Status,
	}
}

func (l *LenientHandoffRule) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLenientHandoffRule starts a lenient handoff rule in status planned.
func NewLenientHandoffRule(code string, name string) *LenientHandoffRule {
	return &LenientHandoffRule{
		Code:         code,
		Name:         name,
		Threshold:    0.0,
		Version:      0,
		Attributes:   map[string]string{},
		Active:       false,
		OwnerID:      "",
		WindowDays:   0,
		ContactEmail: "",
		Category:     "",
		Status:       LenientHandoffRuleStatusPlanned,
	}
}

// LenientHandoffRuleRule is a rule a lenient handoff rule must pass. Check returns its problems, or none.
type LenientHandoffRuleRule interface {
	Check(item *LenientHandoffRule) []string
}

type LenientHandoffRuleRequiredNameRule struct {
	Message string
}

var _ LenientHandoffRuleRule = (*LenientHandoffRuleRequiredNameRule)(nil)

func (l *LenientHandoffRuleRequiredNameRule) Check(item *LenientHandoffRule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientHandoffRuleCodeLengthRule struct {
	MaxLength int
}

var _ LenientHandoffRuleRule = (*LenientHandoffRuleCodeLengthRule)(nil)

func (l *LenientHandoffRuleCodeLengthRule) Check(item *LenientHandoffRule) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientHandoffRuleRequiredOwnerIDRule struct {
	Message string
}

var _ LenientHandoffRuleRule = (*LenientHandoffRuleRequiredOwnerIDRule)(nil)

func (l *LenientHandoffRuleRequiredOwnerIDRule) Check(item *LenientHandoffRule) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientHandoffRuleAllowedCategoryRule struct {
	Allowed []string
}

var _ LenientHandoffRuleRule = (*LenientHandoffRuleAllowedCategoryRule)(nil)

func (l *LenientHandoffRuleAllowedCategoryRule) Check(item *LenientHandoffRule) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is not allowed", item.Category)}
	}
	return []string{}
}

type LenientHandoffRuleWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ LenientHandoffRuleRule = (*LenientHandoffRuleWindowDaysRangeRule)(nil)

func (l *LenientHandoffRuleWindowDaysRangeRule) Check(item *LenientHandoffRule) []string {
	value := item.WindowDays
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, l.Max))
	}
	return problems
}

type LenientHandoffRuleActiveGuardRule struct {
	Limit float64
}

var _ LenientHandoffRuleRule = (*LenientHandoffRuleActiveGuardRule)(nil)

func (l *LenientHandoffRuleActiveGuardRule) Check(item *LenientHandoffRule) []string {
	if item.Active && item.Threshold > l.Limit {
		return []string{fmt.Sprintf("threshold %v exceeds %v while active", item.Threshold, l.Limit)}
	}
	return []string{}
}

// LenientHandoffRuleValidator runs every rule of a lenient handoff rule.
type LenientHandoffRuleValidator struct {
	Rules []LenientHandoffRuleRule
}

func (l *LenientHandoffRuleValidator) Validate(item *LenientHandoffRule) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientHandoffRuleValidator) RequireValid(item *LenientHandoffRule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientHandoffRuleValidator) ValidateAll(items []*LenientHandoffRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientHandoffRuleValidator() *LenientHandoffRuleValidator {
	return &LenientHandoffRuleValidator{
		Rules: []LenientHandoffRuleRule{
			&LenientHandoffRuleRequiredNameRule{Message: "lenient handoff rule needs this field"},
			&LenientHandoffRuleCodeLengthRule{MaxLength: 64},
			&LenientHandoffRuleRequiredOwnerIDRule{Message: "lenient handoff rule needs an entry"},
			&LenientHandoffRuleAllowedCategoryRule{Allowed: []string{}},
			&LenientHandoffRuleWindowDaysRangeRule{Min: 80, Max: 1000},
			&LenientHandoffRuleActiveGuardRule{Limit: 2.4},
		},
	}
}

// LenientHandoffRuleStore keeps lenient handoff rules by code.
type LenientHandoffRuleStore interface {
	Find(code string) (*LenientHandoffRule, bool)
	Save(item *LenientHandoffRule)
	Remove(code string) bool
	List() []*LenientHandoffRule
}

// MemoryLenientHandoffRuleStore keeps records in memory, in the order they were first saved.
type MemoryLenientHandoffRuleStore struct {
	Items map[string]*LenientHandoffRule
	Order []string
}

var _ LenientHandoffRuleStore = (*MemoryLenientHandoffRuleStore)(nil)

func (m *MemoryLenientHandoffRuleStore) Find(code string) (*LenientHandoffRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientHandoffRuleStore) Save(item *LenientHandoffRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientHandoffRuleStore) Remove(code string) bool {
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

func (m *MemoryLenientHandoffRuleStore) List() []*LenientHandoffRule {
	out := []*LenientHandoffRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientHandoffRuleStore() LenientHandoffRuleStore {
	return &MemoryLenientHandoffRuleStore{Items: map[string]*LenientHandoffRule{}, Order: []string{}}
}

// CachedLenientHandoffRuleStore serves reads from a short-lived cache in front of another store.
type CachedLenientHandoffRuleStore struct {
	Inner  LenientHandoffRuleStore
	Cache  *cache.TTLCache[*LenientHandoffRule]
	Hits   int
	Misses int
}

var _ LenientHandoffRuleStore = (*CachedLenientHandoffRuleStore)(nil)

func (c *CachedLenientHandoffRuleStore) Find(code string) (*LenientHandoffRule, bool) {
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

func (c *CachedLenientHandoffRuleStore) Save(item *LenientHandoffRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientHandoffRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientHandoffRuleStore) List() []*LenientHandoffRule {
	return c.Inner.List()
}

func NewCachedLenientHandoffRuleStore(inner LenientHandoffRuleStore, ttl int, clockValue clock.Clock) LenientHandoffRuleStore {
	return &CachedLenientHandoffRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientHandoffRule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientHandoffRuleQuery selects lenient handoff rules. Empty fields match all.
type LenientHandoffRuleQuery struct {
	Category     string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (l *LenientHandoffRuleQuery) Matches(item *LenientHandoffRule) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Threshold < l.MinThreshold {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientHandoffRuleQuery) Apply(items []*LenientHandoffRule) []*LenientHandoffRule {
	matched := collections.Filter(items, func(candidate *LenientHandoffRule) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientHandoffRules(store LenientHandoffRuleStore, query *LenientHandoffRuleQuery) []*LenientHandoffRule {
	return query.Apply(store.List())
}

// LenientHandoffRuleAdjuster is one step of the lenient handoff rule calculation.
type LenientHandoffRuleAdjuster interface {
	Describe() string
	Adjust(item *LenientHandoffRule, value float64) float64
}

type CategoryLenientHandoffRuleAdjuster struct {
	Factors map[string]float64
}

var _ LenientHandoffRuleAdjuster = (*CategoryLenientHandoffRuleAdjuster)(nil)

func (c *CategoryLenientHandoffRuleAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryLenientHandoffRuleAdjuster) Adjust(item *LenientHandoffRule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLenientHandoffRuleAdjuster struct {
	Percent float64
}

var _ LenientHandoffRuleAdjuster = (*PercentLenientHandoffRuleAdjuster)(nil)

func (p *PercentLenientHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientHandoffRuleAdjuster) Adjust(item *LenientHandoffRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLenientHandoffRuleAdjuster struct {
	Minimum float64
}

var _ LenientHandoffRuleAdjuster = (*MinimumLenientHandoffRuleAdjuster)(nil)

func (m *MinimumLenientHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientHandoffRuleAdjuster) Adjust(item *LenientHandoffRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedLenientHandoffRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientHandoffRuleAdjuster = (*FlaggedLenientHandoffRuleAdjuster)(nil)

func (f *FlaggedLenientHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientHandoffRuleAdjuster) Adjust(item *LenientHandoffRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LenientHandoffRuleEngine runs the lenient handoff rule steps in order and keeps a trace of each.
type LenientHandoffRuleEngine struct {
	Steps   []LenientHandoffRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientHandoffRuleEngine) Price(item *LenientHandoffRule) float64 {
	current := item.NetTotal()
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

func (l *LenientHandoffRuleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientHandoffRuleEngine) EvaluateAll(items []*LenientHandoffRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientHandoffRuleEngine(flagsValue *flags.Registry) *LenientHandoffRuleEngine {
	return &LenientHandoffRuleEngine{
		Steps: []LenientHandoffRuleAdjuster{
			&CategoryLenientHandoffRuleAdjuster{Factors: map[string]float64{"online": 1.1, "north": 1.2}},
			&PercentLenientHandoffRuleAdjuster{Percent: 16.7},
			&MinimumLenientHandoffRuleAdjuster{Minimum: 38.7},
			&FlaggedLenientHandoffRuleAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-handoff-rule-manual",
				Percent: -5.8,
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 83996.4,
	}
}

// LenientHandoffRuleView how screens and exports show a lenient handoff rule.
type LenientHandoffRuleView struct {
	Code         string
	Name         string
	Threshold    string
	Version      string
	Active       string
	OwnerIDText  string
	WindowDays   string
	ContactEmail string
	CategoryText string
	StatusLabel  string
}

func ToLenientHandoffRuleView(item *LenientHandoffRule) *LenientHandoffRuleView {
	return &LenientHandoffRuleView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Version:      strconv.Itoa(item.Version),
		Active:       fmt.Sprintf("%v", item.Active),
		OwnerIDText:  text.Truncate(item.OwnerID, 40),
		WindowDays:   strconv.Itoa(item.WindowDays),
		ContactEmail: item.ContactEmail,
		CategoryText: item.Category,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientHandoffRuleViews(items []*LenientHandoffRule) []*LenientHandoffRuleView {
	views := []*LenientHandoffRuleView{}
	for _, item := range items {
		views = append(views, ToLenientHandoffRuleView(item))
	}
	return views
}

func SumLenientHandoffRuleView(view *LenientHandoffRuleView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedThreshold + float64(parsedVersion) + float64(parsedWindowDays), nil
}

// LenientHandoffRuleDesk moves lenient handoff rules through their life cycle and keeps a journal of what it
// did.
type LenientHandoffRuleDesk struct {
	Store     LenientHandoffRuleStore
	Validator *LenientHandoffRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientHandoffRuleEngine
}

func (l *LenientHandoffRuleDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientHandoffRuleDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient handoff rule %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientHandoffRuleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *LenientHandoffRuleDesk) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient handoff rule %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientHandoffRuleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *LenientHandoffRuleDesk) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient handoff rule %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientHandoffRuleDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLenientHandoffRuleDesk(store LenientHandoffRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *LenientHandoffRuleDesk {
	return &LenientHandoffRuleDesk{
		Store:     store,
		Validator: DefaultLenientHandoffRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientHandoffRuleEngine(flagsValue),
	}
}

// ClassifyLenientHandoffRule names the band a lenient handoff rule score falls in.
func ClassifyLenientHandoffRule(score float64) string {
	if score < 14.8 {
		return "critical"
	}
	if score < 50.5 {
		return "low"
	}
	if score < 71.4 {
		return "high"
	}
	return "elevated"
}

func LenientHandoffRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LenientHandoffRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeLenientHandoffRule runs the default retry policy against a probe that succeeds late.
func ProbeLenientHandoffRule() int {
	policy := retry.DefaultPolicy("lenient-handoff-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
