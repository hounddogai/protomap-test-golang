package preference

import (
	"fmt"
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

// LegacyChargebackTargetStatus where a legacy chargeback target is in its life cycle.
type LegacyChargebackTargetStatus string

const (
	LegacyChargebackTargetStatusOpen     LegacyChargebackTargetStatus = "open"
	LegacyChargebackTargetStatusInReview LegacyChargebackTargetStatus = "in_review"
	LegacyChargebackTargetStatusResolved LegacyChargebackTargetStatus = "resolved"
	LegacyChargebackTargetStatusReopened LegacyChargebackTargetStatus = "reopened"
	LegacyChargebackTargetStatusArchived LegacyChargebackTargetStatus = "archived"
)

// LegacyChargebackTarget is a legacy chargeback target as the chargeback team keeps it.
type LegacyChargebackTarget struct {
	Code     string
	Title    string
	Timezone string
	Version  int
	Name     string
	Status   LegacyChargebackTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyChargebackTarget) IsTerminal() bool {
	switch l.Status {
	case LegacyChargebackTargetStatusArchived:
		return true
	}
	return false
}

func (l *LegacyChargebackTarget) CanMoveTo(next LegacyChargebackTargetStatus) bool {
	switch l.Status {
	case LegacyChargebackTargetStatusOpen:
		switch next {
		case LegacyChargebackTargetStatusInReview:
			return true
		}
		return false
	case LegacyChargebackTargetStatusInReview:
		return next == LegacyChargebackTargetStatusResolved || next == LegacyChargebackTargetStatusArchived
	case LegacyChargebackTargetStatusResolved:
		return next == LegacyChargebackTargetStatusArchived
	case LegacyChargebackTargetStatusReopened:
		return next == LegacyChargebackTargetStatusArchived
	}
	return false
}

func (l *LegacyChargebackTarget) MoveTo(next LegacyChargebackTargetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy chargeback target %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *LegacyChargebackTarget) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LegacyChargebackTarget) MeasuredValue() float64 {
	return float64(l.Version)
}

func (l *LegacyChargebackTarget) Copy() *LegacyChargebackTarget {
	return &LegacyChargebackTarget{
		Code:     l.Code,
		Title:    l.Title,
		Timezone: l.Timezone,
		Version:  l.Version,
		Name:     l.Name,
		Status:   l.Status,
	}
}

func (l *LegacyChargebackTarget) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyChargebackTarget starts a legacy chargeback target in status open.
func NewLegacyChargebackTarget(code string, title string) *LegacyChargebackTarget {
	return &LegacyChargebackTarget{
		Code:     code,
		Title:    title,
		Timezone: "",
		Version:  0,
		Name:     "",
		Status:   LegacyChargebackTargetStatusOpen,
	}
}

// LegacyChargebackTargetRule is a rule a legacy chargeback target must pass. Check returns its problems, or
// none.
type LegacyChargebackTargetRule interface {
	Check(item *LegacyChargebackTarget) []string
}

type LegacyChargebackTargetAllowedTitleRule struct {
	Allowed []string
}

var _ LegacyChargebackTargetRule = (*LegacyChargebackTargetAllowedTitleRule)(nil)

func (l *LegacyChargebackTargetAllowedTitleRule) Check(item *LegacyChargebackTarget) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is stale", item.Title)}
	}
	return []string{}
}

type LegacyChargebackTargetVersionRangeRule struct {
	Min int
	Max int
}

var _ LegacyChargebackTargetRule = (*LegacyChargebackTargetVersionRangeRule)(nil)

