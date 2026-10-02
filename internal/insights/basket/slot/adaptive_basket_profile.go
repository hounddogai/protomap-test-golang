package slot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveBasketProfileStatus where a adaptive basket profile is in its life cycle.
type AdaptiveBasketProfileStatus string

const (
	AdaptiveBasketProfileStatusProposed  AdaptiveBasketProfileStatus = "proposed"
	AdaptiveBasketProfileStatusApproved  AdaptiveBasketProfileStatus = "approved"
	AdaptiveBasketProfileStatusRejected  AdaptiveBasketProfileStatus = "rejected"
	AdaptiveBasketProfileStatusWithdrawn AdaptiveBasketProfileStatus = "withdrawn"
)

// AdaptiveBasketProfile is a adaptive basket profile as the basket team keeps it.
type AdaptiveBasketProfile struct {
	Code      string
	Title     string
	SKU       string
	GraceDays int
	VendorID  string
	ListPrice float64
	Sequence  int
	Status    AdaptiveBasketProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveBasketProfile) IsTerminal() bool {
	switch a.Status {
	case AdaptiveBasketProfileStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptiveBasketProfile) CanMoveTo(next AdaptiveBasketProfileStatus) bool {
	switch a.Status {
	case AdaptiveBasketProfileStatusProposed:
		return next == AdaptiveBasketProfileStatusRejected
	case AdaptiveBasketProfileStatusApproved:
		return next == AdaptiveBasketProfileStatusRejected || next == AdaptiveBasketProfileStatusWithdrawn
	case AdaptiveBasketProfileStatusRejected:
		return next == AdaptiveBasketProfileStatusWithdrawn
	}
	return false
}

func (a *AdaptiveBasketProfile) MoveTo(next AdaptiveBasketProfileStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive basket profile %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveBasketProfile) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Title)
}

func (a *AdaptiveBasketProfile) EffectiveLoad() float64 {
	return math.Round((float64(a.Sequence)+a.ListPrice)*100) / 100
}

func (a *AdaptiveBasketProfile) Copy() *AdaptiveBasketProfile {
	return &AdaptiveBasketProfile{
		Code:      a.Code,
		Title:     a.Title,
		SKU:       a.SKU,
		GraceDays: a.GraceDays,
		VendorID:  a.VendorID,
		ListPrice: a.ListPrice,
		Sequence:  a.Sequence,
		Status:    a.Status,
	}
}

func (a *AdaptiveBasketProfile) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveBasketProfile starts a adaptive basket profile in status proposed.
func NewAdaptiveBasketProfile(code string, title string) *AdaptiveBasketProfile {
	return &AdaptiveBasketProfile{
		Code:      code,
		Title:     title,
		SKU:       "",
		GraceDays: 0,
		VendorID:  "",
		ListPrice: 0.0,
		Sequence:  0,
		Status:    AdaptiveBasketProfileStatusProposed,
	}
}

// AdaptiveBasketProfileRule is a rule a adaptive basket profile must pass. Check returns its problems, or
// none.
type AdaptiveBasketProfileRule interface {
	Check(item *AdaptiveBasketProfile) []string
}

type AdaptiveBasketProfileAllowedSKURule struct {
	Allowed []string
}

var _ AdaptiveBasketProfileRule = (*AdaptiveBasketProfileAllowedSKURule)(nil)

func (a *AdaptiveBasketProfileAllowedSKURule) Check(item *AdaptiveBasketProfile) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is expired", item.SKU)}
	}
	return []string{}
}

type AdaptiveBasketProfileCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveBasketProfileRule = (*AdaptiveBasketProfileCodePrefixRule)(nil)

