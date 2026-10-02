package agreement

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

// AccrualSummaryStatus where a accrual summary is in its life cycle.
type AccrualSummaryStatus string

const (
	AccrualSummaryStatusRequested AccrualSummaryStatus = "requested"
	AccrualSummaryStatusGranted   AccrualSummaryStatus = "granted"
	AccrualSummaryStatusRevoked   AccrualSummaryStatus = "revoked"
	AccrualSummaryStatusExpired   AccrualSummaryStatus = "expired"
)

// AccrualSummary is one accrual summary, with what the planners need to act on it.
type AccrualSummary struct {
	Code     string
	Label    string
	Amount   float64
	Capacity int
	OwnerID  string
	Reviewer string
	Status   AccrualSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualSummary) IsTerminal() bool {
	switch a.Status {
	case AccrualSummaryStatusExpired:
		return true
	}
	return false
}

func (a *AccrualSummary) CanMoveTo(next AccrualSummaryStatus) bool {
	switch a.Status {
	case AccrualSummaryStatusRequested:
		switch next {
		case AccrualSummaryStatusExpired:
			return true
		}
		return false
	case AccrualSummaryStatusGranted:
		return next == AccrualSummaryStatusRevoked || next == AccrualSummaryStatusExpired
	case AccrualSummaryStatusRevoked:
		return next == AccrualSummaryStatusExpired
	}
	return false
}

func (a *AccrualSummary) MoveTo(next AccrualSummaryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual summary %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualSummary) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AccrualSummary) WeightedLoad() float64 {
	return math.Round((a.Amount+float64(a.Capacity))*100) / 100
}

func (a *AccrualSummary) Copy() *AccrualSummary {
	return &AccrualSummary{
		Code:     a.Code,
		Label:    a.Label,
		Amount:   a.Amount,
		Capacity: a.Capacity,
		OwnerID:  a.OwnerID,
		Reviewer: a.Reviewer,
		Status:   a.Status,
	}
}

func (a *AccrualSummary) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualSummary starts a accrual summary in status requested.
func NewAccrualSummary(code string, label string) *AccrualSummary {
	return &AccrualSummary{
		Code:     code,
		Label:    label,
		Amount:   0.0,
		Capacity: 0,
		OwnerID:  "",
		Reviewer: "",
		Status:   AccrualSummaryStatusRequested,
	}
}

// AccrualSummaryRule is a rule a accrual summary must pass. Check returns its problems, or none.
type AccrualSummaryRule interface {
	Check(item *AccrualSummary) []string
}

type AccrualSummaryOwnerIDLengthRule struct {
	MaxLength int
}

var _ AccrualSummaryRule = (*AccrualSummaryOwnerIDLengthRule)(nil)

