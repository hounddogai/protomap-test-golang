package boxsummary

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

// BuyBoxTargetStatus where a buy box target is in its life cycle.
type BuyBoxTargetStatus string

const (
	BuyBoxTargetStatusNew     BuyBoxTargetStatus = "new"
	BuyBoxTargetStatusQueued  BuyBoxTargetStatus = "queued"
	BuyBoxTargetStatusRunning BuyBoxTargetStatus = "running"
	BuyBoxTargetStatusDone    BuyBoxTargetStatus = "done"
	BuyBoxTargetStatusFailed  BuyBoxTargetStatus = "failed"
)

// BuyBoxTarget is a buy box target as the buy box team keeps it.
type BuyBoxTarget struct {
	Code       string
	Name       string
	ExpiresAt  int
	MarginRate float64
	OwnerID    string
	Status     BuyBoxTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxTarget) IsTerminal() bool {
	switch b.Status {
	case BuyBoxTargetStatusFailed:
		return true
	}
	return false
}

func (b *BuyBoxTarget) CanMoveTo(next BuyBoxTargetStatus) bool {
	switch b.Status {
	case BuyBoxTargetStatusNew:
		switch next {
		case BuyBoxTargetStatusRunning, BuyBoxTargetStatusDone:
			return true
		}
		return false
	case BuyBoxTargetStatusQueued:
		switch next {
		case BuyBoxTargetStatusRunning, BuyBoxTargetStatusDone:
			return true
		}
		return false
	case BuyBoxTargetStatusRunning:
		return next == BuyBoxTargetStatusDone
	case BuyBoxTargetStatusDone:
		return next == BuyBoxTargetStatusFailed
	}
	return false
}

func (b *BuyBoxTarget) MoveTo(next BuyBoxTargetStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box target %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxTarget) Label() string {
	return fmt.Sprintf("%v %v", "buy box target", b.Code)
}

func (b *BuyBoxTarget) AdjustedLoad() float64 {
	return math.Round((b.MarginRate-float64(b.ExpiresAt))*100) / 100
}

func (b *BuyBoxTarget) Copy() *BuyBoxTarget {
	return &BuyBoxTarget{
		Code:       b.Code,
		Name:       b.Name,
		ExpiresAt:  b.ExpiresAt,
		MarginRate: b.MarginRate,
		OwnerID:    b.OwnerID,
		Status:     b.Status,
	}
}

func (b *BuyBoxTarget) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBuyBoxTarget starts a buy box target in status new.
func NewBuyBoxTarget(code string, name string) *BuyBoxTarget {
	return &BuyBoxTarget{
		Code:       code,
		Name:       name,
		ExpiresAt:  0,
		MarginRate: 0.0,
		OwnerID:    "",
		Status:     BuyBoxTargetStatusNew,
	}
}

// BuyBoxTargetRule is a rule a buy box target must pass. Check returns its problems, or none.
type BuyBoxTargetRule interface {
	Check(item *BuyBoxTarget) []string
}

type BuyBoxTargetOwnerIDLengthRule struct {
	MaxLength int
}

var _ BuyBoxTargetRule = (*BuyBoxTargetOwnerIDLengthRule)(nil)

