package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyFeeTargetStatus where a legacy fee target is in its life cycle.
type LegacyFeeTargetStatus string

const (
	LegacyFeeTargetStatusIdle     LegacyFeeTargetStatus = "idle"
	LegacyFeeTargetStatusWarming  LegacyFeeTargetStatus = "warming"
	LegacyFeeTargetStatusReady    LegacyFeeTargetStatus = "ready"
	LegacyFeeTargetStatusDraining LegacyFeeTargetStatus = "draining"
	LegacyFeeTargetStatusStopped  LegacyFeeTargetStatus = "stopped"
)

// LegacyFeeTarget is the record of a legacy fee target and its current status.
type LegacyFeeTarget struct {
	Code      string
	Name      string
	Capacity  int
	UnitPrice float64
	Visible   bool
	Status    LegacyFeeTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyFeeTarget) IsTerminal() bool {
	switch l.Status {
	case LegacyFeeTargetStatusStopped:
		return true
	}
	return false
}

func (l *LegacyFeeTarget) CanMoveTo(next LegacyFeeTargetStatus) bool {
	switch l.Status {
	case LegacyFeeTargetStatusIdle:
		switch next {
		case LegacyFeeTargetStatusWarming, LegacyFeeTargetStatusDraining:
			return true
		}
		return false
	case LegacyFeeTargetStatusWarming:
		switch next {
		case LegacyFeeTargetStatusDraining:
			return true
		}
		return false
	case LegacyFeeTargetStatusReady:
		return next == LegacyFeeTargetStatusDraining || next == LegacyFeeTargetStatusStopped
	case LegacyFeeTargetStatusDraining:
		switch next {
		case LegacyFeeTargetStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyFeeTarget) MoveTo(next LegacyFeeTargetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy fee target %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyFeeTarget) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LegacyFeeTarget) EffectiveExposure() float64 {
	return math.Round(float64(l.Capacity)*l.UnitPrice*100) / 100
}

func (l *LegacyFeeTarget) Copy() *LegacyFeeTarget {
	return &LegacyFeeTarget{
		Code:      l.Code,
		Name:      l.Name,
		Capacity:  l.Capacity,
		UnitPrice: l.UnitPrice,
		Visible:   l.Visible,
		Status:    l.Status,
	}
}

func (l *LegacyFeeTarget) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyFeeTarget starts a legacy fee target in status idle.
func NewLegacyFeeTarget(code string, name string) *LegacyFeeTarget {
	return &LegacyFeeTarget{
		Code:      code,
		Name:      name,
		Capacity:  0,
		UnitPrice: 0.0,
		Visible:   false,
		Status:    LegacyFeeTargetStatusIdle,
	}
}

// LegacyFeeTargetRule is a rule a legacy fee target must pass. Check returns its problems, or none.
type LegacyFeeTargetRule interface {
	Check(item *LegacyFeeTarget) []string
}

type LegacyFeeTargetAllowedNameRule struct {
	Allowed []string
}

var _ LegacyFeeTargetRule = (*LegacyFeeTargetAllowedNameRule)(nil)

func (l *LegacyFeeTargetAllowedNameRule) Check(item *LegacyFeeTarget) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type LegacyFeeTargetRequiredCodeRule struct {
	Message string
}

var _ LegacyFeeTargetRule = (*LegacyFeeTargetRequiredCodeRule)(nil)

func (l *LegacyFeeTargetRequiredCodeRule) Check(item *LegacyFeeTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyFeeTargetNameLengthRule struct {
	MaxLength int
}

var _ LegacyFeeTargetRule = (*LegacyFeeTargetNameLengthRule)(nil)

func (l *LegacyFeeTargetNameLengthRule) Check(item *LegacyFeeTarget) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyFeeTargetValidator runs every rule of a legacy fee target.
type LegacyFeeTargetValidator struct {
	Rules []LegacyFeeTargetRule
}

func (l *LegacyFeeTargetValidator) Validate(item *LegacyFeeTarget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyFeeTargetValidator) RequireValid(item *LegacyFeeTarget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyFeeTargetValidator) ValidateAll(items []*LegacyFeeTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyFeeTargetValidator() *LegacyFeeTargetValidator {
	return &LegacyFeeTargetValidator{
		Rules: []LegacyFeeTargetRule{
			&LegacyFeeTargetAllowedNameRule{Allowed: []string{"default", "rolling"}},
			&LegacyFeeTargetRequiredCodeRule{Message: "legacy fee target needs this field"},
			&LegacyFeeTargetNameLengthRule{MaxLength: 32},
		},
	}
}

// LegacyFeeTargetStore keeps legacy fee targets by code.
type LegacyFeeTargetStore interface {
	Find(code string) (*LegacyFeeTarget, bool)
	Save(item *LegacyFeeTarget)
	Remove(code string) bool
	List() []*LegacyFeeTarget
}

// MemoryLegacyFeeTargetStore keeps records in memory, in the order they were first saved.
type MemoryLegacyFeeTargetStore struct {
	Items map[string]*LegacyFeeTarget
	Order []string
}

var _ LegacyFeeTargetStore = (*MemoryLegacyFeeTargetStore)(nil)

func (m *MemoryLegacyFeeTargetStore) Find(code string) (*LegacyFeeTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyFeeTargetStore) Save(item *LegacyFeeTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyFeeTargetStore) Remove(code string) bool {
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

func (m *MemoryLegacyFeeTargetStore) List() []*LegacyFeeTarget {
	out := []*LegacyFeeTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyFeeTargetStore() LegacyFeeTargetStore {
	return &MemoryLegacyFeeTargetStore{Items: map[string]*LegacyFeeTarget{}, Order: []string{}}
}

// CachedLegacyFeeTargetStore serves reads from a short-lived cache in front of another store.
type CachedLegacyFeeTargetStore struct {
	Inner  LegacyFeeTargetStore
	Cache  *cache.TTLCache[*LegacyFeeTarget]
	Hits   int
	Misses int
}

var _ LegacyFeeTargetStore = (*CachedLegacyFeeTargetStore)(nil)

func (c *CachedLegacyFeeTargetStore) Find(code string) (*LegacyFeeTarget, bool) {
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

func (c *CachedLegacyFeeTargetStore) Save(item *LegacyFeeTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyFeeTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyFeeTargetStore) List() []*LegacyFeeTarget {
	return c.Inner.List()
}

func NewCachedLegacyFeeTargetStore(inner LegacyFeeTargetStore, ttl int, clockValue clock.Clock) LegacyFeeTargetStore {
	return &CachedLegacyFeeTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyFeeTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyFeeTargetQuery selects legacy fee targets. Empty fields match all.
type LegacyFeeTargetQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (l *LegacyFeeTargetQuery) Matches(item *LegacyFeeTarget) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.UnitPrice < l.MinUnitPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyFeeTargetQuery) Apply(items []*LegacyFeeTarget) []*LegacyFeeTarget {
	matched := collections.Filter(items, func(candidate *LegacyFeeTarget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyFeeTargets(store LegacyFeeTargetStore, query *LegacyFeeTargetQuery) []*LegacyFeeTarget {
	return query.Apply(store.List())
}

// LegacyFeeTargetModifier is one step of the legacy fee target calculation.
type LegacyFeeTargetModifier interface {
	Describe() string
	Adjust(item *LegacyFeeTarget, value float64) float64
}

type RoundingLegacyFeeTargetAdjuster struct {
	Step float64
}

var _ LegacyFeeTargetModifier = (*RoundingLegacyFeeTargetAdjuster)(nil)

func (r *RoundingLegacyFeeTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyFeeTargetAdjuster) Adjust(item *LegacyFeeTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedLegacyFeeTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyFeeTargetModifier = (*FlaggedLegacyFeeTargetAdjuster)(nil)

func (f *FlaggedLegacyFeeTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyFeeTargetAdjuster) Adjust(item *LegacyFeeTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LegacyFeeTargetUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ LegacyFeeTargetModifier = (*LegacyFeeTargetUnitPriceOffsetAdjuster)(nil)

func (l *LegacyFeeTargetUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", l.Weight)
}

func (l *LegacyFeeTargetUnitPriceOffsetAdjuster) Adjust(item *LegacyFeeTarget, value float64) float64 {
	return value + item.UnitPrice*l.Weight
}

// LegacyFeeTargetEngine runs the legacy fee target steps in order and keeps a trace of each.
type LegacyFeeTargetEngine struct {
	Steps   []LegacyFeeTargetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyFeeTargetEngine) Compute(item *LegacyFeeTarget) float64 {
	current := item.EffectiveExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyFeeTargetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyFeeTargetEngine) EvaluateAll(items []*LegacyFeeTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyFeeTargetEngine(flagsValue *flags.Registry) *LegacyFeeTargetEngine {
	return &LegacyFeeTargetEngine{
		Steps: []LegacyFeeTargetModifier{
			&RoundingLegacyFeeTargetAdjuster{Step: 0.1},
			&FlaggedLegacyFeeTargetAdjuster{Flags: flagsValue, Flag: "legacy-fee-target-tiered", Percent: -3.7},
			&LegacyFeeTargetUnitPriceOffsetAdjuster{Weight: 1.89},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 38257.7,
	}
}

// LegacyFeeTargetView how screens and exports show a legacy fee target.
type LegacyFeeTargetView struct {
	Code          string
	Name          string
	Capacity      string
	UnitPriceText string
	Visible       string
	StatusLabel   string
}

func ToLegacyFeeTargetView(item *LegacyFeeTarget) *LegacyFeeTargetView {
	return &LegacyFeeTargetView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 80),
		Capacity:      strconv.Itoa(item.Capacity),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Visible:       fmt.Sprintf("%v", item.Visible),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyFeeTargetViews(items []*LegacyFeeTarget) []*LegacyFeeTargetView {
	views := []*LegacyFeeTargetView{}
	for _, item := range items {
		views = append(views, ToLegacyFeeTargetView(item))
	}
	return views
}

func SumLegacyFeeTargetView(view *LegacyFeeTargetView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedCapacity) + parsedUnitPrice, nil
}

// LegacyFeeTargetDesk moves legacy fee targets through their life cycle and keeps a journal of what it did.
type LegacyFeeTargetDesk struct {
	Store     LegacyFeeTargetStore
	Validator *LegacyFeeTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyFeeTargetEngine
}

func (l *LegacyFeeTargetDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyFeeTargetDesk) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy fee target %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyFeeTargetStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LegacyFeeTargetDesk) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy fee target %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyFeeTargetStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LegacyFeeTargetDesk) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy fee target %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyFeeTargetDesk) Sweep(cutoff int) int {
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

func NewLegacyFeeTargetDesk(store LegacyFeeTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyFeeTargetDesk {
	return &LegacyFeeTargetDesk{
		Store:     store,
		Validator: DefaultLegacyFeeTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyFeeTargetEngine(flagsValue),
	}
}

// ClassifyLegacyFeeTarget names the band a legacy fee target score falls in.
func ClassifyLegacyFeeTarget(score float64) string {
	if score < 21.6 {
		return "high"
	}
	if score < 72.1 {
		return "ok"
	}
	if score < 91.2 {
		return "watch"
	}
	if score < 96.2 {
		return "critical"
	}
	return "low"
}

func LegacyFeeTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.08
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LegacyFeeTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
