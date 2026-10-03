// Package forecast holds the safety stock forecast records of replenishment's safety stock work, and the
// rules, stores, and calculations around them.
package forecast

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

// SafetyStockForecastStatus where a safety stock forecast is in its life cycle.
type SafetyStockForecastStatus string

const (
	SafetyStockForecastStatusOpen     SafetyStockForecastStatus = "open"
	SafetyStockForecastStatusInReview SafetyStockForecastStatus = "in_review"
	SafetyStockForecastStatusResolved SafetyStockForecastStatus = "resolved"
	SafetyStockForecastStatusReopened SafetyStockForecastStatus = "reopened"
	SafetyStockForecastStatusArchived SafetyStockForecastStatus = "archived"
)

// SafetyStockForecast is one safety stock forecast, with what the planners need to act on it.
type SafetyStockForecast struct {
	Code     string
	Name     string
	Sequence int
	Retries  int
	Title    string
	Phone    string
	Pinned   bool
	Visible  bool
	EndsAt   int
	Reviewer string
	Status   SafetyStockForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockForecast) IsTerminal() bool {
	switch s.Status {
	case SafetyStockForecastStatusArchived:
		return true
	}
	return false
}

func (s *SafetyStockForecast) CanMoveTo(next SafetyStockForecastStatus) bool {
	switch s.Status {
	case SafetyStockForecastStatusOpen:
		return next == SafetyStockForecastStatusInReview
	case SafetyStockForecastStatusInReview:
		switch next {
		case SafetyStockForecastStatusResolved, SafetyStockForecastStatusArchived:
			return true
		}
		return false
	case SafetyStockForecastStatusResolved:
		return next == SafetyStockForecastStatusArchived
	case SafetyStockForecastStatusReopened:
		switch next {
		case SafetyStockForecastStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockForecast) MoveTo(next SafetyStockForecastStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock forecast %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockForecast) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SafetyStockForecast) WeightedTotal() float64 {
	return math.Round((float64(s.EndsAt)-float64(s.Sequence))*100) / 100
}

func (s *SafetyStockForecast) Copy() *SafetyStockForecast {
	return &SafetyStockForecast{
		Code:     s.Code,
		Name:     s.Name,
		Sequence: s.Sequence,
		Retries:  s.Retries,
		Title:    s.Title,
		Phone:    s.Phone,
		Pinned:   s.Pinned,
		Visible:  s.Visible,
		EndsAt:   s.EndsAt,
		Reviewer: s.Reviewer,
		Status:   s.Status,
	}
}

func (s *SafetyStockForecast) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSafetyStockForecast starts a safety stock forecast in status open.
func NewSafetyStockForecast(code string, name string) *SafetyStockForecast {
	return &SafetyStockForecast{
		Code:     code,
		Name:     name,
		Sequence: 0,
		Retries:  0,
		Title:    "",
		Phone:    "",
		Pinned:   false,
		Visible:  false,
		EndsAt:   0,
		Reviewer: "",
		Status:   SafetyStockForecastStatusOpen,
	}
}

// SafetyStockForecastRule is a rule a safety stock forecast must pass. Check returns its problems, or none.
type SafetyStockForecastRule interface {
	Check(item *SafetyStockForecast) []string
}

type SafetyStockForecastEndsAtRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockForecastRule = (*SafetyStockForecastEndsAtRangeRule)(nil)

func (s *SafetyStockForecastEndsAtRangeRule) Check(item *SafetyStockForecast) []string {
	value := item.EndsAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockForecastTitleLengthRule struct {
	MaxLength int
}

var _ SafetyStockForecastRule = (*SafetyStockForecastTitleLengthRule)(nil)

func (s *SafetyStockForecastTitleLengthRule) Check(item *SafetyStockForecast) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockForecastCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockForecastRule = (*SafetyStockForecastCodePrefixRule)(nil)

func (s *SafetyStockForecastCodePrefixRule) Check(item *SafetyStockForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SafetyStockForecastSequenceRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockForecastRule = (*SafetyStockForecastSequenceRangeRule)(nil)

func (s *SafetyStockForecastSequenceRangeRule) Check(item *SafetyStockForecast) []string {
	value := item.Sequence
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SafetyStockForecastValidator runs every rule of a safety stock forecast.
type SafetyStockForecastValidator struct {
	Rules []SafetyStockForecastRule
}

func (s *SafetyStockForecastValidator) Validate(item *SafetyStockForecast) []string {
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

func (s *SafetyStockForecastValidator) RequireValid(item *SafetyStockForecast) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockForecastValidator) ValidateAll(items []*SafetyStockForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockForecastValidator() *SafetyStockForecastValidator {
	return &SafetyStockForecastValidator{
		Rules: []SafetyStockForecastRule{
			&SafetyStockForecastEndsAtRangeRule{Min: 80, Max: 120},
			&SafetyStockForecastTitleLengthRule{MaxLength: 80},
			&SafetyStockForecastCodePrefixRule{Prefix: "ACM"},
			&SafetyStockForecastSequenceRangeRule{Min: 16, Max: 3600},
		},
	}
}

// SafetyStockForecastStore keeps safety stock forecasts by code.
type SafetyStockForecastStore interface {
	Find(code string) (*SafetyStockForecast, bool)
	Save(item *SafetyStockForecast)
	Remove(code string) bool
	List() []*SafetyStockForecast
}

// MemorySafetyStockForecastStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockForecastStore struct {
	Items map[string]*SafetyStockForecast
	Order []string
}

var _ SafetyStockForecastStore = (*MemorySafetyStockForecastStore)(nil)

func (m *MemorySafetyStockForecastStore) Find(code string) (*SafetyStockForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockForecastStore) Save(item *SafetyStockForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockForecastStore) Remove(code string) bool {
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

func (m *MemorySafetyStockForecastStore) List() []*SafetyStockForecast {
	out := []*SafetyStockForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockForecastStore() SafetyStockForecastStore {
	return &MemorySafetyStockForecastStore{Items: map[string]*SafetyStockForecast{}, Order: []string{}}
}

// CachedSafetyStockForecastStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockForecastStore struct {
	Inner  SafetyStockForecastStore
	Cache  *cache.TTLCache[*SafetyStockForecast]
	Hits   int
	Misses int
}

var _ SafetyStockForecastStore = (*CachedSafetyStockForecastStore)(nil)

func (c *CachedSafetyStockForecastStore) Find(code string) (*SafetyStockForecast, bool) {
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

func (c *CachedSafetyStockForecastStore) Save(item *SafetyStockForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockForecastStore) List() []*SafetyStockForecast {
	return c.Inner.List()
}

func NewCachedSafetyStockForecastStore(inner SafetyStockForecastStore, ttl int, clockValue clock.Clock) SafetyStockForecastStore {
	return &CachedSafetyStockForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockForecastQuery selects safety stock forecasts. Empty fields match all.
type SafetyStockForecastQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *SafetyStockForecastQuery) Matches(item *SafetyStockForecast) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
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

func (s *SafetyStockForecastQuery) Apply(items []*SafetyStockForecast) []*SafetyStockForecast {
	matched := collections.Filter(items, func(candidate *SafetyStockForecast) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockForecasts(store SafetyStockForecastStore, query *SafetyStockForecastQuery) []*SafetyStockForecast {
	return query.Apply(store.List())
}

// SafetyStockForecastView how screens and exports show a safety stock forecast.
type SafetyStockForecastView struct {
	Code         string
	Name         string
	SequenceText string
	Retries      string
	Title        string
	Phone        string
	Pinned       string
	VisibleText  string
	EndsAt       string
	Reviewer     string
	StatusLabel  string
}

func ToSafetyStockForecastView(item *SafetyStockForecast) *SafetyStockForecastView {
	return &SafetyStockForecastView{
		Code:         item.Code,
		Name:         item.Name,
		SequenceText: strconv.Itoa(item.Sequence),
		Retries:      strconv.Itoa(item.Retries),
		Title:        item.Title,
		Phone:        text.Truncate(item.Phone, 40),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		EndsAt:       strconv.Itoa(item.EndsAt),
		Reviewer:     item.Reviewer,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockForecastViews(items []*SafetyStockForecast) []*SafetyStockForecastView {
	views := []*SafetyStockForecastView{}
	for _, item := range items {
		views = append(views, ToSafetyStockForecastView(item))
	}
	return views
}

func SumSafetyStockForecastView(view *SafetyStockForecastView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedSequence) + float64(parsedRetries) + float64(parsedEndsAt), nil
}

// SafetyStockForecastCoordinator moves safety stock forecasts through their life cycle and keeps a journal of
// what it did.
type SafetyStockForecastCoordinator struct {
	Store     SafetyStockForecastStore
	Validator *SafetyStockForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SafetyStockForecastCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockForecastCoordinator) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock forecast %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockForecastStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *SafetyStockForecastCoordinator) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock forecast %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockForecastStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *SafetyStockForecastCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewSafetyStockForecastCoordinator(store SafetyStockForecastStore, clockValue clock.Clock) *SafetyStockForecastCoordinator {
	return &SafetyStockForecastCoordinator{
		Store:     store,
		Validator: DefaultSafetyStockForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func SafetyStockForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifySafetyStockForecast names the band a safety stock forecast score falls in.
func ClassifySafetyStockForecast(score float64) string {
	if score < 27.9 {
		return "elevated"
	}
	if score < 74.1 {
		return "medium"
	}
	return "watch"
}

// NormalizeSafetyStockForecastCode puts a safety stock forecast code in its canonical SSF- form.
func NormalizeSafetyStockForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSF-") {
		return clean
	}
	return fmt.Sprintf("SSF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeSafetyStockForecast runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockForecast() int {
	policy := retry.DefaultPolicy("safety-stock-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
