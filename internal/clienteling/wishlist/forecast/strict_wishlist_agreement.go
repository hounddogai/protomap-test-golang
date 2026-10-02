package forecast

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

// StrictWishlistAgreementStatus where a strict wishlist agreement is in its life cycle.
type StrictWishlistAgreementStatus string

const (
	StrictWishlistAgreementStatusIdle     StrictWishlistAgreementStatus = "idle"
	StrictWishlistAgreementStatusWarming  StrictWishlistAgreementStatus = "warming"
	StrictWishlistAgreementStatusReady    StrictWishlistAgreementStatus = "ready"
	StrictWishlistAgreementStatusDraining StrictWishlistAgreementStatus = "draining"
	StrictWishlistAgreementStatusStopped  StrictWishlistAgreementStatus = "stopped"
)

// StrictWishlistAgreement is the record of a strict wishlist agreement and its current status.
type StrictWishlistAgreement struct {
	Code       string
	Title      string
	Source     string
	Ceiling    float64
	MarginRate float64
	Phone      string
	Tags       []string
	Maximum    float64
	Retries    int
	Status     StrictWishlistAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictWishlistAgreement) IsTerminal() bool {
	switch s.Status {
	case StrictWishlistAgreementStatusStopped:
		return true
	}
	return false
}

func (s *StrictWishlistAgreement) CanMoveTo(next StrictWishlistAgreementStatus) bool {
	switch s.Status {
	case StrictWishlistAgreementStatusIdle:
		switch next {
		case StrictWishlistAgreementStatusDraining:
			return true
		}
		return false
	case StrictWishlistAgreementStatusWarming:
		switch next {
		case StrictWishlistAgreementStatusStopped:
			return true
		}
		return false
	case StrictWishlistAgreementStatusReady:
		switch next {
		case StrictWishlistAgreementStatusDraining, StrictWishlistAgreementStatusStopped:
			return true
		}
		return false
	case StrictWishlistAgreementStatusDraining:
		return next == StrictWishlistAgreementStatusStopped
	}
	return false
}

func (s *StrictWishlistAgreement) MoveTo(next StrictWishlistAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict wishlist agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictWishlistAgreement) Label() string {
	return fmt.Sprintf("%v %v", "strict wishlist agreement", s.Code)
}

func (s *StrictWishlistAgreement) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *StrictWishlistAgreement) NetVolume() float64 {
	return math.Round((s.Maximum+s.Ceiling)*100) / 100
}

func (s *StrictWishlistAgreement) Copy() *StrictWishlistAgreement {
	return &StrictWishlistAgreement{
		Code:       s.Code,
		Title:      s.Title,
		Source:     s.Source,
		Ceiling:    s.Ceiling,
		MarginRate: s.MarginRate,
		Phone:      s.Phone,
		Tags:       s.Tags,
		Maximum:    s.Maximum,
		Retries:    s.Retries,
		Status:     s.Status,
	}
}

func (s *StrictWishlistAgreement) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewStrictWishlistAgreement starts a strict wishlist agreement in status idle.
func NewStrictWishlistAgreement(code string, title string) *StrictWishlistAgreement {
	return &StrictWishlistAgreement{
		Code:       code,
		Title:      title,
		Source:     "",
		Ceiling:    0.0,
		MarginRate: 0.0,
		Phone:      "",
		Tags:       []string{},
		Maximum:    0.0,
		Retries:    0,
		Status:     StrictWishlistAgreementStatusIdle,
	}
}

// StrictWishlistAgreementRule is a rule a strict wishlist agreement must pass. Check returns its problems, or
// none.
type StrictWishlistAgreementRule interface {
	Check(item *StrictWishlistAgreement) []string
}

type StrictWishlistAgreementRequiredPhoneRule struct {
	Message string
}

var _ StrictWishlistAgreementRule = (*StrictWishlistAgreementRequiredPhoneRule)(nil)

func (s *StrictWishlistAgreementRequiredPhoneRule) Check(item *StrictWishlistAgreement) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictWishlistAgreementRequiredTitleRule struct {
	Message string
}

