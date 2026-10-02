package boxsummary

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingBuyBoxCycleStatus where a rolling buy box cycle is in its life cycle.
type RollingBuyBoxCycleStatus string

const (
	RollingBuyBoxCycleStatusDraft     RollingBuyBoxCycleStatus = "draft"
	RollingBuyBoxCycleStatusPending   RollingBuyBoxCycleStatus = "pending"
	RollingBuyBoxCycleStatusActive    RollingBuyBoxCycleStatus = "active"
	RollingBuyBoxCycleStatusSuspended RollingBuyBoxCycleStatus = "suspended"
	RollingBuyBoxCycleStatusClosed    RollingBuyBoxCycleStatus = "closed"
)

// RollingBuyBoxCycle is one rolling buy box cycle, with what the planners need to act on it.
type RollingBuyBoxCycle struct {
	Code       string
	Label      string
	VendorID   string
	Visible    bool
	StoreID    string
	Version    int
	Attributes map[string]string
	Status     RollingBuyBoxCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingBuyBoxCycle) IsTerminal() bool {
	switch r.Status {
	case RollingBuyBoxCycleStatusClosed:
		return true
	}
	return false
}

func (r *RollingBuyBoxCycle) CanMoveTo(next RollingBuyBoxCycleStatus) bool {
	switch r.Status {
	case RollingBuyBoxCycleStatusDraft:
		switch next {
		case RollingBuyBoxCycleStatusSuspended, RollingBuyBoxCycleStatusClosed:
			return true
		}
		return false
	case RollingBuyBoxCycleStatusPending:
		switch next {
		case RollingBuyBoxCycleStatusSuspended:
			return true
		}
		return false
	case RollingBuyBoxCycleStatusActive:
		switch next {
		case RollingBuyBoxCycleStatusSuspended, RollingBuyBoxCycleStatusClosed:
			return true
		}
		return false
	case RollingBuyBoxCycleStatusSuspended:
		return next == RollingBuyBoxCycleStatusClosed
	}
	return false
}

func (r *RollingBuyBoxCycle) MoveTo(next RollingBuyBoxCycleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling buy box cycle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RollingBuyBoxCycle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RollingBuyBoxCycle) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RollingBuyBoxCycle) MeasuredValue() float64 {
	return float64(r.Version)
}

func (r *RollingBuyBoxCycle) Copy() *RollingBuyBoxCycle {
	return &RollingBuyBoxCycle{
		Code:       r.Code,
		Label:      r.Label,
		VendorID:   r.VendorID,
		Visible:    r.Visible,
		StoreID:    r.StoreID,
		Version:    r.Version,
		Attributes: r.Attributes,
		Status:     r.Status,
	}
}

func (r *RollingBuyBoxCycle) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRollingBuyBoxCycle starts a rolling buy box cycle in status draft.
func NewRollingBuyBoxCycle(code string, label string) *RollingBuyBoxCycle {
	return &RollingBuyBoxCycle{
		Code:       code,
		Label:      label,
		VendorID:   "",
		Visible:    false,
		StoreID:    "",
		Version:    0,
		Attributes: map[string]string{},
		Status:     RollingBuyBoxCycleStatusDraft,
	}
}

// RollingBuyBoxCycleRule is a rule a rolling buy box cycle must pass. Check returns its problems, or none.
type RollingBuyBoxCycleRule interface {
	Check(item *RollingBuyBoxCycle) []string
}

type RollingBuyBoxCycleCodePrefixRule struct {
	Prefix string
}

var _ RollingBuyBoxCycleRule = (*RollingBuyBoxCycleCodePrefixRule)(nil)

func (r *RollingBuyBoxCycleCodePrefixRule) Check(item *RollingBuyBoxCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingBuyBoxCycleRequiredLabelRule struct {
	Message string
}

var _ RollingBuyBoxCycleRule = (*RollingBuyBoxCycleRequiredLabelRule)(nil)

func (r *RollingBuyBoxCycleRequiredLabelRule) Check(item *RollingBuyBoxCycle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingBuyBoxCycleAllowedStoreIDRule struct {
	Allowed []string
}

var _ RollingBuyBoxCycleRule = (*RollingBuyBoxCycleAllowedStoreIDRule)(nil)

func (r *RollingBuyBoxCycleAllowedStoreIDRule) Check(item *RollingBuyBoxCycle) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is unknown", item.StoreID)}
	}
	return []string{}
}

type RollingBuyBoxCycleVisibleGuardRule struct {
	Limit int
}

var _ RollingBuyBoxCycleRule = (*RollingBuyBoxCycleVisibleGuardRule)(nil)

func (r *RollingBuyBoxCycleVisibleGuardRule) Check(item *RollingBuyBoxCycle) []string {
	if item.Visible && item.Version > r.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while visible", item.Version, r.Limit)}
	}
	return []string{}
}

type RollingBuyBoxCycleLabelLengthRule struct {
	MaxLength int
}

var _ RollingBuyBoxCycleRule = (*RollingBuyBoxCycleLabelLengthRule)(nil)

func (r *RollingBuyBoxCycleLabelLengthRule) Check(item *RollingBuyBoxCycle) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingBuyBoxCycleValidator runs every rule of a rolling buy box cycle.
type RollingBuyBoxCycleValidator struct {
	Rules []RollingBuyBoxCycleRule
}

