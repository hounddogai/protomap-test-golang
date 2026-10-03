// Package ledger holds the payout hold ledger records of marketplace's payout hold work, and the rules,
// stores, and calculations around them.
package ledger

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

// PayoutHoldLedgerStatus where a payout hold ledger is in its life cycle.
type PayoutHoldLedgerStatus string

const (
	PayoutHoldLedgerStatusPlanned    PayoutHoldLedgerStatus = "planned"
	PayoutHoldLedgerStatusScheduled  PayoutHoldLedgerStatus = "scheduled"
	PayoutHoldLedgerStatusInProgress PayoutHoldLedgerStatus = "in_progress"
	PayoutHoldLedgerStatusCompleted  PayoutHoldLedgerStatus = "completed"
	PayoutHoldLedgerStatusCancelled  PayoutHoldLedgerStatus = "cancelled"
)

// PayoutHoldLedger is the record of a payout hold ledger and its current status.
type PayoutHoldLedger struct {
	Code         string
	Label        string
	StartsAt     int
	EndsAt       int
	Score        float64
	Sequence     int
	Phone        string
	Attempts     int
	ReorderPoint int
	DiscountRate float64
	Status       PayoutHoldLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldLedger) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldLedgerStatusCancelled:
		return true
	}
	return false
}

