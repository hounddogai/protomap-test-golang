package request

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultCommissionVarianceStatus where a default commission variance is in its life cycle.
type DefaultCommissionVarianceStatus string

const (
	DefaultCommissionVarianceStatusIdle     DefaultCommissionVarianceStatus = "idle"
	DefaultCommissionVarianceStatusWarming  DefaultCommissionVarianceStatus = "warming"
	DefaultCommissionVarianceStatusReady    DefaultCommissionVarianceStatus = "ready"
	DefaultCommissionVarianceStatusDraining DefaultCommissionVarianceStatus = "draining"
	DefaultCommissionVarianceStatusStopped  DefaultCommissionVarianceStatus = "stopped"
)

// DefaultCommissionVariance is one default commission variance, with what the planners need to act on it.
type DefaultCommissionVariance struct {
	Code      string
	Title     string
	Checksum  string
	Phone     string
	Ratio     float64
	Margin    float64
	Threshold float64
	UpdatedAt int
	Status    DefaultCommissionVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCommissionVariance) IsTerminal() bool {
	switch d.Status {
	case DefaultCommissionVarianceStatusStopped:
		return true
	}
	return false
}

func (d *DefaultCommissionVariance) CanMoveTo(next DefaultCommissionVarianceStatus) bool {
	switch d.Status {
	case DefaultCommissionVarianceStatusIdle:
		switch next {
		case DefaultCommissionVarianceStatusReady, DefaultCommissionVarianceStatusStopped:
			return true
		}
		return false
	case DefaultCommissionVarianceStatusWarming:
		switch next {
		case DefaultCommissionVarianceStatusDraining:
			return true
		}
		return false
	case DefaultCommissionVarianceStatusReady:
		return next == DefaultCommissionVarianceStatusStopped
	case DefaultCommissionVarianceStatusDraining:
		switch next {
		case DefaultCommissionVarianceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultCommissionVariance) MoveTo(next DefaultCommissionVarianceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default commission variance %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultCommissionVariance) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DefaultCommissionVariance) EffectiveExposure() float64 {
	return math.Round((d.Threshold-d.Margin)*100) / 100
}

func (d *DefaultCommissionVariance) Copy() *DefaultCommissionVariance {
	return &DefaultCommissionVariance{
		Code:      d.Code,
		Title:     d.Title,
		Checksum:  d.Checksum,
		Phone:     d.Phone,
		Ratio:     d.Ratio,
		Margin:    d.Margin,
		Threshold: d.Threshold,
		UpdatedAt: d.UpdatedAt,
		Status:    d.Status,
	}
}

func (d *DefaultCommissionVariance) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultCommissionVariance starts a default commission variance in status idle.
func NewDefaultCommissionVariance(code string, title string) *DefaultCommissionVariance {
	return &DefaultCommissionVariance{
		Code:      code,
		Title:     title,
		Checksum:  "",
		Phone:     "",
		Ratio:     0.0,
		Margin:    0.0,
		Threshold: 0.0,
		UpdatedAt: 0,
		Status:    DefaultCommissionVarianceStatusIdle,
	}
}

// DefaultCommissionVarianceRule is a rule a default commission variance must pass. Check returns its
// problems, or none.
type DefaultCommissionVarianceRule interface {
	Check(item *DefaultCommissionVariance) []string
}

type DefaultCommissionVarianceAllowedCodeRule struct {
	Allowed []string
}

var _ DefaultCommissionVarianceRule = (*DefaultCommissionVarianceAllowedCodeRule)(nil)

func (d *DefaultCommissionVarianceAllowedCodeRule) Check(item *DefaultCommissionVariance) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type DefaultCommissionVarianceRequiredChecksumRule struct {
	Message string
}

var _ DefaultCommissionVarianceRule = (*DefaultCommissionVarianceRequiredChecksumRule)(nil)

func (d *DefaultCommissionVarianceRequiredChecksumRule) Check(item *DefaultCommissionVariance) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCommissionVarianceMarginRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultCommissionVarianceRule = (*DefaultCommissionVarianceMarginRangeRule)(nil)

func (d *DefaultCommissionVarianceMarginRangeRule) Check(item *DefaultCommissionVariance) []string {
	value := item.Margin
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultCommissionVarianceValidator runs every rule of a default commission variance.
type DefaultCommissionVarianceValidator struct {
	Rules []DefaultCommissionVarianceRule
}

func (d *DefaultCommissionVarianceValidator) Validate(item *DefaultCommissionVariance) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultCommissionVarianceValidator) RequireValid(item *DefaultCommissionVariance) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCommissionVarianceValidator) ValidateAll(items []*DefaultCommissionVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCommissionVarianceValidator() *DefaultCommissionVarianceValidator {
	return &DefaultCommissionVarianceValidator{
		Rules: []DefaultCommissionVarianceRule{
			&DefaultCommissionVarianceAllowedCodeRule{Allowed: []string{"seasonal", "fallback"}},
			&DefaultCommissionVarianceRequiredChecksumRule{
				Message: "default commission variance needs this field",
			},
			&DefaultCommissionVarianceMarginRangeRule{Min: 6.7, Max: 4274.9},
		},
	}
}

// DefaultCommissionVarianceStore keeps default commission variances by code.
type DefaultCommissionVarianceStore interface {
	Find(code string) (*DefaultCommissionVariance, bool)
	Save(item *DefaultCommissionVariance)
	Remove(code string) bool
	List() []*DefaultCommissionVariance
}

// MemoryDefaultCommissionVarianceStore keeps records in memory, in the order they were first saved.
type MemoryDefaultCommissionVarianceStore struct {
	Items map[string]*DefaultCommissionVariance
	Order []string
}

var _ DefaultCommissionVarianceStore = (*MemoryDefaultCommissionVarianceStore)(nil)

func (m *MemoryDefaultCommissionVarianceStore) Find(code string) (*DefaultCommissionVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultCommissionVarianceStore) Save(item *DefaultCommissionVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultCommissionVarianceStore) Remove(code string) bool {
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

func (m *MemoryDefaultCommissionVarianceStore) List() []*DefaultCommissionVariance {
	out := []*DefaultCommissionVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultCommissionVarianceStore() DefaultCommissionVarianceStore {
	return &MemoryDefaultCommissionVarianceStore{
		Items: map[string]*DefaultCommissionVariance{},
		Order: []string{},
	}
}

// CachedDefaultCommissionVarianceStore serves reads from a short-lived cache in front of another store.
type CachedDefaultCommissionVarianceStore struct {
	Inner  DefaultCommissionVarianceStore
	Cache  *cache.TTLCache[*DefaultCommissionVariance]
	Hits   int
	Misses int
}

var _ DefaultCommissionVarianceStore = (*CachedDefaultCommissionVarianceStore)(nil)

func (c *CachedDefaultCommissionVarianceStore) Find(code string) (*DefaultCommissionVariance, bool) {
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

func (c *CachedDefaultCommissionVarianceStore) Save(item *DefaultCommissionVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultCommissionVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultCommissionVarianceStore) List() []*DefaultCommissionVariance {
	return c.Inner.List()
}

func NewCachedDefaultCommissionVarianceStore(inner DefaultCommissionVarianceStore, ttl int, clockValue clock.Clock) DefaultCommissionVarianceStore {
	return &CachedDefaultCommissionVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultCommissionVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultCommissionVarianceQuery selects default commission variances. Empty fields match all.
type DefaultCommissionVarianceQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (d *DefaultCommissionVarianceQuery) Matches(item *DefaultCommissionVariance) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Ratio < d.MinRatio {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultCommissionVarianceQuery) Apply(items []*DefaultCommissionVariance) []*DefaultCommissionVariance {
	matched := collections.Filter(items, func(candidate *DefaultCommissionVariance) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultCommissionVariances(store DefaultCommissionVarianceStore, query *DefaultCommissionVarianceQuery) []*DefaultCommissionVariance {
	return query.Apply(store.List())
}

// DefaultCommissionVarianceModifier is one step of the default commission variance calculation.
type DefaultCommissionVarianceModifier interface {
	Describe() string
	Adjust(item *DefaultCommissionVariance, value float64) float64
}

type CapDefaultCommissionVarianceAdjuster struct {
	Cap float64
}

var _ DefaultCommissionVarianceModifier = (*CapDefaultCommissionVarianceAdjuster)(nil)

func (c *CapDefaultCommissionVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultCommissionVarianceAdjuster) Adjust(item *DefaultCommissionVariance, value float64) float64 {
	return min(value, c.Cap)
}

type TitleDefaultCommissionVarianceAdjuster struct {
	Factors map[string]float64
}

var _ DefaultCommissionVarianceModifier = (*TitleDefaultCommissionVarianceAdjuster)(nil)

func (tdcva *TitleDefaultCommissionVarianceAdjuster) Describe() string {
	return "by title"
}

func (tdcva *TitleDefaultCommissionVarianceAdjuster) Adjust(item *DefaultCommissionVariance, value float64) float64 {
	factor, ok := tdcva.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentDefaultCommissionVarianceAdjuster struct {
	Percent float64
}

var _ DefaultCommissionVarianceModifier = (*PercentDefaultCommissionVarianceAdjuster)(nil)

func (p *PercentDefaultCommissionVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultCommissionVarianceAdjuster) Adjust(item *DefaultCommissionVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultCommissionVarianceEngine runs the default commission variance steps in order and keeps a trace of
// each.
type DefaultCommissionVarianceEngine struct {
	Steps   []DefaultCommissionVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultCommissionVarianceEngine) Compute(item *DefaultCommissionVariance) float64 {
	current := item.EffectiveExposure()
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

func (d *DefaultCommissionVarianceEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultCommissionVarianceEngine) EvaluateAll(items []*DefaultCommissionVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultCommissionVarianceEngine() *DefaultCommissionVarianceEngine {
	return &DefaultCommissionVarianceEngine{
		Steps: []DefaultCommissionVarianceModifier{
			&CapDefaultCommissionVarianceAdjuster{Cap: 9741.0},
			&TitleDefaultCommissionVarianceAdjuster{Factors: map[string]float64{"west": 0.84}},
			&PercentDefaultCommissionVarianceAdjuster{Percent: 17.6},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 14029.2,
	}
}

func MergeDefaultCommissionVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultCommissionVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
