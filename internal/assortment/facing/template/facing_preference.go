package template

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingPreferenceStatus where a facing preference is in its life cycle.
type FacingPreferenceStatus string

const (
	FacingPreferenceStatusIdle     FacingPreferenceStatus = "idle"
	FacingPreferenceStatusWarming  FacingPreferenceStatus = "warming"
	FacingPreferenceStatusReady    FacingPreferenceStatus = "ready"
	FacingPreferenceStatusDraining FacingPreferenceStatus = "draining"
	FacingPreferenceStatusStopped  FacingPreferenceStatus = "stopped"
)

// FacingPreference is the record of a facing preference and its current status.
type FacingPreference struct {
	Code       string
	Name       string
	Attempts   int
	BasketSize int
	Notes      string
	Margin     float64
	Status     FacingPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingPreference) IsTerminal() bool {
	switch f.Status {
	case FacingPreferenceStatusStopped:
		return true
	}
	return false
}

func (f *FacingPreference) CanMoveTo(next FacingPreferenceStatus) bool {
	switch f.Status {
	case FacingPreferenceStatusIdle:
		return next == FacingPreferenceStatusReady || next == FacingPreferenceStatusStopped
	case FacingPreferenceStatusWarming:
		return next == FacingPreferenceStatusDraining
	case FacingPreferenceStatusReady:
		return next == FacingPreferenceStatusDraining || next == FacingPreferenceStatusStopped
	case FacingPreferenceStatusDraining:
		switch next {
		case FacingPreferenceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FacingPreference) MoveTo(next FacingPreferenceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing preference %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingPreference) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FacingPreference) WeightedTotal() float64 {
	return math.Round((float64(f.Attempts)+f.Margin)*100) / 100
}

func (f *FacingPreference) Copy() *FacingPreference {
	return &FacingPreference{
		Code:       f.Code,
		Name:       f.Name,
		Attempts:   f.Attempts,
		BasketSize: f.BasketSize,
		Notes:      f.Notes,
		Margin:     f.Margin,
		Status:     f.Status,
	}
}

func (f *FacingPreference) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingPreference starts a facing preference in status idle.
func NewFacingPreference(code string, name string) *FacingPreference {
	return &FacingPreference{
		Code:       code,
		Name:       name,
		Attempts:   0,
		BasketSize: 0,
		Notes:      "",
		Margin:     0.0,
		Status:     FacingPreferenceStatusIdle,
	}
}

// FacingPreferenceRule is a rule a facing preference must pass. Check returns its problems, or none.
type FacingPreferenceRule interface {
	Check(item *FacingPreference) []string
}

type FacingPreferenceAllowedNameRule struct {
	Allowed []string
}

var _ FacingPreferenceRule = (*FacingPreferenceAllowedNameRule)(nil)

func (f *FacingPreferenceAllowedNameRule) Check(item *FacingPreference) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

type FacingPreferenceRequiredNotesRule struct {
	Message string
}

var _ FacingPreferenceRule = (*FacingPreferenceRequiredNotesRule)(nil)

func (f *FacingPreferenceRequiredNotesRule) Check(item *FacingPreference) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingPreferenceNameLengthRule struct {
	MaxLength int
}

var _ FacingPreferenceRule = (*FacingPreferenceNameLengthRule)(nil)

func (f *FacingPreferenceNameLengthRule) Check(item *FacingPreference) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FacingPreferenceValidator runs every rule of a facing preference.
type FacingPreferenceValidator struct {
	Rules []FacingPreferenceRule
}

func (f *FacingPreferenceValidator) Validate(item *FacingPreference) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingPreferenceValidator) RequireValid(item *FacingPreference) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingPreferenceValidator) ValidateAll(items []*FacingPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingPreferenceValidator() *FacingPreferenceValidator {
	return &FacingPreferenceValidator{
		Rules: []FacingPreferenceRule{
			&FacingPreferenceAllowedNameRule{Allowed: []string{"batched", "rolling", "weighted"}},
			&FacingPreferenceRequiredNotesRule{Message: "facing preference needs a value"},
			&FacingPreferenceNameLengthRule{MaxLength: 32},
		},
	}
}

// FacingPreferenceStore keeps facing preferences by code.
type FacingPreferenceStore interface {
	Find(code string) (*FacingPreference, bool)
	Save(item *FacingPreference)
	Remove(code string) bool
	List() []*FacingPreference
}

// MemoryFacingPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryFacingPreferenceStore struct {
	Items map[string]*FacingPreference
	Order []string
}

