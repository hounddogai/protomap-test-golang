package entry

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

// CappedPriceZoneSummaryStatus where a capped price zone summary is in its life cycle.
type CappedPriceZoneSummaryStatus string

const (
	CappedPriceZoneSummaryStatusProposed  CappedPriceZoneSummaryStatus = "proposed"
	CappedPriceZoneSummaryStatusApproved  CappedPriceZoneSummaryStatus = "approved"
	CappedPriceZoneSummaryStatusRejected  CappedPriceZoneSummaryStatus = "rejected"
	CappedPriceZoneSummaryStatusWithdrawn CappedPriceZoneSummaryStatus = "withdrawn"
)

// CappedPriceZoneSummary is the record of a capped price zone summary and its current status.
type CappedPriceZoneSummary struct {
	Code            string
	Title           string
	Phone           string
	Discount        float64
	DurationMinutes int
	Ratio           float64
	ContactEmail    string
	Status          CappedPriceZoneSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPriceZoneSummary) IsTerminal() bool {
	switch c.Status {
	case CappedPriceZoneSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedPriceZoneSummary) CanMoveTo(next CappedPriceZoneSummaryStatus) bool {
	switch c.Status {
	case CappedPriceZoneSummaryStatusProposed:
		return next == CappedPriceZoneSummaryStatusWithdrawn
	case CappedPriceZoneSummaryStatusApproved:
		switch next {
		case CappedPriceZoneSummaryStatusRejected, CappedPriceZoneSummaryStatusWithdrawn:
			return true
		}
		return false
	case CappedPriceZoneSummaryStatusRejected:
		return next == CappedPriceZoneSummaryStatusWithdrawn
	}
	return false
}

func (c *CappedPriceZoneSummary) MoveTo(next CappedPriceZoneSummaryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped price zone summary %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedPriceZoneSummary) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CappedPriceZoneSummary) WeightedExposure() float64 {
	return math.Round((float64(c.DurationMinutes)-c.Discount)*100) / 100
}

func (c *CappedPriceZoneSummary) Copy() *CappedPriceZoneSummary {
	return &CappedPriceZoneSummary{
		Code:            c.Code,
		Title:           c.Title,
		Phone:           c.Phone,
		Discount:        c.Discount,
		DurationMinutes: c.DurationMinutes,
		Ratio:           c.Ratio,
		ContactEmail:    c.ContactEmail,
		Status:          c.Status,
	}
}

func (c *CappedPriceZoneSummary) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedPriceZoneSummary starts a capped price zone summary in status proposed.
func NewCappedPriceZoneSummary(code string, title string) *CappedPriceZoneSummary {
	return &CappedPriceZoneSummary{
		Code:            code,
		Title:           title,
		Phone:           "",
		Discount:        0.0,
		DurationMinutes: 0,
		Ratio:           0.0,
		ContactEmail:    "",
		Status:          CappedPriceZoneSummaryStatusProposed,
	}
}

// CappedPriceZoneSummaryRule is a rule a capped price zone summary must pass. Check returns its problems, or
// none.
type CappedPriceZoneSummaryRule interface {
	Check(item *CappedPriceZoneSummary) []string
}

type CappedPriceZoneSummaryRequiredTitleRule struct {
	Message string
}

var _ CappedPriceZoneSummaryRule = (*CappedPriceZoneSummaryRequiredTitleRule)(nil)

