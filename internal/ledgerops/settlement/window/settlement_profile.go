package window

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

// SettlementProfileStatus where a settlement profile is in its life cycle.
type SettlementProfileStatus string

const (
	SettlementProfileStatusProposed  SettlementProfileStatus = "proposed"
	SettlementProfileStatusApproved  SettlementProfileStatus = "approved"
	SettlementProfileStatusRejected  SettlementProfileStatus = "rejected"
	SettlementProfileStatusWithdrawn SettlementProfileStatus = "withdrawn"
)

// SettlementProfile is a settlement profile. Its code is unique within a tenant.
type SettlementProfile struct {
	Code         string
	Name         string
	Maximum      float64
	Brand        string
	LeadTimeDays int
	Status       SettlementProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementProfile) IsTerminal() bool {
	switch s.Status {
	case SettlementProfileStatusWithdrawn:
		return true
	}
	return false
}

func (s *SettlementProfile) CanMoveTo(next SettlementProfileStatus) bool {
	switch s.Status {
	case SettlementProfileStatusProposed:
		return next == SettlementProfileStatusWithdrawn
	case SettlementProfileStatusApproved:
		switch next {
		case SettlementProfileStatusRejected:
			return true
		}
		return false
	case SettlementProfileStatusRejected:
		return next == SettlementProfileStatusWithdrawn
	}
	return false
}

func (s *SettlementProfile) MoveTo(next SettlementProfileStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement profile %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementProfile) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *SettlementProfile) EffectiveLoad() float64 {
	return math.Round((float64(s.LeadTimeDays)+s.Maximum)*100) / 100
}

func (s *SettlementProfile) Copy() *SettlementProfile {
	return &SettlementProfile{
		Code:         s.Code,
		Name:         s.Name,
		Maximum:      s.Maximum,
		Brand:        s.Brand,
		LeadTimeDays: s.LeadTimeDays,
		Status:       s.Status,
	}
}

func (s *SettlementProfile) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementProfile starts a settlement profile in status proposed.
func NewSettlementProfile(code string, name string) *SettlementProfile {
	return &SettlementProfile{
		Code:         code,
		Name:         name,
		Maximum:      0.0,
		Brand:        "",
		LeadTimeDays: 0,
		Status:       SettlementProfileStatusProposed,
	}
}

// SettlementProfileRule is a rule a settlement profile must pass. Check returns its problems, or none.
type SettlementProfileRule interface {
	Check(item *SettlementProfile) []string
}

type SettlementProfileAllowedBrandRule struct {
	Allowed []string
}

var _ SettlementProfileRule = (*SettlementProfileAllowedBrandRule)(nil)

func (s *SettlementProfileAllowedBrandRule) Check(item *SettlementProfile) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is blocked", item.Brand)}
	}
	return []string{}
}

type SettlementProfileMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementProfileRule = (*SettlementProfileMaximumRangeRule)(nil)

