package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientCashDrawerCheckpointStatus where a lenient cash drawer checkpoint is in its life cycle.
type LenientCashDrawerCheckpointStatus string

const (
	LenientCashDrawerCheckpointStatusIdle     LenientCashDrawerCheckpointStatus = "idle"
	LenientCashDrawerCheckpointStatusWarming  LenientCashDrawerCheckpointStatus = "warming"
	LenientCashDrawerCheckpointStatusReady    LenientCashDrawerCheckpointStatus = "ready"
	LenientCashDrawerCheckpointStatusDraining LenientCashDrawerCheckpointStatus = "draining"
	LenientCashDrawerCheckpointStatusStopped  LenientCashDrawerCheckpointStatus = "stopped"
)

// LenientCashDrawerCheckpoint is a lenient cash drawer checkpoint. Its code is unique within a tenant.
type LenientCashDrawerCheckpoint struct {
	Code       string
	Name       string
	PromoCode  string
	BasketSize int
	Maximum    float64
	CreatedAt  int
	Region     string
	Status     LenientCashDrawerCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientCashDrawerCheckpoint) IsTerminal() bool {
	switch l.Status {
	case LenientCashDrawerCheckpointStatusStopped:
		return true
	}
	return false
}

func (l *LenientCashDrawerCheckpoint) CanMoveTo(next LenientCashDrawerCheckpointStatus) bool {
	switch l.Status {
	case LenientCashDrawerCheckpointStatusIdle:
		switch next {
		case LenientCashDrawerCheckpointStatusReady:
			return true
		}
		return false
	case LenientCashDrawerCheckpointStatusWarming:
		switch next {
		case LenientCashDrawerCheckpointStatusStopped:
			return true
		}
		return false
	case LenientCashDrawerCheckpointStatusReady:
		return next == LenientCashDrawerCheckpointStatusStopped
	case LenientCashDrawerCheckpointStatusDraining:
		return next == LenientCashDrawerCheckpointStatusStopped
	}
	return false
}

func (l *LenientCashDrawerCheckpoint) MoveTo(next LenientCashDrawerCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient cash drawer checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LenientCashDrawerCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LenientCashDrawerCheckpoint) WeightedValue() float64 {
	return math.Round((float64(l.BasketSize)-l.Maximum)*100) / 100
}

func (l *LenientCashDrawerCheckpoint) Copy() *LenientCashDrawerCheckpoint {
	return &LenientCashDrawerCheckpoint{
		Code:       l.Code,
		Name:       l.Name,
		PromoCode:  l.PromoCode,
		BasketSize: l.BasketSize,
		Maximum:    l.Maximum,
		CreatedAt:  l.CreatedAt,
		Region:     l.Region,
		Status:     l.Status,
	}
}

func (l *LenientCashDrawerCheckpoint) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLenientCashDrawerCheckpoint starts a lenient cash drawer checkpoint in status idle.
func NewLenientCashDrawerCheckpoint(code string, name string) *LenientCashDrawerCheckpoint {
	return &LenientCashDrawerCheckpoint{
		Code:       code,
		Name:       name,
		PromoCode:  "",
		BasketSize: 0,
		Maximum:    0.0,
		CreatedAt:  0,
		Region:     "",
		Status:     LenientCashDrawerCheckpointStatusIdle,
	}
}

// LenientCashDrawerCheckpointRule is a rule a lenient cash drawer checkpoint must pass. Check returns its
// problems, or none.
type LenientCashDrawerCheckpointRule interface {
	Check(item *LenientCashDrawerCheckpoint) []string
}

type LenientCashDrawerCheckpointRegionLengthRule struct {
	MaxLength int
}

var _ LenientCashDrawerCheckpointRule = (*LenientCashDrawerCheckpointRegionLengthRule)(nil)