var _ StrictWishlistAgreementRule = (*StrictWishlistAgreementRequiredTitleRule)(nil)

func (s *StrictWishlistAgreementRequiredTitleRule) Check(item *StrictWishlistAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictWishlistAgreementMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ StrictWishlistAgreementRule = (*StrictWishlistAgreementMarginRateRangeRule)(nil)

func (s *StrictWishlistAgreementMarginRateRangeRule) Check(item *StrictWishlistAgreement) []string {
	value := item.MarginRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, s.Max))
	}
	return problems
}

// StrictWishlistAgreementValidator runs every rule of a strict wishlist agreement.
type StrictWishlistAgreementValidator struct {
	Rules []StrictWishlistAgreementRule
}

func (s *StrictWishlistAgreementValidator) Validate(item *StrictWishlistAgreement) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictWishlistAgreementValidator) RequireValid(item *StrictWishlistAgreement) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictWishlistAgreementValidator) ValidateAll(items []*StrictWishlistAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictWishlistAgreementValidator() *StrictWishlistAgreementValidator {
	return &StrictWishlistAgreementValidator{
		Rules: []StrictWishlistAgreementRule{
			&StrictWishlistAgreementRequiredPhoneRule{Message: "strict wishlist agreement needs an entry"},
			&StrictWishlistAgreementRequiredTitleRule{Message: "strict wishlist agreement needs a value"},
			&StrictWishlistAgreementMarginRateRangeRule{Min: 4.4, Max: 4934.1},
		},
	}
}

// StrictWishlistAgreementStore keeps strict wishlist agreements by code.
type StrictWishlistAgreementStore interface {
	Find(code string) (*StrictWishlistAgreement, bool)
	Save(item *StrictWishlistAgreement)
	Remove(code string) bool
	List() []*StrictWishlistAgreement
}

// MemoryStrictWishlistAgreementStore keeps records in memory, in the order they were first saved.
type MemoryStrictWishlistAgreementStore struct {
	Items map[string]*StrictWishlistAgreement
	Order []string
}

var _ StrictWishlistAgreementStore = (*MemoryStrictWishlistAgreementStore)(nil)

func (m *MemoryStrictWishlistAgreementStore) Find(code string) (*StrictWishlistAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictWishlistAgreementStore) Save(item *StrictWishlistAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictWishlistAgreementStore) Remove(code string) bool {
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

func (m *MemoryStrictWishlistAgreementStore) List() []*StrictWishlistAgreement {
	out := []*StrictWishlistAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictWishlistAgreementStore() StrictWishlistAgreementStore {
	return &MemoryStrictWishlistAgreementStore{Items: map[string]*StrictWishlistAgreement{}, Order: []string{}}
}

// CachedStrictWishlistAgreementStore serves reads from a short-lived cache in front of another store.
type CachedStrictWishlistAgreementStore struct {
	Inner  StrictWishlistAgreementStore
	Cache  *cache.TTLCache[*StrictWishlistAgreement]
	Hits   int
	Misses int
}

var _ StrictWishlistAgreementStore = (*CachedStrictWishlistAgreementStore)(nil)

func (c *CachedStrictWishlistAgreementStore) Find(code string) (*StrictWishlistAgreement, bool) {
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

func (c *CachedStrictWishlistAgreementStore) Save(item *StrictWishlistAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictWishlistAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictWishlistAgreementStore) List() []*StrictWishlistAgreement {
	return c.Inner.List()
}

func NewCachedStrictWishlistAgreementStore(inner StrictWishlistAgreementStore, ttl int, clockValue clock.Clock) StrictWishlistAgreementStore {
	return &CachedStrictWishlistAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictWishlistAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictWishlistAgreementQuery selects strict wishlist agreements. Empty fields match all.
type StrictWishlistAgreementQuery struct {
	Source     string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (s *StrictWishlistAgreementQuery) Matches(item *StrictWishlistAgreement) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.Maximum < s.MinMaximum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictWishlistAgreementQuery) Apply(items []*StrictWishlistAgreement) []*StrictWishlistAgreement {
	matched := collections.Filter(items, func(candidate *StrictWishlistAgreement) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictWishlistAgreements(store StrictWishlistAgreementStore, query *StrictWishlistAgreementQuery) []*StrictWishlistAgreement {
	return query.Apply(store.List())
}

// StrictWishlistAgreementFactor is one step of the strict wishlist agreement calculation.
type StrictWishlistAgreementFactor interface {
	Describe() string
	Adjust(item *StrictWishlistAgreement, value float64) float64
}

type MinimumStrictWishlistAgreementAdjuster struct {
	Minimum float64
}

var _ StrictWishlistAgreementFactor = (*MinimumStrictWishlistAgreementAdjuster)(nil)

func (m *MinimumStrictWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictWishlistAgreementAdjuster) Adjust(item *StrictWishlistAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceStrictWishlistAgreementAdjuster struct {
	Factors map[string]float64
}

var _ StrictWishlistAgreementFactor = (*SourceStrictWishlistAgreementAdjuster)(nil)

func (s *SourceStrictWishlistAgreementAdjuster) Describe() string {
	return "by source"
}

func (s *SourceStrictWishlistAgreementAdjuster) Adjust(item *StrictWishlistAgreement, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingStrictWishlistAgreementAdjuster struct {
	Step float64
}

var _ StrictWishlistAgreementFactor = (*RoundingStrictWishlistAgreementAdjuster)(nil)

func (r *RoundingStrictWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictWishlistAgreementAdjuster) Adjust(item *StrictWishlistAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapStrictWishlistAgreementAdjuster struct {
	Cap float64
}

var _ StrictWishlistAgreementFactor = (*CapStrictWishlistAgreementAdjuster)(nil)

func (c *CapStrictWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictWishlistAgreementAdjuster) Adjust(item *StrictWishlistAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type TieredStrictWishlistAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictWishlistAgreementFactor = (*TieredStrictWishlistAgreementAdjuster)(nil)

func (tswaa *TieredStrictWishlistAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tswaa.Bounds))
}

func (tswaa *TieredStrictWishlistAgreementAdjuster) Adjust(item *StrictWishlistAgreement, value float64) float64 {
	for index := range len(tswaa.Bounds) {
		if value <= tswaa.Bounds[index] && index < len(tswaa.Rates) {
			return value * tswaa.Rates[index]
		}
	}
	return value
}

// StrictWishlistAgreementEngine runs the strict wishlist agreement steps in order and keeps a trace of each.
type StrictWishlistAgreementEngine struct {
	Steps   []StrictWishlistAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictWishlistAgreementEngine) Evaluate(item *StrictWishlistAgreement) float64 {
	current := item.NetVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictWishlistAgreementEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictWishlistAgreementEngine) EvaluateAll(items []*StrictWishlistAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictWishlistAgreementEngine() *StrictWishlistAgreementEngine {
	return &StrictWishlistAgreementEngine{
		Steps: []StrictWishlistAgreementFactor{
			&MinimumStrictWishlistAgreementAdjuster{Minimum: 28.3},
			&SourceStrictWishlistAgreementAdjuster{
				Factors: map[string]float64{"north": 1.0, "central": 0.7, "south": 1.13},
			},
			&RoundingStrictWishlistAgreementAdjuster{Step: 1.0},
			&CapStrictWishlistAgreementAdjuster{Cap: 18467.0},
			&TieredStrictWishlistAgreementAdjuster{
				Bounds: []float64{1228.0, 4042.0, 6881.0, 8208.0},
				Rates:  []float64{1.16, 0.82, 1.13, 0.97},
			},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 95010.3,
	}
}

// ClassifyStrictWishlistAgreement names the band a strict wishlist agreement score falls in.
func ClassifyStrictWishlistAgreement(score float64) string {
	if score < 56.8 {
		return "critical"
	}
	if score < 84.1 {
		return "elevated"
	}
	return "low"
}

func StrictWishlistAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
