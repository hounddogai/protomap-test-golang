package stockestimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockTierStatus where a safety stock tier is in its life cycle.
type SafetyStockTierStatus string

const (
	SafetyStockTierStatusOpen     SafetyStockTierStatus = "open"
	SafetyStockTierStatusInReview SafetyStockTierStatus = "in_review"
	SafetyStockTierStatusResolved SafetyStockTierStatus = "resolved"
	SafetyStockTierStatusReopened SafetyStockTierStatus = "reopened"
	SafetyStockTierStatusArchived SafetyStockTierStatus = "archived"
)

// SafetyStockTier is a safety stock tier. Its code is unique within a tenant.
type SafetyStockTier struct {
	Code       string
	Name       string
	UnitPrice  float64
	Score      float64
	BasketSize int
	CreatedAt  int
	Version    int
	Status     SafetyStockTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockTier) IsTerminal() bool {
	switch s.Status {
	case SafetyStockTierStatusArchived:
		return true
	}
	return false
}

func (s *SafetyStockTier) CanMoveTo(next SafetyStockTierStatus) bool {
	switch s.Status {
	case SafetyStockTierStatusOpen:
		return next == SafetyStockTierStatusResolved || next == SafetyStockTierStatusReopened
	case SafetyStockTierStatusInReview:
		return next == SafetyStockTierStatusReopened
	case SafetyStockTierStatusResolved:
		return next == SafetyStockTierStatusReopened || next == SafetyStockTierStatusArchived
	case SafetyStockTierStatusReopened:
		return next == SafetyStockTierStatusArchived
	}
	return false
}

func (s *SafetyStockTier) MoveTo(next SafetyStockTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *SafetyStockTier) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *SafetyStockTier) ProjectedLoad() float64 {
	return math.Round(float64(s.BasketSize)*s.Score*100) / 100
}

func (s *SafetyStockTier) Copy() *SafetyStockTier {
	return &SafetyStockTier{
		Code:       s.Code,
		Name:       s.Name,
		UnitPrice:  s.UnitPrice,
		Score:      s.Score,
		BasketSize: s.BasketSize,
		CreatedAt:  s.CreatedAt,
		Version:    s.Version,
		Status:     s.Status,
	}
}

func (s *SafetyStockTier) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSafetyStockTier starts a safety stock tier in status open.
func NewSafetyStockTier(code string, name string) *SafetyStockTier {
	return &SafetyStockTier{
		Code:       code,
		Name:       name,
		UnitPrice:  0.0,
		Score:      0.0,
		BasketSize: 0,
		CreatedAt:  0,
		Version:    0,
		Status:     SafetyStockTierStatusOpen,
	}
}

// SafetyStockTierRule is a rule a safety stock tier must pass. Check returns its problems, or none.
type SafetyStockTierRule interface {
	Check(item *SafetyStockTier) []string
}

type SafetyStockTierRequiredCodeRule struct {
	Message string
}

var _ SafetyStockTierRule = (*SafetyStockTierRequiredCodeRule)(nil)