func (a *AdaptiveBasketProfileCodePrefixRule) Check(item *AdaptiveBasketProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveBasketProfileVendorIDLengthRule struct {
	MaxLength int
}

var _ AdaptiveBasketProfileRule = (*AdaptiveBasketProfileVendorIDLengthRule)(nil)

func (a *AdaptiveBasketProfileVendorIDLengthRule) Check(item *AdaptiveBasketProfile) []string {
	size := len(item.VendorID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveBasketProfileRequiredSKURule struct {
	Message string
}

var _ AdaptiveBasketProfileRule = (*AdaptiveBasketProfileRequiredSKURule)(nil)

func (a *AdaptiveBasketProfileRequiredSKURule) Check(item *AdaptiveBasketProfile) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AdaptiveBasketProfileValidator runs every rule of a adaptive basket profile.
type AdaptiveBasketProfileValidator struct {
	Rules []AdaptiveBasketProfileRule
}

func (a *AdaptiveBasketProfileValidator) Validate(item *AdaptiveBasketProfile) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveBasketProfileValidator) RequireValid(item *AdaptiveBasketProfile) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveBasketProfileValidator) ValidateAll(items []*AdaptiveBasketProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveBasketProfileValidator() *AdaptiveBasketProfileValidator {
	return &AdaptiveBasketProfileValidator{
		Rules: []AdaptiveBasketProfileRule{
			&AdaptiveBasketProfileAllowedSKURule{Allowed: []string{"legacy"}},
			&AdaptiveBasketProfileCodePrefixRule{Prefix: "OPS"},
			&AdaptiveBasketProfileVendorIDLengthRule{MaxLength: 1000},
			&AdaptiveBasketProfileRequiredSKURule{Message: "adaptive basket profile needs a value"},
		},
	}
}

// AdaptiveBasketProfileStore keeps adaptive basket profiles by code.
type AdaptiveBasketProfileStore interface {
	Find(code string) (*AdaptiveBasketProfile, bool)
	Save(item *AdaptiveBasketProfile)
	Remove(code string) bool
	List() []*AdaptiveBasketProfile
}

// MemoryAdaptiveBasketProfileStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveBasketProfileStore struct {
	Items map[string]*AdaptiveBasketProfile
	Order []string
}

var _ AdaptiveBasketProfileStore = (*MemoryAdaptiveBasketProfileStore)(nil)

func (m *MemoryAdaptiveBasketProfileStore) Find(code string) (*AdaptiveBasketProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveBasketProfileStore) Save(item *AdaptiveBasketProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveBasketProfileStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveBasketProfileStore) List() []*AdaptiveBasketProfile {
	out := []*AdaptiveBasketProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveBasketProfileStore() AdaptiveBasketProfileStore {
	return &MemoryAdaptiveBasketProfileStore{Items: map[string]*AdaptiveBasketProfile{}, Order: []string{}}
}

// CachedAdaptiveBasketProfileStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveBasketProfileStore struct {
	Inner  AdaptiveBasketProfileStore
	Cache  *cache.TTLCache[*AdaptiveBasketProfile]
	Hits   int
	Misses int
}

var _ AdaptiveBasketProfileStore = (*CachedAdaptiveBasketProfileStore)(nil)

func (c *CachedAdaptiveBasketProfileStore) Find(code string) (*AdaptiveBasketProfile, bool) {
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

func (c *CachedAdaptiveBasketProfileStore) Save(item *AdaptiveBasketProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveBasketProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveBasketProfileStore) List() []*AdaptiveBasketProfile {
	return c.Inner.List()
}

func NewCachedAdaptiveBasketProfileStore(inner AdaptiveBasketProfileStore, ttl int, clockValue clock.Clock) AdaptiveBasketProfileStore {
	return &CachedAdaptiveBasketProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveBasketProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveBasketProfileQuery selects adaptive basket profiles. Empty fields match all.
type AdaptiveBasketProfileQuery struct {
	Title       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (a *AdaptiveBasketProfileQuery) Matches(item *AdaptiveBasketProfile) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Sequence < a.MinSequence {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveBasketProfileQuery) Apply(items []*AdaptiveBasketProfile) []*AdaptiveBasketProfile {
	matched := collections.Filter(items, func(candidate *AdaptiveBasketProfile) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveBasketProfiles(store AdaptiveBasketProfileStore, query *AdaptiveBasketProfileQuery) []*AdaptiveBasketProfile {
	return query.Apply(store.List())
}

// AdaptiveBasketProfileAdjuster is one step of the adaptive basket profile calculation.
type AdaptiveBasketProfileAdjuster interface {
	Describe() string
	Adjust(item *AdaptiveBasketProfile, value float64) float64
}

type RoundingAdaptiveBasketProfileAdjuster struct {
	Step float64
}

var _ AdaptiveBasketProfileAdjuster = (*RoundingAdaptiveBasketProfileAdjuster)(nil)

func (r *RoundingAdaptiveBasketProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveBasketProfileAdjuster) Adjust(item *AdaptiveBasketProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAdaptiveBasketProfileAdjuster struct {
	Minimum float64
}

var _ AdaptiveBasketProfileAdjuster = (*MinimumAdaptiveBasketProfileAdjuster)(nil)

func (m *MinimumAdaptiveBasketProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveBasketProfileAdjuster) Adjust(item *AdaptiveBasketProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAdaptiveBasketProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveBasketProfileAdjuster = (*FlaggedAdaptiveBasketProfileAdjuster)(nil)

func (f *FlaggedAdaptiveBasketProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveBasketProfileAdjuster) Adjust(item *AdaptiveBasketProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AdaptiveBasketProfileEngine runs the adaptive basket profile steps in order and keeps a trace of each.
type AdaptiveBasketProfileEngine struct {
	Steps   []AdaptiveBasketProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveBasketProfileEngine) Evaluate(item *AdaptiveBasketProfile) float64 {
	current := item.EffectiveLoad()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptiveBasketProfileEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveBasketProfileEngine) EvaluateAll(items []*AdaptiveBasketProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptiveBasketProfileEngine(flagsValue *flags.Registry) *AdaptiveBasketProfileEngine {
	return &AdaptiveBasketProfileEngine{
		Steps: []AdaptiveBasketProfileAdjuster{
			&RoundingAdaptiveBasketProfileAdjuster{Step: 0.5},
			&MinimumAdaptiveBasketProfileAdjuster{Minimum: 30.2},
			&FlaggedAdaptiveBasketProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-basket-profile-rolling",
				Percent: -2.7,
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 38186.4,
	}
}

// AdaptiveBasketProfileBudgetFit counts how many amounts fit in a budget of 849.0, in order.
func AdaptiveBasketProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 849.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AdaptiveBasketProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.64
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AdaptiveBasketProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
