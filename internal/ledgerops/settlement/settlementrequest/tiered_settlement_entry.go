package settlementrequest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredSettlementEntryStatus where a tiered settlement entry is in its life cycle.
type TieredSettlementEntryStatus string

const (
	TieredSettlementEntryStatusDraft     TieredSettlementEntryStatus = "draft"
	TieredSettlementEntryStatusPending   TieredSettlementEntryStatus = "pending"
	TieredSettlementEntryStatusActive    TieredSettlementEntryStatus = "active"
	TieredSettlementEntryStatusSuspended TieredSettlementEntryStatus = "suspended"
	TieredSettlementEntryStatusClosed    TieredSettlementEntryStatus = "closed"
)

// TieredSettlementEntry is one tiered settlement entry, with what the planners need to act on it.
type TieredSettlementEntry struct {
	Code      string
	Name      string
	Threshold float64
	Capacity  int
	Timezone  string
	Limit     int
	UpdatedAt int
	Status    TieredSettlementEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tse *TieredSettlementEntry) IsTerminal() bool {
	switch tse.Status {
	case TieredSettlementEntryStatusClosed:
		return true
	}
	return false
}

func (tse *TieredSettlementEntry) CanMoveTo(next TieredSettlementEntryStatus) bool {
	switch tse.Status {
	case TieredSettlementEntryStatusDraft:
		switch next {
		case TieredSettlementEntryStatusActive, TieredSettlementEntryStatusClosed:
			return true
		}
		return false
	case TieredSettlementEntryStatusPending:
		return next == TieredSettlementEntryStatusActive || next == TieredSettlementEntryStatusSuspended
	case TieredSettlementEntryStatusActive:
		return next == TieredSettlementEntryStatusSuspended || next == TieredSettlementEntryStatusClosed
	case TieredSettlementEntryStatusSuspended:
		return next == TieredSettlementEntryStatusClosed
	}
	return false
}

func (tse *TieredSettlementEntry) MoveTo(next TieredSettlementEntryStatus) error {
	if !tse.CanMoveTo(next) {
		return fmt.Errorf("tiered settlement entry %v cannot move from %v to %v", tse.Code, tse.Status, next)
	}
	tse.Status = next
	tse.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (tse *TieredSettlementEntry) Label() string {
	return fmt.Sprintf("%v %v", "tiered settlement entry", tse.Code)
}

func (tse *TieredSettlementEntry) NetTotal() float64 {
	return math.Round((tse.Threshold-float64(tse.Capacity))*100) / 100
}

func (tse *TieredSettlementEntry) Copy() *TieredSettlementEntry {
	return &TieredSettlementEntry{
		Code:      tse.Code,
		Name:      tse.Name,
		Threshold: tse.Threshold,
		Capacity:  tse.Capacity,
		Timezone:  tse.Timezone,
		Limit:     tse.Limit,
		UpdatedAt: tse.UpdatedAt,
		Status:    tse.Status,
	}
}

func (tse *TieredSettlementEntry) GroupKey() string {
	return text.Normalize(tse.Name)
}

// NewTieredSettlementEntry starts a tiered settlement entry in status draft.
func NewTieredSettlementEntry(code string, name string) *TieredSettlementEntry {
	return &TieredSettlementEntry{
		Code:      code,
		Name:      name,
		Threshold: 0.0,
		Capacity:  0,
		Timezone:  "",
		Limit:     0,
		UpdatedAt: 0,
		Status:    TieredSettlementEntryStatusDraft,
	}
}

// TieredSettlementEntryRule is a rule a tiered settlement entry must pass. Check returns its problems, or
// none.
type TieredSettlementEntryRule interface {
	Check(item *TieredSettlementEntry) []string
}

type TieredSettlementEntryRequiredCodeRule struct {
	Message string
}

var _ TieredSettlementEntryRule = (*TieredSettlementEntryRequiredCodeRule)(nil)

func (tsercr *TieredSettlementEntryRequiredCodeRule) Check(item *TieredSettlementEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tsercr.Message}
	}
	return []string{}
}

type TieredSettlementEntryCodePrefixRule struct {
	Prefix string
}

var _ TieredSettlementEntryRule = (*TieredSettlementEntryCodePrefixRule)(nil)

func (tsecpr *TieredSettlementEntryCodePrefixRule) Check(item *TieredSettlementEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tsecpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tsecpr.Prefix)}
	}
	return []string{}
}

type TieredSettlementEntryTimezoneLengthRule struct {
	MaxLength int
}

var _ TieredSettlementEntryRule = (*TieredSettlementEntryTimezoneLengthRule)(nil)

func (tsetlr *TieredSettlementEntryTimezoneLengthRule) Check(item *TieredSettlementEntry) []string {
	size := len(item.Timezone)
	if size > tsetlr.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, tsetlr.MaxLength)}
	}
	return []string{}
}

// TieredSettlementEntryValidator runs every rule of a tiered settlement entry.
type TieredSettlementEntryValidator struct {
	Rules []TieredSettlementEntryRule
}