func (b *BuyBoxTargetOwnerIDLengthRule) Check(item *BuyBoxTarget) []string {
	size := len(item.OwnerID)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxTargetMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxTargetRule = (*BuyBoxTargetMarginRateRangeRule)(nil)

func (b *BuyBoxTargetMarginRateRangeRule) Check(item *BuyBoxTarget) []string {
	value := item.MarginRate
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BuyBoxTargetRequiredOwnerIDRule struct {
	Message string
}

var _ BuyBoxTargetRule = (*BuyBoxTargetRequiredOwnerIDRule)(nil)

func (b *BuyBoxTargetRequiredOwnerIDRule) Check(item *BuyBoxTarget) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxTargetRequiredNameRule struct {
	Message string
}

var _ BuyBoxTargetRule = (*BuyBoxTargetRequiredNameRule)(nil)

func (b *BuyBoxTargetRequiredNameRule) Check(item *BuyBoxTarget) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BuyBoxTargetValidator runs every rule of a buy box target.
type BuyBoxTargetValidator struct {
	Rules []BuyBoxTargetRule
}

func (b *BuyBoxTargetValidator) Validate(item *BuyBoxTarget) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxTargetValidator) RequireValid(item *BuyBoxTarget) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxTargetValidator) ValidateAll(items []*BuyBoxTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxTargetValidator() *BuyBoxTargetValidator {
	return &BuyBoxTargetValidator{
		Rules: []BuyBoxTargetRule{
			&BuyBoxTargetOwnerIDLengthRule{MaxLength: 16},
			&BuyBoxTargetMarginRateRangeRule{Min: 7.7, Max: 352.9},
			&BuyBoxTargetRequiredOwnerIDRule{Message: "buy box target needs an entry"},
			&BuyBoxTargetRequiredNameRule{Message: "buy box target needs this field"},
		},
	}
}

// BuyBoxTargetStore keeps buy box targets by code.
type BuyBoxTargetStore interface {
	Find(code string) (*BuyBoxTarget, bool)
	Save(item *BuyBoxTarget)
	Remove(code string) bool
	List() []*BuyBoxTarget
}

// MemoryBuyBoxTargetStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxTargetStore struct {
	Items map[string]*BuyBoxTarget
	Order []string
}

var _ BuyBoxTargetStore = (*MemoryBuyBoxTargetStore)(nil)

func (m *MemoryBuyBoxTargetStore) Find(code string) (*BuyBoxTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxTargetStore) Save(item *BuyBoxTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxTargetStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxTargetStore) List() []*BuyBoxTarget {
	out := []*BuyBoxTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxTargetStore() BuyBoxTargetStore {
	return &MemoryBuyBoxTargetStore{Items: map[string]*BuyBoxTarget{}, Order: []string{}}
}

// CachedBuyBoxTargetStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxTargetStore struct {
	Inner  BuyBoxTargetStore
	Cache  *cache.TTLCache[*BuyBoxTarget]
	Hits   int
	Misses int
}

var _ BuyBoxTargetStore = (*CachedBuyBoxTargetStore)(nil)

