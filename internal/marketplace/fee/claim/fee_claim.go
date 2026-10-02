// Package claim holds the fee claim records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package claim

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

// FeeClaimStatus where a fee claim is in its life cycle.
type FeeClaimStatus string

const (
	FeeClaimStatusNew     FeeClaimStatus = "new"
	FeeClaimStatusQueued  FeeClaimStatus = "queued"
	FeeClaimStatusRunning FeeClaimStatus = "running"
	FeeClaimStatusDone    FeeClaimStatus = "done"
	FeeClaimStatusFailed  FeeClaimStatus = "failed"
)

// FeeClaim is a fee claim. Its code is unique within a tenant.
type FeeClaim struct {
	Code         string
	Label        string
	DiscountRate float64
	Sequence     int
	UpdatedAt    int
	Reviewer     string
	Unit         string
	Score        float64
	Status       FeeClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeClaim) IsTerminal() bool {
	switch f.Status {
	case FeeClaimStatusFailed:
		return true
	}
	return false
}

func (f *FeeClaim) CanMoveTo(next FeeClaimStatus) bool {
	switch f.Status {
	case FeeClaimStatusNew:
		switch next {
		case FeeClaimStatusQueued:
			return true
		}
		return false
	case FeeClaimStatusQueued:
		return next == FeeClaimStatusDone || next == FeeClaimStatusFailed
	case FeeClaimStatusRunning:
		return next == FeeClaimStatusDone || next == FeeClaimStatusFailed
	case FeeClaimStatusDone:
		switch next {
		case FeeClaimStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *FeeClaim) MoveTo(next FeeClaimStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee claim %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FeeClaim) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fee claim", f.Code)
}

func (f *FeeClaim) EffectiveTotal() float64 {
	return math.Round((float64(f.Sequence)+f.Score)*100) / 100
}

func (f *FeeClaim) Copy() *FeeClaim {
	return &FeeClaim{
		Code:         f.Code,
		Label:        f.Label,
		DiscountRate: f.DiscountRate,
		Sequence:     f.Sequence,
		UpdatedAt:    f.UpdatedAt,
		Reviewer:     f.Reviewer,
		Unit:         f.Unit,
		Score:        f.Score,
		Status:       f.Status,
	}
}

func (f *FeeClaim) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewFeeClaim starts a fee claim in status new.
func NewFeeClaim(code string, label string) *FeeClaim {
	return &FeeClaim{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Sequence:     0,
		UpdatedAt:    0,
		Reviewer:     "",
		Unit:         "",
		Score:        0.0,
		Status:       FeeClaimStatusNew,
	}
}

// FeeClaimRule is a rule a fee claim must pass. Check returns its problems, or none.
type FeeClaimRule interface {
	Check(item *FeeClaim) []string
}

type FeeClaimRequiredLabelRule struct {
	Message string
}

var _ FeeClaimRule = (*FeeClaimRequiredLabelRule)(nil)

func (f *FeeClaimRequiredLabelRule) Check(item *FeeClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeClaimCodeLengthRule struct {
	MaxLength int
}

var _ FeeClaimRule = (*FeeClaimCodeLengthRule)(nil)

func (f *FeeClaimCodeLengthRule) Check(item *FeeClaim) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeClaimRequiredUnitRule struct {
	Message string
}

var _ FeeClaimRule = (*FeeClaimRequiredUnitRule)(nil)

func (f *FeeClaimRequiredUnitRule) Check(item *FeeClaim) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeClaimLabelLengthRule struct {
	MaxLength int
}

var _ FeeClaimRule = (*FeeClaimLabelLengthRule)(nil)

func (f *FeeClaimLabelLengthRule) Check(item *FeeClaim) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeClaimUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ FeeClaimRule = (*FeeClaimUpdatedAtRangeRule)(nil)

func (f *FeeClaimUpdatedAtRangeRule) Check(item *FeeClaim) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, f.Max))
	}
	return problems
}

// FeeClaimValidator runs every rule of a fee claim.
type FeeClaimValidator struct {
	Rules []FeeClaimRule
}