var _ FacingPreferenceStore = (*MemoryFacingPreferenceStore)(nil)

func (m *MemoryFacingPreferenceStore) Find(code string) (*FacingPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingPreferenceStore) Save(item *FacingPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingPreferenceStore) Remove(code string) bool {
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

func (m *MemoryFacingPreferenceStore) List() []*FacingPreference {
	out := []*FacingPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingPreferenceStore() FacingPreferenceStore {
	return &MemoryFacingPreferenceStore{Items: map[string]*FacingPreference{}, Order: []string{}}
}

// CachedFacingPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedFacingPreferenceStore struct {
	Inner  FacingPreferenceStore
	Cache  *cache.TTLCache[*FacingPreference]
	Hits   int
	Misses int
}

var _ FacingPreferenceStore = (*CachedFacingPreferenceStore)(nil)

func (c *CachedFacingPreferenceStore) Find(code string) (*FacingPreference, bool) {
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

func (c *CachedFacingPreferenceStore) Save(item *FacingPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingPreferenceStore) List() []*FacingPreference {
	return c.Inner.List()
}

func NewCachedFacingPreferenceStore(inner FacingPreferenceStore, ttl int, clockValue clock.Clock) FacingPreferenceStore {
	return &CachedFacingPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingPreferenceQuery selects facing preferences. Empty fields match all.
type FacingPreferenceQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (f *FacingPreferenceQuery) Matches(item *FacingPreference) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Margin < f.MinMargin {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingPreferenceQuery) Apply(items []*FacingPreference) []*FacingPreference {
	matched := collections.Filter(items, func(candidate *FacingPreference) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingPreferences(store FacingPreferenceStore, query *FacingPreferenceQuery) []*FacingPreference {
	return query.Apply(store.List())
}

// FacingPreferenceModifier is one step of the facing preference calculation.
type FacingPreferenceModifier interface {
	Describe() string
	Adjust(item *FacingPreference, value float64) float64
}

type CapFacingPreferenceAdjuster struct {
	Cap float64
}

var _ FacingPreferenceModifier = (*CapFacingPreferenceAdjuster)(nil)

func (c *CapFacingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingPreferenceAdjuster) Adjust(item *FacingPreference, value float64) float64 {
	return min(value, c.Cap)
}

type TieredFacingPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingPreferenceModifier = (*TieredFacingPreferenceAdjuster)(nil)

func (tfpa *TieredFacingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfpa.Bounds))
}

func (tfpa *TieredFacingPreferenceAdjuster) Adjust(item *FacingPreference, value float64) float64 {
	for index := range len(tfpa.Bounds) {
		if value <= tfpa.Bounds[index] && index < len(tfpa.Rates) {
			return value * tfpa.Rates[index]
		}
	}
	return value
}

type PercentFacingPreferenceAdjuster struct {
	Percent float64
}

var _ FacingPreferenceModifier = (*PercentFacingPreferenceAdjuster)(nil)

func (p *PercentFacingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingPreferenceAdjuster) Adjust(item *FacingPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameFacingPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ FacingPreferenceModifier = (*NameFacingPreferenceAdjuster)(nil)

func (n *NameFacingPreferenceAdjuster) Describe() string {
	return "by name"
}

func (n *NameFacingPreferenceAdjuster) Adjust(item *FacingPreference, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FacingPreferenceEngine runs the facing preference steps in order and keeps a trace of each.
type FacingPreferenceEngine struct {
	Steps   []FacingPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingPreferenceEngine) Compute(item *FacingPreference) float64 {
	current := item.WeightedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingPreferenceEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingPreferenceEngine) EvaluateAll(items []*FacingPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFacingPreferenceEngine() *FacingPreferenceEngine {
	return &FacingPreferenceEngine{
		Steps: []FacingPreferenceModifier{
			&CapFacingPreferenceAdjuster{Cap: 863.0},
			&TieredFacingPreferenceAdjuster{Bounds: []float64{6854.0, 9808.0}, Rates: []float64{1.03, 0.88}},
			&PercentFacingPreferenceAdjuster{Percent: -22.6},
			&NameFacingPreferenceAdjuster{Factors: map[string]float64{"north": 1.22}},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 96917.1,
	}
}

func MergeFacingPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FacingPreferenceBudgetFit counts how many amounts fit in a budget of 88735.0, in order.
func FacingPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88735.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
