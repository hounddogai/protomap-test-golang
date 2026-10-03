package request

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

// ShrinkProfileStatus where a shrink profile is in its life cycle.
type ShrinkProfileStatus string

const (
	ShrinkProfileStatusPlanned    ShrinkProfileStatus = "planned"
	ShrinkProfileStatusScheduled  ShrinkProfileStatus = "scheduled"
	ShrinkProfileStatusInProgress ShrinkProfileStatus = "in_progress"
	ShrinkProfileStatusCompleted  ShrinkProfileStatus = "completed"
	ShrinkProfileStatusCancelled  ShrinkProfileStatus = "cancelled"
)

// ShrinkProfile is the record of a shrink profile and its current status.
type ShrinkProfile struct {
	Code      string
	Name      string
	PackSize  int
	Score     float64
	Unit      string
	Aisle     string
	UnitPrice float64
	Approved  bool
	Timezone  string
	Status    ShrinkProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkProfile) IsTerminal() bool {
	switch s.Status {
	case ShrinkProfileStatusCancelled:
		return true
	}
	return false
}

func (s *ShrinkProfile) CanMoveTo(next ShrinkProfileStatus) bool {
	switch s.Status {
	case ShrinkProfileStatusPlanned:
		switch next {
		case ShrinkProfileStatusCancelled:
			return true
		}
		return false
	case ShrinkProfileStatusScheduled:
		return next == ShrinkProfileStatusCancelled
	case ShrinkProfileStatusInProgress:
		return next == ShrinkProfileStatusCancelled
	case ShrinkProfileStatusCompleted:
		return next == ShrinkProfileStatusCancelled
	}
	return false
}

func (s *ShrinkProfile) MoveTo(next ShrinkProfileStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink profile %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkProfile) Label() string {
	return fmt.Sprintf("%v %v", "shrink profile", s.Code)
}

func (s *ShrinkProfile) WeightedValue() float64 {
	return math.Round(s.Score*float64(s.PackSize)*100) / 100
}

func (s *ShrinkProfile) Copy() *ShrinkProfile {
	return &ShrinkProfile{
		Code:      s.Code,
		Name:      s.Name,
		PackSize:  s.PackSize,
		Score:     s.Score,
		Unit:      s.Unit,
		Aisle:     s.Aisle,
		UnitPrice: s.UnitPrice,
		Approved:  s.Approved,
		Timezone:  s.Timezone,
		Status:    s.Status,
	}
}

func (s *ShrinkProfile) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewShrinkProfile starts a shrink profile in status planned.
func NewShrinkProfile(code string, name string) *ShrinkProfile {
	return &ShrinkProfile{
		Code:      code,
		Name:      name,
		PackSize:  0,
		Score:     0.0,
		Unit:      "",
		Aisle:     "",
		UnitPrice: 0.0,
		Approved:  false,
		Timezone:  "",
		Status:    ShrinkProfileStatusPlanned,
	}
}

// ShrinkProfileRule is a rule a shrink profile must pass. Check returns its problems, or none.
type ShrinkProfileRule interface {
	Check(item *ShrinkProfile) []string
}

type ShrinkProfileCodePrefixRule struct {
	Prefix string
}

var _ ShrinkProfileRule = (*ShrinkProfileCodePrefixRule)(nil)

