package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandTierStatus where a demand tier is in its life cycle.
type DemandTierStatus string

const (
	DemandTierStatusPlanned    DemandTierStatus = "planned"
	DemandTierStatusScheduled  DemandTierStatus = "scheduled"
	DemandTierStatusInProgress DemandTierStatus = "in_progress"
	DemandTierStatusCompleted  DemandTierStatus = "completed"
	DemandTierStatusCancelled  DemandTierStatus = "cancelled"
)

// DemandTier is a demand tier. Its code is unique within a tenant.
type DemandTier struct {
	Code      string
	Label     string
	Priority  int
	GraceDays int
	Minimum   float64
	Locale    string
	Status    DemandTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandTier) IsTerminal() bool {
	switch d.Status {
	case DemandTierStatusCancelled:
		return true
	}
	return false
}

func (d *DemandTier) CanMoveTo(next DemandTierStatus) bool {
	switch d.Status {
	case DemandTierStatusPlanned:
		switch next {
		case DemandTierStatusInProgress:
			return true
		}
		return false
	case DemandTierStatusScheduled:
		return next == DemandTierStatusInProgress || next == DemandTierStatusCancelled
	case DemandTierStatusInProgress:
		return next == DemandTierStatusCompleted
	case DemandTierStatusCompleted:
		switch next {
		case DemandTierStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DemandTier) MoveTo(next DemandTierStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand tier %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandTier) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DemandTier) NetLoad() float64 {
	return math.Round((float64(d.Priority)-d.Minimum)*100) / 100
}

func (d *DemandTier) Copy() *DemandTier {
	return &DemandTier{
		Code:      d.Code,
		Label:     d.Label,
		Priority:  d.Priority,
		GraceDays: d.GraceDays,
		Minimum:   d.Minimum,
		Locale:    d.Locale,
		Status:    d.Status,
	}
}

func (d *DemandTier) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDemandTier starts a demand tier in status planned.
func NewDemandTier(code string, label string) *DemandTier {
	return &DemandTier{
		Code:      code,
		Label:     label,
		Priority:  0,
		GraceDays: 0,
		Minimum:   0.0,
		Locale:    "",
		Status:    DemandTierStatusPlanned,
	}
}

// DemandTierRule is a rule a demand tier must pass. Check returns its problems, or none.
type DemandTierRule interface {
	Check(item *DemandTier) []string
}

type DemandTierMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ DemandTierRule = (*DemandTierMinimumRangeRule)(nil)

func (d *DemandTierMinimumRangeRule) Check(item *DemandTier) []string {
	value := item.Minimum
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, d.Max))
	}
	return problems
}

type DemandTierCodePrefixRule struct {
	Prefix string
}

var _ DemandTierRule = (*DemandTierCodePrefixRule)(nil)

func (d *DemandTierCodePrefixRule) Check(item *DemandTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DemandTierCodeLengthRule struct {
	MaxLength int
}

var _ DemandTierRule = (*DemandTierCodeLengthRule)(nil)

func (d *DemandTierCodeLengthRule) Check(item *DemandTier) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandTierPriorityRangeRule struct {
	Min int
	Max int
}

var _ DemandTierRule = (*DemandTierPriorityRangeRule)(nil)

func (d *DemandTierPriorityRangeRule) Check(item *DemandTier) []string {
	value := item.Priority
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, d.Max))
	}
	return problems
}

// DemandTierValidator runs every rule of a demand tier.
type DemandTierValidator struct {
	Rules []DemandTierRule
}

