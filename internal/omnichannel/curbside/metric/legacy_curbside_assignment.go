package metric

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyCurbsideAssignmentStatus where a legacy curbside assignment is in its life cycle.
type LegacyCurbsideAssignmentStatus string

const (
	LegacyCurbsideAssignmentStatusOpen     LegacyCurbsideAssignmentStatus = "open"
	LegacyCurbsideAssignmentStatusInReview LegacyCurbsideAssignmentStatus = "in_review"
	LegacyCurbsideAssignmentStatusResolved LegacyCurbsideAssignmentStatus = "resolved"
	LegacyCurbsideAssignmentStatusReopened LegacyCurbsideAssignmentStatus = "reopened"
	LegacyCurbsideAssignmentStatusArchived LegacyCurbsideAssignmentStatus = "archived"
)

// LegacyCurbsideAssignment is the record of a legacy curbside assignment and its current status.
type LegacyCurbsideAssignment struct {
	Code            string
	Label           string
	Locale          string
	StartsAt        int
	ShelfCode       string
	DurationMinutes int
	Status          LegacyCurbsideAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyCurbsideAssignment) IsTerminal() bool {
	switch l.Status {
	case LegacyCurbsideAssignmentStatusArchived:
		return true
	}
	return false
}

func (l *LegacyCurbsideAssignment) CanMoveTo(next LegacyCurbsideAssignmentStatus) bool {
	switch l.Status {
	case LegacyCurbsideAssignmentStatusOpen:
		switch next {
		case LegacyCurbsideAssignmentStatusReopened, LegacyCurbsideAssignmentStatusArchived:
			return true
		}
		return false
	case LegacyCurbsideAssignmentStatusInReview:
		switch next {
		case LegacyCurbsideAssignmentStatusArchived:
			return true
		}
		return false
	case LegacyCurbsideAssignmentStatusResolved:
		return next == LegacyCurbsideAssignmentStatusArchived
	case LegacyCurbsideAssignmentStatusReopened:
		return next == LegacyCurbsideAssignmentStatusArchived
	}
	return false
}

func (l *LegacyCurbsideAssignment) MoveTo(next LegacyCurbsideAssignmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy curbside assignment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyCurbsideAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LegacyCurbsideAssignment) EffectiveLoad() float64 {
	return math.Round((float64(l.DurationMinutes)+float64(l.StartsAt))*100) / 100
}

func (l *LegacyCurbsideAssignment) Copy() *LegacyCurbsideAssignment {
	return &LegacyCurbsideAssignment{
		Code:            l.Code,
		Label:           l.Label,
		Locale:          l.Locale,
		StartsAt:        l.StartsAt,
		ShelfCode:       l.ShelfCode,
		DurationMinutes: l.DurationMinutes,
		Status:          l.Status,
	}
}

func (l *LegacyCurbsideAssignment) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewLegacyCurbsideAssignment starts a legacy curbside assignment in status open.
func NewLegacyCurbsideAssignment(code string, label string) *LegacyCurbsideAssignment {
	return &LegacyCurbsideAssignment{
		Code:            code,
		Label:           label,
		Locale:          "",
		StartsAt:        0,
		ShelfCode:       "",
		DurationMinutes: 0,
		Status:          LegacyCurbsideAssignmentStatusOpen,
	}
}

// LegacyCurbsideAssignmentRule is a rule a legacy curbside assignment must pass. Check returns its problems,
// or none.
type LegacyCurbsideAssignmentRule interface {
	Check(item *LegacyCurbsideAssignment) []string
}

type LegacyCurbsideAssignmentCodePrefixRule struct {
	Prefix string
}

var _ LegacyCurbsideAssignmentRule = (*LegacyCurbsideAssignmentCodePrefixRule)(nil)

