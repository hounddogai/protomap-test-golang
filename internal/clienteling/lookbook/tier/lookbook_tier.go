// Package tier holds the lookbook tier records of clienteling's lookbook work, and the rules, stores, and
// calculations around them.
package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookTierStatus where a lookbook tier is in its life cycle.
type LookbookTierStatus string

const (
	LookbookTierStatusPlanned    LookbookTierStatus = "planned"
	LookbookTierStatusScheduled  LookbookTierStatus = "scheduled"
	LookbookTierStatusInProgress LookbookTierStatus = "in_progress"
	LookbookTierStatusCompleted  LookbookTierStatus = "completed"
	LookbookTierStatusCancelled  LookbookTierStatus = "cancelled"
)

// LookbookTier is a lookbook tier as the lookbook team keeps it.
type LookbookTier struct {
	Code     string
	Name     string
	Unit     string
	StartsAt int
	PackSize int
	Status   LookbookTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookTier) IsTerminal() bool {
	switch l.Status {
	case LookbookTierStatusCancelled:
		return true
	}
	return false
}

func (l *LookbookTier) CanMoveTo(next LookbookTierStatus) bool {
	switch l.Status {
	case LookbookTierStatusPlanned:
		return next == LookbookTierStatusScheduled || next == LookbookTierStatusCancelled
	case LookbookTierStatusScheduled:
		return next == LookbookTierStatusCancelled
	case LookbookTierStatusInProgress:
		switch next {
		case LookbookTierStatusCancelled:
			return true
		}
		return false
	case LookbookTierStatusCompleted:
		return next == LookbookTierStatusCancelled
	}
	return false
}

func (l *LookbookTier) MoveTo(next LookbookTierStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook tier %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookTier) Label() string {
	return fmt.Sprintf("%v %v", "lookbook tier", l.Code)
}

func (l *LookbookTier) NetValue() float64 {
	return math.Round((float64(l.StartsAt)+float64(l.PackSize))*100) / 100
}

func (l *LookbookTier) Copy() *LookbookTier {
	return &LookbookTier{
		Code:     l.Code,
		Name:     l.Name,
		Unit:     l.Unit,
		StartsAt: l.StartsAt,
		PackSize: l.PackSize,
		Status:   l.Status,
	}
}

func (l *LookbookTier) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLookbookTier starts a lookbook tier in status planned.
func NewLookbookTier(code string, name string) *LookbookTier {
	return &LookbookTier{
		Code:     code,
		Name:     name,
		Unit:     "",
		StartsAt: 0,
		PackSize: 0,
		Status:   LookbookTierStatusPlanned,
	}
}

// LookbookTierRule is a rule a lookbook tier must pass. Check returns its problems, or none.
type LookbookTierRule interface {
	Check(item *LookbookTier) []string
}

type LookbookTierPackSizeRangeRule struct {
	Min int
	Max int
}

var _ LookbookTierRule = (*LookbookTierPackSizeRangeRule)(nil)

func (l *LookbookTierPackSizeRangeRule) Check(item *LookbookTier) []string {
	value := item.PackSize
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookTierCodePrefixRule struct {
	Prefix string
}

var _ LookbookTierRule = (*LookbookTierCodePrefixRule)(nil)

func (l *LookbookTierCodePrefixRule) Check(item *LookbookTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LookbookTierAllowedUnitRule struct {
	Allowed []string
}

var _ LookbookTierRule = (*LookbookTierAllowedUnitRule)(nil)

func (l *LookbookTierAllowedUnitRule) Check(item *LookbookTier) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is stale", item.Unit)}
	}
	return []string{}
}

type LookbookTierRequiredUnitRule struct {
	Message string
}

var _ LookbookTierRule = (*LookbookTierRequiredUnitRule)(nil)

func (l *LookbookTierRequiredUnitRule) Check(item *LookbookTier) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookTierStartsAtRangeRule struct {
	Min int
	Max int
}

