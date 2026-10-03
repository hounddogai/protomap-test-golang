package bundle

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

// LegacyCatalogFeedProfileStatus where a legacy catalog feed profile is in its life cycle.
type LegacyCatalogFeedProfileStatus string

const (
	LegacyCatalogFeedProfileStatusCreated   LegacyCatalogFeedProfileStatus = "created"
	LegacyCatalogFeedProfileStatusValidated LegacyCatalogFeedProfileStatus = "validated"
	LegacyCatalogFeedProfileStatusPublished LegacyCatalogFeedProfileStatus = "published"
	LegacyCatalogFeedProfileStatusRetired   LegacyCatalogFeedProfileStatus = "retired"
)

// LegacyCatalogFeedProfile is a legacy catalog feed profile as the catalog feed team keeps it.
type LegacyCatalogFeedProfile struct {
	Code      string
	Name      string
	VendorID  string
	Amount    float64
	Sequence  int
	UpdatedAt int
	Timezone  string
	Limit     int
	EndsAt    int
	Status    LegacyCatalogFeedProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyCatalogFeedProfile) IsTerminal() bool {
	switch l.Status {
	case LegacyCatalogFeedProfileStatusRetired:
		return true
	}
	return false
}

func (l *LegacyCatalogFeedProfile) CanMoveTo(next LegacyCatalogFeedProfileStatus) bool {
	switch l.Status {
	case LegacyCatalogFeedProfileStatusCreated:
		return next == LegacyCatalogFeedProfileStatusValidated
	case LegacyCatalogFeedProfileStatusValidated:
		return next == LegacyCatalogFeedProfileStatusRetired
	case LegacyCatalogFeedProfileStatusPublished:
		switch next {
		case LegacyCatalogFeedProfileStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyCatalogFeedProfile) MoveTo(next LegacyCatalogFeedProfileStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy catalog feed profile %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyCatalogFeedProfile) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LegacyCatalogFeedProfile) EffectiveValue() float64 {
	return math.Round(float64(l.UpdatedAt)*float64(l.Sequence)*100) / 100
}

func (l *LegacyCatalogFeedProfile) Copy() *LegacyCatalogFeedProfile {
	return &LegacyCatalogFeedProfile{
		Code:      l.Code,
		Name:      l.Name,
		VendorID:  l.VendorID,
		Amount:    l.Amount,
		Sequence:  l.Sequence,
		UpdatedAt: l.UpdatedAt,
		Timezone:  l.Timezone,
		Limit:     l.Limit,
		EndsAt:    l.EndsAt,
		Status:    l.Status,
	}
}

func (l *LegacyCatalogFeedProfile) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyCatalogFeedProfile starts a legacy catalog feed profile in status created.
func NewLegacyCatalogFeedProfile(code string, name string) *LegacyCatalogFeedProfile {
	return &LegacyCatalogFeedProfile{
		Code:      code,
		Name:      name,
		VendorID:  "",
		Amount:    0.0,
		Sequence:  0,
		UpdatedAt: 0,
		Timezone:  "",
		Limit:     0,
		EndsAt:    0,
		Status:    LegacyCatalogFeedProfileStatusCreated,
	}
}

// LegacyCatalogFeedProfileRule is a rule a legacy catalog feed profile must pass. Check returns its problems,
// or none.
type LegacyCatalogFeedProfileRule interface {
	Check(item *LegacyCatalogFeedProfile) []string
}

type LegacyCatalogFeedProfileSequenceRangeRule struct {
	Min int
	Max int
}

var _ LegacyCatalogFeedProfileRule = (*LegacyCatalogFeedProfileSequenceRangeRule)(nil)

func (l *LegacyCatalogFeedProfileSequenceRangeRule) Check(item *LegacyCatalogFeedProfile) []string {
	value := item.Sequence
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyCatalogFeedProfileRequiredCodeRule struct {
	Message string
}

var _ LegacyCatalogFeedProfileRule = (*LegacyCatalogFeedProfileRequiredCodeRule)(nil)

func (l *LegacyCatalogFeedProfileRequiredCodeRule) Check(item *LegacyCatalogFeedProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCatalogFeedProfileRequiredNameRule struct {
	Message string
}

var _ LegacyCatalogFeedProfileRule = (*LegacyCatalogFeedProfileRequiredNameRule)(nil)

func (l *LegacyCatalogFeedProfileRequiredNameRule) Check(item *LegacyCatalogFeedProfile) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCatalogFeedProfileCodeLengthRule struct {
	MaxLength int
}

var _ LegacyCatalogFeedProfileRule = (*LegacyCatalogFeedProfileCodeLengthRule)(nil)

func (l *LegacyCatalogFeedProfileCodeLengthRule) Check(item *LegacyCatalogFeedProfile) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyCatalogFeedProfileValidator runs every rule of a legacy catalog feed profile.
type LegacyCatalogFeedProfileValidator struct {
	Rules []LegacyCatalogFeedProfileRule
}

func (l *LegacyCatalogFeedProfileValidator) Validate(item *LegacyCatalogFeedProfile) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyCatalogFeedProfileValidator) RequireValid(item *LegacyCatalogFeedProfile) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyCatalogFeedProfileValidator) ValidateAll(items []*LegacyCatalogFeedProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyCatalogFeedProfileValidator() *LegacyCatalogFeedProfileValidator {
	return &LegacyCatalogFeedProfileValidator{
		Rules: []LegacyCatalogFeedProfileRule{
			&LegacyCatalogFeedProfileSequenceRangeRule{Min: 120, Max: 86400},
			&LegacyCatalogFeedProfileRequiredCodeRule{Message: "legacy catalog feed profile needs an entry"},
			&LegacyCatalogFeedProfileRequiredNameRule{Message: "legacy catalog feed profile needs this field"},
			&LegacyCatalogFeedProfileCodeLengthRule{MaxLength: 32},
		},
	}
}

// LegacyCatalogFeedProfileStore keeps legacy catalog feed profiles by code.
type LegacyCatalogFeedProfileStore interface {
	Find(code string) (*LegacyCatalogFeedProfile, bool)
	Save(item *LegacyCatalogFeedProfile)
	Remove(code string) bool
	List() []*LegacyCatalogFeedProfile
}

// MemoryLegacyCatalogFeedProfileStore keeps records in memory, in the order they were first saved.
type MemoryLegacyCatalogFeedProfileStore struct {
	Items map[string]*LegacyCatalogFeedProfile
	Order []string
}

var _ LegacyCatalogFeedProfileStore = (*MemoryLegacyCatalogFeedProfileStore)(nil)

func (m *MemoryLegacyCatalogFeedProfileStore) Find(code string) (*LegacyCatalogFeedProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyCatalogFeedProfileStore) Save(item *LegacyCatalogFeedProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyCatalogFeedProfileStore) Remove(code string) bool {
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

func (m *MemoryLegacyCatalogFeedProfileStore) List() []*LegacyCatalogFeedProfile {
	out := []*LegacyCatalogFeedProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyCatalogFeedProfileStore() LegacyCatalogFeedProfileStore {
	return &MemoryLegacyCatalogFeedProfileStore{
		Items: map[string]*LegacyCatalogFeedProfile{},
		Order: []string{},
	}
}

// CachedLegacyCatalogFeedProfileStore serves reads from a short-lived cache in front of another store.
type CachedLegacyCatalogFeedProfileStore struct {
	Inner  LegacyCatalogFeedProfileStore
	Cache  *cache.TTLCache[*LegacyCatalogFeedProfile]
	Hits   int
	Misses int
}

var _ LegacyCatalogFeedProfileStore = (*CachedLegacyCatalogFeedProfileStore)(nil)

func (c *CachedLegacyCatalogFeedProfileStore) Find(code string) (*LegacyCatalogFeedProfile, bool) {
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

func (c *CachedLegacyCatalogFeedProfileStore) Save(item *LegacyCatalogFeedProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyCatalogFeedProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyCatalogFeedProfileStore) List() []*LegacyCatalogFeedProfile {
	return c.Inner.List()
}

func NewCachedLegacyCatalogFeedProfileStore(inner LegacyCatalogFeedProfileStore, ttl int, clockValue clock.Clock) LegacyCatalogFeedProfileStore {
	return &CachedLegacyCatalogFeedProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyCatalogFeedProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyCatalogFeedProfileQuery selects legacy catalog feed profiles. Empty fields match all.
type LegacyCatalogFeedProfileQuery struct {
	Name        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (l *LegacyCatalogFeedProfileQuery) Matches(item *LegacyCatalogFeedProfile) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Sequence < l.MinSequence {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyCatalogFeedProfileQuery) Apply(items []*LegacyCatalogFeedProfile) []*LegacyCatalogFeedProfile {
	matched := collections.Filter(items, func(candidate *LegacyCatalogFeedProfile) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyCatalogFeedProfiles(store LegacyCatalogFeedProfileStore, query *LegacyCatalogFeedProfileQuery) []*LegacyCatalogFeedProfile {
	return query.Apply(store.List())
}

// LegacyCatalogFeedProfileStep is one step of the legacy catalog feed profile calculation.
type LegacyCatalogFeedProfileStep interface {
	Describe() string
	Adjust(item *LegacyCatalogFeedProfile, value float64) float64
}

type MinimumLegacyCatalogFeedProfileAdjuster struct {
	Minimum float64
}

var _ LegacyCatalogFeedProfileStep = (*MinimumLegacyCatalogFeedProfileAdjuster)(nil)

func (m *MinimumLegacyCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyCatalogFeedProfileAdjuster) Adjust(item *LegacyCatalogFeedProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredLegacyCatalogFeedProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyCatalogFeedProfileStep = (*TieredLegacyCatalogFeedProfileAdjuster)(nil)

func (tlcfpa *TieredLegacyCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcfpa.Bounds))
}

func (tlcfpa *TieredLegacyCatalogFeedProfileAdjuster) Adjust(item *LegacyCatalogFeedProfile, value float64) float64 {
	for index := range len(tlcfpa.Bounds) {
		if value <= tlcfpa.Bounds[index] && index < len(tlcfpa.Rates) {
			return value * tlcfpa.Rates[index]
		}
	}
	return value
}

type CapLegacyCatalogFeedProfileAdjuster struct {
	Cap float64
}

var _ LegacyCatalogFeedProfileStep = (*CapLegacyCatalogFeedProfileAdjuster)(nil)

func (c *CapLegacyCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyCatalogFeedProfileAdjuster) Adjust(item *LegacyCatalogFeedProfile, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingLegacyCatalogFeedProfileAdjuster struct {
	Step float64
}

var _ LegacyCatalogFeedProfileStep = (*RoundingLegacyCatalogFeedProfileAdjuster)(nil)

func (r *RoundingLegacyCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyCatalogFeedProfileAdjuster) Adjust(item *LegacyCatalogFeedProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LegacyCatalogFeedProfileEngine runs the legacy catalog feed profile steps in order and keeps a trace of
// each.
type LegacyCatalogFeedProfileEngine struct {
	Steps   []LegacyCatalogFeedProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyCatalogFeedProfileEngine) Price(item *LegacyCatalogFeedProfile) float64 {
	current := item.EffectiveValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyCatalogFeedProfileEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyCatalogFeedProfileEngine) EvaluateAll(items []*LegacyCatalogFeedProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyCatalogFeedProfileEngine() *LegacyCatalogFeedProfileEngine {
	return &LegacyCatalogFeedProfileEngine{
		Steps: []LegacyCatalogFeedProfileStep{
			&MinimumLegacyCatalogFeedProfileAdjuster{Minimum: 42.9},
			&TieredLegacyCatalogFeedProfileAdjuster{
				Bounds: []float64{5073.0, 7077.0},
				Rates:  []float64{1.09, 1.01},
			},
			&CapLegacyCatalogFeedProfileAdjuster{Cap: 37381.0},
			&RoundingLegacyCatalogFeedProfileAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 67610.4,
	}
}

func LegacyCatalogFeedProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func LegacyCatalogFeedProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
