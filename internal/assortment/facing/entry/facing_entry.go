// Package entry holds the facing entry records of assortment's facing work, and the rules, stores, and
// calculations around them.
package entry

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

// FacingEntryStatus where a facing entry is in its life cycle.
type FacingEntryStatus string

const (
	FacingEntryStatusPlanned    FacingEntryStatus = "planned"
	FacingEntryStatusScheduled  FacingEntryStatus = "scheduled"
	FacingEntryStatusInProgress FacingEntryStatus = "in_progress"
	FacingEntryStatusCompleted  FacingEntryStatus = "completed"
	FacingEntryStatusCancelled  FacingEntryStatus = "cancelled"
)

// FacingEntry is a facing entry as the facing team keeps it.
type FacingEntry struct {
	Code            string
	Name            string
	StartsAt        int
	Attempts        int
	PackSize        int
	DurationMinutes int
	Sequence        int
	Status          FacingEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingEntry) IsTerminal() bool {
	switch f.Status {
	case FacingEntryStatusCancelled:
		return true
	}
	return false
}

func (f *FacingEntry) CanMoveTo(next FacingEntryStatus) bool {
	switch f.Status {
	case FacingEntryStatusPlanned:
		return next == FacingEntryStatusInProgress || next == FacingEntryStatusCompleted
	case FacingEntryStatusScheduled:
		return next == FacingEntryStatusCompleted
	case FacingEntryStatusInProgress:
		switch next {
		case FacingEntryStatusCompleted, FacingEntryStatusCancelled:
			return true
		}
		return false
	case FacingEntryStatusCompleted:
		switch next {
		case FacingEntryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FacingEntry) MoveTo(next FacingEntryStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing entry %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *FacingEntry) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FacingEntry) WeightedLoad() float64 {
	return math.Round(float64(f.DurationMinutes)*float64(f.Sequence)*100) / 100
}

func (f *FacingEntry) Copy() *FacingEntry {
	return &FacingEntry{
		Code:            f.Code,
		Name:            f.Name,
		StartsAt:        f.StartsAt,
		Attempts:        f.Attempts,
		PackSize:        f.PackSize,
		DurationMinutes: f.DurationMinutes,
		Sequence:        f.Sequence,
		Status:          f.Status,
	}
}

func (f *FacingEntry) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingEntry starts a facing entry in status planned.
func NewFacingEntry(code string, name string) *FacingEntry {
	return &FacingEntry{
		Code:            code,
		Name:            name,
		StartsAt:        0,
		Attempts:        0,
		PackSize:        0,
		DurationMinutes: 0,
		Sequence:        0,
		Status:          FacingEntryStatusPlanned,
	}
}

// FacingEntryRule is a rule a facing entry must pass. Check returns its problems, or none.
type FacingEntryRule interface {
	Check(item *FacingEntry) []string
}

type FacingEntryAttemptsRangeRule struct {
	Min int
	Max int
}

var _ FacingEntryRule = (*FacingEntryAttemptsRangeRule)(nil)

func (f *FacingEntryAttemptsRangeRule) Check(item *FacingEntry) []string {
	value := item.Attempts
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, f.Max))
	}
	return problems
}

type FacingEntryPackSizeRangeRule struct {
	Min int
	Max int
}

var _ FacingEntryRule = (*FacingEntryPackSizeRangeRule)(nil)

func (f *FacingEntryPackSizeRangeRule) Check(item *FacingEntry) []string {
	value := item.PackSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingEntryStartsAtRangeRule struct {
	Min int
	Max int
}

var _ FacingEntryRule = (*FacingEntryStartsAtRangeRule)(nil)

func (f *FacingEntryStartsAtRangeRule) Check(item *FacingEntry) []string {
	value := item.StartsAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, f.Max))
	}
	return problems
}

// FacingEntryValidator runs every rule of a facing entry.
type FacingEntryValidator struct {
	Rules []FacingEntryRule
}

