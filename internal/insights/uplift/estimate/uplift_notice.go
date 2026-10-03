package estimate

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

// UpliftNoticeStatus where a uplift notice is in its life cycle.
type UpliftNoticeStatus string

const (
	UpliftNoticeStatusPlanned    UpliftNoticeStatus = "planned"
	UpliftNoticeStatusScheduled  UpliftNoticeStatus = "scheduled"
	UpliftNoticeStatusInProgress UpliftNoticeStatus = "in_progress"
	UpliftNoticeStatusCompleted  UpliftNoticeStatus = "completed"
	UpliftNoticeStatusCancelled  UpliftNoticeStatus = "cancelled"
)

// UpliftNotice is one uplift notice, with what the planners need to act on it.
type UpliftNotice struct {
	Code         string
	Title        string
	Visible      bool
	UpdatedAt    int
	Phone        string
	Unit         string
	Margin       float64
	Active       bool
	Retries      int
	ReorderPoint int
	Status       UpliftNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftNotice) IsTerminal() bool {
	switch u.Status {
	case UpliftNoticeStatusCancelled:
		return true
	}
	return false
}

func (u *UpliftNotice) CanMoveTo(next UpliftNoticeStatus) bool {
	switch u.Status {
	case UpliftNoticeStatusPlanned:
		return next == UpliftNoticeStatusScheduled || next == UpliftNoticeStatusCompleted
	case UpliftNoticeStatusScheduled:
		return next == UpliftNoticeStatusInProgress || next == UpliftNoticeStatusCancelled
	case UpliftNoticeStatusInProgress:
		switch next {
		case UpliftNoticeStatusCompleted, UpliftNoticeStatusCancelled:
			return true
		}
		return false
	case UpliftNoticeStatusCompleted:
		switch next {
		case UpliftNoticeStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftNotice) MoveTo(next UpliftNoticeStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift notice %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (u *UpliftNotice) Label() string {
	return fmt.Sprintf("%v (%v)", u.Code, u.Title)
}

func (u *UpliftNotice) AdjustedLoad() float64 {
	return math.Round(float64(u.ReorderPoint)*float64(u.Retries)*100) / 100
}

func (u *UpliftNotice) Copy() *UpliftNotice {
	return &UpliftNotice{
		Code:         u.Code,
		Title:        u.Title,
		Visible:      u.Visible,
		UpdatedAt:    u.UpdatedAt,
		Phone:        u.Phone,
		Unit:         u.Unit,
		Margin:       u.Margin,
		Active:       u.Active,
		Retries:      u.Retries,
		ReorderPoint: u.ReorderPoint,
		Status:       u.Status,
	}
}

func (u *UpliftNotice) GroupKey() string {
	return text.Normalize(u.Unit)
}

// NewUpliftNotice starts a uplift notice in status planned.
func NewUpliftNotice(code string, title string) *UpliftNotice {
	return &UpliftNotice{
		Code:         code,
		Title:        title,
		Visible:      false,
		UpdatedAt:    0,
		Phone:        "",
		Unit:         "",
		Margin:       0.0,
		Active:       false,
		Retries:      0,
		ReorderPoint: 0,
		Status:       UpliftNoticeStatusPlanned,
	}
}

// UpliftNoticeRule is a rule a uplift notice must pass. Check returns its problems, or none.
type UpliftNoticeRule interface {
	Check(item *UpliftNotice) []string
}

type UpliftNoticeCodeLengthRule struct {
	MaxLength int
}

var _ UpliftNoticeRule = (*UpliftNoticeCodeLengthRule)(nil)

func (u *UpliftNoticeCodeLengthRule) Check(item *UpliftNotice) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftNoticeRetriesRangeRule struct {
	Min int
	Max int
}

var _ UpliftNoticeRule = (*UpliftNoticeRetriesRangeRule)(nil)

func (u *UpliftNoticeRetriesRangeRule) Check(item *UpliftNotice) []string {
	value := item.Retries
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftNoticeMarginRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftNoticeRule = (*UpliftNoticeMarginRangeRule)(nil)

func (u *UpliftNoticeMarginRangeRule) Check(item *UpliftNotice) []string {
	value := item.Margin
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftNoticeReorderPointRangeRule struct {
	Min int
	Max int
}

var _ UpliftNoticeRule = (*UpliftNoticeReorderPointRangeRule)(nil)

func (u *UpliftNoticeReorderPointRangeRule) Check(item *UpliftNotice) []string {
	value := item.ReorderPoint
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftNoticeRequiredUnitRule struct {
	Message string
}

var _ UpliftNoticeRule = (*UpliftNoticeRequiredUnitRule)(nil)

func (u *UpliftNoticeRequiredUnitRule) Check(item *UpliftNotice) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftNoticeValidator runs every rule of a uplift notice.
type UpliftNoticeValidator struct {
	Rules []UpliftNoticeRule
}

func (u *UpliftNoticeValidator) Validate(item *UpliftNotice) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftNoticeValidator) RequireValid(item *UpliftNotice) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftNoticeValidator) ValidateAll(items []*UpliftNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftNoticeValidator() *UpliftNoticeValidator {
	return &UpliftNoticeValidator{
		Rules: []UpliftNoticeRule{
			&UpliftNoticeCodeLengthRule{MaxLength: 16},
			&UpliftNoticeRetriesRangeRule{Min: 32, Max: 64},
			&UpliftNoticeMarginRangeRule{Min: 4.4, Max: 3742.1},
			&UpliftNoticeReorderPointRangeRule{Min: 80, Max: 1000},
			&UpliftNoticeRequiredUnitRule{Message: "uplift notice needs an entry"},
		},
	}
}

// UpliftNoticeStore keeps uplift notices by code.
type UpliftNoticeStore interface {
	Find(code string) (*UpliftNotice, bool)
	Save(item *UpliftNotice)
	Remove(code string) bool
	List() []*UpliftNotice
}

// MemoryUpliftNoticeStore keeps records in memory, in the order they were first saved.
type MemoryUpliftNoticeStore struct {
	Items map[string]*UpliftNotice
	Order []string
}

var _ UpliftNoticeStore = (*MemoryUpliftNoticeStore)(nil)

func (m *MemoryUpliftNoticeStore) Find(code string) (*UpliftNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftNoticeStore) Save(item *UpliftNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftNoticeStore) Remove(code string) bool {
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

func (m *MemoryUpliftNoticeStore) List() []*UpliftNotice {
	out := []*UpliftNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftNoticeStore() UpliftNoticeStore {
	return &MemoryUpliftNoticeStore{Items: map[string]*UpliftNotice{}, Order: []string{}}
}

// CachedUpliftNoticeStore serves reads from a short-lived cache in front of another store.
type CachedUpliftNoticeStore struct {
	Inner  UpliftNoticeStore
	Cache  *cache.TTLCache[*UpliftNotice]
	Hits   int
	Misses int
}

var _ UpliftNoticeStore = (*CachedUpliftNoticeStore)(nil)

func (c *CachedUpliftNoticeStore) Find(code string) (*UpliftNotice, bool) {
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

func (c *CachedUpliftNoticeStore) Save(item *UpliftNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftNoticeStore) List() []*UpliftNotice {
	return c.Inner.List()
}

func NewCachedUpliftNoticeStore(inner UpliftNoticeStore, ttl int, clockValue clock.Clock) UpliftNoticeStore {
	return &CachedUpliftNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftNotice](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftNoticeQuery selects uplift notices. Empty fields match all.
type UpliftNoticeQuery struct {
	Unit      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (u *UpliftNoticeQuery) Matches(item *UpliftNotice) bool {
	if u.Unit != "" && text.Normalize(item.Unit) != text.Normalize(u.Unit) {
		return false
	}
	if item.Margin < u.MinMargin {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftNoticeQuery) Apply(items []*UpliftNotice) []*UpliftNotice {
	matched := collections.Filter(items, func(candidate *UpliftNotice) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftNotices(store UpliftNoticeStore, query *UpliftNoticeQuery) []*UpliftNotice {
	return query.Apply(store.List())
}

// UpliftNoticeWorkflow moves uplift notices through their life cycle and keeps a journal of what it did.
type UpliftNoticeWorkflow struct {
	Store     UpliftNoticeStore
	Validator *UpliftNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (u *UpliftNoticeWorkflow) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftNoticeWorkflow) Start(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift notice %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftNoticeStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (u *UpliftNoticeWorkflow) Finish(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift notice %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftNoticeStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (u *UpliftNoticeWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftNoticeWorkflow(store UpliftNoticeStore, clockValue clock.Clock) *UpliftNoticeWorkflow {
	return &UpliftNoticeWorkflow{
		Store:     store,
		Validator: DefaultUpliftNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func UpliftNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func UpliftNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
