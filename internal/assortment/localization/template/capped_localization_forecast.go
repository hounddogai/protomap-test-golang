package template

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedLocalizationForecastStatus where a capped localization forecast is in its life cycle.
type CappedLocalizationForecastStatus string

const (
	CappedLocalizationForecastStatusRequested CappedLocalizationForecastStatus = "requested"
	CappedLocalizationForecastStatusGranted   CappedLocalizationForecastStatus = "granted"
	CappedLocalizationForecastStatusRevoked   CappedLocalizationForecastStatus = "revoked"
	CappedLocalizationForecastStatusExpired   CappedLocalizationForecastStatus = "expired"
)

// CappedLocalizationForecast is a capped localization forecast. Its code is unique within a tenant.
type CappedLocalizationForecast struct {
	Code    string
	Title   string
	Summary string
	EndsAt  int
	Unit    string
	Status  CappedLocalizationForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedLocalizationForecast) IsTerminal() bool {
	switch c.Status {
	case CappedLocalizationForecastStatusExpired:
		return true
	}
	return false
}

func (c *CappedLocalizationForecast) CanMoveTo(next CappedLocalizationForecastStatus) bool {
	switch c.Status {
	case CappedLocalizationForecastStatusRequested:
		switch next {
		case CappedLocalizationForecastStatusExpired:
			return true
		}
		return false
	case CappedLocalizationForecastStatusGranted:
		switch next {
		case CappedLocalizationForecastStatusRevoked:
			return true
		}
		return false
	case CappedLocalizationForecastStatusRevoked:
		switch next {
		case CappedLocalizationForecastStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedLocalizationForecast) MoveTo(next CappedLocalizationForecastStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped localization forecast %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedLocalizationForecast) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CappedLocalizationForecast) MeasuredValue() float64 {
	return float64(c.EndsAt)
}

func (c *CappedLocalizationForecast) Copy() *CappedLocalizationForecast {
	return &CappedLocalizationForecast{
		Code:    c.Code,
		Title:   c.Title,
		Summary: c.Summary,
		EndsAt:  c.EndsAt,
		Unit:    c.Unit,
		Status:  c.Status,
	}
}

func (c *CappedLocalizationForecast) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedLocalizationForecast starts a capped localization forecast in status requested.
func NewCappedLocalizationForecast(code string, title string) *CappedLocalizationForecast {
	return &CappedLocalizationForecast{
		Code:    code,
		Title:   title,
		Summary: "",
		EndsAt:  0,
		Unit:    "",
		Status:  CappedLocalizationForecastStatusRequested,
	}
}

// CappedLocalizationForecastRule is a rule a capped localization forecast must pass. Check returns its
// problems, or none.
type CappedLocalizationForecastRule interface {
	Check(item *CappedLocalizationForecast) []string
}

type CappedLocalizationForecastEndsAtRangeRule struct {
	Min int
	Max int
}

var _ CappedLocalizationForecastRule = (*CappedLocalizationForecastEndsAtRangeRule)(nil)

func (c *CappedLocalizationForecastEndsAtRangeRule) Check(item *CappedLocalizationForecast) []string {
	value := item.EndsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedLocalizationForecastRequiredCodeRule struct {
	Message string
}

var _ CappedLocalizationForecastRule = (*CappedLocalizationForecastRequiredCodeRule)(nil)

func (c *CappedLocalizationForecastRequiredCodeRule) Check(item *CappedLocalizationForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedLocalizationForecastCodePrefixRule struct {
	Prefix string
}

var _ CappedLocalizationForecastRule = (*CappedLocalizationForecastCodePrefixRule)(nil)

func (c *CappedLocalizationForecastCodePrefixRule) Check(item *CappedLocalizationForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedLocalizationForecastCodeLengthRule struct {
	MaxLength int
}

var _ CappedLocalizationForecastRule = (*CappedLocalizationForecastCodeLengthRule)(nil)

func (c *CappedLocalizationForecastCodeLengthRule) Check(item *CappedLocalizationForecast) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedLocalizationForecastRequiredTitleRule struct {
	Message string
}

var _ CappedLocalizationForecastRule = (*CappedLocalizationForecastRequiredTitleRule)(nil)

func (c *CappedLocalizationForecastRequiredTitleRule) Check(item *CappedLocalizationForecast) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedLocalizationForecastValidator runs every rule of a capped localization forecast.
type CappedLocalizationForecastValidator struct {
	Rules []CappedLocalizationForecastRule
}

func (c *CappedLocalizationForecastValidator) Validate(item *CappedLocalizationForecast) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedLocalizationForecastValidator) RequireValid(item *CappedLocalizationForecast) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedLocalizationForecastValidator) ValidateAll(items []*CappedLocalizationForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedLocalizationForecastValidator() *CappedLocalizationForecastValidator {
	return &CappedLocalizationForecastValidator{
		Rules: []CappedLocalizationForecastRule{
			&CappedLocalizationForecastEndsAtRangeRule{Min: 64, Max: 255},
			&CappedLocalizationForecastRequiredCodeRule{
				Message: "capped localization forecast needs this field",
			},
			&CappedLocalizationForecastCodePrefixRule{Prefix: "Q"},
			&CappedLocalizationForecastCodeLengthRule{MaxLength: 120},
			&CappedLocalizationForecastRequiredTitleRule{Message: "capped localization forecast needs an entry"},
		},
	}
}

// CappedLocalizationForecastStore keeps capped localization forecasts by code.
type CappedLocalizationForecastStore interface {
	Find(code string) (*CappedLocalizationForecast, bool)
	Save(item *CappedLocalizationForecast)
	Remove(code string) bool
	List() []*CappedLocalizationForecast
}

// MemoryCappedLocalizationForecastStore keeps records in memory, in the order they were first saved.
type MemoryCappedLocalizationForecastStore struct {
	Items map[string]*CappedLocalizationForecast
	Order []string
}

var _ CappedLocalizationForecastStore = (*MemoryCappedLocalizationForecastStore)(nil)

func (m *MemoryCappedLocalizationForecastStore) Find(code string) (*CappedLocalizationForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedLocalizationForecastStore) Save(item *CappedLocalizationForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedLocalizationForecastStore) Remove(code string) bool {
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

func (m *MemoryCappedLocalizationForecastStore) List() []*CappedLocalizationForecast {
	out := []*CappedLocalizationForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedLocalizationForecastStore() CappedLocalizationForecastStore {
	return &MemoryCappedLocalizationForecastStore{
		Items: map[string]*CappedLocalizationForecast{},
		Order: []string{},
	}
}

// CachedCappedLocalizationForecastStore serves reads from a short-lived cache in front of another store.
type CachedCappedLocalizationForecastStore struct {
	Inner  CappedLocalizationForecastStore
	Cache  *cache.TTLCache[*CappedLocalizationForecast]
	Hits   int
	Misses int
}

var _ CappedLocalizationForecastStore = (*CachedCappedLocalizationForecastStore)(nil)

func (c *CachedCappedLocalizationForecastStore) Find(code string) (*CappedLocalizationForecast, bool) {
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

func (c *CachedCappedLocalizationForecastStore) Save(item *CappedLocalizationForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedLocalizationForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedLocalizationForecastStore) List() []*CappedLocalizationForecast {
	return c.Inner.List()
}

func NewCachedCappedLocalizationForecastStore(inner CappedLocalizationForecastStore, ttl int, clockValue clock.Clock) CappedLocalizationForecastStore {
	return &CachedCappedLocalizationForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedLocalizationForecast](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedLocalizationForecastQuery selects capped localization forecasts. Empty fields match all.
type CappedLocalizationForecastQuery struct {
	Unit      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *CappedLocalizationForecastQuery) Matches(item *CappedLocalizationForecast) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedLocalizationForecastQuery) Apply(items []*CappedLocalizationForecast) []*CappedLocalizationForecast {
	matched := collections.Filter(items, func(candidate *CappedLocalizationForecast) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedLocalizationForecasts(store CappedLocalizationForecastStore, query *CappedLocalizationForecastQuery) []*CappedLocalizationForecast {
	return query.Apply(store.List())
}

// CappedLocalizationForecastCoordinator moves capped localization forecasts through their life cycle and
// keeps a journal of what it did.
type CappedLocalizationForecastCoordinator struct {
	Store     CappedLocalizationForecastStore
	Validator *CappedLocalizationForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedLocalizationForecastCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedLocalizationForecastCoordinator) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped localization forecast %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedLocalizationForecastStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CappedLocalizationForecastCoordinator) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped localization forecast %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedLocalizationForecastStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CappedLocalizationForecastCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedLocalizationForecastCoordinator(store CappedLocalizationForecastStore, clockValue clock.Clock) *CappedLocalizationForecastCoordinator {
	return &CappedLocalizationForecastCoordinator{
		Store:     store,
		Validator: DefaultCappedLocalizationForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCappedLocalizationForecast names the band a capped localization forecast score falls in.
func ClassifyCappedLocalizationForecast(score float64) string {
	if score < 18.3 {
		return "ok"
	}
	if score < 19.2 {
		return "minimal"
	}
	if score < 28.3 {
		return "high"
	}
	if score < 78.3 {
		return "watch"
	}
	return "medium"
}

func CappedLocalizationForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