func (l *LenientCashDrawerCheckpointRegionLengthRule) Check(item *LenientCashDrawerCheckpoint) []string {
	size := len(item.Region)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientCashDrawerCheckpointMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ LenientCashDrawerCheckpointRule = (*LenientCashDrawerCheckpointMaximumRangeRule)(nil)

func (l *LenientCashDrawerCheckpointMaximumRangeRule) Check(item *LenientCashDrawerCheckpoint) []string {
	value := item.Maximum
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, l.Max))
	}
	return problems
}

type LenientCashDrawerCheckpointCodePrefixRule struct {
	Prefix string
}

var _ LenientCashDrawerCheckpointRule = (*LenientCashDrawerCheckpointCodePrefixRule)(nil)

func (l *LenientCashDrawerCheckpointCodePrefixRule) Check(item *LenientCashDrawerCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientCashDrawerCheckpointAllowedNameRule struct {
	Allowed []string
}

var _ LenientCashDrawerCheckpointRule = (*LenientCashDrawerCheckpointAllowedNameRule)(nil)

func (l *LenientCashDrawerCheckpointAllowedNameRule) Check(item *LenientCashDrawerCheckpoint) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type LenientCashDrawerCheckpointBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ LenientCashDrawerCheckpointRule = (*LenientCashDrawerCheckpointBasketSizeRangeRule)(nil)

func (l *LenientCashDrawerCheckpointBasketSizeRangeRule) Check(item *LenientCashDrawerCheckpoint) []string {
	value := item.BasketSize
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientCashDrawerCheckpointRequiredCodeRule struct {
	Message string
}

var _ LenientCashDrawerCheckpointRule = (*LenientCashDrawerCheckpointRequiredCodeRule)(nil)

func (l *LenientCashDrawerCheckpointRequiredCodeRule) Check(item *LenientCashDrawerCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientCashDrawerCheckpointValidator runs every rule of a lenient cash drawer checkpoint.
type LenientCashDrawerCheckpointValidator struct {
	Rules []LenientCashDrawerCheckpointRule
}

func (l *LenientCashDrawerCheckpointValidator) Validate(item *LenientCashDrawerCheckpoint) []string {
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

func (l *LenientCashDrawerCheckpointValidator) RequireValid(item *LenientCashDrawerCheckpoint) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientCashDrawerCheckpointValidator) ValidateAll(items []*LenientCashDrawerCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientCashDrawerCheckpointValidator() *LenientCashDrawerCheckpointValidator {
	return &LenientCashDrawerCheckpointValidator{
		Rules: []LenientCashDrawerCheckpointRule{
			&LenientCashDrawerCheckpointRegionLengthRule{MaxLength: 1000},
			&LenientCashDrawerCheckpointMaximumRangeRule{Min: 5.5, Max: 3500.8},
			&LenientCashDrawerCheckpointCodePrefixRule{Prefix: "Q"},
			&LenientCashDrawerCheckpointAllowedNameRule{Allowed: []string{"global", "strict"}},
			&LenientCashDrawerCheckpointBasketSizeRangeRule{Min: 32, Max: 86400},
			&LenientCashDrawerCheckpointRequiredCodeRule{
				Message: "lenient cash drawer checkpoint needs this field",
			},
		},
	}
}

// LenientCashDrawerCheckpointStore keeps lenient cash drawer checkpoints by code.
type LenientCashDrawerCheckpointStore interface {
	Find(code string) (*LenientCashDrawerCheckpoint, bool)
	Save(item *LenientCashDrawerCheckpoint)
	Remove(code string) bool
	List() []*LenientCashDrawerCheckpoint
}

// MemoryLenientCashDrawerCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryLenientCashDrawerCheckpointStore struct {
	Items map[string]*LenientCashDrawerCheckpoint
	Order []string
}

var _ LenientCashDrawerCheckpointStore = (*MemoryLenientCashDrawerCheckpointStore)(nil)

func (m *MemoryLenientCashDrawerCheckpointStore) Find(code string) (*LenientCashDrawerCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientCashDrawerCheckpointStore) Save(item *LenientCashDrawerCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientCashDrawerCheckpointStore) Remove(code string) bool {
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

func (m *MemoryLenientCashDrawerCheckpointStore) List() []*LenientCashDrawerCheckpoint {
	out := []*LenientCashDrawerCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientCashDrawerCheckpointStore() LenientCashDrawerCheckpointStore {
	return &MemoryLenientCashDrawerCheckpointStore{
		Items: map[string]*LenientCashDrawerCheckpoint{},
		Order: []string{},
	}
}

// CachedLenientCashDrawerCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedLenientCashDrawerCheckpointStore struct {
	Inner  LenientCashDrawerCheckpointStore
	Cache  *cache.TTLCache[*LenientCashDrawerCheckpoint]
	Hits   int
	Misses int
}

var _ LenientCashDrawerCheckpointStore = (*CachedLenientCashDrawerCheckpointStore)(nil)

func (c *CachedLenientCashDrawerCheckpointStore) Find(code string) (*LenientCashDrawerCheckpoint, bool) {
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

func (c *CachedLenientCashDrawerCheckpointStore) Save(item *LenientCashDrawerCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientCashDrawerCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientCashDrawerCheckpointStore) List() []*LenientCashDrawerCheckpoint {
	return c.Inner.List()
}

func NewCachedLenientCashDrawerCheckpointStore(inner LenientCashDrawerCheckpointStore, ttl int, clockValue clock.Clock) LenientCashDrawerCheckpointStore {
	return &CachedLenientCashDrawerCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientCashDrawerCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientCashDrawerCheckpointQuery selects lenient cash drawer checkpoints. Empty fields match all.
type LenientCashDrawerCheckpointQuery struct {
	Region     string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (l *LenientCashDrawerCheckpointQuery) Matches(item *LenientCashDrawerCheckpoint) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Maximum < l.MinMaximum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientCashDrawerCheckpointQuery) Apply(items []*LenientCashDrawerCheckpoint) []*LenientCashDrawerCheckpoint {
	matched := collections.Filter(items, func(candidate *LenientCashDrawerCheckpoint) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientCashDrawerCheckpoints(store LenientCashDrawerCheckpointStore, query *LenientCashDrawerCheckpointQuery) []*LenientCashDrawerCheckpoint {
	return query.Apply(store.List())
}

// LenientCashDrawerCheckpointModifier is one step of the lenient cash drawer checkpoint calculation.
type LenientCashDrawerCheckpointModifier interface {
	Describe() string
	Adjust(item *LenientCashDrawerCheckpoint, value float64) float64
}

type LenientCashDrawerCheckpointBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ LenientCashDrawerCheckpointModifier = (*LenientCashDrawerCheckpointBasketSizeOffsetAdjuster)(nil)

func (l *LenientCashDrawerCheckpointBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", l.Weight)
}

func (l *LenientCashDrawerCheckpointBasketSizeOffsetAdjuster) Adjust(item *LenientCashDrawerCheckpoint, value float64) float64 {
	return value + float64(item.BasketSize)*l.Weight
}

type RoundingLenientCashDrawerCheckpointAdjuster struct {
	Step float64
}

var _ LenientCashDrawerCheckpointModifier = (*RoundingLenientCashDrawerCheckpointAdjuster)(nil)

func (r *RoundingLenientCashDrawerCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientCashDrawerCheckpointAdjuster) Adjust(item *LenientCashDrawerCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLenientCashDrawerCheckpointAdjuster struct {
	Minimum float64
}

var _ LenientCashDrawerCheckpointModifier = (*MinimumLenientCashDrawerCheckpointAdjuster)(nil)

func (m *MinimumLenientCashDrawerCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientCashDrawerCheckpointAdjuster) Adjust(item *LenientCashDrawerCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapLenientCashDrawerCheckpointAdjuster struct {
	Cap float64
}

var _ LenientCashDrawerCheckpointModifier = (*CapLenientCashDrawerCheckpointAdjuster)(nil)

func (c *CapLenientCashDrawerCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientCashDrawerCheckpointAdjuster) Adjust(item *LenientCashDrawerCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type RegionLenientCashDrawerCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ LenientCashDrawerCheckpointModifier = (*RegionLenientCashDrawerCheckpointAdjuster)(nil)

func (r *RegionLenientCashDrawerCheckpointAdjuster) Describe() string {
	return "by region"
}

func (r *RegionLenientCashDrawerCheckpointAdjuster) Adjust(item *LenientCashDrawerCheckpoint, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLenientCashDrawerCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientCashDrawerCheckpointModifier = (*TieredLenientCashDrawerCheckpointAdjuster)(nil)

func (tlcdca *TieredLenientCashDrawerCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcdca.Bounds))
}

func (tlcdca *TieredLenientCashDrawerCheckpointAdjuster) Adjust(item *LenientCashDrawerCheckpoint, value float64) float64 {
	for index := range len(tlcdca.Bounds) {
		if value <= tlcdca.Bounds[index] && index < len(tlcdca.Rates) {
			return value * tlcdca.Rates[index]
		}
	}
	return value
}

// LenientCashDrawerCheckpointEngine runs the lenient cash drawer checkpoint steps in order and keeps a trace
// of each.
type LenientCashDrawerCheckpointEngine struct {
	Steps   []LenientCashDrawerCheckpointModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientCashDrawerCheckpointEngine) Price(item *LenientCashDrawerCheckpoint) float64 {
	current := item.WeightedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientCashDrawerCheckpointEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientCashDrawerCheckpointEngine) EvaluateAll(items []*LenientCashDrawerCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientCashDrawerCheckpointEngine() *LenientCashDrawerCheckpointEngine {
	return &LenientCashDrawerCheckpointEngine{
		Steps: []LenientCashDrawerCheckpointModifier{
			&LenientCashDrawerCheckpointBasketSizeOffsetAdjuster{Weight: 0.2},
			&RoundingLenientCashDrawerCheckpointAdjuster{Step: 0.5},
			&MinimumLenientCashDrawerCheckpointAdjuster{Minimum: 32.8},
			&CapLenientCashDrawerCheckpointAdjuster{Cap: 31329.0},
			&RegionLenientCashDrawerCheckpointAdjuster{
				Factors: map[string]float64{"north": 0.75, "south": 1.21, "west": 0.75},
			},
			&TieredLenientCashDrawerCheckpointAdjuster{
				Bounds: []float64{1534.0, 2361.0, 6569.0},
				Rates:  []float64{1.2, 1.11, 0.87},
			},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 37954.2,
	}
}

// LenientCashDrawerCheckpointCoordinator moves lenient cash drawer checkpoints through their life cycle and
// keeps a journal of what it did.
type LenientCashDrawerCheckpointCoordinator struct {
	Store     LenientCashDrawerCheckpointStore
	Validator *LenientCashDrawerCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientCashDrawerCheckpointEngine
}

func (l *LenientCashDrawerCheckpointCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientCashDrawerCheckpointCoordinator) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient cash drawer checkpoint %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientCashDrawerCheckpointStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LenientCashDrawerCheckpointCoordinator) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient cash drawer checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientCashDrawerCheckpointStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LenientCashDrawerCheckpointCoordinator) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient cash drawer checkpoint %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientCashDrawerCheckpointCoordinator) Sweep(cutoff int) int {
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

func NewLenientCashDrawerCheckpointCoordinator(store LenientCashDrawerCheckpointStore, clockValue clock.Clock) *LenientCashDrawerCheckpointCoordinator {
	return &LenientCashDrawerCheckpointCoordinator{
		Store:     store,
		Validator: DefaultLenientCashDrawerCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientCashDrawerCheckpointEngine(),
	}
}

// LenientCashDrawerCheckpointBudgetFit counts how many amounts fit in a budget of 60506.0, in order.
func LenientCashDrawerCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60506.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeLenientCashDrawerCheckpointCode puts a lenient cash drawer checkpoint code in its canonical LCDC-
// form.
func NormalizeLenientCashDrawerCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LCDC-") {
		return clean
	}
	return fmt.Sprintf("LCDC-%v", strings.ReplaceAll(clean, " ", "-"))
}