func (c *CachedBuyBoxTargetStore) Find(code string) (*BuyBoxTarget, bool) {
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

func (c *CachedBuyBoxTargetStore) Save(item *BuyBoxTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxTargetStore) List() []*BuyBoxTarget {
	return c.Inner.List()
}

func NewCachedBuyBoxTargetStore(inner BuyBoxTargetStore, ttl int, clockValue clock.Clock) BuyBoxTargetStore {
	return &CachedBuyBoxTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxTarget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxTargetQuery selects buy box targets. Empty fields match all.
type BuyBoxTargetQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (b *BuyBoxTargetQuery) Matches(item *BuyBoxTarget) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.ExpiresAt < b.MinExpiresAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxTargetQuery) Apply(items []*BuyBoxTarget) []*BuyBoxTarget {
	matched := collections.Filter(items, func(candidate *BuyBoxTarget) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxTargets(store BuyBoxTargetStore, query *BuyBoxTargetQuery) []*BuyBoxTarget {
	return query.Apply(store.List())
}

// BuyBoxTargetFactor is one step of the buy box target calculation.
type BuyBoxTargetFactor interface {
	Describe() string
	Adjust(item *BuyBoxTarget, value float64) float64
}

type PercentBuyBoxTargetAdjuster struct {
	Percent float64
}

var _ BuyBoxTargetFactor = (*PercentBuyBoxTargetAdjuster)(nil)

func (p *PercentBuyBoxTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBuyBoxTargetAdjuster) Adjust(item *BuyBoxTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapBuyBoxTargetAdjuster struct {
	Cap float64
}

var _ BuyBoxTargetFactor = (*CapBuyBoxTargetAdjuster)(nil)

func (c *CapBuyBoxTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBuyBoxTargetAdjuster) Adjust(item *BuyBoxTarget, value float64) float64 {
	return min(value, c.Cap)
}

type TieredBuyBoxTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxTargetFactor = (*TieredBuyBoxTargetAdjuster)(nil)

func (tbbta *TieredBuyBoxTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbta.Bounds))
}

func (tbbta *TieredBuyBoxTargetAdjuster) Adjust(item *BuyBoxTarget, value float64) float64 {
	for index := range len(tbbta.Bounds) {
		if value <= tbbta.Bounds[index] && index < len(tbbta.Rates) {
			return value * tbbta.Rates[index]
		}
	}
	return value
}

type RoundingBuyBoxTargetAdjuster struct {
	Step float64
}

var _ BuyBoxTargetFactor = (*RoundingBuyBoxTargetAdjuster)(nil)

func (r *RoundingBuyBoxTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBuyBoxTargetAdjuster) Adjust(item *BuyBoxTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumBuyBoxTargetAdjuster struct {
	Minimum float64
}

var _ BuyBoxTargetFactor = (*MinimumBuyBoxTargetAdjuster)(nil)

func (m *MinimumBuyBoxTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxTargetAdjuster) Adjust(item *BuyBoxTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedBuyBoxTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxTargetFactor = (*FlaggedBuyBoxTargetAdjuster)(nil)

func (f *FlaggedBuyBoxTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxTargetAdjuster) Adjust(item *BuyBoxTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// BuyBoxTargetEngine runs the buy box target steps in order and keeps a trace of each.
type BuyBoxTargetEngine struct {
	Steps   []BuyBoxTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxTargetEngine) Compute(item *BuyBoxTarget) float64 {
	current := item.AdjustedLoad()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxTargetEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxTargetEngine) EvaluateAll(items []*BuyBoxTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBuyBoxTargetEngine(flagsValue *flags.Registry) *BuyBoxTargetEngine {
	return &BuyBoxTargetEngine{
		Steps: []BuyBoxTargetFactor{
			&PercentBuyBoxTargetAdjuster{Percent: 0.7},
			&CapBuyBoxTargetAdjuster{Cap: 5525.0},
			&TieredBuyBoxTargetAdjuster{Bounds: []float64{1695.0, 9381.0}, Rates: []float64{0.96, 0.89}},
			&RoundingBuyBoxTargetAdjuster{Step: 0.5},
			&MinimumBuyBoxTargetAdjuster{Minimum: 13.6},
			&FlaggedBuyBoxTargetAdjuster{Flags: flagsValue, Flag: "buy-box-target-primary", Percent: 1.7},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 84390.6,
	}
}

// BuyBoxTargetReport totals of buy box targets by name.
type BuyBoxTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxTargetReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxTargetReport(title string, items []*BuyBoxTarget, clockValue clock.Clock) *BuyBoxTargetReport {
	groups := collections.GroupBy(items, func(entry *BuyBoxTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BuyBoxTarget) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BuyBoxTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxTargetService moves buy box targets through their life cycle and keeps a journal of what it did.
type BuyBoxTargetService struct {
	Store     BuyBoxTargetStore
	Validator *BuyBoxTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BuyBoxTargetEngine
}

func (b *BuyBoxTargetService) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BuyBoxTargetService) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box target %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BuyBoxTargetStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (b *BuyBoxTargetService) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box target %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BuyBoxTargetStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (b *BuyBoxTargetService) Estimate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("buy box target %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BuyBoxTargetService) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewBuyBoxTargetService(store BuyBoxTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *BuyBoxTargetService {
	return &BuyBoxTargetService{
		Store:     store,
		Validator: DefaultBuyBoxTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBuyBoxTargetEngine(flagsValue),
	}
}

// ProbeBuyBoxTarget runs the default retry policy against a probe that succeeds late.
func ProbeBuyBoxTarget() int {
	policy := retry.DefaultPolicy("buy-box-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BuyBoxTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// BuyBoxTargetBudgetFit counts how many amounts fit in a budget of 63570.0, in order.
func BuyBoxTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63570.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