func (f *FeeClaimValidator) Validate(item *FeeClaim) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeClaimValidator) RequireValid(item *FeeClaim) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeClaimValidator) ValidateAll(items []*FeeClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeClaimValidator() *FeeClaimValidator {
	return &FeeClaimValidator{
		Rules: []FeeClaimRule{
			&FeeClaimRequiredLabelRule{Message: "fee claim needs a value"},
			&FeeClaimCodeLengthRule{MaxLength: 3600},
			&FeeClaimRequiredUnitRule{Message: "fee claim needs this field"},
			&FeeClaimLabelLengthRule{MaxLength: 16},
			&FeeClaimUpdatedAtRangeRule{Min: 64, Max: 80},
		},
	}
}

// FeeClaimStore keeps fee claims by code.
type FeeClaimStore interface {
	Find(code string) (*FeeClaim, bool)
	Save(item *FeeClaim)
	Remove(code string) bool
	List() []*FeeClaim
}

// MemoryFeeClaimStore keeps records in memory, in the order they were first saved.
type MemoryFeeClaimStore struct {
	Items map[string]*FeeClaim
	Order []string
}

var _ FeeClaimStore = (*MemoryFeeClaimStore)(nil)

func (m *MemoryFeeClaimStore) Find(code string) (*FeeClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeClaimStore) Save(item *FeeClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeClaimStore) Remove(code string) bool {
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

func (m *MemoryFeeClaimStore) List() []*FeeClaim {
	out := []*FeeClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeClaimStore() FeeClaimStore {
	return &MemoryFeeClaimStore{Items: map[string]*FeeClaim{}, Order: []string{}}
}

// CachedFeeClaimStore serves reads from a short-lived cache in front of another store.
type CachedFeeClaimStore struct {
	Inner  FeeClaimStore
	Cache  *cache.TTLCache[*FeeClaim]
	Hits   int
	Misses int
}

var _ FeeClaimStore = (*CachedFeeClaimStore)(nil)

func (c *CachedFeeClaimStore) Find(code string) (*FeeClaim, bool) {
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

func (c *CachedFeeClaimStore) Save(item *FeeClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeClaimStore) List() []*FeeClaim {
	return c.Inner.List()
}

func NewCachedFeeClaimStore(inner FeeClaimStore, ttl int, clockValue clock.Clock) FeeClaimStore {
	return &CachedFeeClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeClaimQuery selects fee claims. Empty fields match all.
type FeeClaimQuery struct {
	Unit     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (f *FeeClaimQuery) Matches(item *FeeClaim) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.Score < f.MinScore {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeClaimQuery) Apply(items []*FeeClaim) []*FeeClaim {
	matched := collections.Filter(items, func(candidate *FeeClaim) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeClaims(store FeeClaimStore, query *FeeClaimQuery) []*FeeClaim {
	return query.Apply(store.List())
}

// FeeClaimFactor is one step of the fee claim calculation.
type FeeClaimFactor interface {
	Describe() string
	Adjust(item *FeeClaim, value float64) float64
}

type RoundingFeeClaimAdjuster struct {
	Step float64
}

var _ FeeClaimFactor = (*RoundingFeeClaimAdjuster)(nil)

func (r *RoundingFeeClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeClaimAdjuster) Adjust(item *FeeClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredFeeClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeClaimFactor = (*TieredFeeClaimAdjuster)(nil)

func (tfca *TieredFeeClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfca.Bounds))
}

func (tfca *TieredFeeClaimAdjuster) Adjust(item *FeeClaim, value float64) float64 {
	for index := range len(tfca.Bounds) {
		if value <= tfca.Bounds[index] && index < len(tfca.Rates) {
			return value * tfca.Rates[index]
		}
	}
	return value
}

type MinimumFeeClaimAdjuster struct {
	Minimum float64
}

var _ FeeClaimFactor = (*MinimumFeeClaimAdjuster)(nil)

func (m *MinimumFeeClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeClaimAdjuster) Adjust(item *FeeClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedFeeClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeClaimFactor = (*FlaggedFeeClaimAdjuster)(nil)

func (f *FlaggedFeeClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeClaimAdjuster) Adjust(item *FeeClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapFeeClaimAdjuster struct {
	Cap float64
}

var _ FeeClaimFactor = (*CapFeeClaimAdjuster)(nil)

func (c *CapFeeClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeClaimAdjuster) Adjust(item *FeeClaim, value float64) float64 {
	return min(value, c.Cap)
}

type FeeClaimUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ FeeClaimFactor = (*FeeClaimUpdatedAtOffsetAdjuster)(nil)

func (f *FeeClaimUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", f.Weight)
}

func (f *FeeClaimUpdatedAtOffsetAdjuster) Adjust(item *FeeClaim, value float64) float64 {
	return value + float64(item.UpdatedAt)*f.Weight
}

// FeeClaimEngine runs the fee claim steps in order and keeps a trace of each.
type FeeClaimEngine struct {
	Steps   []FeeClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeClaimEngine) Evaluate(item *FeeClaim) float64 {
	current := item.EffectiveTotal()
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

func (f *FeeClaimEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeClaimEngine) EvaluateAll(items []*FeeClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeClaimEngine(flagsValue *flags.Registry) *FeeClaimEngine {
	return &FeeClaimEngine{
		Steps: []FeeClaimFactor{
			&RoundingFeeClaimAdjuster{Step: 0.1},
			&TieredFeeClaimAdjuster{
				Bounds: []float64{3147.0, 4209.0, 4715.0},
				Rates:  []float64{1.17, 0.96, 1.04},
			},
			&MinimumFeeClaimAdjuster{Minimum: 29.0},
			&FlaggedFeeClaimAdjuster{Flags: flagsValue, Flag: "fee-claim-pending", Percent: -8.0},
			&CapFeeClaimAdjuster{Cap: 31821.0},
			&FeeClaimUpdatedAtOffsetAdjuster{Weight: 0.32},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 60633.4,
	}
}

// FeeClaimReport totals of fee claims by unit.
type FeeClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeClaimReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeClaimReport(title string, items []*FeeClaim, clockValue clock.Clock) *FeeClaimReport {
	groups := collections.GroupBy(items, func(entry *FeeClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FeeClaim) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FeeClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeClaimManager moves fee claims through their life cycle and keeps a journal of what it did.
type FeeClaimManager struct {
	Store     FeeClaimStore
	Validator *FeeClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeClaimEngine
}

func (f *FeeClaimManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeClaimManager) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee claim %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeClaimStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FeeClaimManager) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee claim %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeClaimStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FeeClaimManager) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee claim %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeClaimManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewFeeClaimManager(store FeeClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *FeeClaimManager {
	return &FeeClaimManager{
		Store:     store,
		Validator: DefaultFeeClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeClaimEngine(flagsValue),
	}
}

// ProbeFeeClaim runs the default retry policy against a probe that succeeds late.
func ProbeFeeClaim() int {
	policy := retry.DefaultPolicy("fee-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FeeClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