func (a *AccrualSummaryOwnerIDLengthRule) Check(item *AccrualSummary) []string {
	size := len(item.OwnerID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualSummaryCodeLengthRule struct {
	MaxLength int
}

var _ AccrualSummaryRule = (*AccrualSummaryCodeLengthRule)(nil)

func (a *AccrualSummaryCodeLengthRule) Check(item *AccrualSummary) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualSummaryCapacityRangeRule struct {
	Min int
	Max int
}

var _ AccrualSummaryRule = (*AccrualSummaryCapacityRangeRule)(nil)

func (a *AccrualSummaryCapacityRangeRule) Check(item *AccrualSummary) []string {
	value := item.Capacity
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualSummaryRequiredCodeRule struct {
	Message string
}

var _ AccrualSummaryRule = (*AccrualSummaryRequiredCodeRule)(nil)

func (a *AccrualSummaryRequiredCodeRule) Check(item *AccrualSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualSummaryValidator runs every rule of a accrual summary.
type AccrualSummaryValidator struct {
	Rules []AccrualSummaryRule
}

func (a *AccrualSummaryValidator) Validate(item *AccrualSummary) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualSummaryValidator) RequireValid(item *AccrualSummary) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualSummaryValidator) ValidateAll(items []*AccrualSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualSummaryValidator() *AccrualSummaryValidator {
	return &AccrualSummaryValidator{
		Rules: []AccrualSummaryRule{
			&AccrualSummaryOwnerIDLengthRule{MaxLength: 86400},
			&AccrualSummaryCodeLengthRule{MaxLength: 255},
			&AccrualSummaryCapacityRangeRule{Min: 16, Max: 86400},
			&AccrualSummaryRequiredCodeRule{Message: "accrual summary needs an entry"},
		},
	}
}

// AccrualSummaryStore keeps accrual summaries by code.
type AccrualSummaryStore interface {
	Find(code string) (*AccrualSummary, bool)
	Save(item *AccrualSummary)
	Remove(code string) bool
	List() []*AccrualSummary
}

// MemoryAccrualSummaryStore keeps records in memory, in the order they were first saved.
type MemoryAccrualSummaryStore struct {
	Items map[string]*AccrualSummary
	Order []string
}

var _ AccrualSummaryStore = (*MemoryAccrualSummaryStore)(nil)

func (m *MemoryAccrualSummaryStore) Find(code string) (*AccrualSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualSummaryStore) Save(item *AccrualSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualSummaryStore) Remove(code string) bool {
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

func (m *MemoryAccrualSummaryStore) List() []*AccrualSummary {
	out := []*AccrualSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualSummaryStore() AccrualSummaryStore {
	return &MemoryAccrualSummaryStore{Items: map[string]*AccrualSummary{}, Order: []string{}}
}

// CachedAccrualSummaryStore serves reads from a short-lived cache in front of another store.
type CachedAccrualSummaryStore struct {
	Inner  AccrualSummaryStore
	Cache  *cache.TTLCache[*AccrualSummary]
	Hits   int
	Misses int
}

var _ AccrualSummaryStore = (*CachedAccrualSummaryStore)(nil)

func (c *CachedAccrualSummaryStore) Find(code string) (*AccrualSummary, bool) {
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

func (c *CachedAccrualSummaryStore) Save(item *AccrualSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualSummaryStore) List() []*AccrualSummary {
	return c.Inner.List()
}

func NewCachedAccrualSummaryStore(inner AccrualSummaryStore, ttl int, clockValue clock.Clock) AccrualSummaryStore {
	return &CachedAccrualSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualSummaryQuery selects accrual summaries. Empty fields match all.
type AccrualSummaryQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AccrualSummaryQuery) Matches(item *AccrualSummary) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualSummaryQuery) Apply(items []*AccrualSummary) []*AccrualSummary {
	matched := collections.Filter(items, func(candidate *AccrualSummary) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualSummaries(store AccrualSummaryStore, query *AccrualSummaryQuery) []*AccrualSummary {
	return query.Apply(store.List())
}

// AccrualSummaryAdjuster is one step of the accrual summary calculation.
type AccrualSummaryAdjuster interface {
	Describe() string
	Adjust(item *AccrualSummary, value float64) float64
}

type LabelAccrualSummaryAdjuster struct {
	Factors map[string]float64
}

var _ AccrualSummaryAdjuster = (*LabelAccrualSummaryAdjuster)(nil)

func (l *LabelAccrualSummaryAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAccrualSummaryAdjuster) Adjust(item *AccrualSummary, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAccrualSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualSummaryAdjuster = (*FlaggedAccrualSummaryAdjuster)(nil)

func (f *FlaggedAccrualSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualSummaryAdjuster) Adjust(item *AccrualSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type AccrualSummaryCapacityOffsetAdjuster struct {
	Weight float64
}

var _ AccrualSummaryAdjuster = (*AccrualSummaryCapacityOffsetAdjuster)(nil)

func (a *AccrualSummaryCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", a.Weight)
}

func (a *AccrualSummaryCapacityOffsetAdjuster) Adjust(item *AccrualSummary, value float64) float64 {
	return value + float64(item.Capacity)*a.Weight
}

type TieredAccrualSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualSummaryAdjuster = (*TieredAccrualSummaryAdjuster)(nil)

func (tasa *TieredAccrualSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAccrualSummaryAdjuster) Adjust(item *AccrualSummary, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

type PercentAccrualSummaryAdjuster struct {
	Percent float64
}

var _ AccrualSummaryAdjuster = (*PercentAccrualSummaryAdjuster)(nil)

func (p *PercentAccrualSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualSummaryAdjuster) Adjust(item *AccrualSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AccrualSummaryEngine runs the accrual summary steps in order and keeps a trace of each.
type AccrualSummaryEngine struct {
	Steps   []AccrualSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualSummaryEngine) Compute(item *AccrualSummary) float64 {
	current := item.WeightedLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualSummaryEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualSummaryEngine) EvaluateAll(items []*AccrualSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualSummaryEngine(flagsValue *flags.Registry) *AccrualSummaryEngine {
	return &AccrualSummaryEngine{
		Steps: []AccrualSummaryAdjuster{
			&LabelAccrualSummaryAdjuster{Factors: map[string]float64{"east": 0.7}},
			&FlaggedAccrualSummaryAdjuster{Flags: flagsValue, Flag: "accrual-summary-adaptive", Percent: -8.2},
			&AccrualSummaryCapacityOffsetAdjuster{Weight: 0.02},
			&TieredAccrualSummaryAdjuster{
				Bounds: []float64{796.0, 6077.0, 8218.0},
				Rates:  []float64{1.03, 1.04, 0.93},
			},
			&PercentAccrualSummaryAdjuster{Percent: 13.3},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 38705.8,
	}
}

// AccrualSummaryReport totals of accrual summaries by label.
type AccrualSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualSummaryReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualSummaryReport(title string, items []*AccrualSummary, clockValue clock.Clock) *AccrualSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &AccrualSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualSummaryCoordinator moves accrual summaries through their life cycle and keeps a journal of what it
// did.
type AccrualSummaryCoordinator struct {
	Store     AccrualSummaryStore
	Validator *AccrualSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualSummaryEngine
}

func (a *AccrualSummaryCoordinator) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualSummaryCoordinator) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual summary %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualSummaryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AccrualSummaryCoordinator) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual summary %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualSummaryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AccrualSummaryCoordinator) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual summary %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualSummaryCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAccrualSummaryCoordinator(store AccrualSummaryStore, clockValue clock.Clock, flagsValue *flags.Registry) *AccrualSummaryCoordinator {
	return &AccrualSummaryCoordinator{
		Store:     store,
		Validator: DefaultAccrualSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualSummaryEngine(flagsValue),
	}
}

// ProbeAccrualSummary runs the default retry policy against a probe that succeeds late.
func ProbeAccrualSummary() int {
	policy := retry.DefaultPolicy("accrual-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AccrualSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AccrualSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyAccrualSummary names the band a accrual summary score falls in.
func ClassifyAccrualSummary(score float64) string {
	if score < 30.1 {
		return "critical"
	}
	if score < 46.7 {
		return "high"
	}
	if score < 67.7 {
		return "medium"
	}
	return "ok"
}
