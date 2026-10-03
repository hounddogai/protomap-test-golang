package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPlanogramRecordStatus where a default planogram record is in its life cycle.
type DefaultPlanogramRecordStatus string

const (
	DefaultPlanogramRecordStatusProposed  DefaultPlanogramRecordStatus = "proposed"
	DefaultPlanogramRecordStatusApproved  DefaultPlanogramRecordStatus = "approved"
	DefaultPlanogramRecordStatusRejected  DefaultPlanogramRecordStatus = "rejected"
	DefaultPlanogramRecordStatusWithdrawn DefaultPlanogramRecordStatus = "withdrawn"
)

// DefaultPlanogramRecord is a default planogram record. Its code is unique within a tenant.
type DefaultPlanogramRecord struct {
	Code       string
	Name       string
	WindowDays int
	Locale     string
	Timezone   string
	Aisle      string
	UpdatedAt  int
	Tags       []string
	Status     DefaultPlanogramRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPlanogramRecord) IsTerminal() bool {
	switch d.Status {
	case DefaultPlanogramRecordStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultPlanogramRecord) CanMoveTo(next DefaultPlanogramRecordStatus) bool {
	switch d.Status {
	case DefaultPlanogramRecordStatusProposed:
		return next == DefaultPlanogramRecordStatusWithdrawn
	case DefaultPlanogramRecordStatusApproved:
		switch next {
		case DefaultPlanogramRecordStatusRejected, DefaultPlanogramRecordStatusWithdrawn:
			return true
		}
		return false
	case DefaultPlanogramRecordStatusRejected:
		switch next {
		case DefaultPlanogramRecordStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultPlanogramRecord) MoveTo(next DefaultPlanogramRecordStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default planogram record %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultPlanogramRecord) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DefaultPlanogramRecord) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DefaultPlanogramRecord) EffectiveLoad() float64 {
	return math.Round(float64(d.WindowDays)*float64(d.UpdatedAt)*100) / 100
}

func (d *DefaultPlanogramRecord) Copy() *DefaultPlanogramRecord {
	return &DefaultPlanogramRecord{
		Code:       d.Code,
		Name:       d.Name,
		WindowDays: d.WindowDays,
		Locale:     d.Locale,
		Timezone:   d.Timezone,
		Aisle:      d.Aisle,
		UpdatedAt:  d.UpdatedAt,
		Tags:       d.Tags,
		Status:     d.Status,
	}
}

func (d *DefaultPlanogramRecord) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDefaultPlanogramRecord starts a default planogram record in status proposed.
func NewDefaultPlanogramRecord(code string, name string) *DefaultPlanogramRecord {
	return &DefaultPlanogramRecord{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Locale:     "",
		Timezone:   "",
		Aisle:      "",
		UpdatedAt:  0,
		Tags:       []string{},
		Status:     DefaultPlanogramRecordStatusProposed,
	}
}

// DefaultPlanogramRecordRule is a rule a default planogram record must pass. Check returns its problems, or
// none.
type DefaultPlanogramRecordRule interface {
	Check(item *DefaultPlanogramRecord) []string
}

type DefaultPlanogramRecordLocaleLengthRule struct {
	MaxLength int
}

var _ DefaultPlanogramRecordRule = (*DefaultPlanogramRecordLocaleLengthRule)(nil)

func (d *DefaultPlanogramRecordLocaleLengthRule) Check(item *DefaultPlanogramRecord) []string {
	size := len(item.Locale)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultPlanogramRecordTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ DefaultPlanogramRecordRule = (*DefaultPlanogramRecordTagsLimitRule)(nil)

func (d *DefaultPlanogramRecordTagsLimitRule) Check(item *DefaultPlanogramRecord) []string {
	problems := []string{}
	if len(item.Tags) > d.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), d.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(d.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type DefaultPlanogramRecordUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultPlanogramRecordRule = (*DefaultPlanogramRecordUpdatedAtRangeRule)(nil)

func (d *DefaultPlanogramRecordUpdatedAtRangeRule) Check(item *DefaultPlanogramRecord) []string {
	value := item.UpdatedAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DefaultPlanogramRecordValidatorExtra runs every rule of a default planogram record.
type DefaultPlanogramRecordValidatorExtra struct {
	Rules []DefaultPlanogramRecordRule
}

func (d *DefaultPlanogramRecordValidatorExtra) Validate(item *DefaultPlanogramRecord) []string {
	problems := []string{}
	for _, ruleValue := range d.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultPlanogramRecordValidatorExtra) RequireValid(item *DefaultPlanogramRecord) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPlanogramRecordValidatorExtra) ValidateAll(items []*DefaultPlanogramRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPlanogramRecordValidator() *DefaultPlanogramRecordValidatorExtra {
	return &DefaultPlanogramRecordValidatorExtra{
		Rules: []DefaultPlanogramRecordRule{
			&DefaultPlanogramRecordLocaleLengthRule{MaxLength: 64},
			&DefaultPlanogramRecordTagsLimitRule{MaxCount: 1000, Banned: []string{"global"}},
			&DefaultPlanogramRecordUpdatedAtRangeRule{Min: 255, Max: 1000},
		},
	}
}

// DefaultPlanogramRecordStore keeps default planogram records by code.
type DefaultPlanogramRecordStore interface {
	Find(code string) (*DefaultPlanogramRecord, bool)
	Save(item *DefaultPlanogramRecord)
	Remove(code string) bool
	List() []*DefaultPlanogramRecord
}

// MemoryDefaultPlanogramRecordStore keeps records in memory, in the order they were first saved.
type MemoryDefaultPlanogramRecordStore struct {
	Items map[string]*DefaultPlanogramRecord
	Order []string
}

var _ DefaultPlanogramRecordStore = (*MemoryDefaultPlanogramRecordStore)(nil)

func (m *MemoryDefaultPlanogramRecordStore) Find(code string) (*DefaultPlanogramRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultPlanogramRecordStore) Save(item *DefaultPlanogramRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultPlanogramRecordStore) Remove(code string) bool {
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

func (m *MemoryDefaultPlanogramRecordStore) List() []*DefaultPlanogramRecord {
	out := []*DefaultPlanogramRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultPlanogramRecordStore() DefaultPlanogramRecordStore {
	return &MemoryDefaultPlanogramRecordStore{Items: map[string]*DefaultPlanogramRecord{}, Order: []string{}}
}

// CachedDefaultPlanogramRecordStore serves reads from a short-lived cache in front of another store.
type CachedDefaultPlanogramRecordStore struct {
	Inner  DefaultPlanogramRecordStore
	Cache  *cache.TTLCache[*DefaultPlanogramRecord]
	Hits   int
	Misses int
}

var _ DefaultPlanogramRecordStore = (*CachedDefaultPlanogramRecordStore)(nil)

func (c *CachedDefaultPlanogramRecordStore) Find(code string) (*DefaultPlanogramRecord, bool) {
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

func (c *CachedDefaultPlanogramRecordStore) Save(item *DefaultPlanogramRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultPlanogramRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultPlanogramRecordStore) List() []*DefaultPlanogramRecord {
	return c.Inner.List()
}

func NewCachedDefaultPlanogramRecordStore(inner DefaultPlanogramRecordStore, ttl int, clockValue clock.Clock) DefaultPlanogramRecordStore {
	return &CachedDefaultPlanogramRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultPlanogramRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultPlanogramRecordQuery selects default planogram records. Empty fields match all.
type DefaultPlanogramRecordQuery struct {
	Locale        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (d *DefaultPlanogramRecordQuery) Matches(item *DefaultPlanogramRecord) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.WindowDays < d.MinWindowDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultPlanogramRecordQuery) Apply(items []*DefaultPlanogramRecord) []*DefaultPlanogramRecord {
	matched := collections.Filter(items, func(candidate *DefaultPlanogramRecord) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultPlanogramRecords(store DefaultPlanogramRecordStore, query *DefaultPlanogramRecordQuery) []*DefaultPlanogramRecord {
	return query.Apply(store.List())
}

// DefaultPlanogramRecordModifier is one step of the default planogram record calculation.
type DefaultPlanogramRecordModifier interface {
	Describe() string
	Adjust(item *DefaultPlanogramRecord, value float64) float64
}

type FlaggedDefaultPlanogramRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultPlanogramRecordModifier = (*FlaggedDefaultPlanogramRecordAdjuster)(nil)

func (f *FlaggedDefaultPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultPlanogramRecordAdjuster) Adjust(item *DefaultPlanogramRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LocaleDefaultPlanogramRecordAdjuster struct {
	Factors map[string]float64
}

var _ DefaultPlanogramRecordModifier = (*LocaleDefaultPlanogramRecordAdjuster)(nil)

func (l *LocaleDefaultPlanogramRecordAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleDefaultPlanogramRecordAdjuster) Adjust(item *DefaultPlanogramRecord, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumDefaultPlanogramRecordAdjuster struct {
	Minimum float64
}

var _ DefaultPlanogramRecordModifier = (*MinimumDefaultPlanogramRecordAdjuster)(nil)

func (m *MinimumDefaultPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultPlanogramRecordAdjuster) Adjust(item *DefaultPlanogramRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type DefaultPlanogramRecordUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ DefaultPlanogramRecordModifier = (*DefaultPlanogramRecordUpdatedAtOffsetAdjuster)(nil)

func (d *DefaultPlanogramRecordUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", d.Weight)
}

func (d *DefaultPlanogramRecordUpdatedAtOffsetAdjuster) Adjust(item *DefaultPlanogramRecord, value float64) float64 {
	return value + float64(item.UpdatedAt)*d.Weight
}

type RoundingDefaultPlanogramRecordAdjuster struct {
	Step float64
}

var _ DefaultPlanogramRecordModifier = (*RoundingDefaultPlanogramRecordAdjuster)(nil)

func (r *RoundingDefaultPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultPlanogramRecordAdjuster) Adjust(item *DefaultPlanogramRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapDefaultPlanogramRecordAdjuster struct {
	Cap float64
}

var _ DefaultPlanogramRecordModifier = (*CapDefaultPlanogramRecordAdjuster)(nil)

func (c *CapDefaultPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultPlanogramRecordAdjuster) Adjust(item *DefaultPlanogramRecord, value float64) float64 {
	return min(value, c.Cap)
}

// DefaultPlanogramRecordEngineExtra runs the default planogram record steps in order and keeps a trace of
// each.
type DefaultPlanogramRecordEngineExtra struct {
	Steps   []DefaultPlanogramRecordModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPlanogramRecordEngineExtra) Evaluate(item *DefaultPlanogramRecord) float64 {
	current := item.EffectiveLoad()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultPlanogramRecordEngineExtra) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPlanogramRecordEngineExtra) EvaluateAll(items []*DefaultPlanogramRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultPlanogramRecordEngine(flagsValue *flags.Registry) *DefaultPlanogramRecordEngineExtra {
	return &DefaultPlanogramRecordEngineExtra{
		Steps: []DefaultPlanogramRecordModifier{
			&FlaggedDefaultPlanogramRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "default-planogram-record-regional",
				Percent: 4.2,
			},
			&LocaleDefaultPlanogramRecordAdjuster{
				Factors: map[string]float64{"central": 1.35, "south": 1.15, "retail": 0.72},
			},
			&MinimumDefaultPlanogramRecordAdjuster{Minimum: 0.3},
			&DefaultPlanogramRecordUpdatedAtOffsetAdjuster{Weight: 0.49},
			&RoundingDefaultPlanogramRecordAdjuster{Step: 0.25},
			&CapDefaultPlanogramRecordAdjuster{Cap: 17994.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 15290.8,
	}
}

// DefaultPlanogramRecordReport totals of default planogram records by locale.
type DefaultPlanogramRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultPlanogramRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultPlanogramRecordReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"locale", "count", "total", "share"})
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

func BuildDefaultPlanogramRecordReport(title string, items []*DefaultPlanogramRecord, clockValue clock.Clock) *DefaultPlanogramRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &DefaultPlanogramRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultPlanogramRecordBudgetFit counts how many amounts fit in a budget of 19809.0, in order.
func DefaultPlanogramRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19809.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDefaultPlanogramRecordCode puts a default planogram record code in its canonical DPR- form.
func NormalizeDefaultPlanogramRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DPR-") {
		return clean
	}
	return fmt.Sprintf("DPR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultPlanogramRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func DefaultPlanogramRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
