// Package ledger holds the churn ledger records of insights's churn work, and the rules, stores, and
// calculations around them.
package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnLedgerStatus where a churn ledger is in its life cycle.
type ChurnLedgerStatus string

const (
	ChurnLedgerStatusRequested ChurnLedgerStatus = "requested"
	ChurnLedgerStatusGranted   ChurnLedgerStatus = "granted"
	ChurnLedgerStatusRevoked   ChurnLedgerStatus = "revoked"
	ChurnLedgerStatusExpired   ChurnLedgerStatus = "expired"
)

// ChurnLedger is the record of a churn ledger and its current status.
type ChurnLedger struct {
	Code            string
	Label           string
	DurationMinutes int
	Archived        bool
	Summary         string
	Amount          float64
	Rate            float64
	ReorderPoint    int
	BasketSize      int
	SKU             string
	Status          ChurnLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnLedger) IsTerminal() bool {
	switch c.Status {
	case ChurnLedgerStatusExpired:
		return true
	}
	return false
}

func (c *ChurnLedger) CanMoveTo(next ChurnLedgerStatus) bool {
	switch c.Status {
	case ChurnLedgerStatusRequested:
		switch next {
		case ChurnLedgerStatusGranted:
			return true
		}
		return false
	case ChurnLedgerStatusGranted:
		switch next {
		case ChurnLedgerStatusRevoked, ChurnLedgerStatusExpired:
			return true
		}
		return false
	case ChurnLedgerStatusRevoked:
		switch next {
		case ChurnLedgerStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnLedger) MoveTo(next ChurnLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "churn ledger", c.Code)
}

func (c *ChurnLedger) WeightedLoad() float64 {
	return math.Round(c.Rate*float64(c.ReorderPoint)*100) / 100
}

func (c *ChurnLedger) Copy() *ChurnLedger {
	return &ChurnLedger{
		Code:            c.Code,
		Label:           c.Label,
		DurationMinutes: c.DurationMinutes,
		Archived:        c.Archived,
		Summary:         c.Summary,
		Amount:          c.Amount,
		Rate:            c.Rate,
		ReorderPoint:    c.ReorderPoint,
		BasketSize:      c.BasketSize,
		SKU:             c.SKU,
		Status:          c.Status,
	}
}

func (c *ChurnLedger) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChurnLedger starts a churn ledger in status requested.
func NewChurnLedger(code string, label string) *ChurnLedger {
	return &ChurnLedger{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		Archived:        false,
		Summary:         "",
		Amount:          0.0,
		Rate:            0.0,
		ReorderPoint:    0,
		BasketSize:      0,
		SKU:             "",
		Status:          ChurnLedgerStatusRequested,
	}
}

// ChurnLedgerRule is a rule a churn ledger must pass. Check returns its problems, or none.
type ChurnLedgerRule interface {
	Check(item *ChurnLedger) []string
}

type ChurnLedgerRequiredCodeRule struct {
	Message string
}

var _ ChurnLedgerRule = (*ChurnLedgerRequiredCodeRule)(nil)

func (c *ChurnLedgerRequiredCodeRule) Check(item *ChurnLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnLedgerCodeLengthRule struct {
	MaxLength int
}

var _ ChurnLedgerRule = (*ChurnLedgerCodeLengthRule)(nil)

func (c *ChurnLedgerCodeLengthRule) Check(item *ChurnLedger) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnLedgerRequiredLabelRule struct {
	Message string
}

var _ ChurnLedgerRule = (*ChurnLedgerRequiredLabelRule)(nil)

func (c *ChurnLedgerRequiredLabelRule) Check(item *ChurnLedger) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnLedgerValidator runs every rule of a churn ledger.
type ChurnLedgerValidator struct {
	Rules []ChurnLedgerRule
}

func (c *ChurnLedgerValidator) Validate(item *ChurnLedger) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnLedgerValidator) RequireValid(item *ChurnLedger) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnLedgerValidator) ValidateAll(items []*ChurnLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnLedgerValidator() *ChurnLedgerValidator {
	return &ChurnLedgerValidator{
		Rules: []ChurnLedgerRule{
			&ChurnLedgerRequiredCodeRule{Message: "churn ledger needs a value"},
			&ChurnLedgerCodeLengthRule{MaxLength: 32},
			&ChurnLedgerRequiredLabelRule{Message: "churn ledger needs a value"},
		},
	}
}

// ChurnLedgerStore keeps churn ledgers by code.
type ChurnLedgerStore interface {
	Find(code string) (*ChurnLedger, bool)
	Save(item *ChurnLedger)
	Remove(code string) bool
	List() []*ChurnLedger
}

// MemoryChurnLedgerStore keeps records in memory, in the order they were first saved.
type MemoryChurnLedgerStore struct {
	Items map[string]*ChurnLedger
	Order []string
}

var _ ChurnLedgerStore = (*MemoryChurnLedgerStore)(nil)

func (m *MemoryChurnLedgerStore) Find(code string) (*ChurnLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnLedgerStore) Save(item *ChurnLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnLedgerStore) Remove(code string) bool {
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

func (m *MemoryChurnLedgerStore) List() []*ChurnLedger {
	out := []*ChurnLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnLedgerStore() ChurnLedgerStore {
	return &MemoryChurnLedgerStore{Items: map[string]*ChurnLedger{}, Order: []string{}}
}

// CachedChurnLedgerStore serves reads from a short-lived cache in front of another store.
type CachedChurnLedgerStore struct {
	Inner  ChurnLedgerStore
	Cache  *cache.TTLCache[*ChurnLedger]
	Hits   int
	Misses int
}

var _ ChurnLedgerStore = (*CachedChurnLedgerStore)(nil)

func (c *CachedChurnLedgerStore) Find(code string) (*ChurnLedger, bool) {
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

func (c *CachedChurnLedgerStore) Save(item *ChurnLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnLedgerStore) List() []*ChurnLedger {
	return c.Inner.List()
}

func NewCachedChurnLedgerStore(inner ChurnLedgerStore, ttl int, clockValue clock.Clock) ChurnLedgerStore {
	return &CachedChurnLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnLedger](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnLedgerQuery selects churn ledgers. Empty fields match all.
type ChurnLedgerQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (c *ChurnLedgerQuery) Matches(item *ChurnLedger) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.DurationMinutes < c.MinDurationMinutes {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnLedgerQuery) Apply(items []*ChurnLedger) []*ChurnLedger {
	matched := collections.Filter(items, func(candidate *ChurnLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnLedgers(store ChurnLedgerStore, query *ChurnLedgerQuery) []*ChurnLedger {
	return query.Apply(store.List())
}

// ChurnLedgerFactor is one step of the churn ledger calculation.
type ChurnLedgerFactor interface {
	Describe() string
	Adjust(item *ChurnLedger, value float64) float64
}

type ChurnLedgerAmountOffsetAdjuster struct {
	Weight float64
}

var _ ChurnLedgerFactor = (*ChurnLedgerAmountOffsetAdjuster)(nil)

func (c *ChurnLedgerAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", c.Weight)
}

func (c *ChurnLedgerAmountOffsetAdjuster) Adjust(item *ChurnLedger, value float64) float64 {
	return value + item.Amount*c.Weight
}

type PercentChurnLedgerAdjuster struct {
	Percent float64
}

var _ ChurnLedgerFactor = (*PercentChurnLedgerAdjuster)(nil)

func (p *PercentChurnLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnLedgerAdjuster) Adjust(item *ChurnLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingChurnLedgerAdjuster struct {
	Step float64
}

var _ ChurnLedgerFactor = (*RoundingChurnLedgerAdjuster)(nil)

func (r *RoundingChurnLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnLedgerAdjuster) Adjust(item *ChurnLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelChurnLedgerAdjuster struct {
	Factors map[string]float64
}

var _ ChurnLedgerFactor = (*LabelChurnLedgerAdjuster)(nil)

func (l *LabelChurnLedgerAdjuster) Describe() string {
	return "by label"
}

func (l *LabelChurnLedgerAdjuster) Adjust(item *ChurnLedger, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredChurnLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnLedgerFactor = (*TieredChurnLedgerAdjuster)(nil)

func (tcla *TieredChurnLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcla.Bounds))
}

func (tcla *TieredChurnLedgerAdjuster) Adjust(item *ChurnLedger, value float64) float64 {
	for index := range len(tcla.Bounds) {
		if value <= tcla.Bounds[index] && index < len(tcla.Rates) {
			return value * tcla.Rates[index]
		}
	}
	return value
}

type FlaggedChurnLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnLedgerFactor = (*FlaggedChurnLedgerAdjuster)(nil)

func (f *FlaggedChurnLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnLedgerAdjuster) Adjust(item *ChurnLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ChurnLedgerEngine runs the churn ledger steps in order and keeps a trace of each.
type ChurnLedgerEngine struct {
	Steps   []ChurnLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnLedgerEngine) Price(item *ChurnLedger) float64 {
	current := item.WeightedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnLedgerEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnLedgerEngine) EvaluateAll(items []*ChurnLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChurnLedgerEngine(flagsValue *flags.Registry) *ChurnLedgerEngine {
	return &ChurnLedgerEngine{
		Steps: []ChurnLedgerFactor{
			&ChurnLedgerAmountOffsetAdjuster{Weight: 1.23},
			&PercentChurnLedgerAdjuster{Percent: 6.2},
			&RoundingChurnLedgerAdjuster{Step: 0.5},
			&LabelChurnLedgerAdjuster{Factors: map[string]float64{"central": 0.84, "south": 1.17}},
			&TieredChurnLedgerAdjuster{
				Bounds: []float64{219.0, 5435.0, 8491.0},
				Rates:  []float64{0.8, 1.07, 1.02},
			},
			&FlaggedChurnLedgerAdjuster{Flags: flagsValue, Flag: "churn-ledger-lenient", Percent: -0.3},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 44967.3,
	}
}

// ChurnLedgerService moves churn ledgers through their life cycle and keeps a journal of what it did.
type ChurnLedgerService struct {
	Store     ChurnLedgerStore
	Validator *ChurnLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnLedgerEngine
}

func (c *ChurnLedgerService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnLedgerService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn ledger %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnLedgerStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ChurnLedgerService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn ledger %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnLedgerStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ChurnLedgerService) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn ledger %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnLedgerService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewChurnLedgerService(store ChurnLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnLedgerService {
	return &ChurnLedgerService{
		Store:     store,
		Validator: DefaultChurnLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnLedgerEngine(flagsValue),
	}
}

func ChurnLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeChurnLedger runs the default retry policy against a probe that succeeds late.
func ProbeChurnLedger() int {
	policy := retry.DefaultPolicy("churn-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