func (tsev *TieredSettlementEntryValidator) Validate(item *TieredSettlementEntry) []string {
	problems := []string{}
	for _, rule := range tsev.Rules {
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

func (tsev *TieredSettlementEntryValidator) RequireValid(item *TieredSettlementEntry) error {
	problems := tsev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsev *TieredSettlementEntryValidator) ValidateAll(items []*TieredSettlementEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredSettlementEntryValidator() *TieredSettlementEntryValidator {
	return &TieredSettlementEntryValidator{
		Rules: []TieredSettlementEntryRule{
			&TieredSettlementEntryRequiredCodeRule{Message: "tiered settlement entry needs a value"},
			&TieredSettlementEntryCodePrefixRule{Prefix: "Q"},
			&TieredSettlementEntryTimezoneLengthRule{MaxLength: 80},
		},
	}
}

// TieredSettlementEntryStore keeps tiered settlement entries by code.
type TieredSettlementEntryStore interface {
	Find(code string) (*TieredSettlementEntry, bool)
	Save(item *TieredSettlementEntry)
	Remove(code string) bool
	List() []*TieredSettlementEntry
}

// MemoryTieredSettlementEntryStore keeps records in memory, in the order they were first saved.
type MemoryTieredSettlementEntryStore struct {
	Items map[string]*TieredSettlementEntry
	Order []string
}

var _ TieredSettlementEntryStore = (*MemoryTieredSettlementEntryStore)(nil)

func (m *MemoryTieredSettlementEntryStore) Find(code string) (*TieredSettlementEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredSettlementEntryStore) Save(item *TieredSettlementEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredSettlementEntryStore) Remove(code string) bool {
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

func (m *MemoryTieredSettlementEntryStore) List() []*TieredSettlementEntry {
	out := []*TieredSettlementEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredSettlementEntryStore() TieredSettlementEntryStore {
	return &MemoryTieredSettlementEntryStore{Items: map[string]*TieredSettlementEntry{}, Order: []string{}}
}

// CachedTieredSettlementEntryStore serves reads from a short-lived cache in front of another store.
type CachedTieredSettlementEntryStore struct {
	Inner  TieredSettlementEntryStore
	Cache  *cache.TTLCache[*TieredSettlementEntry]
	Hits   int
	Misses int
}

var _ TieredSettlementEntryStore = (*CachedTieredSettlementEntryStore)(nil)

func (c *CachedTieredSettlementEntryStore) Find(code string) (*TieredSettlementEntry, bool) {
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

func (c *CachedTieredSettlementEntryStore) Save(item *TieredSettlementEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredSettlementEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredSettlementEntryStore) List() []*TieredSettlementEntry {
	return c.Inner.List()
}

func NewCachedTieredSettlementEntryStore(inner TieredSettlementEntryStore, ttl int, clockValue clock.Clock) TieredSettlementEntryStore {
	return &CachedTieredSettlementEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredSettlementEntry](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredSettlementEntryQuery selects tiered settlement entries. Empty fields match all.
type TieredSettlementEntryQuery struct {
	Name        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (tseq *TieredSettlementEntryQuery) Matches(item *TieredSettlementEntry) bool {
	if tseq.Name != "" && text.Normalize(item.Name) != text.Normalize(tseq.Name) {
		return false
	}
	if item.Capacity < tseq.MinCapacity {
		return false
	}
	if len(tseq.Statuses) > 0 && !slices.Contains(tseq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tseq *TieredSettlementEntryQuery) Apply(items []*TieredSettlementEntry) []*TieredSettlementEntry {
	matched := collections.Filter(items, func(candidate *TieredSettlementEntry) bool { return tseq.Matches(candidate) })
	if tseq.Limit > 0 && len(matched) > tseq.Limit {
		return collections.Take(matched, tseq.Limit)
	}
	return matched
}

func FindTieredSettlementEntries(store TieredSettlementEntryStore, query *TieredSettlementEntryQuery) []*TieredSettlementEntry {
	return query.Apply(store.List())
}

// TieredSettlementEntryAdjuster is one step of the tiered settlement entry calculation.
type TieredSettlementEntryAdjuster interface {
	Describe() string
	Adjust(item *TieredSettlementEntry, value float64) float64
}

type TieredTieredSettlementEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredSettlementEntryAdjuster = (*TieredTieredSettlementEntryAdjuster)(nil)

func (ttsea *TieredTieredSettlementEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttsea.Bounds))
}

func (ttsea *TieredTieredSettlementEntryAdjuster) Adjust(item *TieredSettlementEntry, value float64) float64 {
	for index := range len(ttsea.Bounds) {
		if value <= ttsea.Bounds[index] && index < len(ttsea.Rates) {
			return value * ttsea.Rates[index]
		}
	}
	return value
}

type RoundingTieredSettlementEntryAdjuster struct {
	Step float64
}

var _ TieredSettlementEntryAdjuster = (*RoundingTieredSettlementEntryAdjuster)(nil)

func (r *RoundingTieredSettlementEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredSettlementEntryAdjuster) Adjust(item *TieredSettlementEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedTieredSettlementEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredSettlementEntryAdjuster = (*FlaggedTieredSettlementEntryAdjuster)(nil)

func (f *FlaggedTieredSettlementEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredSettlementEntryAdjuster) Adjust(item *TieredSettlementEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumTieredSettlementEntryAdjuster struct {
	Minimum float64
}

var _ TieredSettlementEntryAdjuster = (*MinimumTieredSettlementEntryAdjuster)(nil)

func (m *MinimumTieredSettlementEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredSettlementEntryAdjuster) Adjust(item *TieredSettlementEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentTieredSettlementEntryAdjuster struct {
	Percent float64
}

var _ TieredSettlementEntryAdjuster = (*PercentTieredSettlementEntryAdjuster)(nil)

func (p *PercentTieredSettlementEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredSettlementEntryAdjuster) Adjust(item *TieredSettlementEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameTieredSettlementEntryAdjuster struct {
	Factors map[string]float64
}

var _ TieredSettlementEntryAdjuster = (*NameTieredSettlementEntryAdjuster)(nil)

func (n *NameTieredSettlementEntryAdjuster) Describe() string {
	return "by name"
}

func (n *NameTieredSettlementEntryAdjuster) Adjust(item *TieredSettlementEntry, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TieredSettlementEntryEngine runs the tiered settlement entry steps in order and keeps a trace of each.
type TieredSettlementEntryEngine struct {
	Steps   []TieredSettlementEntryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tsee *TieredSettlementEntryEngine) Evaluate(item *TieredSettlementEntry) float64 {
	current := item.NetTotal()
	tsee.Trace = []string{}
	for index := range len(tsee.Steps) {
		step := tsee.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tsee.Trace = append(tsee.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tsee.Floor {
		return tsee.Floor
	}
	if current > tsee.Ceiling {
		return tsee.Ceiling
	}
	return current
}

func (tsee *TieredSettlementEntryEngine) Explain() string {
	return strings.Join(tsee.Trace, "\n")
}

func (tsee *TieredSettlementEntryEngine) EvaluateAll(items []*TieredSettlementEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tsee.Evaluate(item)
	}
	return results
}

func DefaultTieredSettlementEntryEngine(flagsValue *flags.Registry) *TieredSettlementEntryEngine {
	return &TieredSettlementEntryEngine{
		Steps: []TieredSettlementEntryAdjuster{
			&TieredTieredSettlementEntryAdjuster{
				Bounds: []float64{770.0, 1195.0, 1402.0},
				Rates:  []float64{1.0, 1.19, 0.99},
			},
			&RoundingTieredSettlementEntryAdjuster{Step: 0.1},
			&FlaggedTieredSettlementEntryAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-settlement-entry-seasonal",
				Percent: -6.1,
			},
			&MinimumTieredSettlementEntryAdjuster{Minimum: 37.4},
			&PercentTieredSettlementEntryAdjuster{Percent: -14.0},
			&NameTieredSettlementEntryAdjuster{Factors: map[string]float64{"west": 1.32}},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 25763.9,
	}
}

// TieredSettlementEntryDesk moves tiered settlement entries through their life cycle and keeps a journal of
// what it did.
type TieredSettlementEntryDesk struct {
	Store     TieredSettlementEntryStore
	Validator *TieredSettlementEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredSettlementEntryEngine
}

func (tsed *TieredSettlementEntryDesk) note(message string) {
	tsed.Journal = append(tsed.Journal, fmt.Sprintf("%v %v", tsed.Clock.Now(), message))
}

func (tsed *TieredSettlementEntryDesk) Start(code string) error {
	item, ok := tsed.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered settlement entry %v not found", code)
	}
	if err := tsed.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredSettlementEntryStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tsed.Store.Save(item)
	tsed.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (tsed *TieredSettlementEntryDesk) Retire(code string, reason string) error {
	item, ok := tsed.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered settlement entry %v not found", code)
	}
	if item.IsTerminal() {
		tsed.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredSettlementEntryStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tsed.Store.Save(item)
	tsed.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (tsed *TieredSettlementEntryDesk) Score(code string) (float64, error) {
	item, ok := tsed.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered settlement entry %v not found", code)
	}
	result := tsed.Engine.Evaluate(item)
	tsed.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tsed *TieredSettlementEntryDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range tsed.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := tsed.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tsed.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredSettlementEntryDesk(store TieredSettlementEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *TieredSettlementEntryDesk {
	return &TieredSettlementEntryDesk{
		Store:     store,
		Validator: DefaultTieredSettlementEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredSettlementEntryEngine(flagsValue),
	}
}

func TieredSettlementEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeTieredSettlementEntry runs the default retry policy against a probe that succeeds late.
func ProbeTieredSettlementEntry() int {
	policy := retry.DefaultPolicy("tiered-settlement-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TieredSettlementEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
