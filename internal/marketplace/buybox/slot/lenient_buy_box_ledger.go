package slot

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientBuyBoxLedgerStatus where a lenient buy box ledger is in its life cycle.
type LenientBuyBoxLedgerStatus string

const (
	LenientBuyBoxLedgerStatusNew     LenientBuyBoxLedgerStatus = "new"
	LenientBuyBoxLedgerStatusQueued  LenientBuyBoxLedgerStatus = "queued"
	LenientBuyBoxLedgerStatusRunning LenientBuyBoxLedgerStatus = "running"
	LenientBuyBoxLedgerStatusDone    LenientBuyBoxLedgerStatus = "done"
	LenientBuyBoxLedgerStatusFailed  LenientBuyBoxLedgerStatus = "failed"
)

// LenientBuyBoxLedger is a lenient buy box ledger as the buy box team keeps it.
type LenientBuyBoxLedger struct {
	Code     string
	Name     string
	Title    string
	TaxCode  string
	Timezone string
	SKU      string
	Amount   float64
	Status   LenientBuyBoxLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientBuyBoxLedger) IsTerminal() bool {
	switch l.Status {
	case LenientBuyBoxLedgerStatusFailed:
		return true
	}
	return false
}

func (l *LenientBuyBoxLedger) CanMoveTo(next LenientBuyBoxLedgerStatus) bool {
	switch l.Status {
	case LenientBuyBoxLedgerStatusNew:
		switch next {
		case LenientBuyBoxLedgerStatusRunning:
			return true
		}
		return false
	case LenientBuyBoxLedgerStatusQueued:
		switch next {
		case LenientBuyBoxLedgerStatusRunning, LenientBuyBoxLedgerStatusDone:
			return true
		}
		return false
	case LenientBuyBoxLedgerStatusRunning:
		return next == LenientBuyBoxLedgerStatusDone || next == LenientBuyBoxLedgerStatusFailed
	case LenientBuyBoxLedgerStatusDone:
		switch next {
		case LenientBuyBoxLedgerStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LenientBuyBoxLedger) MoveTo(next LenientBuyBoxLedgerStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient buy box ledger %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientBuyBoxLedger) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LenientBuyBoxLedger) MeasuredValue() float64 {
	return l.Amount
}

func (l *LenientBuyBoxLedger) Copy() *LenientBuyBoxLedger {
	return &LenientBuyBoxLedger{
		Code:     l.Code,
		Name:     l.Name,
		Title:    l.Title,
		TaxCode:  l.TaxCode,
		Timezone: l.Timezone,
		SKU:      l.SKU,
		Amount:   l.Amount,
		Status:   l.Status,
	}
}

func (l *LenientBuyBoxLedger) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientBuyBoxLedger starts a lenient buy box ledger in status new.
func NewLenientBuyBoxLedger(code string, name string) *LenientBuyBoxLedger {
	return &LenientBuyBoxLedger{
		Code:     code,
		Name:     name,
		Title:    "",
		TaxCode:  "",
		Timezone: "",
		SKU:      "",
		Amount:   0.0,
		Status:   LenientBuyBoxLedgerStatusNew,
	}
}

// LenientBuyBoxLedgerRule is a rule a lenient buy box ledger must pass. Check returns its problems, or none.
type LenientBuyBoxLedgerRule interface {
	Check(item *LenientBuyBoxLedger) []string
}

type LenientBuyBoxLedgerRequiredCodeRule struct {
	Message string
}

var _ LenientBuyBoxLedgerRule = (*LenientBuyBoxLedgerRequiredCodeRule)(nil)

func (l *LenientBuyBoxLedgerRequiredCodeRule) Check(item *LenientBuyBoxLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientBuyBoxLedgerNameLengthRule struct {
	MaxLength int
}

var _ LenientBuyBoxLedgerRule = (*LenientBuyBoxLedgerNameLengthRule)(nil)

func (l *LenientBuyBoxLedgerNameLengthRule) Check(item *LenientBuyBoxLedger) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientBuyBoxLedgerRequiredTitleRule struct {
	Message string
}

var _ LenientBuyBoxLedgerRule = (*LenientBuyBoxLedgerRequiredTitleRule)(nil)

func (l *LenientBuyBoxLedgerRequiredTitleRule) Check(item *LenientBuyBoxLedger) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientBuyBoxLedgerTitleLengthRule struct {
	MaxLength int
}

var _ LenientBuyBoxLedgerRule = (*LenientBuyBoxLedgerTitleLengthRule)(nil)

func (l *LenientBuyBoxLedgerTitleLengthRule) Check(item *LenientBuyBoxLedger) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LenientBuyBoxLedgerValidator runs every rule of a lenient buy box ledger.
type LenientBuyBoxLedgerValidator struct {
	Rules []LenientBuyBoxLedgerRule
}

func (l *LenientBuyBoxLedgerValidator) Validate(item *LenientBuyBoxLedger) []string {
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

func (l *LenientBuyBoxLedgerValidator) RequireValid(item *LenientBuyBoxLedger) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientBuyBoxLedgerValidator) ValidateAll(items []*LenientBuyBoxLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientBuyBoxLedgerValidator() *LenientBuyBoxLedgerValidator {
	return &LenientBuyBoxLedgerValidator{
		Rules: []LenientBuyBoxLedgerRule{
			&LenientBuyBoxLedgerRequiredCodeRule{Message: "lenient buy box ledger needs a value"},
			&LenientBuyBoxLedgerNameLengthRule{MaxLength: 64},
			&LenientBuyBoxLedgerRequiredTitleRule{Message: "lenient buy box ledger needs this field"},
			&LenientBuyBoxLedgerTitleLengthRule{MaxLength: 64},
		},
	}
}

// LenientBuyBoxLedgerStore keeps lenient buy box ledgers by code.
type LenientBuyBoxLedgerStore interface {
	Find(code string) (*LenientBuyBoxLedger, bool)
	Save(item *LenientBuyBoxLedger)
	Remove(code string) bool
	List() []*LenientBuyBoxLedger
}

// MemoryLenientBuyBoxLedgerStore keeps records in memory, in the order they were first saved.
type MemoryLenientBuyBoxLedgerStore struct {
	Items map[string]*LenientBuyBoxLedger
	Order []string
}

var _ LenientBuyBoxLedgerStore = (*MemoryLenientBuyBoxLedgerStore)(nil)

func (m *MemoryLenientBuyBoxLedgerStore) Find(code string) (*LenientBuyBoxLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientBuyBoxLedgerStore) Save(item *LenientBuyBoxLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientBuyBoxLedgerStore) Remove(code string) bool {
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

func (m *MemoryLenientBuyBoxLedgerStore) List() []*LenientBuyBoxLedger {
	out := []*LenientBuyBoxLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientBuyBoxLedgerStore() LenientBuyBoxLedgerStore {
	return &MemoryLenientBuyBoxLedgerStore{Items: map[string]*LenientBuyBoxLedger{}, Order: []string{}}
}

// CachedLenientBuyBoxLedgerStore serves reads from a short-lived cache in front of another store.
type CachedLenientBuyBoxLedgerStore struct {
	Inner  LenientBuyBoxLedgerStore
	Cache  *cache.TTLCache[*LenientBuyBoxLedger]
	Hits   int
	Misses int
}

var _ LenientBuyBoxLedgerStore = (*CachedLenientBuyBoxLedgerStore)(nil)

func (c *CachedLenientBuyBoxLedgerStore) Find(code string) (*LenientBuyBoxLedger, bool) {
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

func (c *CachedLenientBuyBoxLedgerStore) Save(item *LenientBuyBoxLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientBuyBoxLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientBuyBoxLedgerStore) List() []*LenientBuyBoxLedger {
	return c.Inner.List()
}

func NewCachedLenientBuyBoxLedgerStore(inner LenientBuyBoxLedgerStore, ttl int, clockValue clock.Clock) LenientBuyBoxLedgerStore {
	return &CachedLenientBuyBoxLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientBuyBoxLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientBuyBoxLedgerQuery selects lenient buy box ledgers. Empty fields match all.
type LenientBuyBoxLedgerQuery struct {
	Name      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (l *LenientBuyBoxLedgerQuery) Matches(item *LenientBuyBoxLedger) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Amount < l.MinAmount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientBuyBoxLedgerQuery) Apply(items []*LenientBuyBoxLedger) []*LenientBuyBoxLedger {
	matched := collections.Filter(items, func(candidate *LenientBuyBoxLedger) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientBuyBoxLedgers(store LenientBuyBoxLedgerStore, query *LenientBuyBoxLedgerQuery) []*LenientBuyBoxLedger {
	return query.Apply(store.List())
}

// LenientBuyBoxLedgerFactor is one step of the lenient buy box ledger calculation.
type LenientBuyBoxLedgerFactor interface {
	Describe() string
	Adjust(item *LenientBuyBoxLedger, value float64) float64
}

type PercentLenientBuyBoxLedgerAdjuster struct {
	Percent float64
}

var _ LenientBuyBoxLedgerFactor = (*PercentLenientBuyBoxLedgerAdjuster)(nil)

func (p *PercentLenientBuyBoxLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientBuyBoxLedgerAdjuster) Adjust(item *LenientBuyBoxLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLenientBuyBoxLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientBuyBoxLedgerFactor = (*FlaggedLenientBuyBoxLedgerAdjuster)(nil)

func (f *FlaggedLenientBuyBoxLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientBuyBoxLedgerAdjuster) Adjust(item *LenientBuyBoxLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LenientBuyBoxLedgerAmountOffsetAdjuster struct {
	Weight float64
}

var _ LenientBuyBoxLedgerFactor = (*LenientBuyBoxLedgerAmountOffsetAdjuster)(nil)

func (l *LenientBuyBoxLedgerAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", l.Weight)
}

func (l *LenientBuyBoxLedgerAmountOffsetAdjuster) Adjust(item *LenientBuyBoxLedger, value float64) float64 {
	return value + item.Amount*l.Weight
}

type MinimumLenientBuyBoxLedgerAdjuster struct {
	Minimum float64
}

var _ LenientBuyBoxLedgerFactor = (*MinimumLenientBuyBoxLedgerAdjuster)(nil)

func (m *MinimumLenientBuyBoxLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientBuyBoxLedgerAdjuster) Adjust(item *LenientBuyBoxLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameLenientBuyBoxLedgerAdjuster struct {
	Factors map[string]float64
}

var _ LenientBuyBoxLedgerFactor = (*NameLenientBuyBoxLedgerAdjuster)(nil)

func (n *NameLenientBuyBoxLedgerAdjuster) Describe() string {
	return "by name"
}

func (n *NameLenientBuyBoxLedgerAdjuster) Adjust(item *LenientBuyBoxLedger, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLenientBuyBoxLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientBuyBoxLedgerFactor = (*TieredLenientBuyBoxLedgerAdjuster)(nil)

func (tlbbla *TieredLenientBuyBoxLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlbbla.Bounds))
}

func (tlbbla *TieredLenientBuyBoxLedgerAdjuster) Adjust(item *LenientBuyBoxLedger, value float64) float64 {
	for index := range len(tlbbla.Bounds) {
		if value <= tlbbla.Bounds[index] && index < len(tlbbla.Rates) {
			return value * tlbbla.Rates[index]
		}
	}
	return value
}

// LenientBuyBoxLedgerEngine runs the lenient buy box ledger steps in order and keeps a trace of each.
type LenientBuyBoxLedgerEngine struct {
	Steps   []LenientBuyBoxLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientBuyBoxLedgerEngine) Run(item *LenientBuyBoxLedger) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientBuyBoxLedgerEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientBuyBoxLedgerEngine) EvaluateAll(items []*LenientBuyBoxLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientBuyBoxLedgerEngine(flagsValue *flags.Registry) *LenientBuyBoxLedgerEngine {
	return &LenientBuyBoxLedgerEngine{
		Steps: []LenientBuyBoxLedgerFactor{
			&PercentLenientBuyBoxLedgerAdjuster{Percent: 5.2},
			&FlaggedLenientBuyBoxLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-buy-box-ledger-weighted",
				Percent: -4.2,
			},
			&LenientBuyBoxLedgerAmountOffsetAdjuster{Weight: 1.08},
			&MinimumLenientBuyBoxLedgerAdjuster{Minimum: 39.7},
			&NameLenientBuyBoxLedgerAdjuster{Factors: map[string]float64{"online": 1.0, "south": 1.34}},
			&TieredLenientBuyBoxLedgerAdjuster{Bounds: []float64{4311.0, 6617.0}, Rates: []float64{0.96, 0.94}},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 33406.1,
	}
}

// LenientBuyBoxLedgerReport totals of lenient buy box ledgers by name.
type LenientBuyBoxLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientBuyBoxLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientBuyBoxLedgerReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientBuyBoxLedgerReport(title string, items []*LenientBuyBoxLedger, clockValue clock.Clock) *LenientBuyBoxLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &LenientBuyBoxLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientBuyBoxLedgerWorkflow moves lenient buy box ledgers through their life cycle and keeps a journal of
// what it did.
type LenientBuyBoxLedgerWorkflow struct {
	Store     LenientBuyBoxLedgerStore
	Validator *LenientBuyBoxLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientBuyBoxLedgerEngine
}

func (l *LenientBuyBoxLedgerWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientBuyBoxLedgerWorkflow) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient buy box ledger %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientBuyBoxLedgerStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LenientBuyBoxLedgerWorkflow) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient buy box ledger %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientBuyBoxLedgerStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LenientBuyBoxLedgerWorkflow) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient buy box ledger %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientBuyBoxLedgerWorkflow) Sweep(cutoff int) int {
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

func NewLenientBuyBoxLedgerWorkflow(store LenientBuyBoxLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *LenientBuyBoxLedgerWorkflow {
	return &LenientBuyBoxLedgerWorkflow{
		Store:     store,
		Validator: DefaultLenientBuyBoxLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientBuyBoxLedgerEngine(flagsValue),
	}
}

// ClassifyLenientBuyBoxLedger names the band a lenient buy box ledger score falls in.
func ClassifyLenientBuyBoxLedger(score float64) string {
	if score < 1.3 {
		return "low"
	}
	if score < 34.4 {
		return "high"
	}
	if score < 39.0 {
		return "critical"
	}
	return "elevated"
}

func LenientBuyBoxLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeLenientBuyBoxLedger runs the default retry policy against a probe that succeeds late.
func ProbeLenientBuyBoxLedger() int {
	policy := retry.DefaultPolicy("lenient-buy-box-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
