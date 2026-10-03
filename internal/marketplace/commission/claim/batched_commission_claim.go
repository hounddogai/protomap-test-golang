// Package claim holds the batched commission claim records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package claim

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

// BatchedCommissionClaimStatus where a batched commission claim is in its life cycle.
type BatchedCommissionClaimStatus string

const (
	BatchedCommissionClaimStatusProposed  BatchedCommissionClaimStatus = "proposed"
	BatchedCommissionClaimStatusApproved  BatchedCommissionClaimStatus = "approved"
	BatchedCommissionClaimStatusRejected  BatchedCommissionClaimStatus = "rejected"
	BatchedCommissionClaimStatusWithdrawn BatchedCommissionClaimStatus = "withdrawn"
)

// BatchedCommissionClaim is one batched commission claim, with what the planners need to act on it.
type BatchedCommissionClaim struct {
	Code       string
	Label      string
	BasketSize int
	Amount     float64
	UnitPrice  float64
	Notes      string
	Status     BatchedCommissionClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedCommissionClaim) IsTerminal() bool {
	switch b.Status {
	case BatchedCommissionClaimStatusWithdrawn:
		return true
	}
	return false
}

func (b *BatchedCommissionClaim) CanMoveTo(next BatchedCommissionClaimStatus) bool {
	switch b.Status {
	case BatchedCommissionClaimStatusProposed:
		return next == BatchedCommissionClaimStatusRejected || next == BatchedCommissionClaimStatusWithdrawn
	case BatchedCommissionClaimStatusApproved:
		switch next {
		case BatchedCommissionClaimStatusRejected, BatchedCommissionClaimStatusWithdrawn:
			return true
		}
		return false
	case BatchedCommissionClaimStatusRejected:
		switch next {
		case BatchedCommissionClaimStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedCommissionClaim) MoveTo(next BatchedCommissionClaimStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched commission claim %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedCommissionClaim) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BatchedCommissionClaim) ProjectedLoad() float64 {
	return math.Round(b.Amount*float64(b.BasketSize)*100) / 100
}

func (b *BatchedCommissionClaim) Copy() *BatchedCommissionClaim {
	return &BatchedCommissionClaim{
		Code:       b.Code,
		Label:      b.Label,
		BasketSize: b.BasketSize,
		Amount:     b.Amount,
		UnitPrice:  b.UnitPrice,
		Notes:      b.Notes,
		Status:     b.Status,
	}
}

func (b *BatchedCommissionClaim) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedCommissionClaim starts a batched commission claim in status proposed.
func NewBatchedCommissionClaim(code string, label string) *BatchedCommissionClaim {
	return &BatchedCommissionClaim{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		Amount:     0.0,
		UnitPrice:  0.0,
		Notes:      "",
		Status:     BatchedCommissionClaimStatusProposed,
	}
}

// BatchedCommissionClaimRule is a rule a batched commission claim must pass. Check returns its problems, or
// none.
type BatchedCommissionClaimRule interface {
	Check(item *BatchedCommissionClaim) []string
}

type BatchedCommissionClaimRequiredLabelRule struct {
	Message string
}

var _ BatchedCommissionClaimRule = (*BatchedCommissionClaimRequiredLabelRule)(nil)

func (b *BatchedCommissionClaimRequiredLabelRule) Check(item *BatchedCommissionClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedCommissionClaimCodePrefixRule struct {
	Prefix string
}

var _ BatchedCommissionClaimRule = (*BatchedCommissionClaimCodePrefixRule)(nil)

func (b *BatchedCommissionClaimCodePrefixRule) Check(item *BatchedCommissionClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedCommissionClaimUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedCommissionClaimRule = (*BatchedCommissionClaimUnitPriceRangeRule)(nil)

func (b *BatchedCommissionClaimUnitPriceRangeRule) Check(item *BatchedCommissionClaim) []string {
	value := item.UnitPrice
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BatchedCommissionClaimValidator runs every rule of a batched commission claim.
type BatchedCommissionClaimValidator struct {
	Rules []BatchedCommissionClaimRule
}

func (b *BatchedCommissionClaimValidator) Validate(item *BatchedCommissionClaim) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BatchedCommissionClaimValidator) RequireValid(item *BatchedCommissionClaim) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedCommissionClaimValidator) ValidateAll(items []*BatchedCommissionClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedCommissionClaimValidator() *BatchedCommissionClaimValidator {
	return &BatchedCommissionClaimValidator{
		Rules: []BatchedCommissionClaimRule{
			&BatchedCommissionClaimRequiredLabelRule{Message: "batched commission claim needs an entry"},
			&BatchedCommissionClaimCodePrefixRule{Prefix: "OPS"},
			&BatchedCommissionClaimUnitPriceRangeRule{Min: 1.3, Max: 187.8},
		},
	}
}

// BatchedCommissionClaimStore keeps batched commission claims by code.
type BatchedCommissionClaimStore interface {
	Find(code string) (*BatchedCommissionClaim, bool)
	Save(item *BatchedCommissionClaim)
	Remove(code string) bool
	List() []*BatchedCommissionClaim
}

// MemoryBatchedCommissionClaimStore keeps records in memory, in the order they were first saved.
type MemoryBatchedCommissionClaimStore struct {
	Items map[string]*BatchedCommissionClaim
	Order []string
}

var _ BatchedCommissionClaimStore = (*MemoryBatchedCommissionClaimStore)(nil)

func (m *MemoryBatchedCommissionClaimStore) Find(code string) (*BatchedCommissionClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedCommissionClaimStore) Save(item *BatchedCommissionClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedCommissionClaimStore) Remove(code string) bool {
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

func (m *MemoryBatchedCommissionClaimStore) List() []*BatchedCommissionClaim {
	out := []*BatchedCommissionClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedCommissionClaimStore() BatchedCommissionClaimStore {
	return &MemoryBatchedCommissionClaimStore{Items: map[string]*BatchedCommissionClaim{}, Order: []string{}}
}

// CachedBatchedCommissionClaimStore serves reads from a short-lived cache in front of another store.
type CachedBatchedCommissionClaimStore struct {
	Inner  BatchedCommissionClaimStore
	Cache  *cache.TTLCache[*BatchedCommissionClaim]
	Hits   int
	Misses int
}

var _ BatchedCommissionClaimStore = (*CachedBatchedCommissionClaimStore)(nil)

func (c *CachedBatchedCommissionClaimStore) Find(code string) (*BatchedCommissionClaim, bool) {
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

func (c *CachedBatchedCommissionClaimStore) Save(item *BatchedCommissionClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedCommissionClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedCommissionClaimStore) List() []*BatchedCommissionClaim {
	return c.Inner.List()
}

func NewCachedBatchedCommissionClaimStore(inner BatchedCommissionClaimStore, ttl int, clockValue clock.Clock) BatchedCommissionClaimStore {
	return &CachedBatchedCommissionClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedCommissionClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedCommissionClaimQuery selects batched commission claims. Empty fields match all.
type BatchedCommissionClaimQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (b *BatchedCommissionClaimQuery) Matches(item *BatchedCommissionClaim) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.Amount < b.MinAmount {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedCommissionClaimQuery) Apply(items []*BatchedCommissionClaim) []*BatchedCommissionClaim {
	matched := collections.Filter(items, func(candidate *BatchedCommissionClaim) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedCommissionClaims(store BatchedCommissionClaimStore, query *BatchedCommissionClaimQuery) []*BatchedCommissionClaim {
	return query.Apply(store.List())
}

// BatchedCommissionClaimAdjuster is one step of the batched commission claim calculation.
type BatchedCommissionClaimAdjuster interface {
	Describe() string
	Adjust(item *BatchedCommissionClaim, value float64) float64
}

type BatchedCommissionClaimAmountOffsetAdjuster struct {
	Weight float64
}

var _ BatchedCommissionClaimAdjuster = (*BatchedCommissionClaimAmountOffsetAdjuster)(nil)

func (b *BatchedCommissionClaimAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", b.Weight)
}

func (b *BatchedCommissionClaimAmountOffsetAdjuster) Adjust(item *BatchedCommissionClaim, value float64) float64 {
	return value + item.Amount*b.Weight
}

type PercentBatchedCommissionClaimAdjuster struct {
	Percent float64
}

var _ BatchedCommissionClaimAdjuster = (*PercentBatchedCommissionClaimAdjuster)(nil)

func (p *PercentBatchedCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedCommissionClaimAdjuster) Adjust(item *BatchedCommissionClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredBatchedCommissionClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedCommissionClaimAdjuster = (*TieredBatchedCommissionClaimAdjuster)(nil)

func (tbcca *TieredBatchedCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbcca.Bounds))
}

func (tbcca *TieredBatchedCommissionClaimAdjuster) Adjust(item *BatchedCommissionClaim, value float64) float64 {
	for index := range len(tbcca.Bounds) {
		if value <= tbcca.Bounds[index] && index < len(tbcca.Rates) {
			return value * tbcca.Rates[index]
		}
	}
	return value
}

type CapBatchedCommissionClaimAdjuster struct {
	Cap float64
}

var _ BatchedCommissionClaimAdjuster = (*CapBatchedCommissionClaimAdjuster)(nil)

func (c *CapBatchedCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedCommissionClaimAdjuster) Adjust(item *BatchedCommissionClaim, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedBatchedCommissionClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedCommissionClaimAdjuster = (*FlaggedBatchedCommissionClaimAdjuster)(nil)

func (f *FlaggedBatchedCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedCommissionClaimAdjuster) Adjust(item *BatchedCommissionClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingBatchedCommissionClaimAdjuster struct {
	Step float64
}

var _ BatchedCommissionClaimAdjuster = (*RoundingBatchedCommissionClaimAdjuster)(nil)

func (r *RoundingBatchedCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedCommissionClaimAdjuster) Adjust(item *BatchedCommissionClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BatchedCommissionClaimEngine runs the batched commission claim steps in order and keeps a trace of each.
type BatchedCommissionClaimEngine struct {
	Steps   []BatchedCommissionClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedCommissionClaimEngine) Price(item *BatchedCommissionClaim) float64 {
	current := item.ProjectedLoad()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedCommissionClaimEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedCommissionClaimEngine) EvaluateAll(items []*BatchedCommissionClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBatchedCommissionClaimEngine(flagsValue *flags.Registry) *BatchedCommissionClaimEngine {
	return &BatchedCommissionClaimEngine{
		Steps: []BatchedCommissionClaimAdjuster{
			&BatchedCommissionClaimAmountOffsetAdjuster{Weight: 0.9},
			&PercentBatchedCommissionClaimAdjuster{Percent: -9.9},
			&TieredBatchedCommissionClaimAdjuster{
				Bounds: []float64{2587.0, 3892.0, 5066.0, 8840.0},
				Rates:  []float64{0.91, 0.95, 1.08, 0.89},
			},
			&CapBatchedCommissionClaimAdjuster{Cap: 49437.0},
			&FlaggedBatchedCommissionClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-commission-claim-fallback",
				Percent: 1.9,
			},
			&RoundingBatchedCommissionClaimAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 58458.8,
	}
}

// BatchedCommissionClaimView how screens and exports show a batched commission claim.
type BatchedCommissionClaimView struct {
	CodeText    string
	LabelText   string
	BasketSize  string
	Amount      string
	UnitPrice   string
	Notes       string
	StatusLabel string
}

func ToBatchedCommissionClaimView(item *BatchedCommissionClaim) *BatchedCommissionClaimView {
	return &BatchedCommissionClaimView{
		CodeText:    text.Truncate(item.Code, 80),
		LabelText:   item.Label,
		BasketSize:  strconv.Itoa(item.BasketSize),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Notes:       text.Truncate(item.Notes, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedCommissionClaimViews(items []*BatchedCommissionClaim) []*BatchedCommissionClaimView {
	views := []*BatchedCommissionClaimView{}
	for _, item := range items {
		views = append(views, ToBatchedCommissionClaimView(item))
	}
	return views
}

func SumBatchedCommissionClaimView(view *BatchedCommissionClaimView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedBasketSize) + parsedAmount + parsedUnitPrice, nil
}

// BatchedCommissionClaimManager moves batched commission claims through their life cycle and keeps a journal
// of what it did.
type BatchedCommissionClaimManager struct {
	Store     BatchedCommissionClaimStore
	Validator *BatchedCommissionClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedCommissionClaimEngine
}

func (b *BatchedCommissionClaimManager) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedCommissionClaimManager) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched commission claim %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedCommissionClaimStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (b *BatchedCommissionClaimManager) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched commission claim %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedCommissionClaimStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (b *BatchedCommissionClaimManager) Quote(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched commission claim %v not found", code)
	}
	result := b.Engine.Price(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedCommissionClaimManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBatchedCommissionClaimManager(store BatchedCommissionClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *BatchedCommissionClaimManager {
	return &BatchedCommissionClaimManager{
		Store:     store,
		Validator: DefaultBatchedCommissionClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedCommissionClaimEngine(flagsValue),
	}
}

// ProbeBatchedCommissionClaim runs the default retry policy against a probe that succeeds late.
func ProbeBatchedCommissionClaim() int {
	policy := retry.DefaultPolicy("batched-commission-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyBatchedCommissionClaim names the band a batched commission claim score falls in.
func ClassifyBatchedCommissionClaim(score float64) string {
	if score < 27.0 {
		return "low"
	}
	if score < 93.5 {
		return "ok"
	}
	return "high"
}
