package draft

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

// FallbackJournalRollupStatus where a fallback journal rollup is in its life cycle.
type FallbackJournalRollupStatus string

const (
	FallbackJournalRollupStatusOpen     FallbackJournalRollupStatus = "open"
	FallbackJournalRollupStatusInReview FallbackJournalRollupStatus = "in_review"
	FallbackJournalRollupStatusResolved FallbackJournalRollupStatus = "resolved"
	FallbackJournalRollupStatusReopened FallbackJournalRollupStatus = "reopened"
	FallbackJournalRollupStatusArchived FallbackJournalRollupStatus = "archived"
)

// FallbackJournalRollup is a fallback journal rollup. Its code is unique within a tenant.
type FallbackJournalRollup struct {
	Code            string
	Label           string
	Limit           int
	Phone           string
	Active          bool
	ReorderPoint    int
	Country         string
	DurationMinutes int
	Tags            []string
	Status          FallbackJournalRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackJournalRollup) IsTerminal() bool {
	switch f.Status {
	case FallbackJournalRollupStatusArchived:
		return true
	}
	return false
}

func (f *FallbackJournalRollup) CanMoveTo(next FallbackJournalRollupStatus) bool {
	switch f.Status {
	case FallbackJournalRollupStatusOpen:
		return next == FallbackJournalRollupStatusReopened
	case FallbackJournalRollupStatusInReview:
		return next == FallbackJournalRollupStatusResolved
	case FallbackJournalRollupStatusResolved:
		switch next {
		case FallbackJournalRollupStatusArchived:
			return true
		}
		return false
	case FallbackJournalRollupStatusReopened:
		return next == FallbackJournalRollupStatusArchived
	}
	return false
}

func (f *FallbackJournalRollup) MoveTo(next FallbackJournalRollupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback journal rollup %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackJournalRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fallback journal rollup", f.Code)
}

func (f *FallbackJournalRollup) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FallbackJournalRollup) AdjustedTotal() float64 {
	return math.Round((float64(f.ReorderPoint)+float64(f.Limit))*100) / 100
}

func (f *FallbackJournalRollup) Copy() *FallbackJournalRollup {
	return &FallbackJournalRollup{
		Code:            f.Code,
		Label:           f.Label,
		Limit:           f.Limit,
		Phone:           f.Phone,
		Active:          f.Active,
		ReorderPoint:    f.ReorderPoint,
		Country:         f.Country,
		DurationMinutes: f.DurationMinutes,
		Tags:            f.Tags,
		Status:          f.Status,
	}
}

func (f *FallbackJournalRollup) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFallbackJournalRollup starts a fallback journal rollup in status open.
func NewFallbackJournalRollup(code string, label string) *FallbackJournalRollup {
	return &FallbackJournalRollup{
		Code:            code,
		Label:           label,
		Limit:           0,
		Phone:           "",
		Active:          false,
		ReorderPoint:    0,
		Country:         "",
		DurationMinutes: 0,
		Tags:            []string{},
		Status:          FallbackJournalRollupStatusOpen,
	}
}

// FallbackJournalRollupRule is a rule a fallback journal rollup must pass. Check returns its problems, or
// none.
type FallbackJournalRollupRule interface {
	Check(item *FallbackJournalRollup) []string
}

type FallbackJournalRollupRequiredCountryRule struct {
	Message string
}

var _ FallbackJournalRollupRule = (*FallbackJournalRollupRequiredCountryRule)(nil)

func (f *FallbackJournalRollupRequiredCountryRule) Check(item *FallbackJournalRollup) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackJournalRollupRequiredLabelRule struct {
	Message string
}

var _ FallbackJournalRollupRule = (*FallbackJournalRollupRequiredLabelRule)(nil)

