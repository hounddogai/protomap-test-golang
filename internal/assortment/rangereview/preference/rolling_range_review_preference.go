// Package preference holds the rolling range review preference records of assortment's range review work, and
// the rules, stores, and calculations around them.
package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingRangeReviewPreferenceStatus where a rolling range review preference is in its life cycle.
type RollingRangeReviewPreferenceStatus string

const (
	RollingRangeReviewPreferenceStatusDraft     RollingRangeReviewPreferenceStatus = "draft"
	RollingRangeReviewPreferenceStatusPending   RollingRangeReviewPreferenceStatus = "pending"
	RollingRangeReviewPreferenceStatusActive    RollingRangeReviewPreferenceStatus = "active"
	RollingRangeReviewPreferenceStatusSuspended RollingRangeReviewPreferenceStatus = "suspended"
	RollingRangeReviewPreferenceStatusClosed    RollingRangeReviewPreferenceStatus = "closed"
)

// RollingRangeReviewPreference is a rolling range review preference as the range review team keeps it.
type RollingRangeReviewPreference struct {
	Code         string
	Label        string
	FloorValue   float64
	ReorderPoint int
	Tags         []string
	Discount     float64
	ExpiresAt    int
	Channel      string
	Score        float64
	Status       RollingRangeReviewPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingRangeReviewPreference) IsTerminal() bool {
	switch r.Status {
	case RollingRangeReviewPreferenceStatusClosed:
		return true
	}
	return false
}

func (r *RollingRangeReviewPreference) CanMoveTo(next RollingRangeReviewPreferenceStatus) bool {
	switch r.Status {
	case RollingRangeReviewPreferenceStatusDraft:
		return next == RollingRangeReviewPreferenceStatusPending || next == RollingRangeReviewPreferenceStatusSuspended
	case RollingRangeReviewPreferenceStatusPending:
		switch next {
		case RollingRangeReviewPreferenceStatusActive, RollingRangeReviewPreferenceStatusClosed:
			return true
		}
		return false
	case RollingRangeReviewPreferenceStatusActive:
		return next == RollingRangeReviewPreferenceStatusSuspended || next == RollingRangeReviewPreferenceStatusClosed
	case RollingRangeReviewPreferenceStatusSuspended:
		switch next {
		case RollingRangeReviewPreferenceStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingRangeReviewPreference) MoveTo(next RollingRangeReviewPreferenceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling range review preference %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RollingRangeReviewPreference) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rolling range review preference", r.Code)
}

func (r *RollingRangeReviewPreference) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RollingRangeReviewPreference) AdjustedVolume() float64 {
	return math.Round(r.FloorValue*r.Score*100) / 100
}

func (r *RollingRangeReviewPreference) Copy() *RollingRangeReviewPreference {
	return &RollingRangeReviewPreference{
		Code:         r.Code,
		Label:        r.Label,
		FloorValue:   r.FloorValue,
		ReorderPoint: r.ReorderPoint,
		Tags:         r.Tags,
		Discount:     r.Discount,
		ExpiresAt:    r.ExpiresAt,
		Channel:      r.Channel,
		Score:        r.Score,
		Status:       r.Status,
	}
}

func (r *RollingRangeReviewPreference) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingRangeReviewPreference starts a rolling range review preference in status draft.
func NewRollingRangeReviewPreference(code string, label string) *RollingRangeReviewPreference {
	return &RollingRangeReviewPreference{
		Code:         code,
		Label:        label,
		FloorValue:   0.0,
		ReorderPoint: 0,
		Tags:         []string{},
		Discount:     0.0,
		ExpiresAt:    0,
		Channel:      "",
		Score:        0.0,
		Status:       RollingRangeReviewPreferenceStatusDraft,
	}
}

// RollingRangeReviewPreferenceRule is a rule a rolling range review preference must pass. Check returns its
// problems, or none.
type RollingRangeReviewPreferenceRule interface {
	Check(item *RollingRangeReviewPreference) []string
}

