package ledger

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelClaimStatus where a funnel claim is in its life cycle.
type FunnelClaimStatus string

const (
	FunnelClaimStatusNew     FunnelClaimStatus = "new"
	FunnelClaimStatusQueued  FunnelClaimStatus = "queued"
	FunnelClaimStatusRunning FunnelClaimStatus = "running"
	FunnelClaimStatusDone    FunnelClaimStatus = "done"
	FunnelClaimStatusFailed  FunnelClaimStatus = "failed"
)

// FunnelClaim is one funnel claim, with what the planners need to act on it.
type FunnelClaim struct {
	Code         string
	Name         string
	VendorID     string
	Category     string
	ContactEmail string
	Attempts     int
	Pinned       bool
	Timezone     string
	Retries      int
	SKU          string
	Status       FunnelClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelClaim) IsTerminal() bool {
	switch f.Status {
	case FunnelClaimStatusFailed:
		return true
	}
	return false
}

func (f *FunnelClaim) CanMoveTo(next FunnelClaimStatus) bool {
	switch f.Status {
	case FunnelClaimStatusNew:
		return next == FunnelClaimStatusQueued
	case FunnelClaimStatusQueued:
		return next == FunnelClaimStatusDone || next == FunnelClaimStatusFailed
	case FunnelClaimStatusRunning:
		return next == FunnelClaimStatusDone
	case FunnelClaimStatusDone:
		return next == FunnelClaimStatusFailed
	}
	return false
}

func (f *FunnelClaim) MoveTo(next FunnelClaimStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel claim %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelClaim) Label() string {
	return fmt.Sprintf("%v %v", "funnel claim", f.Code)
}

func (f *FunnelClaim) ProjectedValue() float64 {
	return math.Round((float64(f.Retries)+float64(f.Attempts))*100) / 100
}

func (f *FunnelClaim) Copy() *FunnelClaim {
	return &FunnelClaim{
		Code:         f.Code,
		Name:         f.Name,
		VendorID:     f.VendorID,
		Category:     f.Category,
		ContactEmail: f.ContactEmail,
		Attempts:     f.Attempts,
		Pinned:       f.Pinned,
		Timezone:     f.Timezone,
		Retries:      f.Retries,
		SKU:          f.SKU,
		Status:       f.Status,
	}
}

func (f *FunnelClaim) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewFunnelClaim starts a funnel claim in status new.
func NewFunnelClaim(code string, name string) *FunnelClaim {
	return &FunnelClaim{
		Code:         code,
		Name:         name,
		VendorID:     "",
		Category:     "",
		ContactEmail: "",
		Attempts:     0,
		Pinned:       false,
		Timezone:     "",
		Retries:      0,
		SKU:          "",
		Status:       FunnelClaimStatusNew,
	}
}

// FunnelClaimRule is a rule a funnel claim must pass. Check returns its problems, or none.
type FunnelClaimRule interface {
	Check(item *FunnelClaim) []string
}

type FunnelClaimCategoryLengthRule struct {
	MaxLength int
}

var _ FunnelClaimRule = (*FunnelClaimCategoryLengthRule)(nil)

