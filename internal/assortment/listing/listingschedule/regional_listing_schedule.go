// Package listingschedule holds the regional listing schedule records of assortment's listing work, and the
// rules, stores, and calculations around them.
package listingschedule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalListingScheduleStatus where a regional listing schedule is in its life cycle.
type RegionalListingScheduleStatus string

const (
	RegionalListingScheduleStatusDraft     RegionalListingScheduleStatus = "draft"
	RegionalListingScheduleStatusPending   RegionalListingScheduleStatus = "pending"
	RegionalListingScheduleStatusActive    RegionalListingScheduleStatus = "active"
	RegionalListingScheduleStatusSuspended RegionalListingScheduleStatus = "suspended"
	RegionalListingScheduleStatusClosed    RegionalListingScheduleStatus = "closed"
)

// RegionalListingSchedule is the record of a regional listing schedule and its current status.
type RegionalListingSchedule struct {
	Code      string
	Name      string
	UpdatedAt int
	Region    string
	Currency  string
	Priority  int
	Score     float64
	StoreID   string
	Approved  bool
	Weight    float64
	BatchSize int
	Status    RegionalListingScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalListingSchedule) IsTerminal() bool {
	switch r.Status {
	case RegionalListingScheduleStatusClosed:
		return true
	}
	return false
}

func (r *RegionalListingSchedule) CanMoveTo(next RegionalListingScheduleStatus) bool {
	switch r.Status {
	case RegionalListingScheduleStatusDraft:
		return next == RegionalListingScheduleStatusActive
	case RegionalListingScheduleStatusPending:
		return next == RegionalListingScheduleStatusActive
	case RegionalListingScheduleStatusActive:
		return next == RegionalListingScheduleStatusSuspended || next == RegionalListingScheduleStatusClosed
	case RegionalListingScheduleStatusSuspended:
		return next == RegionalListingScheduleStatusClosed
	}
	return false
}

func (r *RegionalListingSchedule) MoveTo(next RegionalListingScheduleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional listing schedule %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalListingSchedule) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RegionalListingSchedule) AdjustedValue() float64 {
	return math.Round((float64(r.BatchSize)-float64(r.UpdatedAt))*100) / 100
}

func (r *RegionalListingSchedule) Copy() *RegionalListingSchedule {
	return &RegionalListingSchedule{
		Code:      r.Code,
		Name:      r.Name,
		UpdatedAt: r.UpdatedAt,
		Region:    r.Region,
		Currency:  r.Currency,
		Priority:  r.Priority,
		Score:     r.Score,
		StoreID:   r.StoreID,
		Approved:  r.Approved,
		Weight:    r.Weight,
		BatchSize: r.BatchSize,
		Status:    r.Status,
	}
}

func (r *RegionalListingSchedule) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRegionalListingSchedule starts a regional listing schedule in status draft.
func NewRegionalListingSchedule(code string, name string) *RegionalListingSchedule {
	return &RegionalListingSchedule{
		Code:      code,
		Name:      name,
		UpdatedAt: 0,
		Region:    "",
		Currency:  "",
		Priority:  0,
		Score:     0.0,
		StoreID:   "",
		Approved:  false,
		Weight:    0.0,
		BatchSize: 0,
		Status:    RegionalListingScheduleStatusDraft,
	}
}

// RegionalListingScheduleRule is a rule a regional listing schedule must pass. Check returns its problems, or
// none.
type RegionalListingScheduleRule interface {
	Check(item *RegionalListingSchedule) []string
}

type RegionalListingScheduleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalListingScheduleRule = (*RegionalListingScheduleScoreRangeRule)(nil)

