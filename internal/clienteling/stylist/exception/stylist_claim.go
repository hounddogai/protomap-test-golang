package exception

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

// StylistClaimStatus where a stylist claim is in its life cycle.
type StylistClaimStatus string

const (
	StylistClaimStatusCreated   StylistClaimStatus = "created"
	StylistClaimStatusValidated StylistClaimStatus = "validated"
	StylistClaimStatusPublished StylistClaimStatus = "published"
	StylistClaimStatusRetired   StylistClaimStatus = "retired"
)

// StylistClaim is a stylist claim. Its code is unique within a tenant.
type StylistClaim struct {
	Code         string
	Title        string
	DiscountRate float64
	Cost         float64
	Reviewer     string
	Retries      int
	Status       StylistClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistClaim) IsTerminal() bool {
	switch s.Status {
	case StylistClaimStatusRetired:
		return true
	}
	return false
}

func (s *StylistClaim) CanMoveTo(next StylistClaimStatus) bool {
	switch s.Status {
	case StylistClaimStatusCreated:
		switch next {
		case StylistClaimStatusValidated:
			return true
		}
		return false
	case StylistClaimStatusValidated:
		switch next {
		case StylistClaimStatusPublished, StylistClaimStatusRetired:
			return true
		}
		return false
	case StylistClaimStatusPublished:
		switch next {
		case StylistClaimStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *StylistClaim) MoveTo(next StylistClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistClaim) Label() string {
	return fmt.Sprintf("%v %v", "stylist claim", s.Code)
}

func (s *StylistClaim) AdjustedExposure() float64 {
	return math.Round((float64(s.Retries)+s.DiscountRate)*100) / 100
}

func (s *StylistClaim) Copy() *StylistClaim {
	return &StylistClaim{
		Code:         s.Code,
		Title:        s.Title,
		DiscountRate: s.DiscountRate,
		Cost:         s.Cost,
		Reviewer:     s.Reviewer,
		Retries:      s.Retries,
		Status:       s.Status,
	}
}

func (s *StylistClaim) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStylistClaim starts a stylist claim in status created.
func NewStylistClaim(code string, title string) *StylistClaim {
	return &StylistClaim{
		Code:         code,
		Title:        title,
		DiscountRate: 0.0,
		Cost:         0.0,
		Reviewer:     "",
		Retries:      0,
		Status:       StylistClaimStatusCreated,
	}
}

// StylistClaimRule is a rule a stylist claim must pass. Check returns its problems, or none.
type StylistClaimRule interface {
	Check(item *StylistClaim) []string
}

type StylistClaimRequiredReviewerRule struct {
	Message string
}

var _ StylistClaimRule = (*StylistClaimRequiredReviewerRule)(nil)

func (s *StylistClaimRequiredReviewerRule) Check(item *StylistClaim) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistClaimRetriesRangeRule struct {
	Min int
	Max int
}

var _ StylistClaimRule = (*StylistClaimRetriesRangeRule)(nil)

func (s *StylistClaimRetriesRangeRule) Check(item *StylistClaim) []string {
	value := item.Retries
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistClaimReviewerLengthRule struct {
	MaxLength int
}

var _ StylistClaimRule = (*StylistClaimReviewerLengthRule)(nil)

func (s *StylistClaimReviewerLengthRule) Check(item *StylistClaim) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistClaimCodeLengthRule struct {
	MaxLength int
}

var _ StylistClaimRule = (*StylistClaimCodeLengthRule)(nil)

func (s *StylistClaimCodeLengthRule) Check(item *StylistClaim) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistClaimValidator runs every rule of a stylist claim.
type StylistClaimValidator struct {
	Rules []StylistClaimRule
}

func (s *StylistClaimValidator) Validate(item *StylistClaim) []string {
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

func (s *StylistClaimValidator) RequireValid(item *StylistClaim) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistClaimValidator) ValidateAll(items []*StylistClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistClaimValidator() *StylistClaimValidator {
	return &StylistClaimValidator{
		Rules: []StylistClaimRule{
			&StylistClaimRequiredReviewerRule{Message: "stylist claim needs this field"},
			&StylistClaimRetriesRangeRule{Min: 16, Max: 120},
			&StylistClaimReviewerLengthRule{MaxLength: 64},
			&StylistClaimCodeLengthRule{MaxLength: 16},
		},
	}
}

// StylistClaimStore keeps stylist claims by code.
type StylistClaimStore interface {
	Find(code string) (*StylistClaim, bool)
	Save(item *StylistClaim)
	Remove(code string) bool
	List() []*StylistClaim
}

// MemoryStylistClaimStore keeps records in memory, in the order they were first saved.
type MemoryStylistClaimStore struct {
	Items map[string]*StylistClaim
	Order []string
}

var _ StylistClaimStore = (*MemoryStylistClaimStore)(nil)

func (m *MemoryStylistClaimStore) Find(code string) (*StylistClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistClaimStore) Save(item *StylistClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistClaimStore) Remove(code string) bool {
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

func (m *MemoryStylistClaimStore) List() []*StylistClaim {
	out := []*StylistClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistClaimStore() StylistClaimStore {
	return &MemoryStylistClaimStore{Items: map[string]*StylistClaim{}, Order: []string{}}
}

// CachedStylistClaimStore serves reads from a short-lived cache in front of another store.
type CachedStylistClaimStore struct {
	Inner  StylistClaimStore
	Cache  *cache.TTLCache[*StylistClaim]
	Hits   int
	Misses int
}

var _ StylistClaimStore = (*CachedStylistClaimStore)(nil)

func (c *CachedStylistClaimStore) Find(code string) (*StylistClaim, bool) {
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

func (c *CachedStylistClaimStore) Save(item *StylistClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistClaimStore) List() []*StylistClaim {
	return c.Inner.List()
}

func NewCachedStylistClaimStore(inner StylistClaimStore, ttl int, clockValue clock.Clock) StylistClaimStore {
	return &CachedStylistClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistClaimQuery selects stylist claims. Empty fields match all.
type StylistClaimQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *StylistClaimQuery) Matches(item *StylistClaim) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Retries < s.MinRetries {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistClaimQuery) Apply(items []*StylistClaim) []*StylistClaim {
	matched := collections.Filter(items, func(candidate *StylistClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistClaims(store StylistClaimStore, query *StylistClaimQuery) []*StylistClaim {
	return query.Apply(store.List())
}

// StylistClaimFactor is one step of the stylist claim calculation.
type StylistClaimFactor interface {
	Describe() string
	Adjust(item *StylistClaim, value float64) float64
}

type RoundingStylistClaimAdjuster struct {
	Step float64
}

var _ StylistClaimFactor = (*RoundingStylistClaimAdjuster)(nil)

func (r *RoundingStylistClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistClaimAdjuster) Adjust(item *StylistClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleStylistClaimAdjuster struct {
	Factors map[string]float64
}

var _ StylistClaimFactor = (*TitleStylistClaimAdjuster)(nil)

func (tsca *TitleStylistClaimAdjuster) Describe() string {
	return "by title"
}

func (tsca *TitleStylistClaimAdjuster) Adjust(item *StylistClaim, value float64) float64 {
	factor, ok := tsca.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStylistClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistClaimFactor = (*FlaggedStylistClaimAdjuster)(nil)

func (f *FlaggedStylistClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistClaimAdjuster) Adjust(item *StylistClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StylistClaimEngine runs the stylist claim steps in order and keeps a trace of each.
type StylistClaimEngine struct {
	Steps   []StylistClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistClaimEngine) Evaluate(item *StylistClaim) float64 {
	current := item.AdjustedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistClaimEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistClaimEngine) EvaluateAll(items []*StylistClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistClaimEngine(flagsValue *flags.Registry) *StylistClaimEngine {
	return &StylistClaimEngine{
		Steps: []StylistClaimFactor{
			&RoundingStylistClaimAdjuster{Step: 0.25},
			&TitleStylistClaimAdjuster{Factors: map[string]float64{"east": 1.15, "west": 1.23, "south": 1.38}},
			&FlaggedStylistClaimAdjuster{Flags: flagsValue, Flag: "stylist-claim-scheduled", Percent: -5.9},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 48150.1,
	}
}

func StylistClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func StylistClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
