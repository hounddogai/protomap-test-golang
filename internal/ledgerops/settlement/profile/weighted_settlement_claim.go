package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedSettlementClaimStatus where a weighted settlement claim is in its life cycle.
type WeightedSettlementClaimStatus string

const (
	WeightedSettlementClaimStatusRequested WeightedSettlementClaimStatus = "requested"
	WeightedSettlementClaimStatusGranted   WeightedSettlementClaimStatus = "granted"
	WeightedSettlementClaimStatusRevoked   WeightedSettlementClaimStatus = "revoked"
	WeightedSettlementClaimStatusExpired   WeightedSettlementClaimStatus = "expired"
)

// WeightedSettlementClaim is one weighted settlement claim, with what the planners need to act on it.
type WeightedSettlementClaim struct {
	Code       string
	Title      string
	Attempts   int
	Category   string
	FloorValue float64
	Quantity   int
	Status     WeightedSettlementClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedSettlementClaim) IsTerminal() bool {
	switch w.Status {
	case WeightedSettlementClaimStatusExpired:
		return true
	}
	return false
}

func (w *WeightedSettlementClaim) CanMoveTo(next WeightedSettlementClaimStatus) bool {
	switch w.Status {
	case WeightedSettlementClaimStatusRequested:
		return next == WeightedSettlementClaimStatusGranted || next == WeightedSettlementClaimStatusExpired
	case WeightedSettlementClaimStatusGranted:
		switch next {
		case WeightedSettlementClaimStatusRevoked, WeightedSettlementClaimStatusExpired:
			return true
		}
		return false
	case WeightedSettlementClaimStatusRevoked:
		return next == WeightedSettlementClaimStatusExpired
	}
	return false
}

func (w *WeightedSettlementClaim) MoveTo(next WeightedSettlementClaimStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted settlement claim %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedSettlementClaim) Label() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Title)
}

func (w *WeightedSettlementClaim) AdjustedVolume() float64 {
	return math.Round(float64(w.Quantity)*w.FloorValue*100) / 100
}

func (w *WeightedSettlementClaim) Copy() *WeightedSettlementClaim {
	return &WeightedSettlementClaim{
		Code:       w.Code,
		Title:      w.Title,
		Attempts:   w.Attempts,
		Category:   w.Category,
		FloorValue: w.FloorValue,
		Quantity:   w.Quantity,
		Status:     w.Status,
	}
}

func (w *WeightedSettlementClaim) GroupKey() string {
	return text.Normalize(w.Category)
}

// NewWeightedSettlementClaim starts a weighted settlement claim in status requested.
func NewWeightedSettlementClaim(code string, title string) *WeightedSettlementClaim {
	return &WeightedSettlementClaim{
		Code:       code,
		Title:      title,
		Attempts:   0,
		Category:   "",
		FloorValue: 0.0,
		Quantity:   0,
		Status:     WeightedSettlementClaimStatusRequested,
	}
}

// WeightedSettlementClaimRule is a rule a weighted settlement claim must pass. Check returns its problems, or
// none.
type WeightedSettlementClaimRule interface {
	Check(item *WeightedSettlementClaim) []string
}

type WeightedSettlementClaimRequiredCategoryRule struct {
	Message string
}

var _ WeightedSettlementClaimRule = (*WeightedSettlementClaimRequiredCategoryRule)(nil)

func (w *WeightedSettlementClaimRequiredCategoryRule) Check(item *WeightedSettlementClaim) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedSettlementClaimRequiredCodeRule struct {
	Message string
}

var _ WeightedSettlementClaimRule = (*WeightedSettlementClaimRequiredCodeRule)(nil)

func (w *WeightedSettlementClaimRequiredCodeRule) Check(item *WeightedSettlementClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedSettlementClaimAttemptsRangeRule struct {
	Min int
	Max int
}

var _ WeightedSettlementClaimRule = (*WeightedSettlementClaimAttemptsRangeRule)(nil)

func (w *WeightedSettlementClaimAttemptsRangeRule) Check(item *WeightedSettlementClaim) []string {
	value := item.Attempts
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, w.Max))
	}
	return problems
}

// WeightedSettlementClaimValidator runs every rule of a weighted settlement claim.
type WeightedSettlementClaimValidator struct {
	Rules []WeightedSettlementClaimRule
}

