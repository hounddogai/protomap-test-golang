package transferreservation

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackTransferPolicyRule is a rule a fallback transfer policy must pass. Check returns its problems, or
// none.
type FallbackTransferPolicyRule interface {
	Check(item *FallbackTransferPolicy) []string
}

type FallbackTransferPolicySourceLengthRule struct {
	MaxLength int
}

var _ FallbackTransferPolicyRule = (*FallbackTransferPolicySourceLengthRule)(nil)

func (f *FallbackTransferPolicySourceLengthRule) Check(item *FallbackTransferPolicy) []string {
	size := len(item.Source)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackTransferPolicyRequiredLabelRule struct {
	Message string
}

var _ FallbackTransferPolicyRule = (*FallbackTransferPolicyRequiredLabelRule)(nil)

func (f *FallbackTransferPolicyRequiredLabelRule) Check(item *FallbackTransferPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackTransferPolicyLabelLengthRule struct {
	MaxLength int
}

var _ FallbackTransferPolicyRule = (*FallbackTransferPolicyLabelLengthRule)(nil)

func (f *FallbackTransferPolicyLabelLengthRule) Check(item *FallbackTransferPolicy) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackTransferPolicyRequiredCodeRule struct {
	Message string
}

var _ FallbackTransferPolicyRule = (*FallbackTransferPolicyRequiredCodeRule)(nil)

func (f *FallbackTransferPolicyRequiredCodeRule) Check(item *FallbackTransferPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackTransferPolicyCapacityRangeRule struct {
	Min int
	Max int
}

var _ FallbackTransferPolicyRule = (*FallbackTransferPolicyCapacityRangeRule)(nil)

func (f *FallbackTransferPolicyCapacityRangeRule) Check(item *FallbackTransferPolicy) []string {
	value := item.Capacity
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, f.Max))
	}
	return problems
}

// FallbackTransferPolicyValidator runs every rule of a fallback transfer policy.
type FallbackTransferPolicyValidator struct {
	Rules []FallbackTransferPolicyRule
}

