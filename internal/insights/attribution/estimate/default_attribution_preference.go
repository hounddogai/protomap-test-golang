package estimate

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

// DefaultAttributionPreferenceStatus where a default attribution preference is in its life cycle.
type DefaultAttributionPreferenceStatus string

const (
	DefaultAttributionPreferenceStatusIdle     DefaultAttributionPreferenceStatus = "idle"
	DefaultAttributionPreferenceStatusWarming  DefaultAttributionPreferenceStatus = "warming"
	DefaultAttributionPreferenceStatusReady    DefaultAttributionPreferenceStatus = "ready"
	DefaultAttributionPreferenceStatusDraining DefaultAttributionPreferenceStatus = "draining"
	DefaultAttributionPreferenceStatusStopped  DefaultAttributionPreferenceStatus = "stopped"
)

// DefaultAttributionPreference is the record of a default attribution preference and its current status.
type DefaultAttributionPreference struct {
	Code     string
	Label    string
	StoreID  string
	Summary  string
	Visible  bool
	Active   bool
	Quantity int
	Status   DefaultAttributionPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAttributionPreference) IsTerminal() bool {
	switch d.Status {
	case DefaultAttributionPreferenceStatusStopped:
		return true
	}
	return false
}

func (d *DefaultAttributionPreference) CanMoveTo(next DefaultAttributionPreferenceStatus) bool {
	switch d.Status {
	case DefaultAttributionPreferenceStatusIdle:
		return next == DefaultAttributionPreferenceStatusWarming || next == DefaultAttributionPreferenceStatusStopped
	case DefaultAttributionPreferenceStatusWarming:
		switch next {
		case DefaultAttributionPreferenceStatusDraining, DefaultAttributionPreferenceStatusStopped:
			return true
		}
		return false
	case DefaultAttributionPreferenceStatusReady:
		return next == DefaultAttributionPreferenceStatusDraining || next == DefaultAttributionPreferenceStatusStopped
	case DefaultAttributionPreferenceStatusDraining:
		return next == DefaultAttributionPreferenceStatusStopped
	}
	return false
}

func (d *DefaultAttributionPreference) MoveTo(next DefaultAttributionPreferenceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default attribution preference %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultAttributionPreference) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default attribution preference", d.Code)
}

func (d *DefaultAttributionPreference) MeasuredValue() float64 {
	return float64(d.Quantity)
}

func (d *DefaultAttributionPreference) Copy() *DefaultAttributionPreference {
	return &DefaultAttributionPreference{
		Code:     d.Code,
		Label:    d.Label,
		StoreID:  d.StoreID,
		Summary:  d.Summary,
		Visible:  d.Visible,
		Active:   d.Active,
		Quantity: d.Quantity,
		Status:   d.Status,
	}
}

func (d *DefaultAttributionPreference) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultAttributionPreference starts a default attribution preference in status idle.
func NewDefaultAttributionPreference(code string, label string) *DefaultAttributionPreference {
	return &DefaultAttributionPreference{
		Code:     code,
		Label:    label,
		StoreID:  "",
		Summary:  "",
		Visible:  false,
		Active:   false,
		Quantity: 0,
		Status:   DefaultAttributionPreferenceStatusIdle,
	}
}

// DefaultAttributionPreferenceRule is a rule a default attribution preference must pass. Check returns its
// problems, or none.
type DefaultAttributionPreferenceRule interface {
	Check(item *DefaultAttributionPreference) []string
}

type DefaultAttributionPreferenceRequiredLabelRule struct {
	Message string
}

var _ DefaultAttributionPreferenceRule = (*DefaultAttributionPreferenceRequiredLabelRule)(nil)

func (d *DefaultAttributionPreferenceRequiredLabelRule) Check(item *DefaultAttributionPreference) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAttributionPreferenceAllowedLabelRule struct {
	Allowed []string
}

var _ DefaultAttributionPreferenceRule = (*DefaultAttributionPreferenceAllowedLabelRule)(nil)

func (d *DefaultAttributionPreferenceAllowedLabelRule) Check(item *DefaultAttributionPreference) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is blocked", item.Label)}
	}
	return []string{}
}

type DefaultAttributionPreferenceRequiredCodeRule struct {
	Message string
}

var _ DefaultAttributionPreferenceRule = (*DefaultAttributionPreferenceRequiredCodeRule)(nil)