func (c *CappedPriceZoneSummaryRequiredTitleRule) Check(item *CappedPriceZoneSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPriceZoneSummaryRequiredCodeRule struct {
	Message string
}

var _ CappedPriceZoneSummaryRule = (*CappedPriceZoneSummaryRequiredCodeRule)(nil)

func (c *CappedPriceZoneSummaryRequiredCodeRule) Check(item *CappedPriceZoneSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPriceZoneSummaryRequiredPhoneRule struct {
	Message string
}

var _ CappedPriceZoneSummaryRule = (*CappedPriceZoneSummaryRequiredPhoneRule)(nil)

func (c *CappedPriceZoneSummaryRequiredPhoneRule) Check(item *CappedPriceZoneSummary) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPriceZoneSummaryTitleLengthRule struct {
	MaxLength int
}

var _ CappedPriceZoneSummaryRule = (*CappedPriceZoneSummaryTitleLengthRule)(nil)

func (c *CappedPriceZoneSummaryTitleLengthRule) Check(item *CappedPriceZoneSummary) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedPriceZoneSummaryValidator runs every rule of a capped price zone summary.
type CappedPriceZoneSummaryValidator struct {
	Rules []CappedPriceZoneSummaryRule
}

func (c *CappedPriceZoneSummaryValidator) Validate(item *CappedPriceZoneSummary) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedPriceZoneSummaryValidator) RequireValid(item *CappedPriceZoneSummary) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPriceZoneSummaryValidator) ValidateAll(items []*CappedPriceZoneSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPriceZoneSummaryValidator() *CappedPriceZoneSummaryValidator {
	return &CappedPriceZoneSummaryValidator{
		Rules: []CappedPriceZoneSummaryRule{
			&CappedPriceZoneSummaryRequiredTitleRule{Message: "capped price zone summary needs this field"},
			&CappedPriceZoneSummaryRequiredCodeRule{Message: "capped price zone summary needs this field"},
			&CappedPriceZoneSummaryRequiredPhoneRule{Message: "capped price zone summary needs this field"},
			&CappedPriceZoneSummaryTitleLengthRule{MaxLength: 3600},
		},
	}
}

// CappedPriceZoneSummaryStore keeps capped price zone summaries by code.
type CappedPriceZoneSummaryStore interface {
	Find(code string) (*CappedPriceZoneSummary, bool)
	Save(item *CappedPriceZoneSummary)
	Remove(code string) bool
	List() []*CappedPriceZoneSummary
}

// MemoryCappedPriceZoneSummaryStore keeps records in memory, in the order they were first saved.
type MemoryCappedPriceZoneSummaryStore struct {
	Items map[string]*CappedPriceZoneSummary
	Order []string
}

var _ CappedPriceZoneSummaryStore = (*MemoryCappedPriceZoneSummaryStore)(nil)

func (m *MemoryCappedPriceZoneSummaryStore) Find(code string) (*CappedPriceZoneSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedPriceZoneSummaryStore) Save(item *CappedPriceZoneSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedPriceZoneSummaryStore) Remove(code string) bool {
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

func (m *MemoryCappedPriceZoneSummaryStore) List() []*CappedPriceZoneSummary {
	out := []*CappedPriceZoneSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedPriceZoneSummaryStore() CappedPriceZoneSummaryStore {
	return &MemoryCappedPriceZoneSummaryStore{Items: map[string]*CappedPriceZoneSummary{}, Order: []string{}}
}

// CachedCappedPriceZoneSummaryStore serves reads from a short-lived cache in front of another store.
type CachedCappedPriceZoneSummaryStore struct {
	Inner  CappedPriceZoneSummaryStore
	Cache  *cache.TTLCache[*CappedPriceZoneSummary]
	Hits   int
	Misses int
}

var _ CappedPriceZoneSummaryStore = (*CachedCappedPriceZoneSummaryStore)(nil)

func (c *CachedCappedPriceZoneSummaryStore) Find(code string) (*CappedPriceZoneSummary, bool) {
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

func (c *CachedCappedPriceZoneSummaryStore) Save(item *CappedPriceZoneSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedPriceZoneSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedPriceZoneSummaryStore) List() []*CappedPriceZoneSummary {
	return c.Inner.List()
}

func NewCachedCappedPriceZoneSummaryStore(inner CappedPriceZoneSummaryStore, ttl int, clockValue clock.Clock) CappedPriceZoneSummaryStore {
	return &CachedCappedPriceZoneSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedPriceZoneSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedPriceZoneSummaryQuery selects capped price zone summaries. Empty fields match all.
type CappedPriceZoneSummaryQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (c *CappedPriceZoneSummaryQuery) Matches(item *CappedPriceZoneSummary) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.DurationMinutes < c.MinDurationMinutes {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedPriceZoneSummaryQuery) Apply(items []*CappedPriceZoneSummary) []*CappedPriceZoneSummary {
	matched := collections.Filter(items, func(candidate *CappedPriceZoneSummary) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedPriceZoneSummaries(store CappedPriceZoneSummaryStore, query *CappedPriceZoneSummaryQuery) []*CappedPriceZoneSummary {
	return query.Apply(store.List())
}

// CappedPriceZoneSummaryService moves capped price zone summaries through their life cycle and keeps a
// journal of what it did.
type CappedPriceZoneSummaryService struct {
	Store     CappedPriceZoneSummaryStore
	Validator *CappedPriceZoneSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedPriceZoneSummaryService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedPriceZoneSummaryService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped price zone summary %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedPriceZoneSummaryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CappedPriceZoneSummaryService) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped price zone summary %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedPriceZoneSummaryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CappedPriceZoneSummaryService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCappedPriceZoneSummaryService(store CappedPriceZoneSummaryStore, clockValue clock.Clock) *CappedPriceZoneSummaryService {
	return &CappedPriceZoneSummaryService{
		Store:     store,
		Validator: DefaultCappedPriceZoneSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CappedPriceZoneSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func CappedPriceZoneSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