func (f *FallbackJournalRollupRequiredLabelRule) Check(item *FallbackJournalRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackJournalRollupCodeLengthRule struct {
	MaxLength int
}

var _ FallbackJournalRollupRule = (*FallbackJournalRollupCodeLengthRule)(nil)

func (f *FallbackJournalRollupCodeLengthRule) Check(item *FallbackJournalRollup) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackJournalRollupLabelLengthRule struct {
	MaxLength int
}

var _ FallbackJournalRollupRule = (*FallbackJournalRollupLabelLengthRule)(nil)

func (f *FallbackJournalRollupLabelLengthRule) Check(item *FallbackJournalRollup) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackJournalRollupDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ FallbackJournalRollupRule = (*FallbackJournalRollupDurationMinutesRangeRule)(nil)

func (f *FallbackJournalRollupDurationMinutesRangeRule) Check(item *FallbackJournalRollup) []string {
	value := item.DurationMinutes
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackJournalRollupPhoneLengthRule struct {
	MaxLength int
}

var _ FallbackJournalRollupRule = (*FallbackJournalRollupPhoneLengthRule)(nil)

func (f *FallbackJournalRollupPhoneLengthRule) Check(item *FallbackJournalRollup) []string {
	size := len(item.Phone)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackJournalRollupValidator runs every rule of a fallback journal rollup.
type FallbackJournalRollupValidator struct {
	Rules []FallbackJournalRollupRule
}

func (f *FallbackJournalRollupValidator) Validate(item *FallbackJournalRollup) []string {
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

func (f *FallbackJournalRollupValidator) RequireValid(item *FallbackJournalRollup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackJournalRollupValidator) ValidateAll(items []*FallbackJournalRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackJournalRollupValidator() *FallbackJournalRollupValidator {
	return &FallbackJournalRollupValidator{
		Rules: []FallbackJournalRollupRule{
			&FallbackJournalRollupRequiredCountryRule{Message: "fallback journal rollup needs an entry"},
			&FallbackJournalRollupRequiredLabelRule{Message: "fallback journal rollup needs an entry"},
			&FallbackJournalRollupCodeLengthRule{MaxLength: 32},
			&FallbackJournalRollupLabelLengthRule{MaxLength: 3600},
			&FallbackJournalRollupDurationMinutesRangeRule{Min: 64, Max: 255},
			&FallbackJournalRollupPhoneLengthRule{MaxLength: 86400},
		},
	}
}

// FallbackJournalRollupStore keeps fallback journal rollups by code.
type FallbackJournalRollupStore interface {
	Find(code string) (*FallbackJournalRollup, bool)
	Save(item *FallbackJournalRollup)
	Remove(code string) bool
	List() []*FallbackJournalRollup
}

// MemoryFallbackJournalRollupStore keeps records in memory, in the order they were first saved.
type MemoryFallbackJournalRollupStore struct {
	Items map[string]*FallbackJournalRollup
	Order []string
}

var _ FallbackJournalRollupStore = (*MemoryFallbackJournalRollupStore)(nil)

func (m *MemoryFallbackJournalRollupStore) Find(code string) (*FallbackJournalRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackJournalRollupStore) Save(item *FallbackJournalRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackJournalRollupStore) Remove(code string) bool {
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

func (m *MemoryFallbackJournalRollupStore) List() []*FallbackJournalRollup {
	out := []*FallbackJournalRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackJournalRollupStore() FallbackJournalRollupStore {
	return &MemoryFallbackJournalRollupStore{Items: map[string]*FallbackJournalRollup{}, Order: []string{}}
}

// CachedFallbackJournalRollupStore serves reads from a short-lived cache in front of another store.
type CachedFallbackJournalRollupStore struct {
	Inner  FallbackJournalRollupStore
	Cache  *cache.TTLCache[*FallbackJournalRollup]
	Hits   int
	Misses int
}

var _ FallbackJournalRollupStore = (*CachedFallbackJournalRollupStore)(nil)

func (c *CachedFallbackJournalRollupStore) Find(code string) (*FallbackJournalRollup, bool) {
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

func (c *CachedFallbackJournalRollupStore) Save(item *FallbackJournalRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackJournalRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackJournalRollupStore) List() []*FallbackJournalRollup {
	return c.Inner.List()
}

func NewCachedFallbackJournalRollupStore(inner FallbackJournalRollupStore, ttl int, clockValue clock.Clock) FallbackJournalRollupStore {
	return &CachedFallbackJournalRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackJournalRollup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackJournalRollupQuery selects fallback journal rollups. Empty fields match all.
type FallbackJournalRollupQuery struct {
	Country         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (f *FallbackJournalRollupQuery) Matches(item *FallbackJournalRollup) bool {
	if f.Country != "" && text.Normalize(item.Country) != text.Normalize(f.Country) {
		return false
	}
	if item.ReorderPoint < f.MinReorderPoint {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackJournalRollupQuery) Apply(items []*FallbackJournalRollup) []*FallbackJournalRollup {
	matched := collections.Filter(items, func(candidate *FallbackJournalRollup) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackJournalRollups(store FallbackJournalRollupStore, query *FallbackJournalRollupQuery) []*FallbackJournalRollup {
	return query.Apply(store.List())
}

// FallbackJournalRollupModifier is one step of the fallback journal rollup calculation.
type FallbackJournalRollupModifier interface {
	Describe() string
	Adjust(item *FallbackJournalRollup, value float64) float64
}

type FallbackJournalRollupDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ FallbackJournalRollupModifier = (*FallbackJournalRollupDurationMinutesOffsetAdjuster)(nil)

func (f *FallbackJournalRollupDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", f.Weight)
}

func (f *FallbackJournalRollupDurationMinutesOffsetAdjuster) Adjust(item *FallbackJournalRollup, value float64) float64 {
	return value + float64(item.DurationMinutes)*f.Weight
}

type CountryFallbackJournalRollupAdjuster struct {
	Factors map[string]float64
}

var _ FallbackJournalRollupModifier = (*CountryFallbackJournalRollupAdjuster)(nil)

func (c *CountryFallbackJournalRollupAdjuster) Describe() string {
	return "by country"
}

func (c *CountryFallbackJournalRollupAdjuster) Adjust(item *FallbackJournalRollup, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFallbackJournalRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackJournalRollupModifier = (*TieredFallbackJournalRollupAdjuster)(nil)

func (tfjra *TieredFallbackJournalRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfjra.Bounds))
}

func (tfjra *TieredFallbackJournalRollupAdjuster) Adjust(item *FallbackJournalRollup, value float64) float64 {
	for index := range len(tfjra.Bounds) {
		if value <= tfjra.Bounds[index] && index < len(tfjra.Rates) {
			return value * tfjra.Rates[index]
		}
	}
	return value
}

type FlaggedFallbackJournalRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackJournalRollupModifier = (*FlaggedFallbackJournalRollupAdjuster)(nil)

func (f *FlaggedFallbackJournalRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackJournalRollupAdjuster) Adjust(item *FallbackJournalRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFallbackJournalRollupAdjuster struct {
	Step float64
}

var _ FallbackJournalRollupModifier = (*RoundingFallbackJournalRollupAdjuster)(nil)

func (r *RoundingFallbackJournalRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackJournalRollupAdjuster) Adjust(item *FallbackJournalRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FallbackJournalRollupEngine runs the fallback journal rollup steps in order and keeps a trace of each.
type FallbackJournalRollupEngine struct {
	Steps   []FallbackJournalRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackJournalRollupEngine) Compute(item *FallbackJournalRollup) float64 {
	current := item.AdjustedTotal()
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

func (f *FallbackJournalRollupEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackJournalRollupEngine) EvaluateAll(items []*FallbackJournalRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackJournalRollupEngine(flagsValue *flags.Registry) *FallbackJournalRollupEngine {
	return &FallbackJournalRollupEngine{
		Steps: []FallbackJournalRollupModifier{
			&FallbackJournalRollupDurationMinutesOffsetAdjuster{Weight: 0.47},
			&CountryFallbackJournalRollupAdjuster{Factors: map[string]float64{"east": 0.78}},
			&TieredFallbackJournalRollupAdjuster{
				Bounds: []float64{3840.0, 6398.0, 7501.0, 8453.0},
				Rates:  []float64{1.07, 0.97, 0.91, 0.9},
			},
			&FlaggedFallbackJournalRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-journal-rollup-tiered",
				Percent: 8.3,
			},
			&RoundingFallbackJournalRollupAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 94015.3,
	}
}

// FallbackJournalRollupReport totals of fallback journal rollups by country.
type FallbackJournalRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackJournalRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackJournalRollupReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"country", "count", "total", "share"})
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

func BuildFallbackJournalRollupReport(title string, items []*FallbackJournalRollup, clockValue clock.Clock) *FallbackJournalRollupReport {
	groups := collections.GroupBy(items, func(entry *FallbackJournalRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackJournalRollup) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackJournalRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackJournalRollupService moves fallback journal rollups through their life cycle and keeps a journal of
// what it did.
type FallbackJournalRollupService struct {
	Store     FallbackJournalRollupStore
	Validator *FallbackJournalRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackJournalRollupEngine
}

func (f *FallbackJournalRollupService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackJournalRollupService) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback journal rollup %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackJournalRollupStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FallbackJournalRollupService) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback journal rollup %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackJournalRollupStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FallbackJournalRollupService) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback journal rollup %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackJournalRollupService) Scan(cutoff int) int {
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

func NewFallbackJournalRollupService(store FallbackJournalRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackJournalRollupService {
	return &FallbackJournalRollupService{
		Store:     store,
		Validator: DefaultFallbackJournalRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackJournalRollupEngine(flagsValue),
	}
}

// ProbeFallbackJournalRollup runs the default retry policy against a probe that succeeds late.
func ProbeFallbackJournalRollup() int {
	policy := retry.DefaultPolicy("fallback-journal-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackJournalRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// FallbackJournalRollupBudgetFit counts how many amounts fit in a budget of 57500.0, in order.
func FallbackJournalRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57500.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
