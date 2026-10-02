// Package summary holds the lookbook summary records of clienteling's lookbook work, and the rules, stores,
// and calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookSummaryStatus where a lookbook summary is in its life cycle.
type LookbookSummaryStatus string

const (
	LookbookSummaryStatusNew     LookbookSummaryStatus = "new"
	LookbookSummaryStatusQueued  LookbookSummaryStatus = "queued"
	LookbookSummaryStatusRunning LookbookSummaryStatus = "running"
	LookbookSummaryStatusDone    LookbookSummaryStatus = "done"
	LookbookSummaryStatusFailed  LookbookSummaryStatus = "failed"
)

// LookbookSummary is a lookbook summary as the lookbook team keeps it.
type LookbookSummary struct {
	Code            string
	Name            string
	EndsAt          int
	Description     string
	DurationMinutes int
	Discount        float64
	SKU             string
	Attributes      map[string]string
	PackSize        int
	Threshold       float64
	Status          LookbookSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookSummary) IsTerminal() bool {
	switch l.Status {
	case LookbookSummaryStatusFailed:
		return true
	}
	return false
}

func (l *LookbookSummary) CanMoveTo(next LookbookSummaryStatus) bool {
	switch l.Status {
	case LookbookSummaryStatusNew:
		return next == LookbookSummaryStatusDone
	case LookbookSummaryStatusQueued:
		switch next {
		case LookbookSummaryStatusRunning, LookbookSummaryStatusFailed:
			return true
		}
		return false
	case LookbookSummaryStatusRunning:
		switch next {
		case LookbookSummaryStatusDone, LookbookSummaryStatusFailed:
			return true
		}
		return false
	case LookbookSummaryStatusDone:
		switch next {
		case LookbookSummaryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookSummary) MoveTo(next LookbookSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookSummary) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LookbookSummary) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LookbookSummary) ProjectedTotal() float64 {
	return math.Round((l.Discount+float64(l.EndsAt))*100) / 100
}

func (l *LookbookSummary) Copy() *LookbookSummary {
	return &LookbookSummary{
		Code:            l.Code,
		Name:            l.Name,
		EndsAt:          l.EndsAt,
		Description:     l.Description,
		DurationMinutes: l.DurationMinutes,
		Discount:        l.Discount,
		SKU:             l.SKU,
		Attributes:      l.Attributes,
		PackSize:        l.PackSize,
		Threshold:       l.Threshold,
		Status:          l.Status,
	}
}

func (l *LookbookSummary) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLookbookSummary starts a lookbook summary in status new.
func NewLookbookSummary(code string, name string) *LookbookSummary {
	return &LookbookSummary{
		Code:            code,
		Name:            name,
		EndsAt:          0,
		Description:     "",
		DurationMinutes: 0,
		Discount:        0.0,
		SKU:             "",
		Attributes:      map[string]string{},
		PackSize:        0,
		Threshold:       0.0,
		Status:          LookbookSummaryStatusNew,
	}
}

// LookbookSummaryRule is a rule a lookbook summary must pass. Check returns its problems, or none.
type LookbookSummaryRule interface {
	Check(item *LookbookSummary) []string
}

type LookbookSummaryDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookSummaryRule = (*LookbookSummaryDiscountRangeRule)(nil)

func (l *LookbookSummaryDiscountRangeRule) Check(item *LookbookSummary) []string {
	value := item.Discount
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookSummaryPackSizeRangeRule struct {
	Min int
	Max int
}

var _ LookbookSummaryRule = (*LookbookSummaryPackSizeRangeRule)(nil)

func (l *LookbookSummaryPackSizeRangeRule) Check(item *LookbookSummary) []string {
	value := item.PackSize
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookSummaryAllowedSKURule struct {
	Allowed []string
}

var _ LookbookSummaryRule = (*LookbookSummaryAllowedSKURule)(nil)

func (l *LookbookSummaryAllowedSKURule) Check(item *LookbookSummary) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is above maximum", item.SKU)}
	}
	return []string{}
}

type LookbookSummaryCodeLengthRule struct {
	MaxLength int
}

var _ LookbookSummaryRule = (*LookbookSummaryCodeLengthRule)(nil)

func (l *LookbookSummaryCodeLengthRule) Check(item *LookbookSummary) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookSummaryRequiredCodeRule struct {
	Message string
}

var _ LookbookSummaryRule = (*LookbookSummaryRequiredCodeRule)(nil)

