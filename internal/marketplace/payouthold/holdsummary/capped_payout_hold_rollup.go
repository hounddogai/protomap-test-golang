package holdsummary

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

// CappedPayoutHoldRollupStatus where a capped payout hold rollup is in its life cycle.
type CappedPayoutHoldRollupStatus string

const (
	CappedPayoutHoldRollupStatusDraft     CappedPayoutHoldRollupStatus = "draft"
	CappedPayoutHoldRollupStatusPending   CappedPayoutHoldRollupStatus = "pending"
	CappedPayoutHoldRollupStatusActive    CappedPayoutHoldRollupStatus = "active"
	CappedPayoutHoldRollupStatusSuspended CappedPayoutHoldRollupStatus = "suspended"
	CappedPayoutHoldRollupStatusClosed    CappedPayoutHoldRollupStatus = "closed"
)

// CappedPayoutHoldRollup is the record of a capped payout hold rollup and its current status.
type CappedPayoutHoldRollup struct {
	Code            string
	Label           string
	Ratio           float64
	EndsAt          int
	Revision        int
	DurationMinutes int
	PromoCode       string
	Phone           string
	Priority        int
	Status          CappedPayoutHoldRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPayoutHoldRollup) IsTerminal() bool {
	switch c.Status {
	case CappedPayoutHoldRollupStatusClosed:
		return true
	}
	return false
}

func (c *CappedPayoutHoldRollup) CanMoveTo(next CappedPayoutHoldRollupStatus) bool {
	switch c.Status {
	case CappedPayoutHoldRollupStatusDraft:
		return next == CappedPayoutHoldRollupStatusSuspended
	case CappedPayoutHoldRollupStatusPending:
		return next == CappedPayoutHoldRollupStatusActive || next == CappedPayoutHoldRollupStatusClosed
	case CappedPayoutHoldRollupStatusActive:
		return next == CappedPayoutHoldRollupStatusSuspended || next == CappedPayoutHoldRollupStatusClosed
	case CappedPayoutHoldRollupStatusSuspended:
		switch next {
		case CappedPayoutHoldRollupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedPayoutHoldRollup) MoveTo(next CappedPayoutHoldRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped payout hold rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *CappedPayoutHoldRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "capped payout hold rollup", c.Code)
}

func (c *CappedPayoutHoldRollup) WeightedVolume() float64 {
	return math.Round((float64(c.EndsAt)-float64(c.DurationMinutes))*100) / 100
}

func (c *CappedPayoutHoldRollup) Copy() *CappedPayoutHoldRollup {
	return &CappedPayoutHoldRollup{
		Code:            c.Code,
		Label:           c.Label,
		Ratio:           c.Ratio,
		EndsAt:          c.EndsAt,
		Revision:        c.Revision,
		DurationMinutes: c.DurationMinutes,
		PromoCode:       c.PromoCode,
		Phone:           c.Phone,
		Priority:        c.Priority,
		Status:          c.Status,
	}
}

func (c *CappedPayoutHoldRollup) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedPayoutHoldRollup starts a capped payout hold rollup in status draft.
func NewCappedPayoutHoldRollup(code string, label string) *CappedPayoutHoldRollup {
	return &CappedPayoutHoldRollup{
		Code:            code,
		Label:           label,
		Ratio:           0.0,
		EndsAt:          0,
		Revision:        0,
		DurationMinutes: 0,
		PromoCode:       "",
		Phone:           "",
		Priority:        0,
		Status:          CappedPayoutHoldRollupStatusDraft,
	}
}

// CappedPayoutHoldRollupRule is a rule a capped payout hold rollup must pass. Check returns its problems, or
// none.
type CappedPayoutHoldRollupRule interface {
	Check(item *CappedPayoutHoldRollup) []string
}

type CappedPayoutHoldRollupRequiredLabelRule struct {
	Message string
}

var _ CappedPayoutHoldRollupRule = (*CappedPayoutHoldRollupRequiredLabelRule)(nil)

func (c *CappedPayoutHoldRollupRequiredLabelRule) Check(item *CappedPayoutHoldRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPayoutHoldRollupCodeLengthRule struct {
	MaxLength int
}

var _ CappedPayoutHoldRollupRule = (*CappedPayoutHoldRollupCodeLengthRule)(nil)

func (c *CappedPayoutHoldRollupCodeLengthRule) Check(item *CappedPayoutHoldRollup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedPayoutHoldRollupDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ CappedPayoutHoldRollupRule = (*CappedPayoutHoldRollupDurationMinutesRangeRule)(nil)

func (c *CappedPayoutHoldRollupDurationMinutesRangeRule) Check(item *CappedPayoutHoldRollup) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, c.Max))
	}
	return problems
}

