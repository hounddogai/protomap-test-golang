package slot

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreReviewStatus where a ship from store review is in its life cycle.
type ShipFromStoreReviewStatus string

const (
	ShipFromStoreReviewStatusCreated   ShipFromStoreReviewStatus = "created"
	ShipFromStoreReviewStatusValidated ShipFromStoreReviewStatus = "validated"
	ShipFromStoreReviewStatusPublished ShipFromStoreReviewStatus = "published"
	ShipFromStoreReviewStatusRetired   ShipFromStoreReviewStatus = "retired"
)

// ShipFromStoreReview is a ship from store review. Its code is unique within a tenant.
type ShipFromStoreReview struct {
	Code      string
	Title     string
	StartsAt  int
	PackSize  int
	ExpiresAt int
	Unit      string
	Threshold float64
	SKU       string
	Ceiling   float64
	Status    ShipFromStoreReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreReview) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreReviewStatusRetired:
		return true
	}
	return false
}

func (s *ShipFromStoreReview) CanMoveTo(next ShipFromStoreReviewStatus) bool {
	switch s.Status {
	case ShipFromStoreReviewStatusCreated:
		return next == ShipFromStoreReviewStatusPublished || next == ShipFromStoreReviewStatusRetired
	case ShipFromStoreReviewStatusValidated:
		return next == ShipFromStoreReviewStatusPublished || next == ShipFromStoreReviewStatusRetired
	case ShipFromStoreReviewStatusPublished:
		return next == ShipFromStoreReviewStatusRetired
	}
	return false
}

func (s *ShipFromStoreReview) MoveTo(next ShipFromStoreReviewStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store review %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ShipFromStoreReview) Label() string {
	return fmt.Sprintf("%v %v", "ship from store review", s.Code)
}

func (s *ShipFromStoreReview) EffectiveLoad() float64 {
	return math.Round((float64(s.PackSize)-s.Ceiling)*100) / 100
}

func (s *ShipFromStoreReview) Copy() *ShipFromStoreReview {
	return &ShipFromStoreReview{
		Code:      s.Code,
		Title:     s.Title,
		StartsAt:  s.StartsAt,
		PackSize:  s.PackSize,
		ExpiresAt: s.ExpiresAt,
		Unit:      s.Unit,
		Threshold: s.Threshold,
		SKU:       s.SKU,
		Ceiling:   s.Ceiling,
		Status:    s.Status,
	}
}

func (s *ShipFromStoreReview) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewShipFromStoreReview starts a ship from store review in status created.
func NewShipFromStoreReview(code string, title string) *ShipFromStoreReview {
	return &ShipFromStoreReview{
		Code:      code,
		Title:     title,
		StartsAt:  0,
		PackSize:  0,
		ExpiresAt: 0,
		Unit:      "",
		Threshold: 0.0,
		SKU:       "",
		Ceiling:   0.0,
		Status:    ShipFromStoreReviewStatusCreated,
	}
}

// ShipFromStoreReviewRule is a rule a ship from store review must pass. Check returns its problems, or none.
type ShipFromStoreReviewRule interface {
	Check(item *ShipFromStoreReview) []string
}

type ShipFromStoreReviewRequiredSKURule struct {
	Message string
}

var _ ShipFromStoreReviewRule = (*ShipFromStoreReviewRequiredSKURule)(nil)

func (s *ShipFromStoreReviewRequiredSKURule) Check(item *ShipFromStoreReview) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreReviewRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreReviewRule = (*ShipFromStoreReviewRequiredCodeRule)(nil)