func (d *DemandTierValidator) Validate(item *DemandTier) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandTierValidator) RequireValid(item *DemandTier) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandTierValidator) ValidateAll(items []*DemandTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandTierValidator() *DemandTierValidator {
	return &DemandTierValidator{
		Rules: []DemandTierRule{
			&DemandTierMinimumRangeRule{Min: 9.5, Max: 3852.0},
			&DemandTierCodePrefixRule{Prefix: "OPS"},
			&DemandTierCodeLengthRule{MaxLength: 255},
			&DemandTierPriorityRangeRule{Min: 16, Max: 1000},
		},
	}
}

// DemandTierStore keeps demand tiers by code.
type DemandTierStore interface {
	Find(code string) (*DemandTier, bool)
	Save(item *DemandTier)
	Remove(code string) bool
	List() []*DemandTier
}

// MemoryDemandTierStore keeps records in memory, in the order they were first saved.
type MemoryDemandTierStore struct {
	Items map[string]*DemandTier
	Order []string
}

var _ DemandTierStore = (*MemoryDemandTierStore)(nil)

func (m *MemoryDemandTierStore) Find(code string) (*DemandTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandTierStore) Save(item *DemandTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandTierStore) Remove(code string) bool {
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

func (m *MemoryDemandTierStore) List() []*DemandTier {
	out := []*DemandTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandTierStore() DemandTierStore {
	return &MemoryDemandTierStore{Items: map[string]*DemandTier{}, Order: []string{}}
}

// CachedDemandTierStore serves reads from a short-lived cache in front of another store.
type CachedDemandTierStore struct {
	Inner  DemandTierStore
	Cache  *cache.TTLCache[*DemandTier]
	Hits   int
	Misses int
}

var _ DemandTierStore = (*CachedDemandTierStore)(nil)

func (c *CachedDemandTierStore) Find(code string) (*DemandTier, bool) {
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

func (c *CachedDemandTierStore) Save(item *DemandTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandTierStore) List() []*DemandTier {
	return c.Inner.List()
}

func NewCachedDemandTierStore(inner DemandTierStore, ttl int, clockValue clock.Clock) DemandTierStore {
	return &CachedDemandTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandTierQuery selects demand tiers. Empty fields match all.
type DemandTierQuery struct {
	Locale       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (d *DemandTierQuery) Matches(item *DemandTier) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.GraceDays < d.MinGraceDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandTierQuery) Apply(items []*DemandTier) []*DemandTier {
	matched := collections.Filter(items, func(candidate *DemandTier) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandTiers(store DemandTierStore, query *DemandTierQuery) []*DemandTier {
	return query.Apply(store.List())
}

// DemandTierAdjuster is one step of the demand tier calculation.
type DemandTierAdjuster interface {
	Describe() string
	Adjust(item *DemandTier, value float64) float64
}

type TieredDemandTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandTierAdjuster = (*TieredDemandTierAdjuster)(nil)

func (tdta *TieredDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdta.Bounds))
}

func (tdta *TieredDemandTierAdjuster) Adjust(item *DemandTier, value float64) float64 {
	for index := range len(tdta.Bounds) {
		if value <= tdta.Bounds[index] && index < len(tdta.Rates) {
			return value * tdta.Rates[index]
		}
	}
	return value
}

type PercentDemandTierAdjuster struct {
	Percent float64
}

var _ DemandTierAdjuster = (*PercentDemandTierAdjuster)(nil)

func (p *PercentDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandTierAdjuster) Adjust(item *DemandTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingDemandTierAdjuster struct {
	Step float64
}

var _ DemandTierAdjuster = (*RoundingDemandTierAdjuster)(nil)

func (r *RoundingDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandTierAdjuster) Adjust(item *DemandTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDemandTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandTierAdjuster = (*FlaggedDemandTierAdjuster)(nil)

func (f *FlaggedDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandTierAdjuster) Adjust(item *DemandTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumDemandTierAdjuster struct {
	Minimum float64
}

var _ DemandTierAdjuster = (*MinimumDemandTierAdjuster)(nil)

func (m *MinimumDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandTierAdjuster) Adjust(item *DemandTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DemandTierEngine runs the demand tier steps in order and keeps a trace of each.
type DemandTierEngine struct {
	Steps   []DemandTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandTierEngine) Compute(item *DemandTier) float64 {
	current := item.NetLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandTierEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandTierEngine) EvaluateAll(items []*DemandTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDemandTierEngine(flagsValue *flags.Registry) *DemandTierEngine {
	return &DemandTierEngine{
		Steps: []DemandTierAdjuster{
			&TieredDemandTierAdjuster{Bounds: []float64{6937.0, 7670.0}, Rates: []float64{1.02, 0.82}},
			&PercentDemandTierAdjuster{Percent: -18.9},
			&RoundingDemandTierAdjuster{Step: 1.0},
			&FlaggedDemandTierAdjuster{Flags: flagsValue, Flag: "demand-tier-lenient", Percent: 7.1},
			&MinimumDemandTierAdjuster{Minimum: 41.9},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 87484.4,
	}
}

// ProbeDemandTier runs the default retry policy against a probe that succeeds late.
func ProbeDemandTier() int {
	policy := retry.DefaultPolicy("demand-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// DemandTierBudgetFit counts how many amounts fit in a budget of 45874.0, in order.
func DemandTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45874.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyDemandTier names the band a demand tier score falls in.
func ClassifyDemandTier(score float64) string {
	if score < 31.7 {
		return "minimal"
	}
	if score < 74.6 {
		return "high"
	}
	return "low"
}

// NormalizeDemandTierCode puts a demand tier code in its canonical DT- form.
func NormalizeDemandTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DT-") {
		return clean
	}
	return fmt.Sprintf("DT-%v", strings.ReplaceAll(clean, " ", "-"))
}