type CappedPayoutHoldRollupPromoCodeLengthRule struct {
	MaxLength int
}

var _ CappedPayoutHoldRollupRule = (*CappedPayoutHoldRollupPromoCodeLengthRule)(nil)

func (c *CappedPayoutHoldRollupPromoCodeLengthRule) Check(item *CappedPayoutHoldRollup) []string {
	size := len(item.PromoCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedPayoutHoldRollupRequiredCodeRule struct {
	Message string
}

var _ CappedPayoutHoldRollupRule = (*CappedPayoutHoldRollupRequiredCodeRule)(nil)

func (c *CappedPayoutHoldRollupRequiredCodeRule) Check(item *CappedPayoutHoldRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedPayoutHoldRollupValidator runs every rule of a capped payout hold rollup.
type CappedPayoutHoldRollupValidator struct {
	Rules []CappedPayoutHoldRollupRule
}

func (c *CappedPayoutHoldRollupValidator) Validate(item *CappedPayoutHoldRollup) []string {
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

func (c *CappedPayoutHoldRollupValidator) RequireValid(item *CappedPayoutHoldRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPayoutHoldRollupValidator) ValidateAll(items []*CappedPayoutHoldRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPayoutHoldRollupValidator() *CappedPayoutHoldRollupValidator {
	return &CappedPayoutHoldRollupValidator{
		Rules: []CappedPayoutHoldRollupRule{
			&CappedPayoutHoldRollupRequiredLabelRule{Message: "capped payout hold rollup needs this field"},
			&CappedPayoutHoldRollupCodeLengthRule{MaxLength: 3600},
			&CappedPayoutHoldRollupDurationMinutesRangeRule{Min: 64, Max: 3600},
			&CappedPayoutHoldRollupPromoCodeLengthRule{MaxLength: 16},
			&CappedPayoutHoldRollupRequiredCodeRule{Message: "capped payout hold rollup needs a value"},
		},
	}
}

// CappedPayoutHoldRollupStore keeps capped payout hold rollups by code.
type CappedPayoutHoldRollupStore interface {
	Find(code string) (*CappedPayoutHoldRollup, bool)
	Save(item *CappedPayoutHoldRollup)
	Remove(code string) bool
	List() []*CappedPayoutHoldRollup
}

// MemoryCappedPayoutHoldRollupStore keeps records in memory, in the order they were first saved.
type MemoryCappedPayoutHoldRollupStore struct {
	Items map[string]*CappedPayoutHoldRollup
	Order []string
}

var _ CappedPayoutHoldRollupStore = (*MemoryCappedPayoutHoldRollupStore)(nil)

func (m *MemoryCappedPayoutHoldRollupStore) Find(code string) (*CappedPayoutHoldRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedPayoutHoldRollupStore) Save(item *CappedPayoutHoldRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedPayoutHoldRollupStore) Remove(code string) bool {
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

func (m *MemoryCappedPayoutHoldRollupStore) List() []*CappedPayoutHoldRollup {
	out := []*CappedPayoutHoldRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedPayoutHoldRollupStore() CappedPayoutHoldRollupStore {
	return &MemoryCappedPayoutHoldRollupStore{Items: map[string]*CappedPayoutHoldRollup{}, Order: []string{}}
}

// CachedCappedPayoutHoldRollupStore serves reads from a short-lived cache in front of another store.
type CachedCappedPayoutHoldRollupStore struct {
	Inner  CappedPayoutHoldRollupStore
	Cache  *cache.TTLCache[*CappedPayoutHoldRollup]
	Hits   int
	Misses int
}

var _ CappedPayoutHoldRollupStore = (*CachedCappedPayoutHoldRollupStore)(nil)

func (c *CachedCappedPayoutHoldRollupStore) Find(code string) (*CappedPayoutHoldRollup, bool) {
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

func (c *CachedCappedPayoutHoldRollupStore) Save(item *CappedPayoutHoldRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedPayoutHoldRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedPayoutHoldRollupStore) List() []*CappedPayoutHoldRollup {
	return c.Inner.List()
}

func NewCachedCappedPayoutHoldRollupStore(inner CappedPayoutHoldRollupStore, ttl int, clockValue clock.Clock) CappedPayoutHoldRollupStore {
	return &CachedCappedPayoutHoldRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedPayoutHoldRollup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedPayoutHoldRollupQuery selects capped payout hold rollups. Empty fields match all.
type CappedPayoutHoldRollupQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (c *CappedPayoutHoldRollupQuery) Matches(item *CappedPayoutHoldRollup) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Ratio < c.MinRatio {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedPayoutHoldRollupQuery) Apply(items []*CappedPayoutHoldRollup) []*CappedPayoutHoldRollup {
	matched := collections.Filter(items, func(candidate *CappedPayoutHoldRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedPayoutHoldRollups(store CappedPayoutHoldRollupStore, query *CappedPayoutHoldRollupQuery) []*CappedPayoutHoldRollup {
	return query.Apply(store.List())
}

// CappedPayoutHoldRollupView how screens and exports show a capped payout hold rollup.
type CappedPayoutHoldRollupView struct {
	Code            string
	Label           string
	Ratio           string
	EndsAt          string
	Revision        string
	DurationMinutes string
	PromoCode       string
	Phone           string
	Priority        string
	StatusLabel     string
}

func ToCappedPayoutHoldRollupView(item *CappedPayoutHoldRollup) *CappedPayoutHoldRollupView {
	return &CappedPayoutHoldRollupView{
		Code:            text.Truncate(item.Code, 120),
		Label:           text.Truncate(item.Label, 40),
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		EndsAt:          strconv.Itoa(item.EndsAt),
		Revision:        strconv.Itoa(item.Revision),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		PromoCode:       text.Truncate(item.PromoCode, 40),
		Phone:           text.Truncate(item.Phone, 120),
		Priority:        strconv.Itoa(item.Priority),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCappedPayoutHoldRollupViews(items []*CappedPayoutHoldRollup) []*CappedPayoutHoldRollupView {
	views := []*CappedPayoutHoldRollupView{}
	for _, item := range items {
		views = append(views, ToCappedPayoutHoldRollupView(item))
	}
	return views
}

func SumCappedPayoutHoldRollupView(view *CappedPayoutHoldRollupView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedRatio + float64(parsedEndsAt) + float64(parsedRevision), nil
}

// CappedPayoutHoldRollupDesk moves capped payout hold rollups through their life cycle and keeps a journal of
// what it did.
type CappedPayoutHoldRollupDesk struct {
	Store     CappedPayoutHoldRollupStore
	Validator *CappedPayoutHoldRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedPayoutHoldRollupDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedPayoutHoldRollupDesk) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped payout hold rollup %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedPayoutHoldRollupStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CappedPayoutHoldRollupDesk) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped payout hold rollup %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedPayoutHoldRollupStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CappedPayoutHoldRollupDesk) ReviewStale(cutoff int) int {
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

func NewCappedPayoutHoldRollupDesk(store CappedPayoutHoldRollupStore, clockValue clock.Clock) *CappedPayoutHoldRollupDesk {
	return &CappedPayoutHoldRollupDesk{
		Store:     store,
		Validator: DefaultCappedPayoutHoldRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CappedPayoutHoldRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// CappedPayoutHoldRollupBudgetFit counts how many amounts fit in a budget of 30823.0, in order.
func CappedPayoutHoldRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30823.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedPayoutHoldRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
