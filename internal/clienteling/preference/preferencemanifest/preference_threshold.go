package preferencemanifest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceThresholdStatus where a preference threshold is in its life cycle.
type PreferenceThresholdStatus string

const (
	PreferenceThresholdStatusPlanned    PreferenceThresholdStatus = "planned"
	PreferenceThresholdStatusScheduled  PreferenceThresholdStatus = "scheduled"
	PreferenceThresholdStatusInProgress PreferenceThresholdStatus = "in_progress"
	PreferenceThresholdStatusCompleted  PreferenceThresholdStatus = "completed"
	PreferenceThresholdStatusCancelled  PreferenceThresholdStatus = "cancelled"
)

// PreferenceThreshold is one preference threshold, with what the planners need to act on it.
type PreferenceThreshold struct {
	Code      string
	Title     string
	Ceiling   float64
	Amount    float64
	UpdatedAt int
	TaxCode   string
	Rate      float64
	Unit      string
	Status    PreferenceThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceThreshold) IsTerminal() bool {
	switch p.Status {
	case PreferenceThresholdStatusCancelled:
		return true
	}
	return false
}

func (p *PreferenceThreshold) CanMoveTo(next PreferenceThresholdStatus) bool {
	switch p.Status {
	case PreferenceThresholdStatusPlanned:
		return next == PreferenceThresholdStatusCompleted
	case PreferenceThresholdStatusScheduled:
		return next == PreferenceThresholdStatusCancelled
	case PreferenceThresholdStatusInProgress:
		return next == PreferenceThresholdStatusCompleted
	case PreferenceThresholdStatusCompleted:
		return next == PreferenceThresholdStatusCancelled
	}
	return false
}

func (p *PreferenceThreshold) MoveTo(next PreferenceThresholdStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference threshold %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PreferenceThreshold) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PreferenceThreshold) ProjectedLoad() float64 {
	return math.Round((p.Rate+p.Ceiling)*100) / 100
}

func (p *PreferenceThreshold) Copy() *PreferenceThreshold {
	return &PreferenceThreshold{
		Code:      p.Code,
		Title:     p.Title,
		Ceiling:   p.Ceiling,
		Amount:    p.Amount,
		UpdatedAt: p.UpdatedAt,
		TaxCode:   p.TaxCode,
		Rate:      p.Rate,
		Unit:      p.Unit,
		Status:    p.Status,
	}
}

func (p *PreferenceThreshold) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPreferenceThreshold starts a preference threshold in status planned.
func NewPreferenceThreshold(code string, title string) *PreferenceThreshold {
	return &PreferenceThreshold{
		Code:      code,
		Title:     title,
		Ceiling:   0.0,
		Amount:    0.0,
		UpdatedAt: 0,
		TaxCode:   "",
		Rate:      0.0,
		Unit:      "",
		Status:    PreferenceThresholdStatusPlanned,
	}
}

// PreferenceThresholdRule is a rule a preference threshold must pass. Check returns its problems, or none.
type PreferenceThresholdRule interface {
	Check(item *PreferenceThreshold) []string
}

type PreferenceThresholdUnitLengthRule struct {
	MaxLength int
}

var _ PreferenceThresholdRule = (*PreferenceThresholdUnitLengthRule)(nil)

func (p *PreferenceThresholdUnitLengthRule) Check(item *PreferenceThreshold) []string {
	size := len(item.Unit)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceThresholdRequiredCodeRule struct {
	Message string
}

var _ PreferenceThresholdRule = (*PreferenceThresholdRequiredCodeRule)(nil)

func (p *PreferenceThresholdRequiredCodeRule) Check(item *PreferenceThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceThresholdCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceThresholdRule = (*PreferenceThresholdCodeLengthRule)(nil)

func (p *PreferenceThresholdCodeLengthRule) Check(item *PreferenceThreshold) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceThresholdRequiredTaxCodeRule struct {
	Message string
}

var _ PreferenceThresholdRule = (*PreferenceThresholdRequiredTaxCodeRule)(nil)

func (p *PreferenceThresholdRequiredTaxCodeRule) Check(item *PreferenceThreshold) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PreferenceThresholdValidator runs every rule of a preference threshold.
type PreferenceThresholdValidator struct {
	Rules []PreferenceThresholdRule
}

func (p *PreferenceThresholdValidator) Validate(item *PreferenceThreshold) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceThresholdValidator) RequireValid(item *PreferenceThreshold) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceThresholdValidator) ValidateAll(items []*PreferenceThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceThresholdValidator() *PreferenceThresholdValidator {
	return &PreferenceThresholdValidator{
		Rules: []PreferenceThresholdRule{
			&PreferenceThresholdUnitLengthRule{MaxLength: 86400},
			&PreferenceThresholdRequiredCodeRule{Message: "preference threshold needs this field"},
			&PreferenceThresholdCodeLengthRule{MaxLength: 120},
			&PreferenceThresholdRequiredTaxCodeRule{Message: "preference threshold needs a value"},
		},
	}
}

// PreferenceThresholdStore keeps preference thresholds by code.
type PreferenceThresholdStore interface {
	Find(code string) (*PreferenceThreshold, bool)
	Save(item *PreferenceThreshold)
	Remove(code string) bool
	List() []*PreferenceThreshold
}

// MemoryPreferenceThresholdStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceThresholdStore struct {
	Items map[string]*PreferenceThreshold
	Order []string
}