func (f *FunnelClaimCategoryLengthRule) Check(item *FunnelClaim) []string {
	size := len(item.Category)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelClaimRequiredVendorIDRule struct {
	Message string
}

var _ FunnelClaimRule = (*FunnelClaimRequiredVendorIDRule)(nil)

func (f *FunnelClaimRequiredVendorIDRule) Check(item *FunnelClaim) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelClaimRequiredCategoryRule struct {
	Message string
}

var _ FunnelClaimRule = (*FunnelClaimRequiredCategoryRule)(nil)

func (f *FunnelClaimRequiredCategoryRule) Check(item *FunnelClaim) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelClaimRequiredNameRule struct {
	Message string
}

var _ FunnelClaimRule = (*FunnelClaimRequiredNameRule)(nil)

func (f *FunnelClaimRequiredNameRule) Check(item *FunnelClaim) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelClaimCodePrefixRule struct {
	Prefix string
}

var _ FunnelClaimRule = (*FunnelClaimCodePrefixRule)(nil)

func (f *FunnelClaimCodePrefixRule) Check(item *FunnelClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelClaimAttemptsRangeRule struct {
	Min int
	Max int
}

var _ FunnelClaimRule = (*FunnelClaimAttemptsRangeRule)(nil)

func (f *FunnelClaimAttemptsRangeRule) Check(item *FunnelClaim) []string {
	value := item.Attempts
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FunnelClaimValidator runs every rule of a funnel claim.
type FunnelClaimValidator struct {
	Rules []FunnelClaimRule
}

func (f *FunnelClaimValidator) Validate(item *FunnelClaim) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelClaimValidator) RequireValid(item *FunnelClaim) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelClaimValidator) ValidateAll(items []*FunnelClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelClaimValidator() *FunnelClaimValidator {
	return &FunnelClaimValidator{
		Rules: []FunnelClaimRule{
			&FunnelClaimCategoryLengthRule{MaxLength: 64},
			&FunnelClaimRequiredVendorIDRule{Message: "funnel claim needs an entry"},
			&FunnelClaimRequiredCategoryRule{Message: "funnel claim needs an entry"},
			&FunnelClaimRequiredNameRule{Message: "funnel claim needs a value"},
			&FunnelClaimCodePrefixRule{Prefix: "Q"},
			&FunnelClaimAttemptsRangeRule{Min: 64, Max: 86400},
		},
	}
}

// FunnelClaimStore keeps funnel claims by code.
type FunnelClaimStore interface {
	Find(code string) (*FunnelClaim, bool)
	Save(item *FunnelClaim)
	Remove(code string) bool
	List() []*FunnelClaim
}

// MemoryFunnelClaimStore keeps records in memory, in the order they were first saved.
type MemoryFunnelClaimStore struct {
	Items map[string]*FunnelClaim
	Order []string
}

var _ FunnelClaimStore = (*MemoryFunnelClaimStore)(nil)

func (m *MemoryFunnelClaimStore) Find(code string) (*FunnelClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelClaimStore) Save(item *FunnelClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelClaimStore) Remove(code string) bool {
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

func (m *MemoryFunnelClaimStore) List() []*FunnelClaim {
	out := []*FunnelClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelClaimStore() FunnelClaimStore {
	return &MemoryFunnelClaimStore{Items: map[string]*FunnelClaim{}, Order: []string{}}
}

// CachedFunnelClaimStore serves reads from a short-lived cache in front of another store.
type CachedFunnelClaimStore struct {
	Inner  FunnelClaimStore
	Cache  *cache.TTLCache[*FunnelClaim]
	Hits   int
	Misses int
}

var _ FunnelClaimStore = (*CachedFunnelClaimStore)(nil)

func (c *CachedFunnelClaimStore) Find(code string) (*FunnelClaim, bool) {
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

func (c *CachedFunnelClaimStore) Save(item *FunnelClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelClaimStore) List() []*FunnelClaim {
	return c.Inner.List()
}

func NewCachedFunnelClaimStore(inner FunnelClaimStore, ttl int, clockValue clock.Clock) FunnelClaimStore {
	return &CachedFunnelClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelClaimQuery selects funnel claims. Empty fields match all.
type FunnelClaimQuery struct {
	Category    string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (f *FunnelClaimQuery) Matches(item *FunnelClaim) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.Attempts < f.MinAttempts {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelClaimQuery) Apply(items []*FunnelClaim) []*FunnelClaim {
	matched := collections.Filter(items, func(candidate *FunnelClaim) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelClaims(store FunnelClaimStore, query *FunnelClaimQuery) []*FunnelClaim {
	return query.Apply(store.List())
}

// FunnelClaimModifier is one step of the funnel claim calculation.
type FunnelClaimModifier interface {
	Describe() string
	Adjust(item *FunnelClaim, value float64) float64
}

type MinimumFunnelClaimAdjuster struct {
	Minimum float64
}

var _ FunnelClaimModifier = (*MinimumFunnelClaimAdjuster)(nil)

func (m *MinimumFunnelClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFunnelClaimAdjuster) Adjust(item *FunnelClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryFunnelClaimAdjuster struct {
	Factors map[string]float64
}

var _ FunnelClaimModifier = (*CategoryFunnelClaimAdjuster)(nil)

func (c *CategoryFunnelClaimAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryFunnelClaimAdjuster) Adjust(item *FunnelClaim, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFunnelClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelClaimModifier = (*TieredFunnelClaimAdjuster)(nil)

func (tfca *TieredFunnelClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfca.Bounds))
}

func (tfca *TieredFunnelClaimAdjuster) Adjust(item *FunnelClaim, value float64) float64 {
	for index := range len(tfca.Bounds) {
		if value <= tfca.Bounds[index] && index < len(tfca.Rates) {
			return value * tfca.Rates[index]
		}
	}
	return value
}

// FunnelClaimEngine runs the funnel claim steps in order and keeps a trace of each.
type FunnelClaimEngine struct {
	Steps   []FunnelClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelClaimEngine) Price(item *FunnelClaim) float64 {
	current := item.ProjectedValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FunnelClaimEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelClaimEngine) EvaluateAll(items []*FunnelClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFunnelClaimEngine() *FunnelClaimEngine {
	return &FunnelClaimEngine{
		Steps: []FunnelClaimModifier{
			&MinimumFunnelClaimAdjuster{Minimum: 22.1},
			&CategoryFunnelClaimAdjuster{
				Factors: map[string]float64{"central": 1.14, "east": 0.7, "north": 1.23},
			},
			&TieredFunnelClaimAdjuster{
				Bounds: []float64{3669.0, 3736.0, 4505.0},
				Rates:  []float64{1.08, 1.01, 0.92},
			},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 54671.0,
	}
}

// FunnelClaimManager moves funnel claims through their life cycle and keeps a journal of what it did.
type FunnelClaimManager struct {
	Store     FunnelClaimStore
	Validator *FunnelClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelClaimEngine
}

func (f *FunnelClaimManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelClaimManager) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel claim %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelClaimStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FunnelClaimManager) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel claim %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelClaimStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FunnelClaimManager) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel claim %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelClaimManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFunnelClaimManager(store FunnelClaimStore, clockValue clock.Clock) *FunnelClaimManager {
	return &FunnelClaimManager{
		Store:     store,
		Validator: DefaultFunnelClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelClaimEngine(),
	}
}

// ClassifyFunnelClaim names the band a funnel claim score falls in.
func ClassifyFunnelClaim(score float64) string {
	if score < 5.1 {
		return "watch"
	}
	if score < 5.7 {
		return "ok"
	}
	if score < 6.3 {
		return "critical"
	}
	return "medium"
}

func FunnelClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ProbeFunnelClaim runs the default retry policy against a probe that succeeds late.
func ProbeFunnelClaim() int {
	policy := retry.DefaultPolicy("funnel-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