func (p *PayoutHoldLedger) CanMoveTo(next PayoutHoldLedgerStatus) bool {
	switch p.Status {
	case PayoutHoldLedgerStatusPlanned:
		return next == PayoutHoldLedgerStatusScheduled || next == PayoutHoldLedgerStatusCancelled
	case PayoutHoldLedgerStatusScheduled:
		return next == PayoutHoldLedgerStatusCompleted || next == PayoutHoldLedgerStatusCancelled
	case PayoutHoldLedgerStatusInProgress:
		switch next {
		case PayoutHoldLedgerStatusCompleted, PayoutHoldLedgerStatusCancelled:
			return true
		}
		return false
	case PayoutHoldLedgerStatusCompleted:
		switch next {
		case PayoutHoldLedgerStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldLedger) MoveTo(next PayoutHoldLedgerStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold ledger %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "payout hold ledger", p.Code)
}

func (p *PayoutHoldLedger) WeightedTotal() float64 {
	return math.Round(p.DiscountRate*float64(p.Attempts)*100) / 100
}

func (p *PayoutHoldLedger) Copy() *PayoutHoldLedger {
	return &PayoutHoldLedger{
		Code:         p.Code,
		Label:        p.Label,
		StartsAt:     p.StartsAt,
		EndsAt:       p.EndsAt,
		Score:        p.Score,
		Sequence:     p.Sequence,
		Phone:        p.Phone,
		Attempts:     p.Attempts,
		ReorderPoint: p.ReorderPoint,
		DiscountRate: p.DiscountRate,
		Status:       p.Status,
	}
}

func (p *PayoutHoldLedger) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldLedger starts a payout hold ledger in status planned.
func NewPayoutHoldLedger(code string, label string) *PayoutHoldLedger {
	return &PayoutHoldLedger{
		Code:         code,
		Label:        label,
		StartsAt:     0,
		EndsAt:       0,
		Score:        0.0,
		Sequence:     0,
		Phone:        "",
		Attempts:     0,
		ReorderPoint: 0,
		DiscountRate: 0.0,
		Status:       PayoutHoldLedgerStatusPlanned,
	}
}

// PayoutHoldLedgerRule is a rule a payout hold ledger must pass. Check returns its problems, or none.
type PayoutHoldLedgerRule interface {
	Check(item *PayoutHoldLedger) []string
}

type PayoutHoldLedgerRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldLedgerRule = (*PayoutHoldLedgerRequiredCodeRule)(nil)

func (p *PayoutHoldLedgerRequiredCodeRule) Check(item *PayoutHoldLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldLedgerStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldLedgerRule = (*PayoutHoldLedgerStartsAtRangeRule)(nil)

func (p *PayoutHoldLedgerStartsAtRangeRule) Check(item *PayoutHoldLedger) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldLedgerLabelLengthRule struct {
	MaxLength int
}

var _ PayoutHoldLedgerRule = (*PayoutHoldLedgerLabelLengthRule)(nil)

func (p *PayoutHoldLedgerLabelLengthRule) Check(item *PayoutHoldLedger) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldLedgerWindowRule struct {
	MaxSpan int
}

var _ PayoutHoldLedgerRule = (*PayoutHoldLedgerWindowRule)(nil)

func (p *PayoutHoldLedgerWindowRule) Check(item *PayoutHoldLedger) []string {
	if item.StartsAt > item.EndsAt {
		return []string{"starts at is after ends at"}
	}
	if p.MaxSpan > 0 && item.EndsAt-item.StartsAt > p.MaxSpan {
		return []string{fmt.Sprintf("spans more than %v seconds", p.MaxSpan)}
	}
	return []string{}
}

type PayoutHoldLedgerCodePrefixRule struct {
	Prefix string
}

var _ PayoutHoldLedgerRule = (*PayoutHoldLedgerCodePrefixRule)(nil)

func (p *PayoutHoldLedgerCodePrefixRule) Check(item *PayoutHoldLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PayoutHoldLedgerValidator runs every rule of a payout hold ledger.
type PayoutHoldLedgerValidator struct {
	Rules []PayoutHoldLedgerRule
}

func (p *PayoutHoldLedgerValidator) Validate(item *PayoutHoldLedger) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldLedgerValidator) RequireValid(item *PayoutHoldLedger) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldLedgerValidator) ValidateAll(items []*PayoutHoldLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldLedgerValidator() *PayoutHoldLedgerValidator {
	return &PayoutHoldLedgerValidator{
		Rules: []PayoutHoldLedgerRule{
			&PayoutHoldLedgerRequiredCodeRule{Message: "payout hold ledger needs a value"},
			&PayoutHoldLedgerStartsAtRangeRule{Min: 64, Max: 255},
			&PayoutHoldLedgerLabelLengthRule{MaxLength: 32},
			&PayoutHoldLedgerWindowRule{MaxSpan: 80},
			&PayoutHoldLedgerCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// PayoutHoldLedgerStore keeps payout hold ledgers by code.
type PayoutHoldLedgerStore interface {
	Find(code string) (*PayoutHoldLedger, bool)
	Save(item *PayoutHoldLedger)
	Remove(code string) bool
	List() []*PayoutHoldLedger
}

// MemoryPayoutHoldLedgerStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldLedgerStore struct {
	Items map[string]*PayoutHoldLedger
	Order []string
}

var _ PayoutHoldLedgerStore = (*MemoryPayoutHoldLedgerStore)(nil)

func (m *MemoryPayoutHoldLedgerStore) Find(code string) (*PayoutHoldLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldLedgerStore) Save(item *PayoutHoldLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldLedgerStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldLedgerStore) List() []*PayoutHoldLedger {
	out := []*PayoutHoldLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldLedgerStore() PayoutHoldLedgerStore {
	return &MemoryPayoutHoldLedgerStore{Items: map[string]*PayoutHoldLedger{}, Order: []string{}}
}

// CachedPayoutHoldLedgerStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldLedgerStore struct {
	Inner  PayoutHoldLedgerStore
	Cache  *cache.TTLCache[*PayoutHoldLedger]
	Hits   int
	Misses int
}

var _ PayoutHoldLedgerStore = (*CachedPayoutHoldLedgerStore)(nil)

func (c *CachedPayoutHoldLedgerStore) Find(code string) (*PayoutHoldLedger, bool) {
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

func (c *CachedPayoutHoldLedgerStore) Save(item *PayoutHoldLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldLedgerStore) List() []*PayoutHoldLedger {
	return c.Inner.List()
}

func NewCachedPayoutHoldLedgerStore(inner PayoutHoldLedgerStore, ttl int, clockValue clock.Clock) PayoutHoldLedgerStore {
	return &CachedPayoutHoldLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldLedgerQuery selects payout hold ledgers. Empty fields match all.
type PayoutHoldLedgerQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PayoutHoldLedgerQuery) Matches(item *PayoutHoldLedger) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.StartsAt < p.MinStartsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldLedgerQuery) Apply(items []*PayoutHoldLedger) []*PayoutHoldLedger {
	matched := collections.Filter(items, func(candidate *PayoutHoldLedger) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldLedgers(store PayoutHoldLedgerStore, query *PayoutHoldLedgerQuery) []*PayoutHoldLedger {
	return query.Apply(store.List())
}

// PayoutHoldLedgerAdjuster is one step of the payout hold ledger calculation.
type PayoutHoldLedgerAdjuster interface {
	Describe() string
	Adjust(item *PayoutHoldLedger, value float64) float64
}

type MinimumPayoutHoldLedgerAdjuster struct {
	Minimum float64
}

var _ PayoutHoldLedgerAdjuster = (*MinimumPayoutHoldLedgerAdjuster)(nil)

func (m *MinimumPayoutHoldLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldLedgerAdjuster) Adjust(item *PayoutHoldLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPayoutHoldLedgerAdjuster struct {
	Percent float64
}

var _ PayoutHoldLedgerAdjuster = (*PercentPayoutHoldLedgerAdjuster)(nil)

func (p *PercentPayoutHoldLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPayoutHoldLedgerAdjuster) Adjust(item *PayoutHoldLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPayoutHoldLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldLedgerAdjuster = (*TieredPayoutHoldLedgerAdjuster)(nil)

func (tphla *TieredPayoutHoldLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphla.Bounds))
}

func (tphla *TieredPayoutHoldLedgerAdjuster) Adjust(item *PayoutHoldLedger, value float64) float64 {
	for index := range len(tphla.Bounds) {
		if value <= tphla.Bounds[index] && index < len(tphla.Rates) {
			return value * tphla.Rates[index]
		}
	}
	return value
}

type CapPayoutHoldLedgerAdjuster struct {
	Cap float64
}

var _ PayoutHoldLedgerAdjuster = (*CapPayoutHoldLedgerAdjuster)(nil)

func (c *CapPayoutHoldLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPayoutHoldLedgerAdjuster) Adjust(item *PayoutHoldLedger, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPayoutHoldLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldLedgerAdjuster = (*FlaggedPayoutHoldLedgerAdjuster)(nil)

func (f *FlaggedPayoutHoldLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldLedgerAdjuster) Adjust(item *PayoutHoldLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PayoutHoldLedgerEngine runs the payout hold ledger steps in order and keeps a trace of each.
type PayoutHoldLedgerEngine struct {
	Steps   []PayoutHoldLedgerAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldLedgerEngine) Price(item *PayoutHoldLedger) float64 {
	current := item.WeightedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldLedgerEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldLedgerEngine) EvaluateAll(items []*PayoutHoldLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPayoutHoldLedgerEngine(flagsValue *flags.Registry) *PayoutHoldLedgerEngine {
	return &PayoutHoldLedgerEngine{
		Steps: []PayoutHoldLedgerAdjuster{
			&MinimumPayoutHoldLedgerAdjuster{Minimum: 37.3},
			&PercentPayoutHoldLedgerAdjuster{Percent: 4.9},
			&TieredPayoutHoldLedgerAdjuster{
				Bounds: []float64{181.0, 3112.0, 5873.0, 6035.0},
				Rates:  []float64{0.83, 0.86, 1.06, 1.1},
			},
			&CapPayoutHoldLedgerAdjuster{Cap: 35644.0},
			&FlaggedPayoutHoldLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "payout-hold-ledger-capped",
				Percent: -10.0,
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 2209.4,
	}
}

// PayoutHoldLedgerView how screens and exports show a payout hold ledger.
type PayoutHoldLedgerView struct {
	Code         string
	LabelText    string
	StartsAt     string
	EndsAtText   string
	Score        string
	SequenceText string
	PhoneText    string
	Attempts     string
	ReorderPoint string
	DiscountRate string
	StatusLabel  string
}

func ToPayoutHoldLedgerView(item *PayoutHoldLedger) *PayoutHoldLedgerView {
	return &PayoutHoldLedgerView{
		Code:         item.Code,
		LabelText:    item.Label,
		StartsAt:     strconv.Itoa(item.StartsAt),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		SequenceText: strconv.Itoa(item.Sequence),
		PhoneText:    text.Truncate(item.Phone, 80),
		Attempts:     strconv.Itoa(item.Attempts),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldLedgerViews(items []*PayoutHoldLedger) []*PayoutHoldLedgerView {
	views := []*PayoutHoldLedgerView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldLedgerView(item))
	}
	return views
}

func SumPayoutHoldLedgerView(view *PayoutHoldLedgerView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedEndsAt) + parsedScore, nil
}

// PayoutHoldLedgerReport totals of payout hold ledgers by label.
type PayoutHoldLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldLedgerReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPayoutHoldLedgerReport(title string, items []*PayoutHoldLedger, clockValue clock.Clock) *PayoutHoldLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &PayoutHoldLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PayoutHoldLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbePayoutHoldLedger runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldLedger() int {
	policy := retry.DefaultPolicy("payout-hold-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePayoutHoldLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PayoutHoldLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
