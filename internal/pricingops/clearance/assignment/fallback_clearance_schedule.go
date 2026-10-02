package assignment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackClearanceScheduleStatus where a fallback clearance schedule is in its life cycle.
type FallbackClearanceScheduleStatus string

const (
	FallbackClearanceScheduleStatusRequested FallbackClearanceScheduleStatus = "requested"
	FallbackClearanceScheduleStatusGranted   FallbackClearanceScheduleStatus = "granted"
	FallbackClearanceScheduleStatusRevoked   FallbackClearanceScheduleStatus = "revoked"
	FallbackClearanceScheduleStatusExpired   FallbackClearanceScheduleStatus = "expired"
)

// FallbackClearanceSchedule is a fallback clearance schedule as the clearance team keeps it.
type FallbackClearanceSchedule struct {
	Code      string
	Title     string
	Limit     int
	Rate      float64
	SKU       string
	BatchSize int
	PackSize  int
	Active    bool
	Status    FallbackClearanceScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackClearanceSchedule) IsTerminal() bool {
	switch f.Status {
	case FallbackClearanceScheduleStatusExpired:
		return true
	}
	return false
}

func (f *FallbackClearanceSchedule) CanMoveTo(next FallbackClearanceScheduleStatus) bool {
	switch f.Status {
	case FallbackClearanceScheduleStatusRequested:
		return next == FallbackClearanceScheduleStatusGranted
	case FallbackClearanceScheduleStatusGranted:
		return next == FallbackClearanceScheduleStatusExpired
	case FallbackClearanceScheduleStatusRevoked:
		switch next {
		case FallbackClearanceScheduleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackClearanceSchedule) MoveTo(next FallbackClearanceScheduleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback clearance schedule %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackClearanceSchedule) Label() string {
	return fmt.Sprintf("%v %v", "fallback clearance schedule", f.Code)
}

func (f *FallbackClearanceSchedule) AdjustedTotal() float64 {
	return math.Round((float64(f.Limit)-float64(f.PackSize))*100) / 100
}

func (f *FallbackClearanceSchedule) Copy() *FallbackClearanceSchedule {
	return &FallbackClearanceSchedule{
		Code:      f.Code,
		Title:     f.Title,
		Limit:     f.Limit,
		Rate:      f.Rate,
		SKU:       f.SKU,
		BatchSize: f.BatchSize,
		PackSize:  f.PackSize,
		Active:    f.Active,
		Status:    f.Status,
	}
}

func (f *FallbackClearanceSchedule) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFallbackClearanceSchedule starts a fallback clearance schedule in status requested.
func NewFallbackClearanceSchedule(code string, title string) *FallbackClearanceSchedule {
	return &FallbackClearanceSchedule{
		Code:      code,
		Title:     title,
		Limit:     0,
		Rate:      0.0,
		SKU:       "",
		BatchSize: 0,
		PackSize:  0,
		Active:    false,
		Status:    FallbackClearanceScheduleStatusRequested,
	}
}

// FallbackClearanceScheduleRule is a rule a fallback clearance schedule must pass. Check returns its
// problems, or none.
type FallbackClearanceScheduleRule interface {
	Check(item *FallbackClearanceSchedule) []string
}

type FallbackClearanceScheduleRequiredTitleRule struct {
	Message string
}

var _ FallbackClearanceScheduleRule = (*FallbackClearanceScheduleRequiredTitleRule)(nil)

func (f *FallbackClearanceScheduleRequiredTitleRule) Check(item *FallbackClearanceSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackClearanceScheduleCodeLengthRule struct {
	MaxLength int
}

var _ FallbackClearanceScheduleRule = (*FallbackClearanceScheduleCodeLengthRule)(nil)

func (f *FallbackClearanceScheduleCodeLengthRule) Check(item *FallbackClearanceSchedule) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackClearanceScheduleActiveGuardRule struct {
	Limit int
}

var _ FallbackClearanceScheduleRule = (*FallbackClearanceScheduleActiveGuardRule)(nil)

func (f *FallbackClearanceScheduleActiveGuardRule) Check(item *FallbackClearanceSchedule) []string {
	if item.Active && item.Limit > f.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while active", item.Limit, f.Limit)}
	}
	return []string{}
}

type FallbackClearanceScheduleRateRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackClearanceScheduleRule = (*FallbackClearanceScheduleRateRangeRule)(nil)

func (f *FallbackClearanceScheduleRateRangeRule) Check(item *FallbackClearanceSchedule) []string {
	value := item.Rate
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackClearanceScheduleLimitRangeRule struct {
	Min int
	Max int
}

var _ FallbackClearanceScheduleRule = (*FallbackClearanceScheduleLimitRangeRule)(nil)

func (f *FallbackClearanceScheduleLimitRangeRule) Check(item *FallbackClearanceSchedule) []string {
	value := item.Limit
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackClearanceScheduleRequiredSKURule struct {
	Message string
}

var _ FallbackClearanceScheduleRule = (*FallbackClearanceScheduleRequiredSKURule)(nil)

func (f *FallbackClearanceScheduleRequiredSKURule) Check(item *FallbackClearanceSchedule) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FallbackClearanceScheduleValidator runs every rule of a fallback clearance schedule.
type FallbackClearanceScheduleValidator struct {
	Rules []FallbackClearanceScheduleRule
}

func (f *FallbackClearanceScheduleValidator) Validate(item *FallbackClearanceSchedule) []string {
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

func (f *FallbackClearanceScheduleValidator) RequireValid(item *FallbackClearanceSchedule) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackClearanceScheduleValidator) ValidateAll(items []*FallbackClearanceSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackClearanceScheduleValidator() *FallbackClearanceScheduleValidator {
	return &FallbackClearanceScheduleValidator{
		Rules: []FallbackClearanceScheduleRule{
			&FallbackClearanceScheduleRequiredTitleRule{Message: "fallback clearance schedule needs an entry"},
			&FallbackClearanceScheduleCodeLengthRule{MaxLength: 86400},
			&FallbackClearanceScheduleActiveGuardRule{Limit: 255},
			&FallbackClearanceScheduleRateRangeRule{Min: 6.2, Max: 4984.3},
			&FallbackClearanceScheduleLimitRangeRule{Min: 120, Max: 1000},
			&FallbackClearanceScheduleRequiredSKURule{Message: "fallback clearance schedule needs a value"},
		},
	}
}

// FallbackClearanceScheduleStore keeps fallback clearance schedules by code.
type FallbackClearanceScheduleStore interface {
	Find(code string) (*FallbackClearanceSchedule, bool)
	Save(item *FallbackClearanceSchedule)
	Remove(code string) bool
	List() []*FallbackClearanceSchedule
}

// MemoryFallbackClearanceScheduleStore keeps records in memory, in the order they were first saved.
type MemoryFallbackClearanceScheduleStore struct {
	Items map[string]*FallbackClearanceSchedule
	Order []string
}

var _ FallbackClearanceScheduleStore = (*MemoryFallbackClearanceScheduleStore)(nil)

func (m *MemoryFallbackClearanceScheduleStore) Find(code string) (*FallbackClearanceSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackClearanceScheduleStore) Save(item *FallbackClearanceSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackClearanceScheduleStore) Remove(code string) bool {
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

func (m *MemoryFallbackClearanceScheduleStore) List() []*FallbackClearanceSchedule {
	out := []*FallbackClearanceSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackClearanceScheduleStore() FallbackClearanceScheduleStore {
	return &MemoryFallbackClearanceScheduleStore{
		Items: map[string]*FallbackClearanceSchedule{},
		Order: []string{},
	}
}

// CachedFallbackClearanceScheduleStore serves reads from a short-lived cache in front of another store.
type CachedFallbackClearanceScheduleStore struct {
	Inner  FallbackClearanceScheduleStore
	Cache  *cache.TTLCache[*FallbackClearanceSchedule]
	Hits   int
	Misses int
}

var _ FallbackClearanceScheduleStore = (*CachedFallbackClearanceScheduleStore)(nil)

func (c *CachedFallbackClearanceScheduleStore) Find(code string) (*FallbackClearanceSchedule, bool) {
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

func (c *CachedFallbackClearanceScheduleStore) Save(item *FallbackClearanceSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackClearanceScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackClearanceScheduleStore) List() []*FallbackClearanceSchedule {
	return c.Inner.List()
}

func NewCachedFallbackClearanceScheduleStore(inner FallbackClearanceScheduleStore, ttl int, clockValue clock.Clock) FallbackClearanceScheduleStore {
	return &CachedFallbackClearanceScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackClearanceSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackClearanceScheduleQuery selects fallback clearance schedules. Empty fields match all.
type FallbackClearanceScheduleQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (f *FallbackClearanceScheduleQuery) Matches(item *FallbackClearanceSchedule) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.BatchSize < f.MinBatchSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackClearanceScheduleQuery) Apply(items []*FallbackClearanceSchedule) []*FallbackClearanceSchedule {
	matched := collections.Filter(items, func(candidate *FallbackClearanceSchedule) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackClearanceSchedules(store FallbackClearanceScheduleStore, query *FallbackClearanceScheduleQuery) []*FallbackClearanceSchedule {
	return query.Apply(store.List())
}

// FallbackClearanceScheduleAdjuster is one step of the fallback clearance schedule calculation.
type FallbackClearanceScheduleAdjuster interface {
	Describe() string
	Adjust(item *FallbackClearanceSchedule, value float64) float64
}

type PercentFallbackClearanceScheduleAdjuster struct {
	Percent float64
}

var _ FallbackClearanceScheduleAdjuster = (*PercentFallbackClearanceScheduleAdjuster)(nil)

func (p *PercentFallbackClearanceScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackClearanceScheduleAdjuster) Adjust(item *FallbackClearanceSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedFallbackClearanceScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackClearanceScheduleAdjuster = (*FlaggedFallbackClearanceScheduleAdjuster)(nil)

func (f *FlaggedFallbackClearanceScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackClearanceScheduleAdjuster) Adjust(item *FallbackClearanceSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FallbackClearanceScheduleRateOffsetAdjuster struct {
	Weight float64
}

var _ FallbackClearanceScheduleAdjuster = (*FallbackClearanceScheduleRateOffsetAdjuster)(nil)

func (f *FallbackClearanceScheduleRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", f.Weight)
}

func (f *FallbackClearanceScheduleRateOffsetAdjuster) Adjust(item *FallbackClearanceSchedule, value float64) float64 {
	return value + item.Rate*f.Weight
}

type RoundingFallbackClearanceScheduleAdjuster struct {
	Step float64
}

var _ FallbackClearanceScheduleAdjuster = (*RoundingFallbackClearanceScheduleAdjuster)(nil)

func (r *RoundingFallbackClearanceScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackClearanceScheduleAdjuster) Adjust(item *FallbackClearanceSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredFallbackClearanceScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackClearanceScheduleAdjuster = (*TieredFallbackClearanceScheduleAdjuster)(nil)

func (tfcsa *TieredFallbackClearanceScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfcsa.Bounds))
}

func (tfcsa *TieredFallbackClearanceScheduleAdjuster) Adjust(item *FallbackClearanceSchedule, value float64) float64 {
	for index := range len(tfcsa.Bounds) {
		if value <= tfcsa.Bounds[index] && index < len(tfcsa.Rates) {
			return value * tfcsa.Rates[index]
		}
	}
	return value
}

type TitleFallbackClearanceScheduleAdjuster struct {
	Factors map[string]float64
}

var _ FallbackClearanceScheduleAdjuster = (*TitleFallbackClearanceScheduleAdjuster)(nil)

func (tfcsa *TitleFallbackClearanceScheduleAdjuster) Describe() string {
	return "by title"
}

func (tfcsa *TitleFallbackClearanceScheduleAdjuster) Adjust(item *FallbackClearanceSchedule, value float64) float64 {
	factor, ok := tfcsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FallbackClearanceScheduleEngine runs the fallback clearance schedule steps in order and keeps a trace of
// each.
type FallbackClearanceScheduleEngine struct {
	Steps   []FallbackClearanceScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackClearanceScheduleEngine) Price(item *FallbackClearanceSchedule) float64 {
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

func (f *FallbackClearanceScheduleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackClearanceScheduleEngine) EvaluateAll(items []*FallbackClearanceSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackClearanceScheduleEngine(flagsValue *flags.Registry) *FallbackClearanceScheduleEngine {
	return &FallbackClearanceScheduleEngine{
		Steps: []FallbackClearanceScheduleAdjuster{
			&PercentFallbackClearanceScheduleAdjuster{Percent: -11.1},
			&FlaggedFallbackClearanceScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-clearance-schedule-global",
				Percent: 8.4,
			},
			&FallbackClearanceScheduleRateOffsetAdjuster{Weight: 0.64},
			&RoundingFallbackClearanceScheduleAdjuster{Step: 0.05},
			&TieredFallbackClearanceScheduleAdjuster{
				Bounds: []float64{6961.0, 8357.0},
				Rates:  []float64{1.11, 0.94},
			},
			&TitleFallbackClearanceScheduleAdjuster{Factors: map[string]float64{"online": 0.93, "west": 0.98}},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 10760.3,
	}
}

// FallbackClearanceScheduleManager moves fallback clearance schedules through their life cycle and keeps a
// journal of what it did.
type FallbackClearanceScheduleManager struct {
	Store     FallbackClearanceScheduleStore
	Validator *FallbackClearanceScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackClearanceScheduleEngine
}

func (f *FallbackClearanceScheduleManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackClearanceScheduleManager) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback clearance schedule %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackClearanceScheduleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FallbackClearanceScheduleManager) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback clearance schedule %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackClearanceScheduleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FallbackClearanceScheduleManager) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback clearance schedule %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackClearanceScheduleManager) Audit(cutoff int) int {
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

func NewFallbackClearanceScheduleManager(store FallbackClearanceScheduleStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackClearanceScheduleManager {
	return &FallbackClearanceScheduleManager{
		Store:     store,
		Validator: DefaultFallbackClearanceScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackClearanceScheduleEngine(flagsValue),
	}
}

func MergeFallbackClearanceScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyFallbackClearanceSchedule names the band a fallback clearance schedule score falls in.
func ClassifyFallbackClearanceSchedule(score float64) string {
	if score < 1.4 {
		return "elevated"
	}
	if score < 50.8 {
		return "ok"
	}
	if score < 57.2 {
		return "low"
	}
	if score < 62.1 {
		return "critical"
	}
	return "medium"
}

// FallbackClearanceScheduleBudgetFit counts how many amounts fit in a budget of 40839.0, in order.
func FallbackClearanceScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40839.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
