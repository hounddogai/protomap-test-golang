// Package schedule holds the default attribution schedule records of insights's attribution work, and the
// rules, stores, and calculations around them.
package schedule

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

// DefaultAttributionScheduleStatus where a default attribution schedule is in its life cycle.
type DefaultAttributionScheduleStatus string

const (
	DefaultAttributionScheduleStatusProposed  DefaultAttributionScheduleStatus = "proposed"
	DefaultAttributionScheduleStatusApproved  DefaultAttributionScheduleStatus = "approved"
	DefaultAttributionScheduleStatusRejected  DefaultAttributionScheduleStatus = "rejected"
	DefaultAttributionScheduleStatusWithdrawn DefaultAttributionScheduleStatus = "withdrawn"
)

// DefaultAttributionSchedule is a default attribution schedule as the attribution team keeps it.
type DefaultAttributionSchedule struct {
	Code         string
	Title        string
	Source       string
	ListPrice    float64
	DiscountRate float64
	Threshold    float64
	ExpiresAt    int
	FloorValue   float64
	Cost         float64
	Name         string
	Status       DefaultAttributionScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAttributionSchedule) IsTerminal() bool {
	switch d.Status {
	case DefaultAttributionScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultAttributionSchedule) CanMoveTo(next DefaultAttributionScheduleStatus) bool {
	switch d.Status {
	case DefaultAttributionScheduleStatusProposed:
		return next == DefaultAttributionScheduleStatusRejected
	case DefaultAttributionScheduleStatusApproved:
		switch next {
		case DefaultAttributionScheduleStatusWithdrawn:
			return true
		}
		return false
	case DefaultAttributionScheduleStatusRejected:
		switch next {
		case DefaultAttributionScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultAttributionSchedule) MoveTo(next DefaultAttributionScheduleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default attribution schedule %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultAttributionSchedule) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DefaultAttributionSchedule) WeightedLoad() float64 {
	return math.Round(d.ListPrice*d.Cost*100) / 100
}

func (d *DefaultAttributionSchedule) Copy() *DefaultAttributionSchedule {
	return &DefaultAttributionSchedule{
		Code:         d.Code,
		Title:        d.Title,
		Source:       d.Source,
		ListPrice:    d.ListPrice,
		DiscountRate: d.DiscountRate,
		Threshold:    d.Threshold,
		ExpiresAt:    d.ExpiresAt,
		FloorValue:   d.FloorValue,
		Cost:         d.Cost,
		Name:         d.Name,
		Status:       d.Status,
	}
}

func (d *DefaultAttributionSchedule) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDefaultAttributionSchedule starts a default attribution schedule in status proposed.
func NewDefaultAttributionSchedule(code string, title string) *DefaultAttributionSchedule {
	return &DefaultAttributionSchedule{
		Code:         code,
		Title:        title,
		Source:       "",
		ListPrice:    0.0,
		DiscountRate: 0.0,
		Threshold:    0.0,
		ExpiresAt:    0,
		FloorValue:   0.0,
		Cost:         0.0,
		Name:         "",
		Status:       DefaultAttributionScheduleStatusProposed,
	}
}

// DefaultAttributionScheduleRule is a rule a default attribution schedule must pass. Check returns its
// problems, or none.
type DefaultAttributionScheduleRule interface {
	Check(item *DefaultAttributionSchedule) []string
}

type DefaultAttributionScheduleTitleLengthRule struct {
	MaxLength int
}

var _ DefaultAttributionScheduleRule = (*DefaultAttributionScheduleTitleLengthRule)(nil)

func (d *DefaultAttributionScheduleTitleLengthRule) Check(item *DefaultAttributionSchedule) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultAttributionScheduleRequiredSourceRule struct {
	Message string
}

var _ DefaultAttributionScheduleRule = (*DefaultAttributionScheduleRequiredSourceRule)(nil)

func (d *DefaultAttributionScheduleRequiredSourceRule) Check(item *DefaultAttributionSchedule) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAttributionScheduleExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultAttributionScheduleRule = (*DefaultAttributionScheduleExpiresAtRangeRule)(nil)

func (d *DefaultAttributionScheduleExpiresAtRangeRule) Check(item *DefaultAttributionSchedule) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultAttributionScheduleNameLengthRule struct {
	MaxLength int
}

var _ DefaultAttributionScheduleRule = (*DefaultAttributionScheduleNameLengthRule)(nil)

func (d *DefaultAttributionScheduleNameLengthRule) Check(item *DefaultAttributionSchedule) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultAttributionScheduleValidator runs every rule of a default attribution schedule.
type DefaultAttributionScheduleValidator struct {
	Rules []DefaultAttributionScheduleRule
}

func (d *DefaultAttributionScheduleValidator) Validate(item *DefaultAttributionSchedule) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultAttributionScheduleValidator) RequireValid(item *DefaultAttributionSchedule) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultAttributionScheduleValidator) ValidateAll(items []*DefaultAttributionSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultAttributionScheduleValidator() *DefaultAttributionScheduleValidator {
	return &DefaultAttributionScheduleValidator{
		Rules: []DefaultAttributionScheduleRule{
			&DefaultAttributionScheduleTitleLengthRule{MaxLength: 32},
			&DefaultAttributionScheduleRequiredSourceRule{Message: "default attribution schedule needs a value"},
			&DefaultAttributionScheduleExpiresAtRangeRule{Min: 1000, Max: 86400},
			&DefaultAttributionScheduleNameLengthRule{MaxLength: 86400},
		},
	}
}

// DefaultAttributionScheduleStore keeps default attribution schedules by code.
type DefaultAttributionScheduleStore interface {
	Find(code string) (*DefaultAttributionSchedule, bool)
	Save(item *DefaultAttributionSchedule)
	Remove(code string) bool
	List() []*DefaultAttributionSchedule
}

// MemoryDefaultAttributionScheduleStore keeps records in memory, in the order they were first saved.
type MemoryDefaultAttributionScheduleStore struct {
	Items map[string]*DefaultAttributionSchedule
	Order []string
}

var _ DefaultAttributionScheduleStore = (*MemoryDefaultAttributionScheduleStore)(nil)

func (m *MemoryDefaultAttributionScheduleStore) Find(code string) (*DefaultAttributionSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultAttributionScheduleStore) Save(item *DefaultAttributionSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultAttributionScheduleStore) Remove(code string) bool {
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

func (m *MemoryDefaultAttributionScheduleStore) List() []*DefaultAttributionSchedule {
	out := []*DefaultAttributionSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultAttributionScheduleStore() DefaultAttributionScheduleStore {
	return &MemoryDefaultAttributionScheduleStore{
		Items: map[string]*DefaultAttributionSchedule{},
		Order: []string{},
	}
}

// CachedDefaultAttributionScheduleStore serves reads from a short-lived cache in front of another store.
type CachedDefaultAttributionScheduleStore struct {
	Inner  DefaultAttributionScheduleStore
	Cache  *cache.TTLCache[*DefaultAttributionSchedule]
	Hits   int
	Misses int
}

var _ DefaultAttributionScheduleStore = (*CachedDefaultAttributionScheduleStore)(nil)

func (c *CachedDefaultAttributionScheduleStore) Find(code string) (*DefaultAttributionSchedule, bool) {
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

func (c *CachedDefaultAttributionScheduleStore) Save(item *DefaultAttributionSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultAttributionScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultAttributionScheduleStore) List() []*DefaultAttributionSchedule {
	return c.Inner.List()
}

func NewCachedDefaultAttributionScheduleStore(inner DefaultAttributionScheduleStore, ttl int, clockValue clock.Clock) DefaultAttributionScheduleStore {
	return &CachedDefaultAttributionScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultAttributionSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultAttributionScheduleQuery selects default attribution schedules. Empty fields match all.
type DefaultAttributionScheduleQuery struct {
	Source       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (d *DefaultAttributionScheduleQuery) Matches(item *DefaultAttributionSchedule) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
		return false
	}
	if item.ListPrice < d.MinListPrice {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultAttributionScheduleQuery) Apply(items []*DefaultAttributionSchedule) []*DefaultAttributionSchedule {
	matched := collections.Filter(items, func(candidate *DefaultAttributionSchedule) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultAttributionSchedules(store DefaultAttributionScheduleStore, query *DefaultAttributionScheduleQuery) []*DefaultAttributionSchedule {
	return query.Apply(store.List())
}

// DefaultAttributionScheduleModifier is one step of the default attribution schedule calculation.
type DefaultAttributionScheduleModifier interface {
	Describe() string
	Adjust(item *DefaultAttributionSchedule, value float64) float64
}

type CapDefaultAttributionScheduleAdjuster struct {
	Cap float64
}

var _ DefaultAttributionScheduleModifier = (*CapDefaultAttributionScheduleAdjuster)(nil)

func (c *CapDefaultAttributionScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultAttributionScheduleAdjuster) Adjust(item *DefaultAttributionSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedDefaultAttributionScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultAttributionScheduleModifier = (*FlaggedDefaultAttributionScheduleAdjuster)(nil)

func (f *FlaggedDefaultAttributionScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultAttributionScheduleAdjuster) Adjust(item *DefaultAttributionSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumDefaultAttributionScheduleAdjuster struct {
	Minimum float64
}

var _ DefaultAttributionScheduleModifier = (*MinimumDefaultAttributionScheduleAdjuster)(nil)

func (m *MinimumDefaultAttributionScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultAttributionScheduleAdjuster) Adjust(item *DefaultAttributionSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceDefaultAttributionScheduleAdjuster struct {
	Factors map[string]float64
}

var _ DefaultAttributionScheduleModifier = (*SourceDefaultAttributionScheduleAdjuster)(nil)

func (s *SourceDefaultAttributionScheduleAdjuster) Describe() string {
	return "by source"
}

func (s *SourceDefaultAttributionScheduleAdjuster) Adjust(item *DefaultAttributionSchedule, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DefaultAttributionScheduleThresholdOffsetAdjuster struct {
	Weight float64
}

var _ DefaultAttributionScheduleModifier = (*DefaultAttributionScheduleThresholdOffsetAdjuster)(nil)

func (d *DefaultAttributionScheduleThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", d.Weight)
}

func (d *DefaultAttributionScheduleThresholdOffsetAdjuster) Adjust(item *DefaultAttributionSchedule, value float64) float64 {
	return value + item.Threshold*d.Weight
}

type RoundingDefaultAttributionScheduleAdjuster struct {
	Step float64
}

var _ DefaultAttributionScheduleModifier = (*RoundingDefaultAttributionScheduleAdjuster)(nil)

func (r *RoundingDefaultAttributionScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultAttributionScheduleAdjuster) Adjust(item *DefaultAttributionSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DefaultAttributionScheduleEngine runs the default attribution schedule steps in order and keeps a trace of
// each.
type DefaultAttributionScheduleEngine struct {
	Steps   []DefaultAttributionScheduleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultAttributionScheduleEngine) Evaluate(item *DefaultAttributionSchedule) float64 {
	current := item.WeightedLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultAttributionScheduleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultAttributionScheduleEngine) EvaluateAll(items []*DefaultAttributionSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultAttributionScheduleEngine(flagsValue *flags.Registry) *DefaultAttributionScheduleEngine {
	return &DefaultAttributionScheduleEngine{
		Steps: []DefaultAttributionScheduleModifier{
			&CapDefaultAttributionScheduleAdjuster{Cap: 5201.0},
			&FlaggedDefaultAttributionScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "default-attribution-schedule-legacy",
				Percent: -7.4,
			},
			&MinimumDefaultAttributionScheduleAdjuster{Minimum: 24.7},
			&SourceDefaultAttributionScheduleAdjuster{Factors: map[string]float64{"north": 0.82}},
			&DefaultAttributionScheduleThresholdOffsetAdjuster{Weight: 0.23},
			&RoundingDefaultAttributionScheduleAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 44970.8,
	}
}

// DefaultAttributionScheduleView how screens and exports show a default attribution schedule.
type DefaultAttributionScheduleView struct {
	Code             string
	Title            string
	SourceText       string
	ListPrice        string
	DiscountRateText string
	Threshold        string
	ExpiresAt        string
	FloorValue       string
	Cost             string
	Name             string
	StatusLabel      string
}

func ToDefaultAttributionScheduleView(item *DefaultAttributionSchedule) *DefaultAttributionScheduleView {
	return &DefaultAttributionScheduleView{
		Code:             text.Truncate(item.Code, 80),
		Title:            item.Title,
		SourceText:       item.Source,
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Cost:             strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Name:             item.Name,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultAttributionScheduleViews(items []*DefaultAttributionSchedule) []*DefaultAttributionScheduleView {
	views := []*DefaultAttributionScheduleView{}
	for _, item := range items {
		views = append(views, ToDefaultAttributionScheduleView(item))
	}
	return views
}

func SumDefaultAttributionScheduleView(view *DefaultAttributionScheduleView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedListPrice + parsedDiscountRate + parsedThreshold, nil
}

// DefaultAttributionScheduleReport totals of default attribution schedules by source.
type DefaultAttributionScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultAttributionScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultAttributionScheduleReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultAttributionScheduleReport(title string, items []*DefaultAttributionSchedule, clockValue clock.Clock) *DefaultAttributionScheduleReport {
	groups := collections.GroupBy(items, func(entry *DefaultAttributionSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultAttributionSchedule) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultAttributionScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeDefaultAttributionSchedule runs the default retry policy against a probe that succeeds late.
func ProbeDefaultAttributionSchedule() int {
	policy := retry.DefaultPolicy("default-attribution-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// DefaultAttributionScheduleBudgetFit counts how many amounts fit in a budget of 39579.0, in order.
func DefaultAttributionScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39579.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DefaultAttributionScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