func (s *SettlementProfileMaximumRangeRule) Check(item *SettlementProfile) []string {
	value := item.Maximum
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementProfileLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ SettlementProfileRule = (*SettlementProfileLeadTimeDaysRangeRule)(nil)

func (s *SettlementProfileLeadTimeDaysRangeRule) Check(item *SettlementProfile) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementProfileCodePrefixRule struct {
	Prefix string
}

var _ SettlementProfileRule = (*SettlementProfileCodePrefixRule)(nil)

func (s *SettlementProfileCodePrefixRule) Check(item *SettlementProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SettlementProfileRequiredBrandRule struct {
	Message string
}

var _ SettlementProfileRule = (*SettlementProfileRequiredBrandRule)(nil)

func (s *SettlementProfileRequiredBrandRule) Check(item *SettlementProfile) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementProfileValidator runs every rule of a settlement profile.
type SettlementProfileValidator struct {
	Rules []SettlementProfileRule
}

func (s *SettlementProfileValidator) Validate(item *SettlementProfile) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementProfileValidator) RequireValid(item *SettlementProfile) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementProfileValidator) ValidateAll(items []*SettlementProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementProfileValidator() *SettlementProfileValidator {
	return &SettlementProfileValidator{
		Rules: []SettlementProfileRule{
			&SettlementProfileAllowedBrandRule{Allowed: []string{"tiered", "adaptive", "legacy"}},
			&SettlementProfileMaximumRangeRule{Min: 3.7, Max: 3892.2},
			&SettlementProfileLeadTimeDaysRangeRule{Min: 32, Max: 86400},
			&SettlementProfileCodePrefixRule{Prefix: "Q"},
			&SettlementProfileRequiredBrandRule{Message: "settlement profile needs a value"},
		},
	}
}

// SettlementProfileStore keeps settlement profiles by code.
type SettlementProfileStore interface {
	Find(code string) (*SettlementProfile, bool)
	Save(item *SettlementProfile)
	Remove(code string) bool
	List() []*SettlementProfile
}

// MemorySettlementProfileStore keeps records in memory, in the order they were first saved.
type MemorySettlementProfileStore struct {
	Items map[string]*SettlementProfile
	Order []string
}

var _ SettlementProfileStore = (*MemorySettlementProfileStore)(nil)

func (m *MemorySettlementProfileStore) Find(code string) (*SettlementProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementProfileStore) Save(item *SettlementProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementProfileStore) Remove(code string) bool {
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

func (m *MemorySettlementProfileStore) List() []*SettlementProfile {
	out := []*SettlementProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementProfileStore() SettlementProfileStore {
	return &MemorySettlementProfileStore{Items: map[string]*SettlementProfile{}, Order: []string{}}
}

// CachedSettlementProfileStore serves reads from a short-lived cache in front of another store.
type CachedSettlementProfileStore struct {
	Inner  SettlementProfileStore
	Cache  *cache.TTLCache[*SettlementProfile]
	Hits   int
	Misses int
}

var _ SettlementProfileStore = (*CachedSettlementProfileStore)(nil)

func (c *CachedSettlementProfileStore) Find(code string) (*SettlementProfile, bool) {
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

func (c *CachedSettlementProfileStore) Save(item *SettlementProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementProfileStore) List() []*SettlementProfile {
	return c.Inner.List()
}

func NewCachedSettlementProfileStore(inner SettlementProfileStore, ttl int, clockValue clock.Clock) SettlementProfileStore {
	return &CachedSettlementProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementProfileQuery selects settlement profiles. Empty fields match all.
type SettlementProfileQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *SettlementProfileQuery) Matches(item *SettlementProfile) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementProfileQuery) Apply(items []*SettlementProfile) []*SettlementProfile {
	matched := collections.Filter(items, func(candidate *SettlementProfile) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementProfiles(store SettlementProfileStore, query *SettlementProfileQuery) []*SettlementProfile {
	return query.Apply(store.List())
}

// SettlementProfileFactor is one step of the settlement profile calculation.
type SettlementProfileFactor interface {
	Describe() string
	Adjust(item *SettlementProfile, value float64) float64
}

type PercentSettlementProfileAdjuster struct {
	Percent float64
}

var _ SettlementProfileFactor = (*PercentSettlementProfileAdjuster)(nil)

func (p *PercentSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementProfileAdjuster) Adjust(item *SettlementProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSettlementProfileAdjuster struct {
	Cap float64
}

var _ SettlementProfileFactor = (*CapSettlementProfileAdjuster)(nil)

func (c *CapSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementProfileAdjuster) Adjust(item *SettlementProfile, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumSettlementProfileAdjuster struct {
	Minimum float64
}

var _ SettlementProfileFactor = (*MinimumSettlementProfileAdjuster)(nil)

func (m *MinimumSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementProfileAdjuster) Adjust(item *SettlementProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SettlementProfileEngine runs the settlement profile steps in order and keeps a trace of each.
type SettlementProfileEngine struct {
	Steps   []SettlementProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementProfileEngine) Compute(item *SettlementProfile) float64 {
	current := item.EffectiveLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SettlementProfileEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementProfileEngine) EvaluateAll(items []*SettlementProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSettlementProfileEngine() *SettlementProfileEngine {
	return &SettlementProfileEngine{
		Steps: []SettlementProfileFactor{
			&PercentSettlementProfileAdjuster{Percent: 0.4},
			&CapSettlementProfileAdjuster{Cap: 18996.0},
			&MinimumSettlementProfileAdjuster{Minimum: 14.6},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 20397.1,
	}
}

func MergeSettlementProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifySettlementProfile names the band a settlement profile score falls in.
func ClassifySettlementProfile(score float64) string {
	if score < 33.3 {
		return "high"
	}
	if score < 55.4 {
		return "low"
	}
	if score < 83.7 {
		return "ok"
	}
	return "minimal"
}
