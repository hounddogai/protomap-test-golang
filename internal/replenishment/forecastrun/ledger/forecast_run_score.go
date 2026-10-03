package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunScoreStatus where a forecast run score is in its life cycle.
type ForecastRunScoreStatus string

const (
	ForecastRunScoreStatusPlanned    ForecastRunScoreStatus = "planned"
	ForecastRunScoreStatusScheduled  ForecastRunScoreStatus = "scheduled"
	ForecastRunScoreStatusInProgress ForecastRunScoreStatus = "in_progress"
	ForecastRunScoreStatusCompleted  ForecastRunScoreStatus = "completed"
	ForecastRunScoreStatusCancelled  ForecastRunScoreStatus = "cancelled"
)

// ForecastRunScore is a forecast run score. Its code is unique within a tenant.
type ForecastRunScore struct {
	Code     string
	Name     string
	Priority int
	StoreID  string
	VendorID string
	Status   ForecastRunScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunScore) IsTerminal() bool {
	switch f.Status {
	case ForecastRunScoreStatusCancelled:
		return true
	}
	return false
}

func (f *ForecastRunScore) CanMoveTo(next ForecastRunScoreStatus) bool {
	switch f.Status {
	case ForecastRunScoreStatusPlanned:
		return next == ForecastRunScoreStatusScheduled || next == ForecastRunScoreStatusCancelled
	case ForecastRunScoreStatusScheduled:
		switch next {
		case ForecastRunScoreStatusInProgress:
			return true
		}
		return false
	case ForecastRunScoreStatusInProgress:
		switch next {
		case ForecastRunScoreStatusCompleted, ForecastRunScoreStatusCancelled:
			return true
		}
		return false
	case ForecastRunScoreStatusCompleted:
		return next == ForecastRunScoreStatusCancelled
	}
	return false
}

func (f *ForecastRunScore) MoveTo(next ForecastRunScoreStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run score %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunScore) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *ForecastRunScore) MeasuredValue() float64 {
	return float64(f.Priority)
}

func (f *ForecastRunScore) Copy() *ForecastRunScore {
	return &ForecastRunScore{
		Code:     f.Code,
		Name:     f.Name,
		Priority: f.Priority,
		StoreID:  f.StoreID,
		VendorID: f.VendorID,
		Status:   f.Status,
	}
}

func (f *ForecastRunScore) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewForecastRunScore starts a forecast run score in status planned.
func NewForecastRunScore(code string, name string) *ForecastRunScore {
	return &ForecastRunScore{
		Code:     code,
		Name:     name,
		Priority: 0,
		StoreID:  "",
		VendorID: "",
		Status:   ForecastRunScoreStatusPlanned,
	}
}

// ForecastRunScoreRule is a rule a forecast run score must pass. Check returns its problems, or none.
type ForecastRunScoreRule interface {
	Check(item *ForecastRunScore) []string
}

type ForecastRunScoreCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunScoreRule = (*ForecastRunScoreCodePrefixRule)(nil)

