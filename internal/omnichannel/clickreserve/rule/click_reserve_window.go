package rule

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

// ClickReserveWindowStatus where a click reserve window is in its life cycle.
type ClickReserveWindowStatus string

const (
	ClickReserveWindowStatusNew     ClickReserveWindowStatus = "new"
	ClickReserveWindowStatusQueued  ClickReserveWindowStatus = "queued"
	ClickReserveWindowStatusRunning ClickReserveWindowStatus = "running"
	ClickReserveWindowStatusDone    ClickReserveWindowStatus = "done"
	ClickReserveWindowStatusFailed  ClickReserveWindowStatus = "failed"
)

// ClickReserveWindow is a click reserve window as the click reserve team keeps it.
type ClickReserveWindow struct {
	Code     string
	Label    string
	Segment  string
	SKU      string
	Timezone string
	EndsAt   int
	Channel  string
	Revision int
	Status   ClickReserveWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveWindow) IsTerminal() bool {
	switch c.Status {
	case ClickReserveWindowStatusFailed:
		return true
	}
	return false
}

func (c *ClickReserveWindow) CanMoveTo(next ClickReserveWindowStatus) bool {
	switch c.Status {
	case ClickReserveWindowStatusNew:
		switch next {
		case ClickReserveWindowStatusFailed:
			return true
		}
		return false
	case ClickReserveWindowStatusQueued:
		return next == ClickReserveWindowStatusRunning
	case ClickReserveWindowStatusRunning:
		return next == ClickReserveWindowStatusDone || next == ClickReserveWindowStatusFailed
	case ClickReserveWindowStatusDone:
		return next == ClickReserveWindowStatusFailed
	}
	return false
}

func (c *ClickReserveWindow) MoveTo(next ClickReserveWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *ClickReserveWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *ClickReserveWindow) NetExposure() float64 {
	return math.Round(float64(c.EndsAt)*float64(c.Revision)*100) / 100
}

func (c *ClickReserveWindow) Copy() *ClickReserveWindow {
	return &ClickReserveWindow{
		Code:     c.Code,
		Label:    c.Label,
		Segment:  c.Segment,
		SKU:      c.SKU,
		Timezone: c.Timezone,
		EndsAt:   c.EndsAt,
		Channel:  c.Channel,
		Revision: c.Revision,
		Status:   c.Status,
	}
}

func (c *ClickReserveWindow) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewClickReserveWindow starts a click reserve window in status new.
func NewClickReserveWindow(code string, label string) *ClickReserveWindow {
	return &ClickReserveWindow{
		Code:     code,
		Label:    label,
		Segment:  "",
		SKU:      "",
		Timezone: "",
		EndsAt:   0,
		Channel:  "",
		Revision: 0,
		Status:   ClickReserveWindowStatusNew,
	}
}

// ClickReserveWindowRule is a rule a click reserve window must pass. Check returns its problems, or none.
type ClickReserveWindowRule interface {
	Check(item *ClickReserveWindow) []string
}

type ClickReserveWindowSKULengthRule struct {
	MaxLength int
}

var _ ClickReserveWindowRule = (*ClickReserveWindowSKULengthRule)(nil)

