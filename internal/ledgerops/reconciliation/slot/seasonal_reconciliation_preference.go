package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalReconciliationPreferenceStatus where a seasonal reconciliation preference is in its life cycle.
type SeasonalReconciliationPreferenceStatus string

const (
	SeasonalReconciliationPreferenceStatusRequested SeasonalReconciliationPreferenceStatus = "requested"
	SeasonalReconciliationPreferenceStatusGranted   SeasonalReconciliationPreferenceStatus = "granted"
	SeasonalReconciliationPreferenceStatusRevoked   SeasonalReconciliationPreferenceStatus = "revoked"
	SeasonalReconciliationPreferenceStatusExpired   SeasonalReconciliationPreferenceStatus = "expired"
)

// SeasonalReconciliationPreference is the record of a seasonal reconciliation preference and its current
// status.
type SeasonalReconciliationPreference struct {
	Code         string
	Title        string
	GraceDays    int
	Score        float64
	LeadTimeDays int
	Country      string
	Pinned       bool
	MarginRate   float64
	Attempts     int
	ExpiresAt    int
	ListPrice    float64
	Status       SeasonalReconciliationPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalReconciliationPreference) IsTerminal() bool {
	switch s.Status {
	case SeasonalReconciliationPreferenceStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalReconciliationPreference) CanMoveTo(next SeasonalReconciliationPreferenceStatus) bool {
	switch s.Status {
	case SeasonalReconciliationPreferenceStatusRequested:
		return next == SeasonalReconciliationPreferenceStatusGranted || next == SeasonalReconciliationPreferenceStatusExpired
	case SeasonalReconciliationPreferenceStatusGranted:
		switch next {
		case SeasonalReconciliationPreferenceStatusRevoked, SeasonalReconciliationPreferenceStatusExpired:
			return true
		}
		return false
	case SeasonalReconciliationPreferenceStatusRevoked:
		return next == SeasonalReconciliationPreferenceStatusExpired
	}
	return false
}

func (s *SeasonalReconciliationPreference) MoveTo(next SeasonalReconciliationPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal reconciliation preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SeasonalReconciliationPreference) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *SeasonalReconciliationPreference) ProjectedVolume() float64 {
	return math.Round((float64(s.GraceDays)-float64(s.Attempts))*100) / 100
}

func (s *SeasonalReconciliationPreference) Copy() *SeasonalReconciliationPreference {
	return &SeasonalReconciliationPreference{
		Code:         s.Code,
		Title:        s.Title,
		GraceDays:    s.GraceDays,
		Score:        s.Score,
		LeadTimeDays: s.LeadTimeDays,
		Country:      s.Country,
		Pinned:       s.Pinned,
		MarginRate:   s.MarginRate,
		Attempts:     s.Attempts,
		ExpiresAt:    s.ExpiresAt,
		ListPrice:    s.ListPrice,
		Status:       s.Status,
	}
}

func (s *SeasonalReconciliationPreference) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSeasonalReconciliationPreference starts a seasonal reconciliation preference in status requested.
func NewSeasonalReconciliationPreference(code string, title string) *SeasonalReconciliationPreference {
	return &SeasonalReconciliationPreference{
		Code:         code,
		Title:        title,
		GraceDays:    0,
		Score:        0.0,
		LeadTimeDays: 0,
		Country:      "",
		Pinned:       false,
		MarginRate:   0.0,
		Attempts:     0,
		ExpiresAt:    0,
		ListPrice:    0.0,
		Status:       SeasonalReconciliationPreferenceStatusRequested,
	}
}

// SeasonalReconciliationPreferenceRule is a rule a seasonal reconciliation preference must pass. Check
// returns its problems, or none.
type SeasonalReconciliationPreferenceRule interface {
	Check(item *SeasonalReconciliationPreference) []string
}

type SeasonalReconciliationPreferenceAllowedCountryRule struct {
	Allowed []string
}

var _ SeasonalReconciliationPreferenceRule = (*SeasonalReconciliationPreferenceAllowedCountryRule)(nil)

func (s *SeasonalReconciliationPreferenceAllowedCountryRule) Check(item *SeasonalReconciliationPreference) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is out of range", item.Country)}
	}
	return []string{}
}

type SeasonalReconciliationPreferenceRequiredCountryRule struct {
	Message string
}

