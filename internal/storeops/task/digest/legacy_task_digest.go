// Package digest holds the legacy task digest records of storeops's task work, and the rules, stores, and
// calculations around them.
package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyTaskDigestStatus where a legacy task digest is in its life cycle.
type LegacyTaskDigestStatus string

const (
	LegacyTaskDigestStatusOpen     LegacyTaskDigestStatus = "open"
	LegacyTaskDigestStatusInReview LegacyTaskDigestStatus = "in_review"
	LegacyTaskDigestStatusResolved LegacyTaskDigestStatus = "resolved"
	LegacyTaskDigestStatusReopened LegacyTaskDigestStatus = "reopened"
	LegacyTaskDigestStatusArchived LegacyTaskDigestStatus = "archived"
)

// LegacyTaskDigest is the record of a legacy task digest and its current status.
type LegacyTaskDigest struct {
	Code       string
	Label      string
	TaxCode    string
	Visible    bool
	FloorValue float64
	Status     LegacyTaskDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyTaskDigest) IsTerminal() bool {
	switch l.Status {
	case LegacyTaskDigestStatusArchived:
		return true
	}
	return false
}

func (l *LegacyTaskDigest) CanMoveTo(next LegacyTaskDigestStatus) bool {
	switch l.Status {
	case LegacyTaskDigestStatusOpen:
		switch next {
		case LegacyTaskDigestStatusReopened, LegacyTaskDigestStatusArchived:
			return true
		}
		return false
	case LegacyTaskDigestStatusInReview:
		switch next {
		case LegacyTaskDigestStatusReopened, LegacyTaskDigestStatusArchived:
			return true
		}
		return false
	case LegacyTaskDigestStatusResolved:
		switch next {
		case LegacyTaskDigestStatusArchived:
			return true
		}
		return false
	case LegacyTaskDigestStatusReopened:
		switch next {
		case LegacyTaskDigestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyTaskDigest) MoveTo(next LegacyTaskDigestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy task digest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyTaskDigest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LegacyTaskDigest) MeasuredValue() float64 {
	return l.FloorValue
}

func (l *LegacyTaskDigest) Copy() *LegacyTaskDigest {
	return &LegacyTaskDigest{
		Code:       l.Code,
		Label:      l.Label,
		TaxCode:    l.TaxCode,
		Visible:    l.Visible,
		FloorValue: l.FloorValue,
		Status:     l.Status,
	}
}

func (l *LegacyTaskDigest) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLegacyTaskDigest starts a legacy task digest in status open.
func NewLegacyTaskDigest(code string, label string) *LegacyTaskDigest {
	return &LegacyTaskDigest{
		Code:       code,
		Label:      label,
		TaxCode:    "",
		Visible:    false,
		FloorValue: 0.0,
		Status:     LegacyTaskDigestStatusOpen,
	}
}

// LegacyTaskDigestRule is a rule a legacy task digest must pass. Check returns its problems, or none.
type LegacyTaskDigestRule interface {
	Check(item *LegacyTaskDigest) []string
}

type LegacyTaskDigestRequiredLabelRule struct {
	Message string
}

var _ LegacyTaskDigestRule = (*LegacyTaskDigestRequiredLabelRule)(nil)

func (l *LegacyTaskDigestRequiredLabelRule) Check(item *LegacyTaskDigest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyTaskDigestRequiredTaxCodeRule struct {
	Message string
}

var _ LegacyTaskDigestRule = (*LegacyTaskDigestRequiredTaxCodeRule)(nil)

func (l *LegacyTaskDigestRequiredTaxCodeRule) Check(item *LegacyTaskDigest) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyTaskDigestVisibleGuardRule struct {
	Limit float64
}

var _ LegacyTaskDigestRule = (*LegacyTaskDigestVisibleGuardRule)(nil)

func (l *LegacyTaskDigestVisibleGuardRule) Check(item *LegacyTaskDigest) []string {
	if item.Visible && item.FloorValue > l.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while visible", item.FloorValue, l.Limit)}
	}
	return []string{}
}

type LegacyTaskDigestRequiredCodeRule struct {
	Message string
}

var _ LegacyTaskDigestRule = (*LegacyTaskDigestRequiredCodeRule)(nil)

func (l *LegacyTaskDigestRequiredCodeRule) Check(item *LegacyTaskDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyTaskDigestCodeLengthRule struct {
	MaxLength int
}

var _ LegacyTaskDigestRule = (*LegacyTaskDigestCodeLengthRule)(nil)

func (l *LegacyTaskDigestCodeLengthRule) Check(item *LegacyTaskDigest) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyTaskDigestTaxCodeLengthRule struct {
	MaxLength int
}

var _ LegacyTaskDigestRule = (*LegacyTaskDigestTaxCodeLengthRule)(nil)

func (l *LegacyTaskDigestTaxCodeLengthRule) Check(item *LegacyTaskDigest) []string {
	size := len(item.TaxCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyTaskDigestValidator runs every rule of a legacy task digest.
type LegacyTaskDigestValidator struct {
	Rules []LegacyTaskDigestRule
}

func (l *LegacyTaskDigestValidator) Validate(item *LegacyTaskDigest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyTaskDigestValidator) RequireValid(item *LegacyTaskDigest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyTaskDigestValidator) ValidateAll(items []*LegacyTaskDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyTaskDigestValidator() *LegacyTaskDigestValidator {
	return &LegacyTaskDigestValidator{
		Rules: []LegacyTaskDigestRule{
			&LegacyTaskDigestRequiredLabelRule{Message: "legacy task digest needs a value"},
			&LegacyTaskDigestRequiredTaxCodeRule{Message: "legacy task digest needs this field"},
			&LegacyTaskDigestVisibleGuardRule{Limit: 5.2},
			&LegacyTaskDigestRequiredCodeRule{Message: "legacy task digest needs this field"},
			&LegacyTaskDigestCodeLengthRule{MaxLength: 64},
			&LegacyTaskDigestTaxCodeLengthRule{MaxLength: 3600},
		},
	}
}

// LegacyTaskDigestStore keeps legacy task digests by code.
type LegacyTaskDigestStore interface {
	Find(code string) (*LegacyTaskDigest, bool)
	Save(item *LegacyTaskDigest)
	Remove(code string) bool
	List() []*LegacyTaskDigest
}

// MemoryLegacyTaskDigestStore keeps records in memory, in the order they were first saved.
type MemoryLegacyTaskDigestStore struct {
	Items map[string]*LegacyTaskDigest
	Order []string
}

var _ LegacyTaskDigestStore = (*MemoryLegacyTaskDigestStore)(nil)

func (m *MemoryLegacyTaskDigestStore) Find(code string) (*LegacyTaskDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyTaskDigestStore) Save(item *LegacyTaskDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyTaskDigestStore) Remove(code string) bool {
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

func (m *MemoryLegacyTaskDigestStore) List() []*LegacyTaskDigest {
	out := []*LegacyTaskDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyTaskDigestStore() LegacyTaskDigestStore {
	return &MemoryLegacyTaskDigestStore{Items: map[string]*LegacyTaskDigest{}, Order: []string{}}
}

// CachedLegacyTaskDigestStore serves reads from a short-lived cache in front of another store.
type CachedLegacyTaskDigestStore struct {
	Inner  LegacyTaskDigestStore
	Cache  *cache.TTLCache[*LegacyTaskDigest]
	Hits   int
	Misses int
}

var _ LegacyTaskDigestStore = (*CachedLegacyTaskDigestStore)(nil)

func (c *CachedLegacyTaskDigestStore) Find(code string) (*LegacyTaskDigest, bool) {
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

func (c *CachedLegacyTaskDigestStore) Save(item *LegacyTaskDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyTaskDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyTaskDigestStore) List() []*LegacyTaskDigest {
	return c.Inner.List()
}

func NewCachedLegacyTaskDigestStore(inner LegacyTaskDigestStore, ttl int, clockValue clock.Clock) LegacyTaskDigestStore {
	return &CachedLegacyTaskDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyTaskDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyTaskDigestQuery selects legacy task digests. Empty fields match all.
type LegacyTaskDigestQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (l *LegacyTaskDigestQuery) Matches(item *LegacyTaskDigest) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.FloorValue < l.MinFloorValue {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyTaskDigestQuery) Apply(items []*LegacyTaskDigest) []*LegacyTaskDigest {
	matched := collections.Filter(items, func(candidate *LegacyTaskDigest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyTaskDigests(store LegacyTaskDigestStore, query *LegacyTaskDigestQuery) []*LegacyTaskDigest {
	return query.Apply(store.List())
}

// LegacyTaskDigestFactor is one step of the legacy task digest calculation.
type LegacyTaskDigestFactor interface {
	Describe() string
	Adjust(item *LegacyTaskDigest, value float64) float64
}

type LegacyTaskDigestFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ LegacyTaskDigestFactor = (*LegacyTaskDigestFloorValueOffsetAdjuster)(nil)

func (l *LegacyTaskDigestFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", l.Weight)
}

func (l *LegacyTaskDigestFloorValueOffsetAdjuster) Adjust(item *LegacyTaskDigest, value float64) float64 {
	return value + item.FloorValue*l.Weight
}

type FlaggedLegacyTaskDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyTaskDigestFactor = (*FlaggedLegacyTaskDigestAdjuster)(nil)

func (f *FlaggedLegacyTaskDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyTaskDigestAdjuster) Adjust(item *LegacyTaskDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredLegacyTaskDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyTaskDigestFactor = (*TieredLegacyTaskDigestAdjuster)(nil)

func (tltda *TieredLegacyTaskDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tltda.Bounds))
}

func (tltda *TieredLegacyTaskDigestAdjuster) Adjust(item *LegacyTaskDigest, value float64) float64 {
	for index := range len(tltda.Bounds) {
		if value <= tltda.Bounds[index] && index < len(tltda.Rates) {
			return value * tltda.Rates[index]
		}
	}
	return value
}

// LegacyTaskDigestEngine runs the legacy task digest steps in order and keeps a trace of each.
type LegacyTaskDigestEngine struct {
	Steps   []LegacyTaskDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyTaskDigestEngine) Run(item *LegacyTaskDigest) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyTaskDigestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyTaskDigestEngine) EvaluateAll(items []*LegacyTaskDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyTaskDigestEngine(flagsValue *flags.Registry) *LegacyTaskDigestEngine {
	return &LegacyTaskDigestEngine{
		Steps: []LegacyTaskDigestFactor{
			&LegacyTaskDigestFloorValueOffsetAdjuster{Weight: 0.44},
			&FlaggedLegacyTaskDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-task-digest-tiered",
				Percent: -2.4,
			},
			&TieredLegacyTaskDigestAdjuster{
				Bounds: []float64{555.0, 649.0, 3090.0, 7889.0},
				Rates:  []float64{0.84, 1.13, 1.07, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 7261.8,
	}
}

// LegacyTaskDigestReport totals of legacy task digests by label.
type LegacyTaskDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyTaskDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyTaskDigestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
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

func BuildLegacyTaskDigestReport(title string, items []*LegacyTaskDigest, clockValue clock.Clock) *LegacyTaskDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &LegacyTaskDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// LegacyTaskDigestCoordinator moves legacy task digests through their life cycle and keeps a journal of what
// it did.
type LegacyTaskDigestCoordinator struct {
	Store     LegacyTaskDigestStore
	Validator *LegacyTaskDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyTaskDigestEngine
}

func (l *LegacyTaskDigestCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyTaskDigestCoordinator) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy task digest %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyTaskDigestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LegacyTaskDigestCoordinator) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy task digest %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyTaskDigestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LegacyTaskDigestCoordinator) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy task digest %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyTaskDigestCoordinator) Audit(cutoff int) int {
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

func NewLegacyTaskDigestCoordinator(store LegacyTaskDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyTaskDigestCoordinator {
	return &LegacyTaskDigestCoordinator{
		Store:     store,
		Validator: DefaultLegacyTaskDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyTaskDigestEngine(flagsValue),
	}
}

// ProbeLegacyTaskDigest runs the default retry policy against a probe that succeeds late.
func ProbeLegacyTaskDigest() int {
	policy := retry.DefaultPolicy("legacy-task-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LegacyTaskDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LegacyTaskDigestBudgetFit counts how many amounts fit in a budget of 60050.0, in order.
func LegacyTaskDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60050.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