func (s *SafetyStockTierRequiredCodeRule) Check(item *SafetyStockTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockTierCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockTierRule = (*SafetyStockTierCreatedAtRangeRule)(nil)

func (s *SafetyStockTierCreatedAtRangeRule) Check(item *SafetyStockTier) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockTierBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockTierRule = (*SafetyStockTierBasketSizeRangeRule)(nil)

func (s *SafetyStockTierBasketSizeRangeRule) Check(item *SafetyStockTier) []string {
	value := item.BasketSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockTierScoreRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockTierRule = (*SafetyStockTierScoreRangeRule)(nil)

func (s *SafetyStockTierScoreRangeRule) Check(item *SafetyStockTier) []string {
	value := item.Score
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockTierAllowedNameRule struct {
	Allowed []string
}

var _ SafetyStockTierRule = (*SafetyStockTierAllowedNameRule)(nil)

func (s *SafetyStockTierAllowedNameRule) Check(item *SafetyStockTier) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type SafetyStockTierCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockTierRule = (*SafetyStockTierCodePrefixRule)(nil)

func (s *SafetyStockTierCodePrefixRule) Check(item *SafetyStockTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// SafetyStockTierValidator runs every rule of a safety stock tier.
type SafetyStockTierValidator struct {
	Rules []SafetyStockTierRule
}

func (s *SafetyStockTierValidator) Validate(item *SafetyStockTier) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockTierValidator) RequireValid(item *SafetyStockTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockTierValidator) ValidateAll(items []*SafetyStockTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockTierValidator() *SafetyStockTierValidator {
	return &SafetyStockTierValidator{
		Rules: []SafetyStockTierRule{
			&SafetyStockTierRequiredCodeRule{Message: "safety stock tier needs this field"},
			&SafetyStockTierCreatedAtRangeRule{Min: 80, Max: 255},
			&SafetyStockTierBasketSizeRangeRule{Min: 120, Max: 255},
			&SafetyStockTierScoreRangeRule{Min: 4.2, Max: 3616.2},
			&SafetyStockTierAllowedNameRule{Allowed: []string{"primary", "adaptive"}},
			&SafetyStockTierCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// SafetyStockTierStore keeps safety stock tiers by code.
type SafetyStockTierStore interface {
	Find(code string) (*SafetyStockTier, bool)
	Save(item *SafetyStockTier)
	Remove(code string) bool
	List() []*SafetyStockTier
}

// MemorySafetyStockTierStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockTierStore struct {
	Items map[string]*SafetyStockTier
	Order []string
}

var _ SafetyStockTierStore = (*MemorySafetyStockTierStore)(nil)

func (m *MemorySafetyStockTierStore) Find(code string) (*SafetyStockTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockTierStore) Save(item *SafetyStockTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockTierStore) Remove(code string) bool {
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

func (m *MemorySafetyStockTierStore) List() []*SafetyStockTier {
	out := []*SafetyStockTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockTierStore() SafetyStockTierStore {
	return &MemorySafetyStockTierStore{Items: map[string]*SafetyStockTier{}, Order: []string{}}
}

// CachedSafetyStockTierStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockTierStore struct {
	Inner  SafetyStockTierStore
	Cache  *cache.TTLCache[*SafetyStockTier]
	Hits   int
	Misses int
}

var _ SafetyStockTierStore = (*CachedSafetyStockTierStore)(nil)

func (c *CachedSafetyStockTierStore) Find(code string) (*SafetyStockTier, bool) {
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

func (c *CachedSafetyStockTierStore) Save(item *SafetyStockTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockTierStore) List() []*SafetyStockTier {
	return c.Inner.List()
}

func NewCachedSafetyStockTierStore(inner SafetyStockTierStore, ttl int, clockValue clock.Clock) SafetyStockTierStore {
	return &CachedSafetyStockTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockTierQuery selects safety stock tiers. Empty fields match all.
type SafetyStockTierQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (s *SafetyStockTierQuery) Matches(item *SafetyStockTier) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Version < s.MinVersion {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockTierQuery) Apply(items []*SafetyStockTier) []*SafetyStockTier {
	matched := collections.Filter(items, func(candidate *SafetyStockTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockTiers(store SafetyStockTierStore, query *SafetyStockTierQuery) []*SafetyStockTier {
	return query.Apply(store.List())
}

// SafetyStockTierView how screens and exports show a safety stock tier.
type SafetyStockTierView struct {
	Code           string
	Name           string
	UnitPrice      string
	Score          string
	BasketSizeText string
	CreatedAt      string
	Version        string
	StatusLabel    string
}

func ToSafetyStockTierView(item *SafetyStockTier) *SafetyStockTierView {
	return &SafetyStockTierView{
		Code:           item.Code,
		Name:           item.Name,
		UnitPrice:      strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		Version:        strconv.Itoa(item.Version),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockTierViews(items []*SafetyStockTier) []*SafetyStockTierView {
	views := []*SafetyStockTierView{}
	for _, item := range items {
		views = append(views, ToSafetyStockTierView(item))
	}
	return views
}

func SumSafetyStockTierView(view *SafetyStockTierView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedUnitPrice + parsedScore + float64(parsedBasketSize), nil
}

// SafetyStockTierManager moves safety stock tiers through their life cycle and keeps a journal of what it
// did.
type SafetyStockTierManager struct {
	Store     SafetyStockTierStore
	Validator *SafetyStockTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SafetyStockTierManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockTierManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock tier %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockTierStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *SafetyStockTierManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock tier %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockTierStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *SafetyStockTierManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewSafetyStockTierManager(store SafetyStockTierStore, clockValue clock.Clock) *SafetyStockTierManager {
	return &SafetyStockTierManager{
		Store:     store,
		Validator: DefaultSafetyStockTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeSafetyStockTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// SafetyStockTierBudgetFit counts how many amounts fit in a budget of 86196.0, in order.
func SafetyStockTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86196.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SafetyStockTierBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