func (d *DefaultAttributionPreferenceRequiredCodeRule) Check(item *DefaultAttributionPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAttributionPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ DefaultAttributionPreferenceRule = (*DefaultAttributionPreferenceCodeLengthRule)(nil)

func (d *DefaultAttributionPreferenceCodeLengthRule) Check(item *DefaultAttributionPreference) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultAttributionPreferenceRequiredSummaryRule struct {
	Message string
}

var _ DefaultAttributionPreferenceRule = (*DefaultAttributionPreferenceRequiredSummaryRule)(nil)

func (d *DefaultAttributionPreferenceRequiredSummaryRule) Check(item *DefaultAttributionPreference) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAttributionPreferenceCodePrefixRule struct {
	Prefix string
}

var _ DefaultAttributionPreferenceRule = (*DefaultAttributionPreferenceCodePrefixRule)(nil)

func (d *DefaultAttributionPreferenceCodePrefixRule) Check(item *DefaultAttributionPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultAttributionPreferenceValidator runs every rule of a default attribution preference.
type DefaultAttributionPreferenceValidator struct {
	Rules []DefaultAttributionPreferenceRule
}

func (d *DefaultAttributionPreferenceValidator) Validate(item *DefaultAttributionPreference) []string {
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

func (d *DefaultAttributionPreferenceValidator) RequireValid(item *DefaultAttributionPreference) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultAttributionPreferenceValidator) ValidateAll(items []*DefaultAttributionPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultAttributionPreferenceValidator() *DefaultAttributionPreferenceValidator {
	return &DefaultAttributionPreferenceValidator{
		Rules: []DefaultAttributionPreferenceRule{
			&DefaultAttributionPreferenceRequiredLabelRule{
				Message: "default attribution preference needs a value",
			},
			&DefaultAttributionPreferenceAllowedLabelRule{Allowed: []string{"weighted", "legacy", "regional"}},
			&DefaultAttributionPreferenceRequiredCodeRule{
				Message: "default attribution preference needs this field",
			},
			&DefaultAttributionPreferenceCodeLengthRule{MaxLength: 3600},
			&DefaultAttributionPreferenceRequiredSummaryRule{
				Message: "default attribution preference needs this field",
			},
			&DefaultAttributionPreferenceCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// DefaultAttributionPreferenceStore keeps default attribution preferences by code.
type DefaultAttributionPreferenceStore interface {
	Find(code string) (*DefaultAttributionPreference, bool)
	Save(item *DefaultAttributionPreference)
	Remove(code string) bool
	List() []*DefaultAttributionPreference
}

// MemoryDefaultAttributionPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryDefaultAttributionPreferenceStore struct {
	Items map[string]*DefaultAttributionPreference
	Order []string
}

var _ DefaultAttributionPreferenceStore = (*MemoryDefaultAttributionPreferenceStore)(nil)

func (m *MemoryDefaultAttributionPreferenceStore) Find(code string) (*DefaultAttributionPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultAttributionPreferenceStore) Save(item *DefaultAttributionPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultAttributionPreferenceStore) Remove(code string) bool {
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

func (m *MemoryDefaultAttributionPreferenceStore) List() []*DefaultAttributionPreference {
	out := []*DefaultAttributionPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultAttributionPreferenceStore() DefaultAttributionPreferenceStore {
	return &MemoryDefaultAttributionPreferenceStore{
		Items: map[string]*DefaultAttributionPreference{},
		Order: []string{},
	}
}

// CachedDefaultAttributionPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedDefaultAttributionPreferenceStore struct {
	Inner  DefaultAttributionPreferenceStore
	Cache  *cache.TTLCache[*DefaultAttributionPreference]
	Hits   int
	Misses int
}

var _ DefaultAttributionPreferenceStore = (*CachedDefaultAttributionPreferenceStore)(nil)

func (c *CachedDefaultAttributionPreferenceStore) Find(code string) (*DefaultAttributionPreference, bool) {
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

func (c *CachedDefaultAttributionPreferenceStore) Save(item *DefaultAttributionPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultAttributionPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultAttributionPreferenceStore) List() []*DefaultAttributionPreference {
	return c.Inner.List()
}

func NewCachedDefaultAttributionPreferenceStore(inner DefaultAttributionPreferenceStore, ttl int, clockValue clock.Clock) DefaultAttributionPreferenceStore {
	return &CachedDefaultAttributionPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultAttributionPreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultAttributionPreferenceQuery selects default attribution preferences. Empty fields match all.
type DefaultAttributionPreferenceQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (d *DefaultAttributionPreferenceQuery) Matches(item *DefaultAttributionPreference) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Quantity < d.MinQuantity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultAttributionPreferenceQuery) Apply(items []*DefaultAttributionPreference) []*DefaultAttributionPreference {
	matched := collections.Filter(items, func(candidate *DefaultAttributionPreference) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultAttributionPreferences(store DefaultAttributionPreferenceStore, query *DefaultAttributionPreferenceQuery) []*DefaultAttributionPreference {
	return query.Apply(store.List())
}

// DefaultAttributionPreferenceAdjuster is one step of the default attribution preference calculation.
type DefaultAttributionPreferenceAdjuster interface {
	Describe() string
	Adjust(item *DefaultAttributionPreference, value float64) float64
}

type DefaultAttributionPreferenceQuantityOffsetAdjuster struct {
	Weight float64
}

var _ DefaultAttributionPreferenceAdjuster = (*DefaultAttributionPreferenceQuantityOffsetAdjuster)(nil)

func (d *DefaultAttributionPreferenceQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", d.Weight)
}

func (d *DefaultAttributionPreferenceQuantityOffsetAdjuster) Adjust(item *DefaultAttributionPreference, value float64) float64 {
	return value + float64(item.Quantity)*d.Weight
}

type MinimumDefaultAttributionPreferenceAdjuster struct {
	Minimum float64
}

var _ DefaultAttributionPreferenceAdjuster = (*MinimumDefaultAttributionPreferenceAdjuster)(nil)

func (m *MinimumDefaultAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultAttributionPreferenceAdjuster) Adjust(item *DefaultAttributionPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDefaultAttributionPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultAttributionPreferenceAdjuster = (*TieredDefaultAttributionPreferenceAdjuster)(nil)

func (tdapa *TieredDefaultAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdapa.Bounds))
}

func (tdapa *TieredDefaultAttributionPreferenceAdjuster) Adjust(item *DefaultAttributionPreference, value float64) float64 {
	for index := range len(tdapa.Bounds) {
		if value <= tdapa.Bounds[index] && index < len(tdapa.Rates) {
			return value * tdapa.Rates[index]
		}
	}
	return value
}

type FlaggedDefaultAttributionPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultAttributionPreferenceAdjuster = (*FlaggedDefaultAttributionPreferenceAdjuster)(nil)

func (f *FlaggedDefaultAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultAttributionPreferenceAdjuster) Adjust(item *DefaultAttributionPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelDefaultAttributionPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ DefaultAttributionPreferenceAdjuster = (*LabelDefaultAttributionPreferenceAdjuster)(nil)

func (l *LabelDefaultAttributionPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDefaultAttributionPreferenceAdjuster) Adjust(item *DefaultAttributionPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentDefaultAttributionPreferenceAdjuster struct {
	Percent float64
}

var _ DefaultAttributionPreferenceAdjuster = (*PercentDefaultAttributionPreferenceAdjuster)(nil)

func (p *PercentDefaultAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultAttributionPreferenceAdjuster) Adjust(item *DefaultAttributionPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultAttributionPreferenceEngine runs the default attribution preference steps in order and keeps a trace
// of each.
type DefaultAttributionPreferenceEngine struct {
	Steps   []DefaultAttributionPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultAttributionPreferenceEngine) Run(item *DefaultAttributionPreference) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultAttributionPreferenceEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultAttributionPreferenceEngine) EvaluateAll(items []*DefaultAttributionPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultAttributionPreferenceEngine(flagsValue *flags.Registry) *DefaultAttributionPreferenceEngine {
	return &DefaultAttributionPreferenceEngine{
		Steps: []DefaultAttributionPreferenceAdjuster{
			&DefaultAttributionPreferenceQuantityOffsetAdjuster{Weight: 1.43},
			&MinimumDefaultAttributionPreferenceAdjuster{Minimum: 25.4},
			&TieredDefaultAttributionPreferenceAdjuster{
				Bounds: []float64{6051.0, 9378.0},
				Rates:  []float64{0.88, 0.92},
			},
			&FlaggedDefaultAttributionPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "default-attribution-preference-batched",
				Percent: 0.3,
			},
			&LabelDefaultAttributionPreferenceAdjuster{Factors: map[string]float64{"online": 1.33}},
			&PercentDefaultAttributionPreferenceAdjuster{Percent: 0.8},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 36401.3,
	}
}

// DefaultAttributionPreferenceReport totals of default attribution preferences by label.
type DefaultAttributionPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultAttributionPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultAttributionPreferenceReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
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

func BuildDefaultAttributionPreferenceReport(title string, items []*DefaultAttributionPreference, clockValue clock.Clock) *DefaultAttributionPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &DefaultAttributionPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DefaultAttributionPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// DefaultAttributionPreferenceBudgetFit counts how many amounts fit in a budget of 75521.0, in order.
func DefaultAttributionPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75521.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeDefaultAttributionPreference runs the default retry policy against a probe that succeeds late.
func ProbeDefaultAttributionPreference() int {
	policy := retry.DefaultPolicy("default-attribution-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