func (r *RollingBuyBoxCycleValidator) Validate(item *RollingBuyBoxCycle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingBuyBoxCycleValidator) RequireValid(item *RollingBuyBoxCycle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingBuyBoxCycleValidator) ValidateAll(items []*RollingBuyBoxCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingBuyBoxCycleValidator() *RollingBuyBoxCycleValidator {
	return &RollingBuyBoxCycleValidator{
		Rules: []RollingBuyBoxCycleRule{
			&RollingBuyBoxCycleCodePrefixRule{Prefix: "ACM"},
			&RollingBuyBoxCycleRequiredLabelRule{Message: "rolling buy box cycle needs an entry"},
			&RollingBuyBoxCycleAllowedStoreIDRule{Allowed: []string{}},
			&RollingBuyBoxCycleVisibleGuardRule{Limit: 255},
			&RollingBuyBoxCycleLabelLengthRule{MaxLength: 86400},
		},
	}
}

// RollingBuyBoxCycleStore keeps rolling buy box cycles by code.
type RollingBuyBoxCycleStore interface {
	Find(code string) (*RollingBuyBoxCycle, bool)
	Save(item *RollingBuyBoxCycle)
	Remove(code string) bool
	List() []*RollingBuyBoxCycle
}

// MemoryRollingBuyBoxCycleStore keeps records in memory, in the order they were first saved.
type MemoryRollingBuyBoxCycleStore struct {
	Items map[string]*RollingBuyBoxCycle
	Order []string
}

var _ RollingBuyBoxCycleStore = (*MemoryRollingBuyBoxCycleStore)(nil)

func (m *MemoryRollingBuyBoxCycleStore) Find(code string) (*RollingBuyBoxCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingBuyBoxCycleStore) Save(item *RollingBuyBoxCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingBuyBoxCycleStore) Remove(code string) bool {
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

func (m *MemoryRollingBuyBoxCycleStore) List() []*RollingBuyBoxCycle {
	out := []*RollingBuyBoxCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingBuyBoxCycleStore() RollingBuyBoxCycleStore {
	return &MemoryRollingBuyBoxCycleStore{Items: map[string]*RollingBuyBoxCycle{}, Order: []string{}}
}

// CachedRollingBuyBoxCycleStore serves reads from a short-lived cache in front of another store.
type CachedRollingBuyBoxCycleStore struct {
	Inner  RollingBuyBoxCycleStore
	Cache  *cache.TTLCache[*RollingBuyBoxCycle]
	Hits   int
	Misses int
}

var _ RollingBuyBoxCycleStore = (*CachedRollingBuyBoxCycleStore)(nil)

func (c *CachedRollingBuyBoxCycleStore) Find(code string) (*RollingBuyBoxCycle, bool) {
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

func (c *CachedRollingBuyBoxCycleStore) Save(item *RollingBuyBoxCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingBuyBoxCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingBuyBoxCycleStore) List() []*RollingBuyBoxCycle {
	return c.Inner.List()
}

func NewCachedRollingBuyBoxCycleStore(inner RollingBuyBoxCycleStore, ttl int, clockValue clock.Clock) RollingBuyBoxCycleStore {
	return &CachedRollingBuyBoxCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingBuyBoxCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingBuyBoxCycleQuery selects rolling buy box cycles. Empty fields match all.
type RollingBuyBoxCycleQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (r *RollingBuyBoxCycleQuery) Matches(item *RollingBuyBoxCycle) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Version < r.MinVersion {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingBuyBoxCycleQuery) Apply(items []*RollingBuyBoxCycle) []*RollingBuyBoxCycle {
	matched := collections.Filter(items, func(candidate *RollingBuyBoxCycle) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingBuyBoxCycles(store RollingBuyBoxCycleStore, query *RollingBuyBoxCycleQuery) []*RollingBuyBoxCycle {
	return query.Apply(store.List())
}

// RollingBuyBoxCycleDesk moves rolling buy box cycles through their life cycle and keeps a journal of what it
// did.
type RollingBuyBoxCycleDesk struct {
	Store     RollingBuyBoxCycleStore
	Validator *RollingBuyBoxCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingBuyBoxCycleDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingBuyBoxCycleDesk) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling buy box cycle %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingBuyBoxCycleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RollingBuyBoxCycleDesk) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling buy box cycle %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingBuyBoxCycleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RollingBuyBoxCycleDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRollingBuyBoxCycleDesk(store RollingBuyBoxCycleStore, clockValue clock.Clock) *RollingBuyBoxCycleDesk {
	return &RollingBuyBoxCycleDesk{
		Store:     store,
		Validator: DefaultRollingBuyBoxCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RollingBuyBoxCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyRollingBuyBoxCycle names the band a rolling buy box cycle score falls in.
func ClassifyRollingBuyBoxCycle(score float64) string {
	if score < 13.0 {
		return "watch"
	}
	if score < 68.5 {
		return "low"
	}
	if score < 81.3 {
		return "minimal"
	}
	return "critical"
}

func RollingBuyBoxCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