var _ PreferenceThresholdStore = (*MemoryPreferenceThresholdStore)(nil)

func (m *MemoryPreferenceThresholdStore) Find(code string) (*PreferenceThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceThresholdStore) Save(item *PreferenceThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceThresholdStore) Remove(code string) bool {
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

func (m *MemoryPreferenceThresholdStore) List() []*PreferenceThreshold {
	out := []*PreferenceThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceThresholdStore() PreferenceThresholdStore {
	return &MemoryPreferenceThresholdStore{Items: map[string]*PreferenceThreshold{}, Order: []string{}}
}

// CachedPreferenceThresholdStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceThresholdStore struct {
	Inner  PreferenceThresholdStore
	Cache  *cache.TTLCache[*PreferenceThreshold]
	Hits   int
	Misses int
}

var _ PreferenceThresholdStore = (*CachedPreferenceThresholdStore)(nil)

func (c *CachedPreferenceThresholdStore) Find(code string) (*PreferenceThreshold, bool) {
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

func (c *CachedPreferenceThresholdStore) Save(item *PreferenceThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceThresholdStore) List() []*PreferenceThreshold {
	return c.Inner.List()
}

func NewCachedPreferenceThresholdStore(inner PreferenceThresholdStore, ttl int, clockValue clock.Clock) PreferenceThresholdStore {
	return &CachedPreferenceThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceThreshold](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceThresholdQuery selects preference thresholds. Empty fields match all.
type PreferenceThresholdQuery struct {
	Unit      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (p *PreferenceThresholdQuery) Matches(item *PreferenceThreshold) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.Amount < p.MinAmount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceThresholdQuery) Apply(items []*PreferenceThreshold) []*PreferenceThreshold {
	matched := collections.Filter(items, func(candidate *PreferenceThreshold) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceThresholds(store PreferenceThresholdStore, query *PreferenceThresholdQuery) []*PreferenceThreshold {
	return query.Apply(store.List())
}

// PreferenceThresholdAdjuster is one step of the preference threshold calculation.
type PreferenceThresholdAdjuster interface {
	Describe() string
	Adjust(item *PreferenceThreshold, value float64) float64
}

type UnitPreferenceThresholdAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceThresholdAdjuster = (*UnitPreferenceThresholdAdjuster)(nil)

func (u *UnitPreferenceThresholdAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitPreferenceThresholdAdjuster) Adjust(item *PreferenceThreshold, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPreferenceThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceThresholdAdjuster = (*FlaggedPreferenceThresholdAdjuster)(nil)

func (f *FlaggedPreferenceThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceThresholdAdjuster) Adjust(item *PreferenceThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PreferenceThresholdRateOffsetAdjuster struct {
	Weight float64
}

var _ PreferenceThresholdAdjuster = (*PreferenceThresholdRateOffsetAdjuster)(nil)

func (p *PreferenceThresholdRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", p.Weight)
}

func (p *PreferenceThresholdRateOffsetAdjuster) Adjust(item *PreferenceThreshold, value float64) float64 {
	return value + item.Rate*p.Weight
}

// PreferenceThresholdEngine runs the preference threshold steps in order and keeps a trace of each.
type PreferenceThresholdEngine struct {
	Steps   []PreferenceThresholdAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceThresholdEngine) Price(item *PreferenceThreshold) float64 {
	current := item.ProjectedLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PreferenceThresholdEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceThresholdEngine) EvaluateAll(items []*PreferenceThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPreferenceThresholdEngine(flagsValue *flags.Registry) *PreferenceThresholdEngine {
	return &PreferenceThresholdEngine{
		Steps: []PreferenceThresholdAdjuster{
			&UnitPreferenceThresholdAdjuster{
				Factors: map[string]float64{"retail": 1.22, "online": 0.98, "north": 0.71},
			},
			&FlaggedPreferenceThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-threshold-weighted",
				Percent: 1.5,
			},
			&PreferenceThresholdRateOffsetAdjuster{Weight: 0.92},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 23439.2,
	}
}

// PreferenceThresholdBudgetFit counts how many amounts fit in a budget of 11599.0, in order.
func PreferenceThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11599.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePreferenceThreshold runs the default retry policy against a probe that succeeds late.
func ProbePreferenceThreshold() int {
	policy := retry.DefaultPolicy("preference-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePreferenceThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