func (f *ForecastRunScoreCodePrefixRule) Check(item *ForecastRunScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunScoreStoreIDLengthRule struct {
	MaxLength int
}

var _ ForecastRunScoreRule = (*ForecastRunScoreStoreIDLengthRule)(nil)

func (f *ForecastRunScoreStoreIDLengthRule) Check(item *ForecastRunScore) []string {
	size := len(item.StoreID)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunScoreRequiredNameRule struct {
	Message string
}

var _ ForecastRunScoreRule = (*ForecastRunScoreRequiredNameRule)(nil)

func (f *ForecastRunScoreRequiredNameRule) Check(item *ForecastRunScore) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunScoreRequiredVendorIDRule struct {
	Message string
}

var _ ForecastRunScoreRule = (*ForecastRunScoreRequiredVendorIDRule)(nil)

func (f *ForecastRunScoreRequiredVendorIDRule) Check(item *ForecastRunScore) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// ForecastRunScoreValidator runs every rule of a forecast run score.
type ForecastRunScoreValidator struct {
	Rules []ForecastRunScoreRule
}

func (f *ForecastRunScoreValidator) Validate(item *ForecastRunScore) []string {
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

func (f *ForecastRunScoreValidator) RequireValid(item *ForecastRunScore) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunScoreValidator) ValidateAll(items []*ForecastRunScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunScoreValidator() *ForecastRunScoreValidator {
	return &ForecastRunScoreValidator{
		Rules: []ForecastRunScoreRule{
			&ForecastRunScoreCodePrefixRule{Prefix: "X"},
			&ForecastRunScoreStoreIDLengthRule{MaxLength: 120},
			&ForecastRunScoreRequiredNameRule{Message: "forecast run score needs a value"},
			&ForecastRunScoreRequiredVendorIDRule{Message: "forecast run score needs a value"},
		},
	}
}

// ForecastRunScoreStore keeps forecast run scores by code.
type ForecastRunScoreStore interface {
	Find(code string) (*ForecastRunScore, bool)
	Save(item *ForecastRunScore)
	Remove(code string) bool
	List() []*ForecastRunScore
}

// MemoryForecastRunScoreStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunScoreStore struct {
	Items map[string]*ForecastRunScore
	Order []string
}

var _ ForecastRunScoreStore = (*MemoryForecastRunScoreStore)(nil)

func (m *MemoryForecastRunScoreStore) Find(code string) (*ForecastRunScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunScoreStore) Save(item *ForecastRunScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunScoreStore) Remove(code string) bool {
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

func (m *MemoryForecastRunScoreStore) List() []*ForecastRunScore {
	out := []*ForecastRunScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunScoreStore() ForecastRunScoreStore {
	return &MemoryForecastRunScoreStore{Items: map[string]*ForecastRunScore{}, Order: []string{}}
}

// CachedForecastRunScoreStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunScoreStore struct {
	Inner  ForecastRunScoreStore
	Cache  *cache.TTLCache[*ForecastRunScore]
	Hits   int
	Misses int
}

var _ ForecastRunScoreStore = (*CachedForecastRunScoreStore)(nil)

func (c *CachedForecastRunScoreStore) Find(code string) (*ForecastRunScore, bool) {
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

func (c *CachedForecastRunScoreStore) Save(item *ForecastRunScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunScoreStore) List() []*ForecastRunScore {
	return c.Inner.List()
}

func NewCachedForecastRunScoreStore(inner ForecastRunScoreStore, ttl int, clockValue clock.Clock) ForecastRunScoreStore {
	return &CachedForecastRunScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunScoreQuery selects forecast run scores. Empty fields match all.
type ForecastRunScoreQuery struct {
	Name        string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunScoreQuery) Matches(item *ForecastRunScore) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Priority < f.MinPriority {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunScoreQuery) Apply(items []*ForecastRunScore) []*ForecastRunScore {
	matched := collections.Filter(items, func(candidate *ForecastRunScore) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunScores(store ForecastRunScoreStore, query *ForecastRunScoreQuery) []*ForecastRunScore {
	return query.Apply(store.List())
}

// ForecastRunScoreAdjuster is one step of the forecast run score calculation.
type ForecastRunScoreAdjuster interface {
	Describe() string
	Adjust(item *ForecastRunScore, value float64) float64
}

type NameForecastRunScoreAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunScoreAdjuster = (*NameForecastRunScoreAdjuster)(nil)

func (n *NameForecastRunScoreAdjuster) Describe() string {
	return "by name"
}

func (n *NameForecastRunScoreAdjuster) Adjust(item *ForecastRunScore, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ForecastRunScorePriorityOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunScoreAdjuster = (*ForecastRunScorePriorityOffsetAdjuster)(nil)

func (f *ForecastRunScorePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", f.Weight)
}

func (f *ForecastRunScorePriorityOffsetAdjuster) Adjust(item *ForecastRunScore, value float64) float64 {
	return value + float64(item.Priority)*f.Weight
}

type PercentForecastRunScoreAdjuster struct {
	Percent float64
}

var _ ForecastRunScoreAdjuster = (*PercentForecastRunScoreAdjuster)(nil)

func (p *PercentForecastRunScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunScoreAdjuster) Adjust(item *ForecastRunScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredForecastRunScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ForecastRunScoreAdjuster = (*TieredForecastRunScoreAdjuster)(nil)

func (tfrsa *TieredForecastRunScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfrsa.Bounds))
}

func (tfrsa *TieredForecastRunScoreAdjuster) Adjust(item *ForecastRunScore, value float64) float64 {
	for index := range len(tfrsa.Bounds) {
		if value <= tfrsa.Bounds[index] && index < len(tfrsa.Rates) {
			return value * tfrsa.Rates[index]
		}
	}
	return value
}

type MinimumForecastRunScoreAdjuster struct {
	Minimum float64
}

var _ ForecastRunScoreAdjuster = (*MinimumForecastRunScoreAdjuster)(nil)

func (m *MinimumForecastRunScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunScoreAdjuster) Adjust(item *ForecastRunScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ForecastRunScoreEngine runs the forecast run score steps in order and keeps a trace of each.
type ForecastRunScoreEngine struct {
	Steps   []ForecastRunScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunScoreEngine) Run(item *ForecastRunScore) float64 {
	current := item.MeasuredValue()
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

func (f *ForecastRunScoreEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunScoreEngine) EvaluateAll(items []*ForecastRunScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultForecastRunScoreEngine() *ForecastRunScoreEngine {
	return &ForecastRunScoreEngine{
		Steps: []ForecastRunScoreAdjuster{
			&NameForecastRunScoreAdjuster{Factors: map[string]float64{"central": 1.36}},
			&ForecastRunScorePriorityOffsetAdjuster{Weight: 0.57},
			&PercentForecastRunScoreAdjuster{Percent: -19.3},
			&TieredForecastRunScoreAdjuster{
				Bounds: []float64{2613.0, 4771.0, 8928.0},
				Rates:  []float64{0.89, 0.99, 1.11},
			},
			&MinimumForecastRunScoreAdjuster{Minimum: 37.5},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 16791.9,
	}
}

// ForecastRunScoreReport totals of forecast run scores by name.
type ForecastRunScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunScoreReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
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

func BuildForecastRunScoreReport(title string, items []*ForecastRunScore, clockValue clock.Clock) *ForecastRunScoreReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunScore) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ForecastRunScoreManager moves forecast run scores through their life cycle and keeps a journal of what it
// did.
type ForecastRunScoreManager struct {
	Store     ForecastRunScoreStore
	Validator *ForecastRunScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ForecastRunScoreEngine
}

func (f *ForecastRunScoreManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunScoreManager) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run score %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunScoreStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *ForecastRunScoreManager) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run score %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunScoreStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *ForecastRunScoreManager) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("forecast run score %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *ForecastRunScoreManager) Sweep(cutoff int) int {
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

func NewForecastRunScoreManager(store ForecastRunScoreStore, clockValue clock.Clock) *ForecastRunScoreManager {
	return &ForecastRunScoreManager{
		Store:     store,
		Validator: DefaultForecastRunScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultForecastRunScoreEngine(),
	}
}

func ForecastRunScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeForecastRunScore runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunScore() int {
	policy := retry.DefaultPolicy("forecast-run-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ForecastRunScoreBudgetFit counts how many amounts fit in a budget of 42386.0, in order.
func ForecastRunScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42386.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ForecastRunScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
