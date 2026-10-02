// Package mapping holds the seasonal competitor quote mapping records of pricingops's competitor quote work,
// and the rules, stores, and calculations around them.
package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalCompetitorQuoteMappingStatus where a seasonal competitor quote mapping is in its life cycle.
type SeasonalCompetitorQuoteMappingStatus string

const (
	SeasonalCompetitorQuoteMappingStatusRequested SeasonalCompetitorQuoteMappingStatus = "requested"
	SeasonalCompetitorQuoteMappingStatusGranted   SeasonalCompetitorQuoteMappingStatus = "granted"
	SeasonalCompetitorQuoteMappingStatusRevoked   SeasonalCompetitorQuoteMappingStatus = "revoked"
	SeasonalCompetitorQuoteMappingStatusExpired   SeasonalCompetitorQuoteMappingStatus = "expired"
)

// SeasonalCompetitorQuoteMapping is the record of a seasonal competitor quote mapping and its current status.
type SeasonalCompetitorQuoteMapping struct {
	Code      string
	Title     string
	Brand     string
	Ceiling   float64
	StartsAt  int
	StoreID   string
	Country   string
	GraceDays int
	Phone     string
	Status    SeasonalCompetitorQuoteMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalCompetitorQuoteMapping) IsTerminal() bool {
	switch s.Status {
	case SeasonalCompetitorQuoteMappingStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalCompetitorQuoteMapping) CanMoveTo(next SeasonalCompetitorQuoteMappingStatus) bool {
	switch s.Status {
	case SeasonalCompetitorQuoteMappingStatusRequested:
		return next == SeasonalCompetitorQuoteMappingStatusGranted || next == SeasonalCompetitorQuoteMappingStatusExpired
	case SeasonalCompetitorQuoteMappingStatusGranted:
		return next == SeasonalCompetitorQuoteMappingStatusRevoked || next == SeasonalCompetitorQuoteMappingStatusExpired
	case SeasonalCompetitorQuoteMappingStatusRevoked:
		switch next {
		case SeasonalCompetitorQuoteMappingStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalCompetitorQuoteMapping) MoveTo(next SeasonalCompetitorQuoteMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal competitor quote mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *SeasonalCompetitorQuoteMapping) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SeasonalCompetitorQuoteMapping) NetValue() float64 {
	return math.Round((s.Ceiling+float64(s.StartsAt))*100) / 100
}

func (s *SeasonalCompetitorQuoteMapping) Copy() *SeasonalCompetitorQuoteMapping {
	return &SeasonalCompetitorQuoteMapping{
		Code:      s.Code,
		Title:     s.Title,
		Brand:     s.Brand,
		Ceiling:   s.Ceiling,
		StartsAt:  s.StartsAt,
		StoreID:   s.StoreID,
		Country:   s.Country,
		GraceDays: s.GraceDays,
		Phone:     s.Phone,
		Status:    s.Status,
	}
}

func (s *SeasonalCompetitorQuoteMapping) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSeasonalCompetitorQuoteMapping starts a seasonal competitor quote mapping in status requested.
func NewSeasonalCompetitorQuoteMapping(code string, title string) *SeasonalCompetitorQuoteMapping {
	return &SeasonalCompetitorQuoteMapping{
		Code:      code,
		Title:     title,
		Brand:     "",
		Ceiling:   0.0,
		StartsAt:  0,
		StoreID:   "",
		Country:   "",
		GraceDays: 0,
		Phone:     "",
		Status:    SeasonalCompetitorQuoteMappingStatusRequested,
	}
}

// SeasonalCompetitorQuoteMappingRule is a rule a seasonal competitor quote mapping must pass. Check returns
// its problems, or none.
type SeasonalCompetitorQuoteMappingRule interface {
	Check(item *SeasonalCompetitorQuoteMapping) []string
}

type SeasonalCompetitorQuoteMappingAllowedTitleRule struct {
	Allowed []string
}

var _ SeasonalCompetitorQuoteMappingRule = (*SeasonalCompetitorQuoteMappingAllowedTitleRule)(nil)

func (s *SeasonalCompetitorQuoteMappingAllowedTitleRule) Check(item *SeasonalCompetitorQuoteMapping) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type SeasonalCompetitorQuoteMappingCodePrefixRule struct {
	Prefix string
}

var _ SeasonalCompetitorQuoteMappingRule = (*SeasonalCompetitorQuoteMappingCodePrefixRule)(nil)

func (s *SeasonalCompetitorQuoteMappingCodePrefixRule) Check(item *SeasonalCompetitorQuoteMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalCompetitorQuoteMappingRequiredTitleRule struct {
	Message string
}

var _ SeasonalCompetitorQuoteMappingRule = (*SeasonalCompetitorQuoteMappingRequiredTitleRule)(nil)

func (s *SeasonalCompetitorQuoteMappingRequiredTitleRule) Check(item *SeasonalCompetitorQuoteMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalCompetitorQuoteMappingValidator runs every rule of a seasonal competitor quote mapping.
type SeasonalCompetitorQuoteMappingValidator struct {
	Rules []SeasonalCompetitorQuoteMappingRule
}

func (s *SeasonalCompetitorQuoteMappingValidator) Validate(item *SeasonalCompetitorQuoteMapping) []string {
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

func (s *SeasonalCompetitorQuoteMappingValidator) RequireValid(item *SeasonalCompetitorQuoteMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalCompetitorQuoteMappingValidator) ValidateAll(items []*SeasonalCompetitorQuoteMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalCompetitorQuoteMappingValidator() *SeasonalCompetitorQuoteMappingValidator {
	return &SeasonalCompetitorQuoteMappingValidator{
		Rules: []SeasonalCompetitorQuoteMappingRule{
			&SeasonalCompetitorQuoteMappingAllowedTitleRule{Allowed: []string{"adaptive", "rolling", "legacy"}},
			&SeasonalCompetitorQuoteMappingCodePrefixRule{Prefix: "ACM"},
			&SeasonalCompetitorQuoteMappingRequiredTitleRule{
				Message: "seasonal competitor quote mapping needs an entry",
			},
		},
	}
}

// SeasonalCompetitorQuoteMappingStore keeps seasonal competitor quote mappings by code.
type SeasonalCompetitorQuoteMappingStore interface {
	Find(code string) (*SeasonalCompetitorQuoteMapping, bool)
	Save(item *SeasonalCompetitorQuoteMapping)
	Remove(code string) bool
	List() []*SeasonalCompetitorQuoteMapping
}

// MemorySeasonalCompetitorQuoteMappingStore keeps records in memory, in the order they were first saved.
type MemorySeasonalCompetitorQuoteMappingStore struct {
	Items map[string]*SeasonalCompetitorQuoteMapping
	Order []string
}

var _ SeasonalCompetitorQuoteMappingStore = (*MemorySeasonalCompetitorQuoteMappingStore)(nil)

func (m *MemorySeasonalCompetitorQuoteMappingStore) Find(code string) (*SeasonalCompetitorQuoteMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalCompetitorQuoteMappingStore) Save(item *SeasonalCompetitorQuoteMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalCompetitorQuoteMappingStore) Remove(code string) bool {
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

func (m *MemorySeasonalCompetitorQuoteMappingStore) List() []*SeasonalCompetitorQuoteMapping {
	out := []*SeasonalCompetitorQuoteMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalCompetitorQuoteMappingStore() SeasonalCompetitorQuoteMappingStore {
	return &MemorySeasonalCompetitorQuoteMappingStore{
		Items: map[string]*SeasonalCompetitorQuoteMapping{},
		Order: []string{},
	}
}

// CachedSeasonalCompetitorQuoteMappingStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalCompetitorQuoteMappingStore struct {
	Inner  SeasonalCompetitorQuoteMappingStore
	Cache  *cache.TTLCache[*SeasonalCompetitorQuoteMapping]
	Hits   int
	Misses int
}

var _ SeasonalCompetitorQuoteMappingStore = (*CachedSeasonalCompetitorQuoteMappingStore)(nil)

func (c *CachedSeasonalCompetitorQuoteMappingStore) Find(code string) (*SeasonalCompetitorQuoteMapping, bool) {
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

func (c *CachedSeasonalCompetitorQuoteMappingStore) Save(item *SeasonalCompetitorQuoteMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalCompetitorQuoteMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalCompetitorQuoteMappingStore) List() []*SeasonalCompetitorQuoteMapping {
	return c.Inner.List()
}

func NewCachedSeasonalCompetitorQuoteMappingStore(inner SeasonalCompetitorQuoteMappingStore, ttl int, clockValue clock.Clock) SeasonalCompetitorQuoteMappingStore {
	return &CachedSeasonalCompetitorQuoteMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalCompetitorQuoteMapping](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalCompetitorQuoteMappingQuery selects seasonal competitor quote mappings. Empty fields match all.
type SeasonalCompetitorQuoteMappingQuery struct {
	Country    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *SeasonalCompetitorQuoteMappingQuery) Matches(item *SeasonalCompetitorQuoteMapping) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalCompetitorQuoteMappingQuery) Apply(items []*SeasonalCompetitorQuoteMapping) []*SeasonalCompetitorQuoteMapping {
	matched := collections.Filter(items, func(candidate *SeasonalCompetitorQuoteMapping) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalCompetitorQuoteMappings(store SeasonalCompetitorQuoteMappingStore, query *SeasonalCompetitorQuoteMappingQuery) []*SeasonalCompetitorQuoteMapping {
	return query.Apply(store.List())
}

// SeasonalCompetitorQuoteMappingAdjuster is one step of the seasonal competitor quote mapping calculation.
type SeasonalCompetitorQuoteMappingAdjuster interface {
	Describe() string
	Adjust(item *SeasonalCompetitorQuoteMapping, value float64) float64
}

type MinimumSeasonalCompetitorQuoteMappingAdjuster struct {
	Minimum float64
}

var _ SeasonalCompetitorQuoteMappingAdjuster = (*MinimumSeasonalCompetitorQuoteMappingAdjuster)(nil)

func (m *MinimumSeasonalCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalCompetitorQuoteMappingAdjuster) Adjust(item *SeasonalCompetitorQuoteMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedSeasonalCompetitorQuoteMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalCompetitorQuoteMappingAdjuster = (*FlaggedSeasonalCompetitorQuoteMappingAdjuster)(nil)

func (f *FlaggedSeasonalCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalCompetitorQuoteMappingAdjuster) Adjust(item *SeasonalCompetitorQuoteMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountrySeasonalCompetitorQuoteMappingAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalCompetitorQuoteMappingAdjuster = (*CountrySeasonalCompetitorQuoteMappingAdjuster)(nil)

func (c *CountrySeasonalCompetitorQuoteMappingAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySeasonalCompetitorQuoteMappingAdjuster) Adjust(item *SeasonalCompetitorQuoteMapping, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type SeasonalCompetitorQuoteMappingStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalCompetitorQuoteMappingAdjuster = (*SeasonalCompetitorQuoteMappingStartsAtOffsetAdjuster)(nil)

func (s *SeasonalCompetitorQuoteMappingStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", s.Weight)
}

func (s *SeasonalCompetitorQuoteMappingStartsAtOffsetAdjuster) Adjust(item *SeasonalCompetitorQuoteMapping, value float64) float64 {
	return value + float64(item.StartsAt)*s.Weight
}

// SeasonalCompetitorQuoteMappingEngine runs the seasonal competitor quote mapping steps in order and keeps a
// trace of each.
type SeasonalCompetitorQuoteMappingEngine struct {
	Steps   []SeasonalCompetitorQuoteMappingAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalCompetitorQuoteMappingEngine) Price(item *SeasonalCompetitorQuoteMapping) float64 {
	current := item.NetValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SeasonalCompetitorQuoteMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalCompetitorQuoteMappingEngine) EvaluateAll(items []*SeasonalCompetitorQuoteMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalCompetitorQuoteMappingEngine(flagsValue *flags.Registry) *SeasonalCompetitorQuoteMappingEngine {
	return &SeasonalCompetitorQuoteMappingEngine{
		Steps: []SeasonalCompetitorQuoteMappingAdjuster{
			&MinimumSeasonalCompetitorQuoteMappingAdjuster{Minimum: 16.8},
			&FlaggedSeasonalCompetitorQuoteMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-competitor-quote-mapping-global",
				Percent: -1.6,
			},
			&CountrySeasonalCompetitorQuoteMappingAdjuster{
				Factors: map[string]float64{"central": 1.37, "east": 1.0, "retail": 0.94},
			},
			&SeasonalCompetitorQuoteMappingStartsAtOffsetAdjuster{Weight: 1.96},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 27544.9,
	}
}

// SeasonalCompetitorQuoteMappingManager moves seasonal competitor quote mappings through their life cycle and
// keeps a journal of what it did.
type SeasonalCompetitorQuoteMappingManager struct {
	Store     SeasonalCompetitorQuoteMappingStore
	Validator *SeasonalCompetitorQuoteMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalCompetitorQuoteMappingEngine
}

func (s *SeasonalCompetitorQuoteMappingManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalCompetitorQuoteMappingManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal competitor quote mapping %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalCompetitorQuoteMappingStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalCompetitorQuoteMappingManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal competitor quote mapping %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalCompetitorQuoteMappingStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalCompetitorQuoteMappingManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal competitor quote mapping %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalCompetitorQuoteMappingManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSeasonalCompetitorQuoteMappingManager(store SeasonalCompetitorQuoteMappingStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalCompetitorQuoteMappingManager {
	return &SeasonalCompetitorQuoteMappingManager{
		Store:     store,
		Validator: DefaultSeasonalCompetitorQuoteMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalCompetitorQuoteMappingEngine(flagsValue),
	}
}

func SeasonalCompetitorQuoteMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ClassifySeasonalCompetitorQuoteMapping names the band a seasonal competitor quote mapping score falls in.
func ClassifySeasonalCompetitorQuoteMapping(score float64) string {
	if score < 32.6 {
		return "low"
	}
	if score < 96.1 {
		return "watch"
	}
	return "minimal"
}

func MergeSeasonalCompetitorQuoteMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeSeasonalCompetitorQuoteMappingCode puts a seasonal competitor quote mapping code in its canonical
// SCQM- form.
func NormalizeSeasonalCompetitorQuoteMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCQM-") {
		return clean
	}
	return fmt.Sprintf("SCQM-%v", strings.ReplaceAll(clean, " ", "-"))
}
