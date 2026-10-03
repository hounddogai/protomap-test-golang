package preference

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

// BasketReservationStatus where a basket reservation is in its life cycle.
type BasketReservationStatus string

const (
	BasketReservationStatusRequested BasketReservationStatus = "requested"
	BasketReservationStatusGranted   BasketReservationStatus = "granted"
	BasketReservationStatusRevoked   BasketReservationStatus = "revoked"
	BasketReservationStatusExpired   BasketReservationStatus = "expired"
)

// BasketReservation is one basket reservation, with what the planners need to act on it.
type BasketReservation struct {
	Code         string
	Title        string
	ContactEmail string
	Description  string
	Tags         []string
	Unit         string
	Score        float64
	Status       BasketReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketReservation) IsTerminal() bool {
	switch b.Status {
	case BasketReservationStatusExpired:
		return true
	}
	return false
}

func (b *BasketReservation) CanMoveTo(next BasketReservationStatus) bool {
	switch b.Status {
	case BasketReservationStatusRequested:
		switch next {
		case BasketReservationStatusGranted, BasketReservationStatusExpired:
			return true
		}
		return false
	case BasketReservationStatusGranted:
		switch next {
		case BasketReservationStatusExpired:
			return true
		}
		return false
	case BasketReservationStatusRevoked:
		switch next {
		case BasketReservationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BasketReservation) MoveTo(next BasketReservationStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket reservation %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketReservation) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BasketReservation) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BasketReservation) MeasuredValue() float64 {
	return b.Score
}

func (b *BasketReservation) Copy() *BasketReservation {
	return &BasketReservation{
		Code:         b.Code,
		Title:        b.Title,
		ContactEmail: b.ContactEmail,
		Description:  b.Description,
		Tags:         b.Tags,
		Unit:         b.Unit,
		Score:        b.Score,
		Status:       b.Status,
	}
}

func (b *BasketReservation) GroupKey() string {
	return text.Normalize(b.Unit)
}

// NewBasketReservation starts a basket reservation in status requested.
func NewBasketReservation(code string, title string) *BasketReservation {
	return &BasketReservation{
		Code:         code,
		Title:        title,
		ContactEmail: "",
		Description:  "",
		Tags:         []string{},
		Unit:         "",
		Score:        0.0,
		Status:       BasketReservationStatusRequested,
	}
}

// BasketReservationRule is a rule a basket reservation must pass. Check returns its problems, or none.
type BasketReservationRule interface {
	Check(item *BasketReservation) []string
}

type BasketReservationTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ BasketReservationRule = (*BasketReservationTagsLimitRule)(nil)

func (b *BasketReservationTagsLimitRule) Check(item *BasketReservation) []string {
	problems := []string{}
	if len(item.Tags) > b.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), b.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(b.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type BasketReservationTitleLengthRule struct {
	MaxLength int
}

var _ BasketReservationRule = (*BasketReservationTitleLengthRule)(nil)

func (b *BasketReservationTitleLengthRule) Check(item *BasketReservation) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketReservationDescriptionLengthRule struct {
	MaxLength int
}

var _ BasketReservationRule = (*BasketReservationDescriptionLengthRule)(nil)

func (b *BasketReservationDescriptionLengthRule) Check(item *BasketReservation) []string {
	size := len(item.Description)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketReservationCodePrefixRule struct {
	Prefix string
}

var _ BasketReservationRule = (*BasketReservationCodePrefixRule)(nil)

func (b *BasketReservationCodePrefixRule) Check(item *BasketReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketReservationRequiredTitleRule struct {
	Message string
}

var _ BasketReservationRule = (*BasketReservationRequiredTitleRule)(nil)

func (b *BasketReservationRequiredTitleRule) Check(item *BasketReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketReservationValidator runs every rule of a basket reservation.
type BasketReservationValidator struct {
	Rules []BasketReservationRule
}

func (b *BasketReservationValidator) Validate(item *BasketReservation) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketReservationValidator) RequireValid(item *BasketReservation) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketReservationValidator) ValidateAll(items []*BasketReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketReservationValidator() *BasketReservationValidator {
	return &BasketReservationValidator{
		Rules: []BasketReservationRule{
			&BasketReservationTagsLimitRule{MaxCount: 32, Banned: []string{"pending"}},
			&BasketReservationTitleLengthRule{MaxLength: 64},
			&BasketReservationDescriptionLengthRule{MaxLength: 80},
			&BasketReservationCodePrefixRule{Prefix: "OPS"},
			&BasketReservationRequiredTitleRule{Message: "basket reservation needs an entry"},
		},
	}
}

// BasketReservationStore keeps basket reservations by code.
type BasketReservationStore interface {
	Find(code string) (*BasketReservation, bool)
	Save(item *BasketReservation)
	Remove(code string) bool
	List() []*BasketReservation
}

// MemoryBasketReservationStore keeps records in memory, in the order they were first saved.
type MemoryBasketReservationStore struct {
	Items map[string]*BasketReservation
	Order []string
}

var _ BasketReservationStore = (*MemoryBasketReservationStore)(nil)

func (m *MemoryBasketReservationStore) Find(code string) (*BasketReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketReservationStore) Save(item *BasketReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketReservationStore) Remove(code string) bool {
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

func (m *MemoryBasketReservationStore) List() []*BasketReservation {
	out := []*BasketReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketReservationStore() BasketReservationStore {
	return &MemoryBasketReservationStore{Items: map[string]*BasketReservation{}, Order: []string{}}
}

// CachedBasketReservationStore serves reads from a short-lived cache in front of another store.
type CachedBasketReservationStore struct {
	Inner  BasketReservationStore
	Cache  *cache.TTLCache[*BasketReservation]
	Hits   int
	Misses int
}

var _ BasketReservationStore = (*CachedBasketReservationStore)(nil)

func (c *CachedBasketReservationStore) Find(code string) (*BasketReservation, bool) {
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

func (c *CachedBasketReservationStore) Save(item *BasketReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketReservationStore) List() []*BasketReservation {
	return c.Inner.List()
}

func NewCachedBasketReservationStore(inner BasketReservationStore, ttl int, clockValue clock.Clock) BasketReservationStore {
	return &CachedBasketReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketReservation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketReservationQuery selects basket reservations. Empty fields match all.
type BasketReservationQuery struct {
	Unit     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (b *BasketReservationQuery) Matches(item *BasketReservation) bool {
	if b.Unit != "" && text.Normalize(item.Unit) != text.Normalize(b.Unit) {
		return false
	}
	if item.Score < b.MinScore {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketReservationQuery) Apply(items []*BasketReservation) []*BasketReservation {
	matched := collections.Filter(items, func(candidate *BasketReservation) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketReservations(store BasketReservationStore, query *BasketReservationQuery) []*BasketReservation {
	return query.Apply(store.List())
}

func BasketReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyBasketReservation names the band a basket reservation score falls in.
func ClassifyBasketReservation(score float64) string {
	if score < 14.2 {
		return "ok"
	}
	if score < 47.6 {
		return "low"
	}
	if score < 50.3 {
		return "elevated"
	}
	if score < 51.7 {
		return "high"
	}
	return "medium"
}

func BasketReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