func (c *ClickReserveWindowSKULengthRule) Check(item *ClickReserveWindow) []string {
	size := len(item.SKU)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveWindowRequiredLabelRule struct {
	Message string
}

var _ ClickReserveWindowRule = (*ClickReserveWindowRequiredLabelRule)(nil)

func (c *ClickReserveWindowRequiredLabelRule) Check(item *ClickReserveWindow) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveWindowEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveWindowRule = (*ClickReserveWindowEndsAtRangeRule)(nil)

func (c *ClickReserveWindowEndsAtRangeRule) Check(item *ClickReserveWindow) []string {
	value := item.EndsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveWindowRevisionRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveWindowRule = (*ClickReserveWindowRevisionRangeRule)(nil)

func (c *ClickReserveWindowRevisionRangeRule) Check(item *ClickReserveWindow) []string {
	value := item.Revision
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReserveWindowRequiredSKURule struct {
	Message string
}

var _ ClickReserveWindowRule = (*ClickReserveWindowRequiredSKURule)(nil)

func (c *ClickReserveWindowRequiredSKURule) Check(item *ClickReserveWindow) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClickReserveWindowValidator runs every rule of a click reserve window.
type ClickReserveWindowValidator struct {
	Rules []ClickReserveWindowRule
}

func (c *ClickReserveWindowValidator) Validate(item *ClickReserveWindow) []string {
	problems := []string{}
	for _, ruleValue := range c.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveWindowValidator) RequireValid(item *ClickReserveWindow) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveWindowValidator) ValidateAll(items []*ClickReserveWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveWindowValidator() *ClickReserveWindowValidator {
	return &ClickReserveWindowValidator{
		Rules: []ClickReserveWindowRule{
			&ClickReserveWindowSKULengthRule{MaxLength: 16},
			&ClickReserveWindowRequiredLabelRule{Message: "click reserve window needs an entry"},
			&ClickReserveWindowEndsAtRangeRule{Min: 16, Max: 255},
			&ClickReserveWindowRevisionRangeRule{Min: 32, Max: 80},
			&ClickReserveWindowRequiredSKURule{Message: "click reserve window needs a value"},
		},
	}
}

// ClickReserveWindowStore keeps click reserve windows by code.
type ClickReserveWindowStore interface {
	Find(code string) (*ClickReserveWindow, bool)
	Save(item *ClickReserveWindow)
	Remove(code string) bool
	List() []*ClickReserveWindow
}

// MemoryClickReserveWindowStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveWindowStore struct {
	Items map[string]*ClickReserveWindow
	Order []string
}

var _ ClickReserveWindowStore = (*MemoryClickReserveWindowStore)(nil)

func (m *MemoryClickReserveWindowStore) Find(code string) (*ClickReserveWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveWindowStore) Save(item *ClickReserveWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveWindowStore) Remove(code string) bool {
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

func (m *MemoryClickReserveWindowStore) List() []*ClickReserveWindow {
	out := []*ClickReserveWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveWindowStore() ClickReserveWindowStore {
	return &MemoryClickReserveWindowStore{Items: map[string]*ClickReserveWindow{}, Order: []string{}}
}

// CachedClickReserveWindowStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveWindowStore struct {
	Inner  ClickReserveWindowStore
	Cache  *cache.TTLCache[*ClickReserveWindow]
	Hits   int
	Misses int
}

var _ ClickReserveWindowStore = (*CachedClickReserveWindowStore)(nil)

func (c *CachedClickReserveWindowStore) Find(code string) (*ClickReserveWindow, bool) {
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

func (c *CachedClickReserveWindowStore) Save(item *ClickReserveWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveWindowStore) List() []*ClickReserveWindow {
	return c.Inner.List()
}

func NewCachedClickReserveWindowStore(inner ClickReserveWindowStore, ttl int, clockValue clock.Clock) ClickReserveWindowStore {
	return &CachedClickReserveWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveWindowQuery selects click reserve windows. Empty fields match all.
type ClickReserveWindowQuery struct {
	Segment   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *ClickReserveWindowQuery) Matches(item *ClickReserveWindow) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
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

func (c *ClickReserveWindowQuery) Apply(items []*ClickReserveWindow) []*ClickReserveWindow {
	matched := collections.Filter(items, func(candidate *ClickReserveWindow) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveWindows(store ClickReserveWindowStore, query *ClickReserveWindowQuery) []*ClickReserveWindow {
	return query.Apply(store.List())
}

// ClickReserveWindowDesk moves click reserve windows through their life cycle and keeps a journal of what it
// did.
type ClickReserveWindowDesk struct {
	Store     ClickReserveWindowStore
	Validator *ClickReserveWindowValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClickReserveWindowDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveWindowDesk) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve window %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveWindowStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ClickReserveWindowDesk) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve window %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveWindowStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ClickReserveWindowDesk) Sweep(cutoff int) int {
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

func NewClickReserveWindowDesk(store ClickReserveWindowStore, clockValue clock.Clock) *ClickReserveWindowDesk {
	return &ClickReserveWindowDesk{
		Store:     store,
		Validator: DefaultClickReserveWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeClickReserveWindowCode puts a click reserve window code in its canonical CRW- form.
func NormalizeClickReserveWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRW-") {
		return clean
	}
	return fmt.Sprintf("CRW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ClickReserveWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeClickReserveWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClickReserveWindowBudgetFit counts how many amounts fit in a budget of 14873.0, in order.
func ClickReserveWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14873.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