func (s *ShrinkProfileCodePrefixRule) Check(item *ShrinkProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkProfileCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkProfileRule = (*ShrinkProfileCodeLengthRule)(nil)

func (s *ShrinkProfileCodeLengthRule) Check(item *ShrinkProfile) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkProfileNameLengthRule struct {
	MaxLength int
}

var _ ShrinkProfileRule = (*ShrinkProfileNameLengthRule)(nil)

func (s *ShrinkProfileNameLengthRule) Check(item *ShrinkProfile) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkProfileValidator runs every rule of a shrink profile.
type ShrinkProfileValidator struct {
	Rules []ShrinkProfileRule
}

func (s *ShrinkProfileValidator) Validate(item *ShrinkProfile) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShrinkProfileValidator) RequireValid(item *ShrinkProfile) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkProfileValidator) ValidateAll(items []*ShrinkProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkProfileValidator() *ShrinkProfileValidator {
	return &ShrinkProfileValidator{
		Rules: []ShrinkProfileRule{
			&ShrinkProfileCodePrefixRule{Prefix: "ACM"},
			&ShrinkProfileCodeLengthRule{MaxLength: 80},
			&ShrinkProfileNameLengthRule{MaxLength: 3600},
		},
	}
}

// ShrinkProfileStore keeps shrink profiles by code.
type ShrinkProfileStore interface {
	Find(code string) (*ShrinkProfile, bool)
	Save(item *ShrinkProfile)
	Remove(code string) bool
	List() []*ShrinkProfile
}

// MemoryShrinkProfileStore keeps records in memory, in the order they were first saved.
type MemoryShrinkProfileStore struct {
	Items map[string]*ShrinkProfile
	Order []string
}

var _ ShrinkProfileStore = (*MemoryShrinkProfileStore)(nil)

func (m *MemoryShrinkProfileStore) Find(code string) (*ShrinkProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkProfileStore) Save(item *ShrinkProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkProfileStore) Remove(code string) bool {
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

func (m *MemoryShrinkProfileStore) List() []*ShrinkProfile {
	out := []*ShrinkProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkProfileStore() ShrinkProfileStore {
	return &MemoryShrinkProfileStore{Items: map[string]*ShrinkProfile{}, Order: []string{}}
}

// CachedShrinkProfileStore serves reads from a short-lived cache in front of another store.
type CachedShrinkProfileStore struct {
	Inner  ShrinkProfileStore
	Cache  *cache.TTLCache[*ShrinkProfile]
	Hits   int
	Misses int
}

var _ ShrinkProfileStore = (*CachedShrinkProfileStore)(nil)

func (c *CachedShrinkProfileStore) Find(code string) (*ShrinkProfile, bool) {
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

func (c *CachedShrinkProfileStore) Save(item *ShrinkProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkProfileStore) List() []*ShrinkProfile {
	return c.Inner.List()
}

func NewCachedShrinkProfileStore(inner ShrinkProfileStore, ttl int, clockValue clock.Clock) ShrinkProfileStore {
	return &CachedShrinkProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkProfile](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkProfileQuery selects shrink profiles. Empty fields match all.
type ShrinkProfileQuery struct {
	Unit        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *ShrinkProfileQuery) Matches(item *ShrinkProfile) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkProfileQuery) Apply(items []*ShrinkProfile) []*ShrinkProfile {
	matched := collections.Filter(items, func(candidate *ShrinkProfile) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkProfiles(store ShrinkProfileStore, query *ShrinkProfileQuery) []*ShrinkProfile {
	return query.Apply(store.List())
}

// ShrinkProfileStep is one step of the shrink profile calculation.
type ShrinkProfileStep interface {
	Describe() string
	Adjust(item *ShrinkProfile, value float64) float64
}

type UnitShrinkProfileAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkProfileStep = (*UnitShrinkProfileAdjuster)(nil)

func (u *UnitShrinkProfileAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitShrinkProfileAdjuster) Adjust(item *ShrinkProfile, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumShrinkProfileAdjuster struct {
	Minimum float64
}

var _ ShrinkProfileStep = (*MinimumShrinkProfileAdjuster)(nil)

func (m *MinimumShrinkProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShrinkProfileAdjuster) Adjust(item *ShrinkProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingShrinkProfileAdjuster struct {
	Step float64
}

var _ ShrinkProfileStep = (*RoundingShrinkProfileAdjuster)(nil)

func (r *RoundingShrinkProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkProfileAdjuster) Adjust(item *ShrinkProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapShrinkProfileAdjuster struct {
	Cap float64
}

var _ ShrinkProfileStep = (*CapShrinkProfileAdjuster)(nil)

func (c *CapShrinkProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkProfileAdjuster) Adjust(item *ShrinkProfile, value float64) float64 {
	return min(value, c.Cap)
}

// ShrinkProfileEngine runs the shrink profile steps in order and keeps a trace of each.
type ShrinkProfileEngine struct {
	Steps   []ShrinkProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkProfileEngine) Evaluate(item *ShrinkProfile) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkProfileEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkProfileEngine) EvaluateAll(items []*ShrinkProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShrinkProfileEngine() *ShrinkProfileEngine {
	return &ShrinkProfileEngine{
		Steps: []ShrinkProfileStep{
			&UnitShrinkProfileAdjuster{Factors: map[string]float64{"east": 1.31}},
			&MinimumShrinkProfileAdjuster{Minimum: 46.5},
			&RoundingShrinkProfileAdjuster{Step: 0.1},
			&CapShrinkProfileAdjuster{Cap: 36709.0},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 22734.5,
	}
}

func ShrinkProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ShrinkProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ShrinkProfileBudgetFit counts how many amounts fit in a budget of 81115.0, in order.
func ShrinkProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81115.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