func (l *LookbookSummaryRequiredCodeRule) Check(item *LookbookSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookSummaryRequiredDescriptionRule struct {
	Message string
}

var _ LookbookSummaryRule = (*LookbookSummaryRequiredDescriptionRule)(nil)

func (l *LookbookSummaryRequiredDescriptionRule) Check(item *LookbookSummary) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LookbookSummaryValidator runs every rule of a lookbook summary.
type LookbookSummaryValidator struct {
	Rules []LookbookSummaryRule
}

func (l *LookbookSummaryValidator) Validate(item *LookbookSummary) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookSummaryValidator) RequireValid(item *LookbookSummary) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookSummaryValidator) ValidateAll(items []*LookbookSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookSummaryValidator() *LookbookSummaryValidator {
	return &LookbookSummaryValidator{
		Rules: []LookbookSummaryRule{
			&LookbookSummaryDiscountRangeRule{Min: 9.0, Max: 569.1},
			&LookbookSummaryPackSizeRangeRule{Min: 16, Max: 86400},
			&LookbookSummaryAllowedSKURule{Allowed: []string{"tiered", "pending", "default"}},
			&LookbookSummaryCodeLengthRule{MaxLength: 16},
			&LookbookSummaryRequiredCodeRule{Message: "lookbook summary needs this field"},
			&LookbookSummaryRequiredDescriptionRule{Message: "lookbook summary needs this field"},
		},
	}
}

// LookbookSummaryStore keeps lookbook summaries by code.
type LookbookSummaryStore interface {
	Find(code string) (*LookbookSummary, bool)
	Save(item *LookbookSummary)
	Remove(code string) bool
	List() []*LookbookSummary
}

// MemoryLookbookSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLookbookSummaryStore struct {
	Items map[string]*LookbookSummary
	Order []string
}

var _ LookbookSummaryStore = (*MemoryLookbookSummaryStore)(nil)

func (m *MemoryLookbookSummaryStore) Find(code string) (*LookbookSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookSummaryStore) Save(item *LookbookSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookSummaryStore) Remove(code string) bool {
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

func (m *MemoryLookbookSummaryStore) List() []*LookbookSummary {
	out := []*LookbookSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookSummaryStore() LookbookSummaryStore {
	return &MemoryLookbookSummaryStore{Items: map[string]*LookbookSummary{}, Order: []string{}}
}

// CachedLookbookSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLookbookSummaryStore struct {
	Inner  LookbookSummaryStore
	Cache  *cache.TTLCache[*LookbookSummary]
	Hits   int
	Misses int
}

var _ LookbookSummaryStore = (*CachedLookbookSummaryStore)(nil)

func (c *CachedLookbookSummaryStore) Find(code string) (*LookbookSummary, bool) {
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

func (c *CachedLookbookSummaryStore) Save(item *LookbookSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookSummaryStore) List() []*LookbookSummary {
	return c.Inner.List()
}

func NewCachedLookbookSummaryStore(inner LookbookSummaryStore, ttl int, clockValue clock.Clock) LookbookSummaryStore {
	return &CachedLookbookSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookSummaryQuery selects lookbook summaries. Empty fields match all.
type LookbookSummaryQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (l *LookbookSummaryQuery) Matches(item *LookbookSummary) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.DurationMinutes < l.MinDurationMinutes {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookSummaryQuery) Apply(items []*LookbookSummary) []*LookbookSummary {
	matched := collections.Filter(items, func(candidate *LookbookSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookSummaries(store LookbookSummaryStore, query *LookbookSummaryQuery) []*LookbookSummary {
	return query.Apply(store.List())
}

// LookbookSummaryManager moves lookbook summaries through their life cycle and keeps a journal of what it
// did.
type LookbookSummaryManager struct {
	Store     LookbookSummaryStore
	Validator *LookbookSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LookbookSummaryManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookSummaryManager) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook summary %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookSummaryStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LookbookSummaryManager) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook summary %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookSummaryStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LookbookSummaryManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLookbookSummaryManager(store LookbookSummaryStore, clockValue clock.Clock) *LookbookSummaryManager {
	return &LookbookSummaryManager{
		Store:     store,
		Validator: DefaultLookbookSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LookbookSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LookbookSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ClassifyLookbookSummary names the band a lookbook summary score falls in.
func ClassifyLookbookSummary(score float64) string {
	if score < 44.3 {
		return "low"
	}
	if score < 83.8 {
		return "medium"
	}
	if score < 95.7 {
		return "elevated"
	}
	if score < 96.1 {
		return "minimal"
	}
	return "critical"
}
