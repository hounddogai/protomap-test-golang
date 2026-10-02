package variance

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

// MarkdownLedgerStatus where a markdown ledger is in its life cycle.
type MarkdownLedgerStatus string

const (
	MarkdownLedgerStatusPlanned    MarkdownLedgerStatus = "planned"
	MarkdownLedgerStatusScheduled  MarkdownLedgerStatus = "scheduled"
	MarkdownLedgerStatusInProgress MarkdownLedgerStatus = "in_progress"
	MarkdownLedgerStatusCompleted  MarkdownLedgerStatus = "completed"
	MarkdownLedgerStatusCancelled  MarkdownLedgerStatus = "cancelled"
)

// MarkdownLedger is one markdown ledger, with what the planners need to act on it.
type MarkdownLedger struct {
	Code       string
	Label      string
	MarginRate float64
	Capacity   int
	Channel    string
	Status     MarkdownLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownLedger) IsTerminal() bool {
	switch m.Status {
	case MarkdownLedgerStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownLedger) CanMoveTo(next MarkdownLedgerStatus) bool {
	switch m.Status {
	case MarkdownLedgerStatusPlanned:
		return next == MarkdownLedgerStatusCompleted
	case MarkdownLedgerStatusScheduled:
		return next == MarkdownLedgerStatusInProgress || next == MarkdownLedgerStatusCancelled
	case MarkdownLedgerStatusInProgress:
		return next == MarkdownLedgerStatusCancelled
	case MarkdownLedgerStatusCompleted:
		switch next {
		case MarkdownLedgerStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownLedger) MoveTo(next MarkdownLedgerStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown ledger %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "markdown ledger", m.Code)
}

func (m *MarkdownLedger) WeightedLoad() float64 {
	return math.Round(m.MarginRate*float64(m.Capacity)*100) / 100
}

func (m *MarkdownLedger) Copy() *MarkdownLedger {
	return &MarkdownLedger{
		Code:       m.Code,
		Label:      m.Label,
		MarginRate: m.MarginRate,
		Capacity:   m.Capacity,
		Channel:    m.Channel,
		Status:     m.Status,
	}
}

func (m *MarkdownLedger) GroupKey() string {
	return text.Normalize(m.Channel)
}

// NewMarkdownLedger starts a markdown ledger in status planned.
func NewMarkdownLedger(code string, label string) *MarkdownLedger {
	return &MarkdownLedger{
		Code:       code,
		Label:      label,
		MarginRate: 0.0,
		Capacity:   0,
		Channel:    "",
		Status:     MarkdownLedgerStatusPlanned,
	}
}

// MarkdownLedgerRule is a rule a markdown ledger must pass. Check returns its problems, or none.
type MarkdownLedgerRule interface {
	Check(item *MarkdownLedger) []string
}

type MarkdownLedgerMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownLedgerRule = (*MarkdownLedgerMarginRateRangeRule)(nil)

func (m *MarkdownLedgerMarginRateRangeRule) Check(item *MarkdownLedger) []string {
	value := item.MarginRate
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownLedgerAllowedChannelRule struct {
	Allowed []string
}

var _ MarkdownLedgerRule = (*MarkdownLedgerAllowedChannelRule)(nil)

func (m *MarkdownLedgerAllowedChannelRule) Check(item *MarkdownLedger) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is stale", item.Channel)}
	}
	return []string{}
}

type MarkdownLedgerCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownLedgerRule = (*MarkdownLedgerCodeLengthRule)(nil)

func (m *MarkdownLedgerCodeLengthRule) Check(item *MarkdownLedger) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownLedgerRequiredCodeRule struct {
	Message string
}

var _ MarkdownLedgerRule = (*MarkdownLedgerRequiredCodeRule)(nil)

func (m *MarkdownLedgerRequiredCodeRule) Check(item *MarkdownLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownLedgerCodePrefixRule struct {
	Prefix string
}

var _ MarkdownLedgerRule = (*MarkdownLedgerCodePrefixRule)(nil)

func (m *MarkdownLedgerCodePrefixRule) Check(item *MarkdownLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownLedgerChannelLengthRule struct {
	MaxLength int
}

var _ MarkdownLedgerRule = (*MarkdownLedgerChannelLengthRule)(nil)

func (m *MarkdownLedgerChannelLengthRule) Check(item *MarkdownLedger) []string {
	size := len(item.Channel)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownLedgerValidator runs every rule of a markdown ledger.
type MarkdownLedgerValidator struct {
	Rules []MarkdownLedgerRule
}

func (m *MarkdownLedgerValidator) Validate(item *MarkdownLedger) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownLedgerValidator) RequireValid(item *MarkdownLedger) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownLedgerValidator) ValidateAll(items []*MarkdownLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownLedgerValidator() *MarkdownLedgerValidator {
	return &MarkdownLedgerValidator{
		Rules: []MarkdownLedgerRule{
			&MarkdownLedgerMarginRateRangeRule{Min: 7.0, Max: 3382.6},
			&MarkdownLedgerAllowedChannelRule{Allowed: []string{"strict", "adaptive"}},
			&MarkdownLedgerCodeLengthRule{MaxLength: 80},
			&MarkdownLedgerRequiredCodeRule{Message: "markdown ledger needs a value"},
			&MarkdownLedgerCodePrefixRule{Prefix: "OPS"},
			&MarkdownLedgerChannelLengthRule{MaxLength: 3600},
		},
	}
}

// MarkdownLedgerStore keeps markdown ledgers by code.
type MarkdownLedgerStore interface {
	Find(code string) (*MarkdownLedger, bool)
	Save(item *MarkdownLedger)
	Remove(code string) bool
	List() []*MarkdownLedger
}

// MemoryMarkdownLedgerStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownLedgerStore struct {
	Items map[string]*MarkdownLedger
	Order []string
}

var _ MarkdownLedgerStore = (*MemoryMarkdownLedgerStore)(nil)

func (m *MemoryMarkdownLedgerStore) Find(code string) (*MarkdownLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownLedgerStore) Save(item *MarkdownLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownLedgerStore) Remove(code string) bool {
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

func (m *MemoryMarkdownLedgerStore) List() []*MarkdownLedger {
	out := []*MarkdownLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownLedgerStore() MarkdownLedgerStore {
	return &MemoryMarkdownLedgerStore{Items: map[string]*MarkdownLedger{}, Order: []string{}}
}

// CachedMarkdownLedgerStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownLedgerStore struct {
	Inner  MarkdownLedgerStore
	Cache  *cache.TTLCache[*MarkdownLedger]
	Hits   int
	Misses int
}

var _ MarkdownLedgerStore = (*CachedMarkdownLedgerStore)(nil)

func (c *CachedMarkdownLedgerStore) Find(code string) (*MarkdownLedger, bool) {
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

func (c *CachedMarkdownLedgerStore) Save(item *MarkdownLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownLedgerStore) List() []*MarkdownLedger {
	return c.Inner.List()
}

func NewCachedMarkdownLedgerStore(inner MarkdownLedgerStore, ttl int, clockValue clock.Clock) MarkdownLedgerStore {
	return &CachedMarkdownLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownLedgerQuery selects markdown ledgers. Empty fields match all.
type MarkdownLedgerQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (m *MarkdownLedgerQuery) Matches(item *MarkdownLedger) bool {
	if m.Channel != "" && text.Normalize(item.Channel) != text.Normalize(m.Channel) {
		return false
	}
	if item.MarginRate < m.MinMarginRate {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownLedgerQuery) Apply(items []*MarkdownLedger) []*MarkdownLedger {
	matched := collections.Filter(items, func(candidate *MarkdownLedger) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownLedgers(store MarkdownLedgerStore, query *MarkdownLedgerQuery) []*MarkdownLedger {
	return query.Apply(store.List())
}

// MarkdownLedgerAdjuster is one step of the markdown ledger calculation.
type MarkdownLedgerAdjuster interface {
	Describe() string
	Adjust(item *MarkdownLedger, value float64) float64
}

type RoundingMarkdownLedgerAdjuster struct {
	Step float64
}

var _ MarkdownLedgerAdjuster = (*RoundingMarkdownLedgerAdjuster)(nil)

func (r *RoundingMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownLedgerAdjuster) Adjust(item *MarkdownLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedMarkdownLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownLedgerAdjuster = (*FlaggedMarkdownLedgerAdjuster)(nil)

func (f *FlaggedMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownLedgerAdjuster) Adjust(item *MarkdownLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelMarkdownLedgerAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownLedgerAdjuster = (*ChannelMarkdownLedgerAdjuster)(nil)

func (c *ChannelMarkdownLedgerAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelMarkdownLedgerAdjuster) Adjust(item *MarkdownLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumMarkdownLedgerAdjuster struct {
	Minimum float64
}

var _ MarkdownLedgerAdjuster = (*MinimumMarkdownLedgerAdjuster)(nil)

func (m *MinimumMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownLedgerAdjuster) Adjust(item *MarkdownLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// MarkdownLedgerEngine runs the markdown ledger steps in order and keeps a trace of each.
type MarkdownLedgerEngine struct {
	Steps   []MarkdownLedgerAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownLedgerEngine) Run(item *MarkdownLedger) float64 {
	current := item.WeightedLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownLedgerEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownLedgerEngine) EvaluateAll(items []*MarkdownLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownLedgerEngine(flagsValue *flags.Registry) *MarkdownLedgerEngine {
	return &MarkdownLedgerEngine{
		Steps: []MarkdownLedgerAdjuster{
			&RoundingMarkdownLedgerAdjuster{Step: 1.0},
			&FlaggedMarkdownLedgerAdjuster{Flags: flagsValue, Flag: "markdown-ledger-batched", Percent: 4.1},
			&ChannelMarkdownLedgerAdjuster{Factors: map[string]float64{"west": 0.71, "south": 1.13}},
			&MinimumMarkdownLedgerAdjuster{Minimum: 21.3},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 2380.3,
	}
}

// MarkdownLedgerReport totals of markdown ledgers by channel.
type MarkdownLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownLedgerReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownLedgerReport(title string, items []*MarkdownLedger, clockValue clock.Clock) *MarkdownLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &MarkdownLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownLedgerWorkflow moves markdown ledgers through their life cycle and keeps a journal of what it did.
type MarkdownLedgerWorkflow struct {
	Store     MarkdownLedgerStore
	Validator *MarkdownLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownLedgerEngine
}

func (m *MarkdownLedgerWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownLedgerWorkflow) Open(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown ledger %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownLedgerStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *MarkdownLedgerWorkflow) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown ledger %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownLedgerStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *MarkdownLedgerWorkflow) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown ledger %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownLedgerWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownLedgerWorkflow(store MarkdownLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownLedgerWorkflow {
	return &MarkdownLedgerWorkflow{
		Store:     store,
		Validator: DefaultMarkdownLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownLedgerEngine(flagsValue),
	}
}

func MarkdownLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MarkdownLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeMarkdownLedger runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownLedger() int {
	policy := retry.DefaultPolicy("markdown-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
