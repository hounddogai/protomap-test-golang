// Package entry holds the funnel entry records of insights's funnel work, and the rules, stores, and
// calculations around them.
package entry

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelEntryStatus where a funnel entry is in its life cycle.
type FunnelEntryStatus string

const (
	FunnelEntryStatusProposed  FunnelEntryStatus = "proposed"
	FunnelEntryStatusApproved  FunnelEntryStatus = "approved"
	FunnelEntryStatusRejected  FunnelEntryStatus = "rejected"
	FunnelEntryStatusWithdrawn FunnelEntryStatus = "withdrawn"
)

// FunnelEntry is one funnel entry, with what the planners need to act on it.
type FunnelEntry struct {
	Code      string
	Label     string
	OwnerID   string
	GraceDays int
	Category  string
	Status    FunnelEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelEntry) IsTerminal() bool {
	switch f.Status {
	case FunnelEntryStatusWithdrawn:
		return true
	}
	return false
}

func (f *FunnelEntry) CanMoveTo(next FunnelEntryStatus) bool {
	switch f.Status {
	case FunnelEntryStatusProposed:
		return next == FunnelEntryStatusApproved
	case FunnelEntryStatusApproved:
		return next == FunnelEntryStatusRejected || next == FunnelEntryStatusWithdrawn
	case FunnelEntryStatusRejected:
		return next == FunnelEntryStatusWithdrawn
	}
	return false
}

func (f *FunnelEntry) MoveTo(next FunnelEntryStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel entry %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelEntry) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Label)
}

func (f *FunnelEntry) MeasuredValue() float64 {
	return float64(f.GraceDays)
}

func (f *FunnelEntry) Copy() *FunnelEntry {
	return &FunnelEntry{
		Code:      f.Code,
		Label:     f.Label,
		OwnerID:   f.OwnerID,
		GraceDays: f.GraceDays,
		Category:  f.Category,
		Status:    f.Status,
	}
}

func (f *FunnelEntry) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewFunnelEntry starts a funnel entry in status proposed.
func NewFunnelEntry(code string, label string) *FunnelEntry {
	return &FunnelEntry{
		Code:      code,
		Label:     label,
		OwnerID:   "",
		GraceDays: 0,
		Category:  "",
		Status:    FunnelEntryStatusProposed,
	}
}

// FunnelEntryRule is a rule a funnel entry must pass. Check returns its problems, or none.
type FunnelEntryRule interface {
	Check(item *FunnelEntry) []string
}

type FunnelEntryRequiredCodeRule struct {
	Message string
}

var _ FunnelEntryRule = (*FunnelEntryRequiredCodeRule)(nil)

func (f *FunnelEntryRequiredCodeRule) Check(item *FunnelEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelEntryGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ FunnelEntryRule = (*FunnelEntryGraceDaysRangeRule)(nil)

func (f *FunnelEntryGraceDaysRangeRule) Check(item *FunnelEntry) []string {
	value := item.GraceDays
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, f.Max))
	}
	return problems
}

type FunnelEntryOwnerIDLengthRule struct {
	MaxLength int
}

var _ FunnelEntryRule = (*FunnelEntryOwnerIDLengthRule)(nil)