var _ LookbookTierRule = (*LookbookTierStartsAtRangeRule)(nil)

func (l *LookbookTierStartsAtRangeRule) Check(item *LookbookTier) []string {
	value := item.StartsAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookTierNameLengthRule struct {
	MaxLength int
}

var _ LookbookTierRule = (*LookbookTierNameLengthRule)(nil)

func (l *LookbookTierNameLengthRule) Check(item *LookbookTier) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LookbookTierValidator runs every rule of a lookbook tier.
type LookbookTierValidator struct {
	Rules []LookbookTierRule
}

func (l *LookbookTierValidator) Validate(item *LookbookTier) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookTierValidator) RequireValid(item *LookbookTier) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookTierValidator) ValidateAll(items []*LookbookTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookTierValidator() *LookbookTierValidator {
	return &LookbookTierValidator{
		Rules: []LookbookTierRule{
			&LookbookTierPackSizeRangeRule{Min: 120, Max: 86400},
			&LookbookTierCodePrefixRule{Prefix: "OPS"},
			&LookbookTierAllowedUnitRule{Allowed: []string{"regional", "regional"}},
			&LookbookTierRequiredUnitRule{Message: "lookbook tier needs this field"},
			&LookbookTierStartsAtRangeRule{Min: 64, Max: 86400},
			&LookbookTierNameLengthRule{MaxLength: 64},
		},
	}
}

// LookbookTierStore keeps lookbook tiers by code.
type LookbookTierStore interface {
	Find(code string) (*LookbookTier, bool)
	Save(item *LookbookTier)
	Remove(code string) bool
	List() []*LookbookTier
}

// MemoryLookbookTierStore keeps records in memory, in the order they were first saved.
type MemoryLookbookTierStore struct {
	Items map[string]*LookbookTier
	Order []string
}

var _ LookbookTierStore = (*MemoryLookbookTierStore)(nil)

func (m *MemoryLookbookTierStore) Find(code string) (*LookbookTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookTierStore) Save(item *LookbookTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookTierStore) Remove(code string) bool {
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

func (m *MemoryLookbookTierStore) List() []*LookbookTier {
	out := []*LookbookTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookTierStore() LookbookTierStore {
	return &MemoryLookbookTierStore{Items: map[string]*LookbookTier{}, Order: []string{}}
}

// CachedLookbookTierStore serves reads from a short-lived cache in front of another store.
type CachedLookbookTierStore struct {
	Inner  LookbookTierStore
	Cache  *cache.TTLCache[*LookbookTier]
	Hits   int
	Misses int
}

var _ LookbookTierStore = (*CachedLookbookTierStore)(nil)

func (c *CachedLookbookTierStore) Find(code string) (*LookbookTier, bool) {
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

func (c *CachedLookbookTierStore) Save(item *LookbookTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookTierStore) List() []*LookbookTier {
	return c.Inner.List()
}

func NewCachedLookbookTierStore(inner LookbookTierStore, ttl int, clockValue clock.Clock) LookbookTierStore {
	return &CachedLookbookTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookTierQuery selects lookbook tiers. Empty fields match all.
type LookbookTierQuery struct {
	Unit        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (l *LookbookTierQuery) Matches(item *LookbookTier) bool {
	if l.Unit != "" && text.Normalize(item.Unit) != text.Normalize(l.Unit) {
		return false
	}
	if item.StartsAt < l.MinStartsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookTierQuery) Apply(items []*LookbookTier) []*LookbookTier {
	matched := collections.Filter(items, func(candidate *LookbookTier) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookTiers(store LookbookTierStore, query *LookbookTierQuery) []*LookbookTier {
	return query.Apply(store.List())
}

// LookbookTierFactor is one step of the lookbook tier calculation.
type LookbookTierFactor interface {
	Describe() string
	Adjust(item *LookbookTier, value float64) float64
}

type CapLookbookTierAdjuster struct {
	Cap float64
}

var _ LookbookTierFactor = (*CapLookbookTierAdjuster)(nil)

func (c *CapLookbookTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookTierAdjuster) Adjust(item *LookbookTier, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLookbookTierAdjuster struct {
	Minimum float64
}

var _ LookbookTierFactor = (*MinimumLookbookTierAdjuster)(nil)

func (m *MinimumLookbookTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookTierAdjuster) Adjust(item *LookbookTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LookbookTierPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ LookbookTierFactor = (*LookbookTierPackSizeOffsetAdjuster)(nil)

func (l *LookbookTierPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", l.Weight)
}

func (l *LookbookTierPackSizeOffsetAdjuster) Adjust(item *LookbookTier, value float64) float64 {
	return value + float64(item.PackSize)*l.Weight
}

type RoundingLookbookTierAdjuster struct {
	Step float64
}

var _ LookbookTierFactor = (*RoundingLookbookTierAdjuster)(nil)

func (r *RoundingLookbookTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookTierAdjuster) Adjust(item *LookbookTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLookbookTierAdjuster struct {
	Percent float64
}

var _ LookbookTierFactor = (*PercentLookbookTierAdjuster)(nil)

func (p *PercentLookbookTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookTierAdjuster) Adjust(item *LookbookTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LookbookTierEngine runs the lookbook tier steps in order and keeps a trace of each.
type LookbookTierEngine struct {
	Steps   []LookbookTierFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookTierEngine) Evaluate(item *LookbookTier) float64 {
	current := item.NetValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookTierEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookTierEngine) EvaluateAll(items []*LookbookTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLookbookTierEngine() *LookbookTierEngine {
	return &LookbookTierEngine{
		Steps: []LookbookTierFactor{
			&CapLookbookTierAdjuster{Cap: 32526.0},
			&MinimumLookbookTierAdjuster{Minimum: 6.2},
			&LookbookTierPackSizeOffsetAdjuster{Weight: 1.78},
			&RoundingLookbookTierAdjuster{Step: 1.0},
			&PercentLookbookTierAdjuster{Percent: -22.4},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 73985.9,
	}
}

// LookbookTierView how screens and exports show a lookbook tier.
type LookbookTierView struct {
	Code        string
	Name        string
	Unit        string
	StartsAt    string
	PackSize    string
	StatusLabel string
}

func ToLookbookTierView(item *LookbookTier) *LookbookTierView {
	return &LookbookTierView{
		Code:        item.Code,
		Name:        item.Name,
		Unit:        item.Unit,
		StartsAt:    strconv.Itoa(item.StartsAt),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookTierViews(items []*LookbookTier) []*LookbookTierView {
	views := []*LookbookTierView{}
	for _, item := range items {
		views = append(views, ToLookbookTierView(item))
	}
	return views
}

func SumLookbookTierView(view *LookbookTierView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedPackSize), nil
}

// LookbookTierDesk moves lookbook tiers through their life cycle and keeps a journal of what it did.
type LookbookTierDesk struct {
	Store     LookbookTierStore
	Validator *LookbookTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookTierEngine
}

func (l *LookbookTierDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookTierDesk) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook tier %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookTierStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *LookbookTierDesk) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook tier %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookTierStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *LookbookTierDesk) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook tier %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookTierDesk) Sweep(cutoff int) int {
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

func NewLookbookTierDesk(store LookbookTierStore, clockValue clock.Clock) *LookbookTierDesk {
	return &LookbookTierDesk{
		Store:     store,
		Validator: DefaultLookbookTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookTierEngine(),
	}
}

// ClassifyLookbookTier names the band a lookbook tier score falls in.
func ClassifyLookbookTier(score float64) string {
	if score < 22.5 {
		return "medium"
	}
	if score < 85.9 {
		return "low"
	}
	return "critical"
}

func MergeLookbookTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