func (l *LegacyCurbsideAssignmentCodePrefixRule) Check(item *LegacyCurbsideAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyCurbsideAssignmentRequiredLocaleRule struct {
	Message string
}

var _ LegacyCurbsideAssignmentRule = (*LegacyCurbsideAssignmentRequiredLocaleRule)(nil)

func (l *LegacyCurbsideAssignmentRequiredLocaleRule) Check(item *LegacyCurbsideAssignment) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCurbsideAssignmentLocaleLengthRule struct {
	MaxLength int
}

var _ LegacyCurbsideAssignmentRule = (*LegacyCurbsideAssignmentLocaleLengthRule)(nil)

func (l *LegacyCurbsideAssignmentLocaleLengthRule) Check(item *LegacyCurbsideAssignment) []string {
	size := len(item.Locale)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyCurbsideAssignmentValidator runs every rule of a legacy curbside assignment.
type LegacyCurbsideAssignmentValidator struct {
	Rules []LegacyCurbsideAssignmentRule
}

func (l *LegacyCurbsideAssignmentValidator) Validate(item *LegacyCurbsideAssignment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyCurbsideAssignmentValidator) RequireValid(item *LegacyCurbsideAssignment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyCurbsideAssignmentValidator) ValidateAll(items []*LegacyCurbsideAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyCurbsideAssignmentValidator() *LegacyCurbsideAssignmentValidator {
	return &LegacyCurbsideAssignmentValidator{
		Rules: []LegacyCurbsideAssignmentRule{
			&LegacyCurbsideAssignmentCodePrefixRule{Prefix: "OPS"},
			&LegacyCurbsideAssignmentRequiredLocaleRule{Message: "legacy curbside assignment needs this field"},
			&LegacyCurbsideAssignmentLocaleLengthRule{MaxLength: 32},
		},
	}
}

// LegacyCurbsideAssignmentStore keeps legacy curbside assignments by code.
type LegacyCurbsideAssignmentStore interface {
	Find(code string) (*LegacyCurbsideAssignment, bool)
	Save(item *LegacyCurbsideAssignment)
	Remove(code string) bool
	List() []*LegacyCurbsideAssignment
}

// MemoryLegacyCurbsideAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryLegacyCurbsideAssignmentStore struct {
	Items map[string]*LegacyCurbsideAssignment
	Order []string
}

var _ LegacyCurbsideAssignmentStore = (*MemoryLegacyCurbsideAssignmentStore)(nil)

func (m *MemoryLegacyCurbsideAssignmentStore) Find(code string) (*LegacyCurbsideAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyCurbsideAssignmentStore) Save(item *LegacyCurbsideAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyCurbsideAssignmentStore) Remove(code string) bool {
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

func (m *MemoryLegacyCurbsideAssignmentStore) List() []*LegacyCurbsideAssignment {
	out := []*LegacyCurbsideAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyCurbsideAssignmentStore() LegacyCurbsideAssignmentStore {
	return &MemoryLegacyCurbsideAssignmentStore{
		Items: map[string]*LegacyCurbsideAssignment{},
		Order: []string{},
	}
}

// CachedLegacyCurbsideAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedLegacyCurbsideAssignmentStore struct {
	Inner  LegacyCurbsideAssignmentStore
	Cache  *cache.TTLCache[*LegacyCurbsideAssignment]
	Hits   int
	Misses int
}

var _ LegacyCurbsideAssignmentStore = (*CachedLegacyCurbsideAssignmentStore)(nil)

func (c *CachedLegacyCurbsideAssignmentStore) Find(code string) (*LegacyCurbsideAssignment, bool) {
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

func (c *CachedLegacyCurbsideAssignmentStore) Save(item *LegacyCurbsideAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyCurbsideAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyCurbsideAssignmentStore) List() []*LegacyCurbsideAssignment {
	return c.Inner.List()
}

func NewCachedLegacyCurbsideAssignmentStore(inner LegacyCurbsideAssignmentStore, ttl int, clockValue clock.Clock) LegacyCurbsideAssignmentStore {
	return &CachedLegacyCurbsideAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyCurbsideAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyCurbsideAssignmentQuery selects legacy curbside assignments. Empty fields match all.
type LegacyCurbsideAssignmentQuery struct {
	Locale             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (l *LegacyCurbsideAssignmentQuery) Matches(item *LegacyCurbsideAssignment) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
		return false
	}
	if item.DurationMinutes < l.MinDurationMinutes {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyCurbsideAssignmentQuery) Apply(items []*LegacyCurbsideAssignment) []*LegacyCurbsideAssignment {
	matched := collections.Filter(items, func(candidate *LegacyCurbsideAssignment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyCurbsideAssignments(store LegacyCurbsideAssignmentStore, query *LegacyCurbsideAssignmentQuery) []*LegacyCurbsideAssignment {
	return query.Apply(store.List())
}

// LegacyCurbsideAssignmentStep is one step of the legacy curbside assignment calculation.
type LegacyCurbsideAssignmentStep interface {
	Describe() string
	Adjust(item *LegacyCurbsideAssignment, value float64) float64
}

type FlaggedLegacyCurbsideAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyCurbsideAssignmentStep = (*FlaggedLegacyCurbsideAssignmentAdjuster)(nil)

func (f *FlaggedLegacyCurbsideAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyCurbsideAssignmentAdjuster) Adjust(item *LegacyCurbsideAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentLegacyCurbsideAssignmentAdjuster struct {
	Percent float64
}

var _ LegacyCurbsideAssignmentStep = (*PercentLegacyCurbsideAssignmentAdjuster)(nil)

func (p *PercentLegacyCurbsideAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyCurbsideAssignmentAdjuster) Adjust(item *LegacyCurbsideAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredLegacyCurbsideAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyCurbsideAssignmentStep = (*TieredLegacyCurbsideAssignmentAdjuster)(nil)

func (tlcaa *TieredLegacyCurbsideAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcaa.Bounds))
}

func (tlcaa *TieredLegacyCurbsideAssignmentAdjuster) Adjust(item *LegacyCurbsideAssignment, value float64) float64 {
	for index := range len(tlcaa.Bounds) {
		if value <= tlcaa.Bounds[index] && index < len(tlcaa.Rates) {
			return value * tlcaa.Rates[index]
		}
	}
	return value
}

// LegacyCurbsideAssignmentEngine runs the legacy curbside assignment steps in order and keeps a trace of
// each.
type LegacyCurbsideAssignmentEngine struct {
	Steps   []LegacyCurbsideAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyCurbsideAssignmentEngine) Price(item *LegacyCurbsideAssignment) float64 {
	current := item.EffectiveLoad()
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

func (l *LegacyCurbsideAssignmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyCurbsideAssignmentEngine) EvaluateAll(items []*LegacyCurbsideAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyCurbsideAssignmentEngine(flagsValue *flags.Registry) *LegacyCurbsideAssignmentEngine {
	return &LegacyCurbsideAssignmentEngine{
		Steps: []LegacyCurbsideAssignmentStep{
			&FlaggedLegacyCurbsideAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-curbside-assignment-regional",
				Percent: 2.5,
			},
			&PercentLegacyCurbsideAssignmentAdjuster{Percent: -7.1},
			&TieredLegacyCurbsideAssignmentAdjuster{
				Bounds: []float64{2714.0, 4841.0, 8944.0, 9477.0},
				Rates:  []float64{1.14, 1.0, 1.08, 1.06},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 65727.8,
	}
}

// LegacyCurbsideAssignmentView how screens and exports show a legacy curbside assignment.
type LegacyCurbsideAssignmentView struct {
	Code                string
	Label               string
	Locale              string
	StartsAt            string
	ShelfCode           string
	DurationMinutesText string
	StatusLabel         string
}

func ToLegacyCurbsideAssignmentView(item *LegacyCurbsideAssignment) *LegacyCurbsideAssignmentView {
	return &LegacyCurbsideAssignmentView{
		Code:                item.Code,
		Label:               text.Truncate(item.Label, 64),
		Locale:              text.Truncate(item.Locale, 80),
		StartsAt:            strconv.Itoa(item.StartsAt),
		ShelfCode:           item.ShelfCode,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyCurbsideAssignmentViews(items []*LegacyCurbsideAssignment) []*LegacyCurbsideAssignmentView {
	views := []*LegacyCurbsideAssignmentView{}
	for _, item := range items {
		views = append(views, ToLegacyCurbsideAssignmentView(item))
	}
	return views
}

func SumLegacyCurbsideAssignmentView(view *LegacyCurbsideAssignmentView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedDurationMinutes), nil
}

// LegacyCurbsideAssignmentDesk moves legacy curbside assignments through their life cycle and keeps a journal
// of what it did.
type LegacyCurbsideAssignmentDesk struct {
	Store     LegacyCurbsideAssignmentStore
	Validator *LegacyCurbsideAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyCurbsideAssignmentEngine
}

func (l *LegacyCurbsideAssignmentDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyCurbsideAssignmentDesk) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy curbside assignment %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyCurbsideAssignmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LegacyCurbsideAssignmentDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy curbside assignment %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyCurbsideAssignmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LegacyCurbsideAssignmentDesk) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy curbside assignment %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyCurbsideAssignmentDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewLegacyCurbsideAssignmentDesk(store LegacyCurbsideAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyCurbsideAssignmentDesk {
	return &LegacyCurbsideAssignmentDesk{
		Store:     store,
		Validator: DefaultLegacyCurbsideAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyCurbsideAssignmentEngine(flagsValue),
	}
}

// LegacyCurbsideAssignmentBudgetFit counts how many amounts fit in a budget of 66043.0, in order.
func LegacyCurbsideAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66043.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLegacyCurbsideAssignment runs the default retry policy against a probe that succeeds late.
func ProbeLegacyCurbsideAssignment() int {
	policy := retry.DefaultPolicy("legacy-curbside-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