func (f *FallbackTransferPolicyValidator) Validate(item *FallbackTransferPolicy) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackTransferPolicyValidator) RequireValid(item *FallbackTransferPolicy) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackTransferPolicyValidator) ValidateAll(items []*FallbackTransferPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackTransferPolicyValidator() *FallbackTransferPolicyValidator {
	return &FallbackTransferPolicyValidator{
		Rules: []FallbackTransferPolicyRule{
			&FallbackTransferPolicySourceLengthRule{MaxLength: 120},
			&FallbackTransferPolicyRequiredLabelRule{Message: "fallback transfer policy needs an entry"},
			&FallbackTransferPolicyLabelLengthRule{MaxLength: 32},
			&FallbackTransferPolicyRequiredCodeRule{Message: "fallback transfer policy needs this field"},
			&FallbackTransferPolicyCapacityRangeRule{Min: 64, Max: 3600},
		},
	}
}

// FallbackTransferPolicyStore keeps fallback transfer policies by code.
type FallbackTransferPolicyStore interface {
	Find(code string) (*FallbackTransferPolicy, bool)
	Save(item *FallbackTransferPolicy)
	Remove(code string) bool
	List() []*FallbackTransferPolicy
}

// MemoryFallbackTransferPolicyStore keeps records in memory, in the order they were first saved.
type MemoryFallbackTransferPolicyStore struct {
	Items map[string]*FallbackTransferPolicy
	Order []string
}

var _ FallbackTransferPolicyStore = (*MemoryFallbackTransferPolicyStore)(nil)

func (m *MemoryFallbackTransferPolicyStore) Find(code string) (*FallbackTransferPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackTransferPolicyStore) Save(item *FallbackTransferPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackTransferPolicyStore) Remove(code string) bool {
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

func (m *MemoryFallbackTransferPolicyStore) List() []*FallbackTransferPolicy {
	out := []*FallbackTransferPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackTransferPolicyStore() FallbackTransferPolicyStore {
	return &MemoryFallbackTransferPolicyStore{Items: map[string]*FallbackTransferPolicy{}, Order: []string{}}
}

// CachedFallbackTransferPolicyStore serves reads from a short-lived cache in front of another store.
type CachedFallbackTransferPolicyStore struct {
	Inner  FallbackTransferPolicyStore
	Cache  *cache.TTLCache[*FallbackTransferPolicy]
	Hits   int
	Misses int
}

var _ FallbackTransferPolicyStore = (*CachedFallbackTransferPolicyStore)(nil)

func (c *CachedFallbackTransferPolicyStore) Find(code string) (*FallbackTransferPolicy, bool) {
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

func (c *CachedFallbackTransferPolicyStore) Save(item *FallbackTransferPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackTransferPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackTransferPolicyStore) List() []*FallbackTransferPolicy {
	return c.Inner.List()
}

func NewCachedFallbackTransferPolicyStore(inner FallbackTransferPolicyStore, ttl int, clockValue clock.Clock) FallbackTransferPolicyStore {
	return &CachedFallbackTransferPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackTransferPolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackTransferPolicyQuery selects fallback transfer policies. Empty fields match all.
type FallbackTransferPolicyQuery struct {
	Source      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (f *FallbackTransferPolicyQuery) Matches(item *FallbackTransferPolicy) bool {
	if f.Source != "" && text.Normalize(item.Source) != text.Normalize(f.Source) {
		return false
	}
	if item.Capacity < f.MinCapacity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackTransferPolicyQuery) Apply(items []*FallbackTransferPolicy) []*FallbackTransferPolicy {
	matched := collections.Filter(items, func(candidate *FallbackTransferPolicy) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackTransferPolicies(store FallbackTransferPolicyStore, query *FallbackTransferPolicyQuery) []*FallbackTransferPolicy {
	return query.Apply(store.List())
}

// FallbackTransferPolicyAdjuster is one step of the fallback transfer policy calculation.
type FallbackTransferPolicyAdjuster interface {
	Describe() string
	Adjust(item *FallbackTransferPolicy, value float64) float64
}

type TieredFallbackTransferPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackTransferPolicyAdjuster = (*TieredFallbackTransferPolicyAdjuster)(nil)

func (tftpa *TieredFallbackTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tftpa.Bounds))
}

func (tftpa *TieredFallbackTransferPolicyAdjuster) Adjust(item *FallbackTransferPolicy, value float64) float64 {
	for index := range len(tftpa.Bounds) {
		if value <= tftpa.Bounds[index] && index < len(tftpa.Rates) {
			return value * tftpa.Rates[index]
		}
	}
	return value
}

type PercentFallbackTransferPolicyAdjuster struct {
	Percent float64
}

var _ FallbackTransferPolicyAdjuster = (*PercentFallbackTransferPolicyAdjuster)(nil)

func (p *PercentFallbackTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackTransferPolicyAdjuster) Adjust(item *FallbackTransferPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapFallbackTransferPolicyAdjuster struct {
	Cap float64
}

var _ FallbackTransferPolicyAdjuster = (*CapFallbackTransferPolicyAdjuster)(nil)

func (c *CapFallbackTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackTransferPolicyAdjuster) Adjust(item *FallbackTransferPolicy, value float64) float64 {
	return min(value, c.Cap)
}

// FallbackTransferPolicyEngine runs the fallback transfer policy steps in order and keeps a trace of each.
type FallbackTransferPolicyEngine struct {
	Steps   []FallbackTransferPolicyAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackTransferPolicyEngine) Compute(item *FallbackTransferPolicy) float64 {
	current := item.AdjustedLoad()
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

func (f *FallbackTransferPolicyEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackTransferPolicyEngine) EvaluateAll(items []*FallbackTransferPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackTransferPolicyEngine() *FallbackTransferPolicyEngine {
	return &FallbackTransferPolicyEngine{
		Steps: []FallbackTransferPolicyAdjuster{
			&TieredFallbackTransferPolicyAdjuster{
				Bounds: []float64{491.0, 7436.0, 7989.0},
				Rates:  []float64{1.15, 0.92, 1.13},
			},
			&PercentFallbackTransferPolicyAdjuster{Percent: -19.2},
			&CapFallbackTransferPolicyAdjuster{Cap: 4541.0},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 28318.8,
	}
}

// ClassifyFallbackTransferPolicy names the band a fallback transfer policy score falls in.
func ClassifyFallbackTransferPolicy(score float64) string {
	if score < 12.7 {
		return "elevated"
	}
	if score < 77.9 {
		return "high"
	}
	if score < 97.0 {
		return "ok"
	}
	if score < 99.5 {
		return "low"
	}
	return "critical"
}

func MergeFallbackTransferPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFallbackTransferPolicyCode puts a fallback transfer policy code in its canonical FTP- form.
func NormalizeFallbackTransferPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FTP-") {
		return clean
	}
	return fmt.Sprintf("FTP-%v", strings.ReplaceAll(clean, " ", "-"))
}