func (s *ShipFromStoreReviewRequiredCodeRule) Check(item *ShipFromStoreReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreReviewSKULengthRule struct {
	MaxLength int
}

var _ ShipFromStoreReviewRule = (*ShipFromStoreReviewSKULengthRule)(nil)

func (s *ShipFromStoreReviewSKULengthRule) Check(item *ShipFromStoreReview) []string {
	size := len(item.SKU)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShipFromStoreReviewValidator runs every rule of a ship from store review.
type ShipFromStoreReviewValidator struct {
	Rules []ShipFromStoreReviewRule
}

func (s *ShipFromStoreReviewValidator) Validate(item *ShipFromStoreReview) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreReviewValidator) RequireValid(item *ShipFromStoreReview) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreReviewValidator) ValidateAll(items []*ShipFromStoreReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreReviewValidator() *ShipFromStoreReviewValidator {
	return &ShipFromStoreReviewValidator{
		Rules: []ShipFromStoreReviewRule{
			&ShipFromStoreReviewRequiredSKURule{Message: "ship from store review needs a value"},
			&ShipFromStoreReviewRequiredCodeRule{Message: "ship from store review needs this field"},
			&ShipFromStoreReviewSKULengthRule{MaxLength: 255},
		},
	}
}

// ShipFromStoreReviewStore keeps ship from store reviews by code.
type ShipFromStoreReviewStore interface {
	Find(code string) (*ShipFromStoreReview, bool)
	Save(item *ShipFromStoreReview)
	Remove(code string) bool
	List() []*ShipFromStoreReview
}

// MemoryShipFromStoreReviewStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreReviewStore struct {
	Items map[string]*ShipFromStoreReview
	Order []string
}

var _ ShipFromStoreReviewStore = (*MemoryShipFromStoreReviewStore)(nil)

func (m *MemoryShipFromStoreReviewStore) Find(code string) (*ShipFromStoreReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreReviewStore) Save(item *ShipFromStoreReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreReviewStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreReviewStore) List() []*ShipFromStoreReview {
	out := []*ShipFromStoreReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreReviewStore() ShipFromStoreReviewStore {
	return &MemoryShipFromStoreReviewStore{Items: map[string]*ShipFromStoreReview{}, Order: []string{}}
}

// CachedShipFromStoreReviewStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreReviewStore struct {
	Inner  ShipFromStoreReviewStore
	Cache  *cache.TTLCache[*ShipFromStoreReview]
	Hits   int
	Misses int
}

var _ ShipFromStoreReviewStore = (*CachedShipFromStoreReviewStore)(nil)

func (c *CachedShipFromStoreReviewStore) Find(code string) (*ShipFromStoreReview, bool) {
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

func (c *CachedShipFromStoreReviewStore) Save(item *ShipFromStoreReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreReviewStore) List() []*ShipFromStoreReview {
	return c.Inner.List()
}

func NewCachedShipFromStoreReviewStore(inner ShipFromStoreReviewStore, ttl int, clockValue clock.Clock) ShipFromStoreReviewStore {
	return &CachedShipFromStoreReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreReview](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreReviewQuery selects ship from store reviews. Empty fields match all.
type ShipFromStoreReviewQuery struct {
	Unit        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *ShipFromStoreReviewQuery) Matches(item *ShipFromStoreReview) bool {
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

func (s *ShipFromStoreReviewQuery) Apply(items []*ShipFromStoreReview) []*ShipFromStoreReview {
	matched := collections.Filter(items, func(candidate *ShipFromStoreReview) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreReviews(store ShipFromStoreReviewStore, query *ShipFromStoreReviewQuery) []*ShipFromStoreReview {
	return query.Apply(store.List())
}

// ShipFromStoreReviewDesk moves ship from store reviews through their life cycle and keeps a journal of what
// it did.
type ShipFromStoreReviewDesk struct {
	Store     ShipFromStoreReviewStore
	Validator *ShipFromStoreReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShipFromStoreReviewDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreReviewDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store review %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreReviewStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ShipFromStoreReviewDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store review %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreReviewStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ShipFromStoreReviewDesk) Audit(cutoff int) int {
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

func NewShipFromStoreReviewDesk(store ShipFromStoreReviewStore, clockValue clock.Clock) *ShipFromStoreReviewDesk {
	return &ShipFromStoreReviewDesk{
		Store:     store,
		Validator: DefaultShipFromStoreReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeShipFromStoreReview runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreReview() int {
	policy := retry.DefaultPolicy("ship-from-store-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyShipFromStoreReview names the band a ship from store review score falls in.
func ClassifyShipFromStoreReview(score float64) string {
	if score < 25.9 {
		return "high"
	}
	if score < 31.7 {
		return "low"
	}
	return "elevated"
}