func (f *FacingEntryValidator) Validate(item *FacingEntry) []string {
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

func (f *FacingEntryValidator) RequireValid(item *FacingEntry) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingEntryValidator) ValidateAll(items []*FacingEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingEntryValidator() *FacingEntryValidator {
	return &FacingEntryValidator{
		Rules: []FacingEntryRule{
			&FacingEntryAttemptsRangeRule{Min: 3600, Max: 3600},
			&FacingEntryPackSizeRangeRule{Min: 32, Max: 120},
			&FacingEntryStartsAtRangeRule{Min: 16, Max: 64},
		},
	}
}

// FacingEntryStore keeps facing entries by code.
type FacingEntryStore interface {
	Find(code string) (*FacingEntry, bool)
	Save(item *FacingEntry)
	Remove(code string) bool
	List() []*FacingEntry
}

// MemoryFacingEntryStore keeps records in memory, in the order they were first saved.
type MemoryFacingEntryStore struct {
	Items map[string]*FacingEntry
	Order []string
}

var _ FacingEntryStore = (*MemoryFacingEntryStore)(nil)

func (m *MemoryFacingEntryStore) Find(code string) (*FacingEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingEntryStore) Save(item *FacingEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingEntryStore) Remove(code string) bool {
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

func (m *MemoryFacingEntryStore) List() []*FacingEntry {
	out := []*FacingEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingEntryStore() FacingEntryStore {
	return &MemoryFacingEntryStore{Items: map[string]*FacingEntry{}, Order: []string{}}
}

// CachedFacingEntryStore serves reads from a short-lived cache in front of another store.
type CachedFacingEntryStore struct {
	Inner  FacingEntryStore
	Cache  *cache.TTLCache[*FacingEntry]
	Hits   int
	Misses int
}

var _ FacingEntryStore = (*CachedFacingEntryStore)(nil)

func (c *CachedFacingEntryStore) Find(code string) (*FacingEntry, bool) {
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

func (c *CachedFacingEntryStore) Save(item *FacingEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingEntryStore) List() []*FacingEntry {
	return c.Inner.List()
}

func NewCachedFacingEntryStore(inner FacingEntryStore, ttl int, clockValue clock.Clock) FacingEntryStore {
	return &CachedFacingEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingEntryQuery selects facing entries. Empty fields match all.
type FacingEntryQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (f *FacingEntryQuery) Matches(item *FacingEntry) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.StartsAt < f.MinStartsAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingEntryQuery) Apply(items []*FacingEntry) []*FacingEntry {
	matched := collections.Filter(items, func(candidate *FacingEntry) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingEntries(store FacingEntryStore, query *FacingEntryQuery) []*FacingEntry {
	return query.Apply(store.List())
}

// FacingEntryStep is one step of the facing entry calculation.
type FacingEntryStep interface {
	Describe() string
	Adjust(item *FacingEntry, value float64) float64
}

type TieredFacingEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingEntryStep = (*TieredFacingEntryAdjuster)(nil)

func (tfea *TieredFacingEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfea.Bounds))
}

func (tfea *TieredFacingEntryAdjuster) Adjust(item *FacingEntry, value float64) float64 {
	for index := range len(tfea.Bounds) {
		if value <= tfea.Bounds[index] && index < len(tfea.Rates) {
			return value * tfea.Rates[index]
		}
	}
	return value
}

type FlaggedFacingEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingEntryStep = (*FlaggedFacingEntryAdjuster)(nil)

func (f *FlaggedFacingEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingEntryAdjuster) Adjust(item *FacingEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentFacingEntryAdjuster struct {
	Percent float64
}

var _ FacingEntryStep = (*PercentFacingEntryAdjuster)(nil)

func (p *PercentFacingEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingEntryAdjuster) Adjust(item *FacingEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FacingEntryEngine runs the facing entry steps in order and keeps a trace of each.
type FacingEntryEngine struct {
	Steps   []FacingEntryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingEntryEngine) Compute(item *FacingEntry) float64 {
	current := item.WeightedLoad()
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

func (f *FacingEntryEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingEntryEngine) EvaluateAll(items []*FacingEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFacingEntryEngine(flagsValue *flags.Registry) *FacingEntryEngine {
	return &FacingEntryEngine{
		Steps: []FacingEntryStep{
			&TieredFacingEntryAdjuster{Bounds: []float64{1158.0, 3582.0}, Rates: []float64{0.84, 1.06}},
			&FlaggedFacingEntryAdjuster{Flags: flagsValue, Flag: "facing-entry-rolling", Percent: 1.3},
			&PercentFacingEntryAdjuster{Percent: -3.3},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 47490.8,
	}
}

// FacingEntryView how screens and exports show a facing entry.
type FacingEntryView struct {
	Code            string
	Name            string
	StartsAt        string
	Attempts        string
	PackSize        string
	DurationMinutes string
	Sequence        string
	StatusLabel     string
}

func ToFacingEntryView(item *FacingEntry) *FacingEntryView {
	return &FacingEntryView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 80),
		StartsAt:        strconv.Itoa(item.StartsAt),
		Attempts:        strconv.Itoa(item.Attempts),
		PackSize:        strconv.Itoa(item.PackSize),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Sequence:        strconv.Itoa(item.Sequence),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFacingEntryViews(items []*FacingEntry) []*FacingEntryView {
	views := []*FacingEntryView{}
	for _, item := range items {
		views = append(views, ToFacingEntryView(item))
	}
	return views
}

func SumFacingEntryView(view *FacingEntryView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedAttempts) + float64(parsedPackSize), nil
}

// FacingEntryReport totals of facing entries by name.
type FacingEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingEntryReport) Render() string {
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

func BuildFacingEntryReport(title string, items []*FacingEntry, clockValue clock.Clock) *FacingEntryReport {
	groups := collections.GroupBy(items, func(entryValue *FacingEntry) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *FacingEntry) float64 { return entryValue.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingEntryCoordinator moves facing entries through their life cycle and keeps a journal of what it did.
type FacingEntryCoordinator struct {
	Store     FacingEntryStore
	Validator *FacingEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingEntryEngine
}

func (f *FacingEntryCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingEntryCoordinator) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing entry %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingEntryStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *FacingEntryCoordinator) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing entry %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingEntryStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *FacingEntryCoordinator) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing entry %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingEntryCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewFacingEntryCoordinator(store FacingEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingEntryCoordinator {
	return &FacingEntryCoordinator{
		Store:     store,
		Validator: DefaultFacingEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingEntryEngine(flagsValue),
	}
}

// FacingEntryBudgetFit counts how many amounts fit in a budget of 84902.0, in order.
func FacingEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84902.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FacingEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeFacingEntry runs the default retry policy against a probe that succeeds late.
func ProbeFacingEntry() int {
	policy := retry.DefaultPolicy("facing-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