func (f *FunnelEntryOwnerIDLengthRule) Check(item *FunnelEntry) []string {
	size := len(item.OwnerID)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FunnelEntryValidator runs every rule of a funnel entry.
type FunnelEntryValidator struct {
	Rules []FunnelEntryRule
}

func (f *FunnelEntryValidator) Validate(item *FunnelEntry) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelEntryValidator) RequireValid(item *FunnelEntry) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelEntryValidator) ValidateAll(items []*FunnelEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelEntryValidator() *FunnelEntryValidator {
	return &FunnelEntryValidator{
		Rules: []FunnelEntryRule{
			&FunnelEntryRequiredCodeRule{Message: "funnel entry needs a value"},
			&FunnelEntryGraceDaysRangeRule{Min: 255, Max: 86400},
			&FunnelEntryOwnerIDLengthRule{MaxLength: 1000},
		},
	}
}

// FunnelEntryStore keeps funnel entries by code.
type FunnelEntryStore interface {
	Find(code string) (*FunnelEntry, bool)
	Save(item *FunnelEntry)
	Remove(code string) bool
	List() []*FunnelEntry
}

// MemoryFunnelEntryStore keeps records in memory, in the order they were first saved.
type MemoryFunnelEntryStore struct {
	Items map[string]*FunnelEntry
	Order []string
}

var _ FunnelEntryStore = (*MemoryFunnelEntryStore)(nil)

func (m *MemoryFunnelEntryStore) Find(code string) (*FunnelEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelEntryStore) Save(item *FunnelEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelEntryStore) Remove(code string) bool {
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

func (m *MemoryFunnelEntryStore) List() []*FunnelEntry {
	out := []*FunnelEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelEntryStore() FunnelEntryStore {
	return &MemoryFunnelEntryStore{Items: map[string]*FunnelEntry{}, Order: []string{}}
}

// CachedFunnelEntryStore serves reads from a short-lived cache in front of another store.
type CachedFunnelEntryStore struct {
	Inner  FunnelEntryStore
	Cache  *cache.TTLCache[*FunnelEntry]
	Hits   int
	Misses int
}

var _ FunnelEntryStore = (*CachedFunnelEntryStore)(nil)

func (c *CachedFunnelEntryStore) Find(code string) (*FunnelEntry, bool) {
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

func (c *CachedFunnelEntryStore) Save(item *FunnelEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelEntryStore) List() []*FunnelEntry {
	return c.Inner.List()
}

func NewCachedFunnelEntryStore(inner FunnelEntryStore, ttl int, clockValue clock.Clock) FunnelEntryStore {
	return &CachedFunnelEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelEntryQuery selects funnel entries. Empty fields match all.
type FunnelEntryQuery struct {
	Category     string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (f *FunnelEntryQuery) Matches(item *FunnelEntry) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.GraceDays < f.MinGraceDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelEntryQuery) Apply(items []*FunnelEntry) []*FunnelEntry {
	matched := collections.Filter(items, func(candidate *FunnelEntry) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelEntries(store FunnelEntryStore, query *FunnelEntryQuery) []*FunnelEntry {
	return query.Apply(store.List())
}

// FunnelEntryModifier is one step of the funnel entry calculation.
type FunnelEntryModifier interface {
	Describe() string
	Adjust(item *FunnelEntry, value float64) float64
}

type CapFunnelEntryAdjuster struct {
	Cap float64
}

var _ FunnelEntryModifier = (*CapFunnelEntryAdjuster)(nil)

func (c *CapFunnelEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFunnelEntryAdjuster) Adjust(item *FunnelEntry, value float64) float64 {
	return min(value, c.Cap)
}

type CategoryFunnelEntryAdjuster struct {
	Factors map[string]float64
}

var _ FunnelEntryModifier = (*CategoryFunnelEntryAdjuster)(nil)

func (c *CategoryFunnelEntryAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryFunnelEntryAdjuster) Adjust(item *FunnelEntry, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFunnelEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FunnelEntryModifier = (*FlaggedFunnelEntryAdjuster)(nil)

func (f *FlaggedFunnelEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFunnelEntryAdjuster) Adjust(item *FunnelEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FunnelEntryEngine runs the funnel entry steps in order and keeps a trace of each.
type FunnelEntryEngine struct {
	Steps   []FunnelEntryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelEntryEngine) Price(item *FunnelEntry) float64 {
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

func (f *FunnelEntryEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelEntryEngine) EvaluateAll(items []*FunnelEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFunnelEntryEngine(flagsValue *flags.Registry) *FunnelEntryEngine {
	return &FunnelEntryEngine{
		Steps: []FunnelEntryModifier{
			&CapFunnelEntryAdjuster{Cap: 6692.0},
			&CategoryFunnelEntryAdjuster{
				Factors: map[string]float64{"retail": 1.11, "south": 0.76, "west": 0.83},
			},
			&FlaggedFunnelEntryAdjuster{Flags: flagsValue, Flag: "funnel-entry-capped", Percent: -7.8},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 79484.2,
	}
}

// FunnelEntryReport totals of funnel entries by category.
type FunnelEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelEntryReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"category", "count", "total", "share"})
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

func BuildFunnelEntryReport(title string, items []*FunnelEntry, clockValue clock.Clock) *FunnelEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &FunnelEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FunnelEntryDesk moves funnel entries through their life cycle and keeps a journal of what it did.
type FunnelEntryDesk struct {
	Store     FunnelEntryStore
	Validator *FunnelEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelEntryEngine
}

func (f *FunnelEntryDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelEntryDesk) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel entry %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelEntryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FunnelEntryDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel entry %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelEntryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FunnelEntryDesk) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel entry %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelEntryDesk) Scan(cutoff int) int {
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

func NewFunnelEntryDesk(store FunnelEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *FunnelEntryDesk {
	return &FunnelEntryDesk{
		Store:     store,
		Validator: DefaultFunnelEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelEntryEngine(flagsValue),
	}
}

func FunnelEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FunnelEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