type RollingRangeReviewPreferenceLabelLengthRule struct {
	MaxLength int
}

var _ RollingRangeReviewPreferenceRule = (*RollingRangeReviewPreferenceLabelLengthRule)(nil)

func (r *RollingRangeReviewPreferenceLabelLengthRule) Check(item *RollingRangeReviewPreference) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingRangeReviewPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ RollingRangeReviewPreferenceRule = (*RollingRangeReviewPreferenceCodeLengthRule)(nil)

func (r *RollingRangeReviewPreferenceCodeLengthRule) Check(item *RollingRangeReviewPreference) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingRangeReviewPreferenceAllowedChannelRule struct {
	Allowed []string
}

var _ RollingRangeReviewPreferenceRule = (*RollingRangeReviewPreferenceAllowedChannelRule)(nil)

func (r *RollingRangeReviewPreferenceAllowedChannelRule) Check(item *RollingRangeReviewPreference) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is below minimum", item.Channel)}
	}
	return []string{}
}

type RollingRangeReviewPreferenceFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ RollingRangeReviewPreferenceRule = (*RollingRangeReviewPreferenceFloorValueRangeRule)(nil)

func (r *RollingRangeReviewPreferenceFloorValueRangeRule) Check(item *RollingRangeReviewPreference) []string {
	value := item.FloorValue
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingRangeReviewPreferenceChannelLengthRule struct {
	MaxLength int
}

var _ RollingRangeReviewPreferenceRule = (*RollingRangeReviewPreferenceChannelLengthRule)(nil)

func (r *RollingRangeReviewPreferenceChannelLengthRule) Check(item *RollingRangeReviewPreference) []string {
	size := len(item.Channel)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingRangeReviewPreferenceDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ RollingRangeReviewPreferenceRule = (*RollingRangeReviewPreferenceDiscountRangeRule)(nil)

func (r *RollingRangeReviewPreferenceDiscountRangeRule) Check(item *RollingRangeReviewPreference) []string {
	value := item.Discount
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RollingRangeReviewPreferenceValidator runs every rule of a rolling range review preference.
type RollingRangeReviewPreferenceValidator struct {
	Rules []RollingRangeReviewPreferenceRule
}

func (r *RollingRangeReviewPreferenceValidator) Validate(item *RollingRangeReviewPreference) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingRangeReviewPreferenceValidator) RequireValid(item *RollingRangeReviewPreference) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingRangeReviewPreferenceValidator) ValidateAll(items []*RollingRangeReviewPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingRangeReviewPreferenceValidator() *RollingRangeReviewPreferenceValidator {
	return &RollingRangeReviewPreferenceValidator{
		Rules: []RollingRangeReviewPreferenceRule{
			&RollingRangeReviewPreferenceLabelLengthRule{MaxLength: 16},
			&RollingRangeReviewPreferenceCodeLengthRule{MaxLength: 255},
			&RollingRangeReviewPreferenceAllowedChannelRule{Allowed: []string{"weighted", "tiered"}},
			&RollingRangeReviewPreferenceFloorValueRangeRule{Min: 8.4, Max: 4057.5},
			&RollingRangeReviewPreferenceChannelLengthRule{MaxLength: 255},
			&RollingRangeReviewPreferenceDiscountRangeRule{Min: 2.2, Max: 1226.9},
		},
	}
}

// RollingRangeReviewPreferenceStore keeps rolling range review preferences by code.
type RollingRangeReviewPreferenceStore interface {
	Find(code string) (*RollingRangeReviewPreference, bool)
	Save(item *RollingRangeReviewPreference)
	Remove(code string) bool
	List() []*RollingRangeReviewPreference
}

// MemoryRollingRangeReviewPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryRollingRangeReviewPreferenceStore struct {
	Items map[string]*RollingRangeReviewPreference
	Order []string
}

var _ RollingRangeReviewPreferenceStore = (*MemoryRollingRangeReviewPreferenceStore)(nil)

func (m *MemoryRollingRangeReviewPreferenceStore) Find(code string) (*RollingRangeReviewPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingRangeReviewPreferenceStore) Save(item *RollingRangeReviewPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingRangeReviewPreferenceStore) Remove(code string) bool {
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

func (m *MemoryRollingRangeReviewPreferenceStore) List() []*RollingRangeReviewPreference {
	out := []*RollingRangeReviewPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingRangeReviewPreferenceStore() RollingRangeReviewPreferenceStore {
	return &MemoryRollingRangeReviewPreferenceStore{
		Items: map[string]*RollingRangeReviewPreference{},
		Order: []string{},
	}
}

// CachedRollingRangeReviewPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedRollingRangeReviewPreferenceStore struct {
	Inner  RollingRangeReviewPreferenceStore
	Cache  *cache.TTLCache[*RollingRangeReviewPreference]
	Hits   int
	Misses int
}

var _ RollingRangeReviewPreferenceStore = (*CachedRollingRangeReviewPreferenceStore)(nil)

func (c *CachedRollingRangeReviewPreferenceStore) Find(code string) (*RollingRangeReviewPreference, bool) {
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

func (c *CachedRollingRangeReviewPreferenceStore) Save(item *RollingRangeReviewPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingRangeReviewPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingRangeReviewPreferenceStore) List() []*RollingRangeReviewPreference {
	return c.Inner.List()
}

func NewCachedRollingRangeReviewPreferenceStore(inner RollingRangeReviewPreferenceStore, ttl int, clockValue clock.Clock) RollingRangeReviewPreferenceStore {
	return &CachedRollingRangeReviewPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingRangeReviewPreference](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingRangeReviewPreferenceQuery selects rolling range review preferences. Empty fields match all.
type RollingRangeReviewPreferenceQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (r *RollingRangeReviewPreferenceQuery) Matches(item *RollingRangeReviewPreference) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Score < r.MinScore {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingRangeReviewPreferenceQuery) Apply(items []*RollingRangeReviewPreference) []*RollingRangeReviewPreference {
	matched := collections.Filter(items, func(candidate *RollingRangeReviewPreference) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingRangeReviewPreferences(store RollingRangeReviewPreferenceStore, query *RollingRangeReviewPreferenceQuery) []*RollingRangeReviewPreference {
	return query.Apply(store.List())
}

// RollingRangeReviewPreferenceManager moves rolling range review preferences through their life cycle and
// keeps a journal of what it did.
type RollingRangeReviewPreferenceManager struct {
	Store     RollingRangeReviewPreferenceStore
	Validator *RollingRangeReviewPreferenceValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingRangeReviewPreferenceManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingRangeReviewPreferenceManager) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling range review preference %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingRangeReviewPreferenceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RollingRangeReviewPreferenceManager) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling range review preference %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingRangeReviewPreferenceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RollingRangeReviewPreferenceManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingRangeReviewPreferenceManager(store RollingRangeReviewPreferenceStore, clockValue clock.Clock) *RollingRangeReviewPreferenceManager {
	return &RollingRangeReviewPreferenceManager{
		Store:     store,
		Validator: DefaultRollingRangeReviewPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RollingRangeReviewPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeRollingRangeReviewPreference runs the default retry policy against a probe that succeeds late.
func ProbeRollingRangeReviewPreference() int {
	policy := retry.DefaultPolicy("rolling-range-review-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RollingRangeReviewPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ClassifyRollingRangeReviewPreference names the band a rolling range review preference score falls in.
func ClassifyRollingRangeReviewPreference(score float64) string {
	if score < 32.5 {
		return "medium"
	}
	if score < 39.0 {
		return "watch"
	}
	if score < 78.5 {
		return "elevated"
	}
	return "critical"
}