func (l *LegacyChargebackTargetVersionRangeRule) Check(item *LegacyChargebackTarget) []string {
	value := item.Version
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyChargebackTargetRequiredCodeRule struct {
	Message string
}

var _ LegacyChargebackTargetRule = (*LegacyChargebackTargetRequiredCodeRule)(nil)

func (l *LegacyChargebackTargetRequiredCodeRule) Check(item *LegacyChargebackTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyChargebackTargetCodePrefixRule struct {
	Prefix string
}

var _ LegacyChargebackTargetRule = (*LegacyChargebackTargetCodePrefixRule)(nil)

func (l *LegacyChargebackTargetCodePrefixRule) Check(item *LegacyChargebackTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyChargebackTargetCodeLengthRule struct {
	MaxLength int
}

var _ LegacyChargebackTargetRule = (*LegacyChargebackTargetCodeLengthRule)(nil)

func (l *LegacyChargebackTargetCodeLengthRule) Check(item *LegacyChargebackTarget) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyChargebackTargetTimezoneLengthRule struct {
	MaxLength int
}

var _ LegacyChargebackTargetRule = (*LegacyChargebackTargetTimezoneLengthRule)(nil)

func (l *LegacyChargebackTargetTimezoneLengthRule) Check(item *LegacyChargebackTarget) []string {
	size := len(item.Timezone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyChargebackTargetValidator runs every rule of a legacy chargeback target.
type LegacyChargebackTargetValidator struct {
	Rules []LegacyChargebackTargetRule
}

func (l *LegacyChargebackTargetValidator) Validate(item *LegacyChargebackTarget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyChargebackTargetValidator) RequireValid(item *LegacyChargebackTarget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyChargebackTargetValidator) ValidateAll(items []*LegacyChargebackTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyChargebackTargetValidator() *LegacyChargebackTargetValidator {
	return &LegacyChargebackTargetValidator{
		Rules: []LegacyChargebackTargetRule{
			&LegacyChargebackTargetAllowedTitleRule{Allowed: []string{"primary", "seasonal", "adaptive"}},
			&LegacyChargebackTargetVersionRangeRule{Min: 16, Max: 1000},
			&LegacyChargebackTargetRequiredCodeRule{Message: "legacy chargeback target needs a value"},
			&LegacyChargebackTargetCodePrefixRule{Prefix: "Q"},
			&LegacyChargebackTargetCodeLengthRule{MaxLength: 1000},
			&LegacyChargebackTargetTimezoneLengthRule{MaxLength: 80},
		},
	}
}

// LegacyChargebackTargetStore keeps legacy chargeback targets by code.
type LegacyChargebackTargetStore interface {
	Find(code string) (*LegacyChargebackTarget, bool)
	Save(item *LegacyChargebackTarget)
	Remove(code string) bool
	List() []*LegacyChargebackTarget
}

// MemoryLegacyChargebackTargetStore keeps records in memory, in the order they were first saved.
type MemoryLegacyChargebackTargetStore struct {
	Items map[string]*LegacyChargebackTarget
	Order []string
}

var _ LegacyChargebackTargetStore = (*MemoryLegacyChargebackTargetStore)(nil)

func (m *MemoryLegacyChargebackTargetStore) Find(code string) (*LegacyChargebackTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyChargebackTargetStore) Save(item *LegacyChargebackTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyChargebackTargetStore) Remove(code string) bool {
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

func (m *MemoryLegacyChargebackTargetStore) List() []*LegacyChargebackTarget {
	out := []*LegacyChargebackTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyChargebackTargetStore() LegacyChargebackTargetStore {
	return &MemoryLegacyChargebackTargetStore{Items: map[string]*LegacyChargebackTarget{}, Order: []string{}}
}

// CachedLegacyChargebackTargetStore serves reads from a short-lived cache in front of another store.
type CachedLegacyChargebackTargetStore struct {
	Inner  LegacyChargebackTargetStore
	Cache  *cache.TTLCache[*LegacyChargebackTarget]
	Hits   int
	Misses int
}

var _ LegacyChargebackTargetStore = (*CachedLegacyChargebackTargetStore)(nil)

func (c *CachedLegacyChargebackTargetStore) Find(code string) (*LegacyChargebackTarget, bool) {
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

func (c *CachedLegacyChargebackTargetStore) Save(item *LegacyChargebackTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyChargebackTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyChargebackTargetStore) List() []*LegacyChargebackTarget {
	return c.Inner.List()
}

func NewCachedLegacyChargebackTargetStore(inner LegacyChargebackTargetStore, ttl int, clockValue clock.Clock) LegacyChargebackTargetStore {
	return &CachedLegacyChargebackTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyChargebackTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyChargebackTargetQuery selects legacy chargeback targets. Empty fields match all.
type LegacyChargebackTargetQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (l *LegacyChargebackTargetQuery) Matches(item *LegacyChargebackTarget) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Version < l.MinVersion {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyChargebackTargetQuery) Apply(items []*LegacyChargebackTarget) []*LegacyChargebackTarget {
	matched := collections.Filter(items, func(candidate *LegacyChargebackTarget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyChargebackTargets(store LegacyChargebackTargetStore, query *LegacyChargebackTargetQuery) []*LegacyChargebackTarget {
	return query.Apply(store.List())
}

// LegacyChargebackTargetFactor is one step of the legacy chargeback target calculation.
type LegacyChargebackTargetFactor interface {
	Describe() string
	Adjust(item *LegacyChargebackTarget, value float64) float64
}

type RoundingLegacyChargebackTargetAdjuster struct {
	Step float64
}

var _ LegacyChargebackTargetFactor = (*RoundingLegacyChargebackTargetAdjuster)(nil)

func (r *RoundingLegacyChargebackTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyChargebackTargetAdjuster) Adjust(item *LegacyChargebackTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedLegacyChargebackTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyChargebackTargetFactor = (*FlaggedLegacyChargebackTargetAdjuster)(nil)

func (f *FlaggedLegacyChargebackTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyChargebackTargetAdjuster) Adjust(item *LegacyChargebackTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumLegacyChargebackTargetAdjuster struct {
	Minimum float64
}

var _ LegacyChargebackTargetFactor = (*MinimumLegacyChargebackTargetAdjuster)(nil)

func (m *MinimumLegacyChargebackTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyChargebackTargetAdjuster) Adjust(item *LegacyChargebackTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLegacyChargebackTargetAdjuster struct {
	Percent float64
}

var _ LegacyChargebackTargetFactor = (*PercentLegacyChargebackTargetAdjuster)(nil)

func (p *PercentLegacyChargebackTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyChargebackTargetAdjuster) Adjust(item *LegacyChargebackTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleLegacyChargebackTargetAdjuster struct {
	Factors map[string]float64
}

var _ LegacyChargebackTargetFactor = (*TitleLegacyChargebackTargetAdjuster)(nil)

func (tlcta *TitleLegacyChargebackTargetAdjuster) Describe() string {
	return "by title"
}

func (tlcta *TitleLegacyChargebackTargetAdjuster) Adjust(item *LegacyChargebackTarget, value float64) float64 {
	factor, ok := tlcta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLegacyChargebackTargetAdjuster struct {
	Cap float64
}

var _ LegacyChargebackTargetFactor = (*CapLegacyChargebackTargetAdjuster)(nil)

func (c *CapLegacyChargebackTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyChargebackTargetAdjuster) Adjust(item *LegacyChargebackTarget, value float64) float64 {
	return min(value, c.Cap)
}

// LegacyChargebackTargetEngine runs the legacy chargeback target steps in order and keeps a trace of each.
type LegacyChargebackTargetEngine struct {
	Steps   []LegacyChargebackTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyChargebackTargetEngine) Price(item *LegacyChargebackTarget) float64 {
	current := item.MeasuredValue()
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

func (l *LegacyChargebackTargetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyChargebackTargetEngine) EvaluateAll(items []*LegacyChargebackTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyChargebackTargetEngine(flagsValue *flags.Registry) *LegacyChargebackTargetEngine {
	return &LegacyChargebackTargetEngine{
		Steps: []LegacyChargebackTargetFactor{
			&RoundingLegacyChargebackTargetAdjuster{Step: 1.0},
			&FlaggedLegacyChargebackTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-chargeback-target-batched",
				Percent: 1.9,
			},
			&MinimumLegacyChargebackTargetAdjuster{Minimum: 14.6},
			&PercentLegacyChargebackTargetAdjuster{Percent: 14.2},
			&TitleLegacyChargebackTargetAdjuster{
				Factors: map[string]float64{"west": 0.74, "retail": 0.89, "east": 1.24},
			},
			&CapLegacyChargebackTargetAdjuster{Cap: 32096.0},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 47893.9,
	}
}

// LegacyChargebackTargetView how screens and exports show a legacy chargeback target.
type LegacyChargebackTargetView struct {
	Code         string
	Title        string
	TimezoneText string
	VersionText  string
	NameText     string
	StatusLabel  string
}

func ToLegacyChargebackTargetView(item *LegacyChargebackTarget) *LegacyChargebackTargetView {
	return &LegacyChargebackTargetView{
		Code:         text.Truncate(item.Code, 120),
		Title:        text.Truncate(item.Title, 64),
		TimezoneText: text.Truncate(item.Timezone, 80),
		VersionText:  strconv.Itoa(item.Version),
		NameText:     text.Truncate(item.Name, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyChargebackTargetViews(items []*LegacyChargebackTarget) []*LegacyChargebackTargetView {
	views := []*LegacyChargebackTargetView{}
	for _, item := range items {
		views = append(views, ToLegacyChargebackTargetView(item))
	}
	return views
}

func SumLegacyChargebackTargetView(view *LegacyChargebackTargetView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedVersion), nil
}

// LegacyChargebackTargetManager moves legacy chargeback targets through their life cycle and keeps a journal
// of what it did.
type LegacyChargebackTargetManager struct {
	Store     LegacyChargebackTargetStore
	Validator *LegacyChargebackTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyChargebackTargetEngine
}

func (l *LegacyChargebackTargetManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyChargebackTargetManager) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy chargeback target %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyChargebackTargetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LegacyChargebackTargetManager) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy chargeback target %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyChargebackTargetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LegacyChargebackTargetManager) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy chargeback target %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyChargebackTargetManager) Audit(cutoff int) int {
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

func NewLegacyChargebackTargetManager(store LegacyChargebackTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyChargebackTargetManager {
	return &LegacyChargebackTargetManager{
		Store:     store,
		Validator: DefaultLegacyChargebackTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyChargebackTargetEngine(flagsValue),
	}
}

func LegacyChargebackTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ProbeLegacyChargebackTarget runs the default retry policy against a probe that succeeds late.
func ProbeLegacyChargebackTarget() int {
	policy := retry.DefaultPolicy("legacy-chargeback-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