func (w *WeightedSettlementClaimValidator) Validate(item *WeightedSettlementClaim) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedSettlementClaimValidator) RequireValid(item *WeightedSettlementClaim) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedSettlementClaimValidator) ValidateAll(items []*WeightedSettlementClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedSettlementClaimValidator() *WeightedSettlementClaimValidator {
	return &WeightedSettlementClaimValidator{
		Rules: []WeightedSettlementClaimRule{
			&WeightedSettlementClaimRequiredCategoryRule{Message: "weighted settlement claim needs an entry"},
			&WeightedSettlementClaimRequiredCodeRule{Message: "weighted settlement claim needs a value"},
			&WeightedSettlementClaimAttemptsRangeRule{Min: 64, Max: 86400},
		},
	}
}

// WeightedSettlementClaimStore keeps weighted settlement claims by code.
type WeightedSettlementClaimStore interface {
	Find(code string) (*WeightedSettlementClaim, bool)
	Save(item *WeightedSettlementClaim)
	Remove(code string) bool
	List() []*WeightedSettlementClaim
}

// MemoryWeightedSettlementClaimStore keeps records in memory, in the order they were first saved.
type MemoryWeightedSettlementClaimStore struct {
	Items map[string]*WeightedSettlementClaim
	Order []string
}

var _ WeightedSettlementClaimStore = (*MemoryWeightedSettlementClaimStore)(nil)

func (m *MemoryWeightedSettlementClaimStore) Find(code string) (*WeightedSettlementClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedSettlementClaimStore) Save(item *WeightedSettlementClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedSettlementClaimStore) Remove(code string) bool {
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

func (m *MemoryWeightedSettlementClaimStore) List() []*WeightedSettlementClaim {
	out := []*WeightedSettlementClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedSettlementClaimStore() WeightedSettlementClaimStore {
	return &MemoryWeightedSettlementClaimStore{Items: map[string]*WeightedSettlementClaim{}, Order: []string{}}
}

// CachedWeightedSettlementClaimStore serves reads from a short-lived cache in front of another store.
type CachedWeightedSettlementClaimStore struct {
	Inner  WeightedSettlementClaimStore
	Cache  *cache.TTLCache[*WeightedSettlementClaim]
	Hits   int
	Misses int
}

var _ WeightedSettlementClaimStore = (*CachedWeightedSettlementClaimStore)(nil)

func (c *CachedWeightedSettlementClaimStore) Find(code string) (*WeightedSettlementClaim, bool) {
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

func (c *CachedWeightedSettlementClaimStore) Save(item *WeightedSettlementClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedSettlementClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedSettlementClaimStore) List() []*WeightedSettlementClaim {
	return c.Inner.List()
}

func NewCachedWeightedSettlementClaimStore(inner WeightedSettlementClaimStore, ttl int, clockValue clock.Clock) WeightedSettlementClaimStore {
	return &CachedWeightedSettlementClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedSettlementClaim](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedSettlementClaimQuery selects weighted settlement claims. Empty fields match all.
type WeightedSettlementClaimQuery struct {
	Category    string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (w *WeightedSettlementClaimQuery) Matches(item *WeightedSettlementClaim) bool {
	if w.Category != "" && text.Normalize(item.Category) != text.Normalize(w.Category) {
		return false
	}
	if item.Quantity < w.MinQuantity {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedSettlementClaimQuery) Apply(items []*WeightedSettlementClaim) []*WeightedSettlementClaim {
	matched := collections.Filter(items, func(candidate *WeightedSettlementClaim) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedSettlementClaims(store WeightedSettlementClaimStore, query *WeightedSettlementClaimQuery) []*WeightedSettlementClaim {
	return query.Apply(store.List())
}

// WeightedSettlementClaimAdjuster is one step of the weighted settlement claim calculation.
type WeightedSettlementClaimAdjuster interface {
	Describe() string
	Adjust(item *WeightedSettlementClaim, value float64) float64
}

type TieredWeightedSettlementClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedSettlementClaimAdjuster = (*TieredWeightedSettlementClaimAdjuster)(nil)

func (twsca *TieredWeightedSettlementClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twsca.Bounds))
}

func (twsca *TieredWeightedSettlementClaimAdjuster) Adjust(item *WeightedSettlementClaim, value float64) float64 {
	for index := range len(twsca.Bounds) {
		if value <= twsca.Bounds[index] && index < len(twsca.Rates) {
			return value * twsca.Rates[index]
		}
	}
	return value
}

type MinimumWeightedSettlementClaimAdjuster struct {
	Minimum float64
}

var _ WeightedSettlementClaimAdjuster = (*MinimumWeightedSettlementClaimAdjuster)(nil)

func (m *MinimumWeightedSettlementClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedSettlementClaimAdjuster) Adjust(item *WeightedSettlementClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type WeightedSettlementClaimAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ WeightedSettlementClaimAdjuster = (*WeightedSettlementClaimAttemptsOffsetAdjuster)(nil)

func (w *WeightedSettlementClaimAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", w.Weight)
}

func (w *WeightedSettlementClaimAttemptsOffsetAdjuster) Adjust(item *WeightedSettlementClaim, value float64) float64 {
	return value + float64(item.Attempts)*w.Weight
}

type RoundingWeightedSettlementClaimAdjuster struct {
	Step float64
}

var _ WeightedSettlementClaimAdjuster = (*RoundingWeightedSettlementClaimAdjuster)(nil)

func (r *RoundingWeightedSettlementClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedSettlementClaimAdjuster) Adjust(item *WeightedSettlementClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedWeightedSettlementClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedSettlementClaimAdjuster = (*FlaggedWeightedSettlementClaimAdjuster)(nil)

func (f *FlaggedWeightedSettlementClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedSettlementClaimAdjuster) Adjust(item *WeightedSettlementClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// WeightedSettlementClaimEngine runs the weighted settlement claim steps in order and keeps a trace of each.
type WeightedSettlementClaimEngine struct {
	Steps   []WeightedSettlementClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedSettlementClaimEngine) Evaluate(item *WeightedSettlementClaim) float64 {
	current := item.AdjustedVolume()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedSettlementClaimEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedSettlementClaimEngine) EvaluateAll(items []*WeightedSettlementClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedSettlementClaimEngine(flagsValue *flags.Registry) *WeightedSettlementClaimEngine {
	return &WeightedSettlementClaimEngine{
		Steps: []WeightedSettlementClaimAdjuster{
			&TieredWeightedSettlementClaimAdjuster{
				Bounds: []float64{1361.0, 2303.0, 3853.0, 7809.0},
				Rates:  []float64{0.85, 0.89, 0.93, 1.11},
			},
			&MinimumWeightedSettlementClaimAdjuster{Minimum: 32.1},
			&WeightedSettlementClaimAttemptsOffsetAdjuster{Weight: 0.1},
			&RoundingWeightedSettlementClaimAdjuster{Step: 1.0},
			&FlaggedWeightedSettlementClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-settlement-claim-strict",
				Percent: -1.0,
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 59525.6,
	}
}

// WeightedSettlementClaimDesk moves weighted settlement claims through their life cycle and keeps a journal
// of what it did.
type WeightedSettlementClaimDesk struct {
	Store     WeightedSettlementClaimStore
	Validator *WeightedSettlementClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedSettlementClaimEngine
}

func (w *WeightedSettlementClaimDesk) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedSettlementClaimDesk) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted settlement claim %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedSettlementClaimStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WeightedSettlementClaimDesk) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted settlement claim %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedSettlementClaimStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WeightedSettlementClaimDesk) Quote(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted settlement claim %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedSettlementClaimDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedSettlementClaimDesk(store WeightedSettlementClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *WeightedSettlementClaimDesk {
	return &WeightedSettlementClaimDesk{
		Store:     store,
		Validator: DefaultWeightedSettlementClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedSettlementClaimEngine(flagsValue),
	}
}

func WeightedSettlementClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func WeightedSettlementClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizeWeightedSettlementClaimCode puts a weighted settlement claim code in its canonical WSC- form.
func NormalizeWeightedSettlementClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WSC-") {
		return clean
	}
	return fmt.Sprintf("WSC-%v", strings.ReplaceAll(clean, " ", "-"))
}