var _ SeasonalReconciliationPreferenceRule = (*SeasonalReconciliationPreferenceRequiredCountryRule)(nil)

func (s *SeasonalReconciliationPreferenceRequiredCountryRule) Check(item *SeasonalReconciliationPreference) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalReconciliationPreferenceRequiredCodeRule struct {
	Message string
}

var _ SeasonalReconciliationPreferenceRule = (*SeasonalReconciliationPreferenceRequiredCodeRule)(nil)

func (s *SeasonalReconciliationPreferenceRequiredCodeRule) Check(item *SeasonalReconciliationPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalReconciliationPreferenceLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ SeasonalReconciliationPreferenceRule = (*SeasonalReconciliationPreferenceLeadTimeDaysRangeRule)(nil)

func (s *SeasonalReconciliationPreferenceLeadTimeDaysRangeRule) Check(item *SeasonalReconciliationPreference) []string {
	value := item.LeadTimeDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalReconciliationPreferencePinnedGuardRule struct {
	Limit int
}

var _ SeasonalReconciliationPreferenceRule = (*SeasonalReconciliationPreferencePinnedGuardRule)(nil)

func (s *SeasonalReconciliationPreferencePinnedGuardRule) Check(item *SeasonalReconciliationPreference) []string {
	if item.Pinned && item.GraceDays > s.Limit {
		return []string{fmt.Sprintf("grace days %v exceeds %v while pinned", item.GraceDays, s.Limit)}
	}
	return []string{}
}

type SeasonalReconciliationPreferenceRequiredTitleRule struct {
	Message string
}

var _ SeasonalReconciliationPreferenceRule = (*SeasonalReconciliationPreferenceRequiredTitleRule)(nil)

func (s *SeasonalReconciliationPreferenceRequiredTitleRule) Check(item *SeasonalReconciliationPreference) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalReconciliationPreferenceValidator runs every rule of a seasonal reconciliation preference.
type SeasonalReconciliationPreferenceValidator struct {
	Rules []SeasonalReconciliationPreferenceRule
}

func (s *SeasonalReconciliationPreferenceValidator) Validate(item *SeasonalReconciliationPreference) []string {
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

func (s *SeasonalReconciliationPreferenceValidator) RequireValid(item *SeasonalReconciliationPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalReconciliationPreferenceValidator) ValidateAll(items []*SeasonalReconciliationPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalReconciliationPreferenceValidator() *SeasonalReconciliationPreferenceValidator {
	return &SeasonalReconciliationPreferenceValidator{
		Rules: []SeasonalReconciliationPreferenceRule{
			&SeasonalReconciliationPreferenceAllowedCountryRule{Allowed: []string{"primary"}},
			&SeasonalReconciliationPreferenceRequiredCountryRule{
				Message: "seasonal reconciliation preference needs a value",
			},
			&SeasonalReconciliationPreferenceRequiredCodeRule{
				Message: "seasonal reconciliation preference needs an entry",
			},
			&SeasonalReconciliationPreferenceLeadTimeDaysRangeRule{Min: 255, Max: 86400},
			&SeasonalReconciliationPreferencePinnedGuardRule{Limit: 80},
			&SeasonalReconciliationPreferenceRequiredTitleRule{
				Message: "seasonal reconciliation preference needs an entry",
			},
		},
	}
}

// SeasonalReconciliationPreferenceStore keeps seasonal reconciliation preferences by code.
type SeasonalReconciliationPreferenceStore interface {
	Find(code string) (*SeasonalReconciliationPreference, bool)
	Save(item *SeasonalReconciliationPreference)
	Remove(code string) bool
	List() []*SeasonalReconciliationPreference
}

// MemorySeasonalReconciliationPreferenceStore keeps records in memory, in the order they were first saved.
type MemorySeasonalReconciliationPreferenceStore struct {
	Items map[string]*SeasonalReconciliationPreference
	Order []string
}

var _ SeasonalReconciliationPreferenceStore = (*MemorySeasonalReconciliationPreferenceStore)(nil)

func (m *MemorySeasonalReconciliationPreferenceStore) Find(code string) (*SeasonalReconciliationPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalReconciliationPreferenceStore) Save(item *SeasonalReconciliationPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalReconciliationPreferenceStore) Remove(code string) bool {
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

func (m *MemorySeasonalReconciliationPreferenceStore) List() []*SeasonalReconciliationPreference {
	out := []*SeasonalReconciliationPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalReconciliationPreferenceStore() SeasonalReconciliationPreferenceStore {
	return &MemorySeasonalReconciliationPreferenceStore{
		Items: map[string]*SeasonalReconciliationPreference{},
		Order: []string{},
	}
}

// CachedSeasonalReconciliationPreferenceStore serves reads from a short-lived cache in front of another
// store.
type CachedSeasonalReconciliationPreferenceStore struct {
	Inner  SeasonalReconciliationPreferenceStore
	Cache  *cache.TTLCache[*SeasonalReconciliationPreference]
	Hits   int
	Misses int
}

var _ SeasonalReconciliationPreferenceStore = (*CachedSeasonalReconciliationPreferenceStore)(nil)

func (c *CachedSeasonalReconciliationPreferenceStore) Find(code string) (*SeasonalReconciliationPreference, bool) {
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

func (c *CachedSeasonalReconciliationPreferenceStore) Save(item *SeasonalReconciliationPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalReconciliationPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalReconciliationPreferenceStore) List() []*SeasonalReconciliationPreference {
	return c.Inner.List()
}

func NewCachedSeasonalReconciliationPreferenceStore(inner SeasonalReconciliationPreferenceStore, ttl int, clockValue clock.Clock) SeasonalReconciliationPreferenceStore {
	return &CachedSeasonalReconciliationPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalReconciliationPreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalReconciliationPreferenceQuery selects seasonal reconciliation preferences. Empty fields match all.
type SeasonalReconciliationPreferenceQuery struct {
	Country       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *SeasonalReconciliationPreferenceQuery) Matches(item *SeasonalReconciliationPreference) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalReconciliationPreferenceQuery) Apply(items []*SeasonalReconciliationPreference) []*SeasonalReconciliationPreference {
	matched := collections.Filter(items, func(candidate *SeasonalReconciliationPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalReconciliationPreferences(store SeasonalReconciliationPreferenceStore, query *SeasonalReconciliationPreferenceQuery) []*SeasonalReconciliationPreference {
	return query.Apply(store.List())
}

// SeasonalReconciliationPreferenceStep is one step of the seasonal reconciliation preference calculation.
type SeasonalReconciliationPreferenceStep interface {
	Describe() string
	Adjust(item *SeasonalReconciliationPreference, value float64) float64
}

type MinimumSeasonalReconciliationPreferenceAdjuster struct {
	Minimum float64
}

var _ SeasonalReconciliationPreferenceStep = (*MinimumSeasonalReconciliationPreferenceAdjuster)(nil)

func (m *MinimumSeasonalReconciliationPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalReconciliationPreferenceAdjuster) Adjust(item *SeasonalReconciliationPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingSeasonalReconciliationPreferenceAdjuster struct {
	Step float64
}

var _ SeasonalReconciliationPreferenceStep = (*RoundingSeasonalReconciliationPreferenceAdjuster)(nil)

func (r *RoundingSeasonalReconciliationPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalReconciliationPreferenceAdjuster) Adjust(item *SeasonalReconciliationPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountrySeasonalReconciliationPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalReconciliationPreferenceStep = (*CountrySeasonalReconciliationPreferenceAdjuster)(nil)

func (c *CountrySeasonalReconciliationPreferenceAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySeasonalReconciliationPreferenceAdjuster) Adjust(item *SeasonalReconciliationPreference, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSeasonalReconciliationPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalReconciliationPreferenceStep = (*TieredSeasonalReconciliationPreferenceAdjuster)(nil)

func (tsrpa *TieredSeasonalReconciliationPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsrpa.Bounds))
}

func (tsrpa *TieredSeasonalReconciliationPreferenceAdjuster) Adjust(item *SeasonalReconciliationPreference, value float64) float64 {
	for index := range len(tsrpa.Bounds) {
		if value <= tsrpa.Bounds[index] && index < len(tsrpa.Rates) {
			return value * tsrpa.Rates[index]
		}
	}
	return value
}

type SeasonalReconciliationPreferenceScoreOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalReconciliationPreferenceStep = (*SeasonalReconciliationPreferenceScoreOffsetAdjuster)(nil)

func (s *SeasonalReconciliationPreferenceScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *SeasonalReconciliationPreferenceScoreOffsetAdjuster) Adjust(item *SeasonalReconciliationPreference, value float64) float64 {
	return value + item.Score*s.Weight
}

// SeasonalReconciliationPreferenceEngine runs the seasonal reconciliation preference steps in order and keeps
// a trace of each.
type SeasonalReconciliationPreferenceEngine struct {
	Steps   []SeasonalReconciliationPreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalReconciliationPreferenceEngine) Run(item *SeasonalReconciliationPreference) float64 {
	current := item.ProjectedVolume()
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

func (s *SeasonalReconciliationPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalReconciliationPreferenceEngine) EvaluateAll(items []*SeasonalReconciliationPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSeasonalReconciliationPreferenceEngine() *SeasonalReconciliationPreferenceEngine {
	return &SeasonalReconciliationPreferenceEngine{
		Steps: []SeasonalReconciliationPreferenceStep{
			&MinimumSeasonalReconciliationPreferenceAdjuster{Minimum: 40.8},
			&RoundingSeasonalReconciliationPreferenceAdjuster{Step: 5.0},
			&CountrySeasonalReconciliationPreferenceAdjuster{
				Factors: map[string]float64{"retail": 1.32, "online": 0.81, "east": 1.22},
			},
			&TieredSeasonalReconciliationPreferenceAdjuster{
				Bounds: []float64{2793.0, 9039.0},
				Rates:  []float64{0.87, 1.07},
			},
			&SeasonalReconciliationPreferenceScoreOffsetAdjuster{Weight: 0.74},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 43753.5,
	}
}

// SeasonalReconciliationPreferenceView how screens and exports show a seasonal reconciliation preference.
type SeasonalReconciliationPreferenceView struct {
	Code             string
	Title            string
	GraceDays        string
	Score            string
	LeadTimeDaysText string
	Country          string
	Pinned           string
	MarginRate       string
	Attempts         string
	ExpiresAtText    string
	ListPrice        string
	StatusLabel      string
}

func ToSeasonalReconciliationPreferenceView(item *SeasonalReconciliationPreference) *SeasonalReconciliationPreferenceView {
	return &SeasonalReconciliationPreferenceView{
		Code:             text.Truncate(item.Code, 80),
		Title:            item.Title,
		GraceDays:        strconv.Itoa(item.GraceDays),
		Score:            strconv.FormatFloat(item.Score, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Country:          text.Truncate(item.Country, 40),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Attempts:         strconv.Itoa(item.Attempts),
		ExpiresAtText:    strconv.Itoa(item.ExpiresAt),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalReconciliationPreferenceViews(items []*SeasonalReconciliationPreference) []*SeasonalReconciliationPreferenceView {
	views := []*SeasonalReconciliationPreferenceView{}
	for _, item := range items {
		views = append(views, ToSeasonalReconciliationPreferenceView(item))
	}
	return views
}

func SumSeasonalReconciliationPreferenceView(view *SeasonalReconciliationPreferenceView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedGraceDays) + parsedScore + float64(parsedLeadTimeDays), nil
}

// SeasonalReconciliationPreferenceService moves seasonal reconciliation preferences through their life cycle
// and keeps a journal of what it did.
type SeasonalReconciliationPreferenceService struct {
	Store     SeasonalReconciliationPreferenceStore
	Validator *SeasonalReconciliationPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalReconciliationPreferenceEngine
}

func (s *SeasonalReconciliationPreferenceService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalReconciliationPreferenceService) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal reconciliation preference %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalReconciliationPreferenceStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalReconciliationPreferenceService) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal reconciliation preference %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalReconciliationPreferenceStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalReconciliationPreferenceService) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal reconciliation preference %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalReconciliationPreferenceService) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewSeasonalReconciliationPreferenceService(store SeasonalReconciliationPreferenceStore, clockValue clock.Clock) *SeasonalReconciliationPreferenceService {
	return &SeasonalReconciliationPreferenceService{
		Store:     store,
		Validator: DefaultSeasonalReconciliationPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalReconciliationPreferenceEngine(),
	}
}

// SeasonalReconciliationPreferenceBudgetFit counts how many amounts fit in a budget of 97572.0, in order.
func SeasonalReconciliationPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97572.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SeasonalReconciliationPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func SeasonalReconciliationPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ProbeSeasonalReconciliationPreference runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalReconciliationPreference() int {
	policy := retry.DefaultPolicy("seasonal-reconciliation-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