func (r *RegionalListingScheduleScoreRangeRule) Check(item *RegionalListingSchedule) []string {
	value := item.Score
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalListingScheduleCurrencyLengthRule struct {
	MaxLength int
}

var _ RegionalListingScheduleRule = (*RegionalListingScheduleCurrencyLengthRule)(nil)

func (r *RegionalListingScheduleCurrencyLengthRule) Check(item *RegionalListingSchedule) []string {
	size := len(item.Currency)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalListingScheduleRequiredCurrencyRule struct {
	Message string
}

var _ RegionalListingScheduleRule = (*RegionalListingScheduleRequiredCurrencyRule)(nil)

func (r *RegionalListingScheduleRequiredCurrencyRule) Check(item *RegionalListingSchedule) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalListingSchedulePriorityRangeRule struct {
	Min int
	Max int
}

var _ RegionalListingScheduleRule = (*RegionalListingSchedulePriorityRangeRule)(nil)

func (r *RegionalListingSchedulePriorityRangeRule) Check(item *RegionalListingSchedule) []string {
	value := item.Priority
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalListingScheduleApprovedGuardRule struct {
	Limit int
}

var _ RegionalListingScheduleRule = (*RegionalListingScheduleApprovedGuardRule)(nil)

func (r *RegionalListingScheduleApprovedGuardRule) Check(item *RegionalListingSchedule) []string {
	if item.Approved && item.UpdatedAt > r.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while approved", item.UpdatedAt, r.Limit)}
	}
	return []string{}
}

type RegionalListingScheduleCodeLengthRule struct {
	MaxLength int
}

var _ RegionalListingScheduleRule = (*RegionalListingScheduleCodeLengthRule)(nil)

func (r *RegionalListingScheduleCodeLengthRule) Check(item *RegionalListingSchedule) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalListingScheduleValidator runs every rule of a regional listing schedule.
type RegionalListingScheduleValidator struct {
	Rules []RegionalListingScheduleRule
}

func (r *RegionalListingScheduleValidator) Validate(item *RegionalListingSchedule) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalListingScheduleValidator) RequireValid(item *RegionalListingSchedule) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalListingScheduleValidator) ValidateAll(items []*RegionalListingSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalListingScheduleValidator() *RegionalListingScheduleValidator {
	return &RegionalListingScheduleValidator{
		Rules: []RegionalListingScheduleRule{
			&RegionalListingScheduleScoreRangeRule{Min: 7.4, Max: 3118.1},
			&RegionalListingScheduleCurrencyLengthRule{MaxLength: 16},
			&RegionalListingScheduleRequiredCurrencyRule{Message: "regional listing schedule needs this field"},
			&RegionalListingSchedulePriorityRangeRule{Min: 1000, Max: 86400},
			&RegionalListingScheduleApprovedGuardRule{Limit: 64},
			&RegionalListingScheduleCodeLengthRule{MaxLength: 64},
		},
	}
}

// RegionalListingScheduleStore keeps regional listing schedules by code.
type RegionalListingScheduleStore interface {
	Find(code string) (*RegionalListingSchedule, bool)
	Save(item *RegionalListingSchedule)
	Remove(code string) bool
	List() []*RegionalListingSchedule
}

// MemoryRegionalListingScheduleStore keeps records in memory, in the order they were first saved.
type MemoryRegionalListingScheduleStore struct {
	Items map[string]*RegionalListingSchedule
	Order []string
}

var _ RegionalListingScheduleStore = (*MemoryRegionalListingScheduleStore)(nil)

func (m *MemoryRegionalListingScheduleStore) Find(code string) (*RegionalListingSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalListingScheduleStore) Save(item *RegionalListingSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalListingScheduleStore) Remove(code string) bool {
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

func (m *MemoryRegionalListingScheduleStore) List() []*RegionalListingSchedule {
	out := []*RegionalListingSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalListingScheduleStore() RegionalListingScheduleStore {
	return &MemoryRegionalListingScheduleStore{Items: map[string]*RegionalListingSchedule{}, Order: []string{}}
}

// CachedRegionalListingScheduleStore serves reads from a short-lived cache in front of another store.
type CachedRegionalListingScheduleStore struct {
	Inner  RegionalListingScheduleStore
	Cache  *cache.TTLCache[*RegionalListingSchedule]
	Hits   int
	Misses int
}

var _ RegionalListingScheduleStore = (*CachedRegionalListingScheduleStore)(nil)

func (c *CachedRegionalListingScheduleStore) Find(code string) (*RegionalListingSchedule, bool) {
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

func (c *CachedRegionalListingScheduleStore) Save(item *RegionalListingSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalListingScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalListingScheduleStore) List() []*RegionalListingSchedule {
	return c.Inner.List()
}

func NewCachedRegionalListingScheduleStore(inner RegionalListingScheduleStore, ttl int, clockValue clock.Clock) RegionalListingScheduleStore {
	return &CachedRegionalListingScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalListingSchedule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalListingScheduleQuery selects regional listing schedules. Empty fields match all.
type RegionalListingScheduleQuery struct {
	Region       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (r *RegionalListingScheduleQuery) Matches(item *RegionalListingSchedule) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.BatchSize < r.MinBatchSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalListingScheduleQuery) Apply(items []*RegionalListingSchedule) []*RegionalListingSchedule {
	matched := collections.Filter(items, func(candidate *RegionalListingSchedule) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalListingSchedules(store RegionalListingScheduleStore, query *RegionalListingScheduleQuery) []*RegionalListingSchedule {
	return query.Apply(store.List())
}

// RegionalListingScheduleModifier is one step of the regional listing schedule calculation.
type RegionalListingScheduleModifier interface {
	Describe() string
	Adjust(item *RegionalListingSchedule, value float64) float64
}

type TieredRegionalListingScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalListingScheduleModifier = (*TieredRegionalListingScheduleAdjuster)(nil)

func (trlsa *TieredRegionalListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trlsa.Bounds))
}

func (trlsa *TieredRegionalListingScheduleAdjuster) Adjust(item *RegionalListingSchedule, value float64) float64 {
	for index := range len(trlsa.Bounds) {
		if value <= trlsa.Bounds[index] && index < len(trlsa.Rates) {
			return value * trlsa.Rates[index]
		}
	}
	return value
}

type RegionRegionalListingScheduleAdjuster struct {
	Factors map[string]float64
}

var _ RegionalListingScheduleModifier = (*RegionRegionalListingScheduleAdjuster)(nil)

func (r *RegionRegionalListingScheduleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionRegionalListingScheduleAdjuster) Adjust(item *RegionalListingSchedule, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RegionalListingScheduleScoreOffsetAdjuster struct {
	Weight float64
}

var _ RegionalListingScheduleModifier = (*RegionalListingScheduleScoreOffsetAdjuster)(nil)

func (r *RegionalListingScheduleScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", r.Weight)
}

func (r *RegionalListingScheduleScoreOffsetAdjuster) Adjust(item *RegionalListingSchedule, value float64) float64 {
	return value + item.Score*r.Weight
}

type CapRegionalListingScheduleAdjuster struct {
	Cap float64
}

var _ RegionalListingScheduleModifier = (*CapRegionalListingScheduleAdjuster)(nil)

func (c *CapRegionalListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalListingScheduleAdjuster) Adjust(item *RegionalListingSchedule, value float64) float64 {
	return min(value, c.Cap)
}

// RegionalListingScheduleEngine runs the regional listing schedule steps in order and keeps a trace of each.
type RegionalListingScheduleEngine struct {
	Steps   []RegionalListingScheduleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalListingScheduleEngine) Run(item *RegionalListingSchedule) float64 {
	current := item.AdjustedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalListingScheduleEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalListingScheduleEngine) EvaluateAll(items []*RegionalListingSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalListingScheduleEngine() *RegionalListingScheduleEngine {
	return &RegionalListingScheduleEngine{
		Steps: []RegionalListingScheduleModifier{
			&TieredRegionalListingScheduleAdjuster{
				Bounds: []float64{4618.0, 4658.0, 5795.0, 8522.0},
				Rates:  []float64{1.13, 0.95, 1.13, 1.07},
			},
			&RegionRegionalListingScheduleAdjuster{Factors: map[string]float64{"central": 0.97, "online": 0.86}},
			&RegionalListingScheduleScoreOffsetAdjuster{Weight: 0.14},
			&CapRegionalListingScheduleAdjuster{Cap: 10462.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 71264.9,
	}
}

// RegionalListingScheduleReport totals of regional listing schedules by region.
type RegionalListingScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalListingScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalListingScheduleReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalListingScheduleReport(title string, items []*RegionalListingSchedule, clockValue clock.Clock) *RegionalListingScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &RegionalListingScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalListingScheduleCoordinator moves regional listing schedules through their life cycle and keeps a
// journal of what it did.
type RegionalListingScheduleCoordinator struct {
	Store     RegionalListingScheduleStore
	Validator *RegionalListingScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalListingScheduleEngine
}

func (r *RegionalListingScheduleCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalListingScheduleCoordinator) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional listing schedule %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalListingScheduleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RegionalListingScheduleCoordinator) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional listing schedule %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalListingScheduleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RegionalListingScheduleCoordinator) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional listing schedule %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalListingScheduleCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRegionalListingScheduleCoordinator(store RegionalListingScheduleStore, clockValue clock.Clock) *RegionalListingScheduleCoordinator {
	return &RegionalListingScheduleCoordinator{
		Store:     store,
		Validator: DefaultRegionalListingScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalListingScheduleEngine(),
	}
}

// ClassifyRegionalListingSchedule names the band a regional listing schedule score falls in.
func ClassifyRegionalListingSchedule(score float64) string {
	if score < 24.5 {
		return "low"
	}
	if score < 71.0 {
		return "ok"
	}
	if score < 90.5 {
		return "high"
	}
	return "medium"
}

func MergeRegionalListingScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
