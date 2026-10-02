// Package slot holds the rolling transfer slot records of replenishment's transfer work, and the rules,
// stores, and calculations around them.
package slot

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

// RollingTransferSlotStatus where a rolling transfer slot is in its life cycle.
type RollingTransferSlotStatus string

const (
	RollingTransferSlotStatusNew     RollingTransferSlotStatus = "new"
	RollingTransferSlotStatusQueued  RollingTransferSlotStatus = "queued"
	RollingTransferSlotStatusRunning RollingTransferSlotStatus = "running"
	RollingTransferSlotStatusDone    RollingTransferSlotStatus = "done"
	RollingTransferSlotStatusFailed  RollingTransferSlotStatus = "failed"
)

// RollingTransferSlot is the record of a rolling transfer slot and its current status.
type RollingTransferSlot struct {
	Code      string
	Label     string
	UpdatedAt int
	Pinned    bool
	Approved  bool
	Active    bool
	EndsAt    int
	Attempts  int
	Reviewer  string
	Country   string
	Status    RollingTransferSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingTransferSlot) IsTerminal() bool {
	switch r.Status {
	case RollingTransferSlotStatusFailed:
		return true
	}
	return false
}

func (r *RollingTransferSlot) CanMoveTo(next RollingTransferSlotStatus) bool {
	switch r.Status {
	case RollingTransferSlotStatusNew:
		return next == RollingTransferSlotStatusDone || next == RollingTransferSlotStatusFailed
	case RollingTransferSlotStatusQueued:
		switch next {
		case RollingTransferSlotStatusRunning:
			return true
		}
		return false
	case RollingTransferSlotStatusRunning:
		switch next {
		case RollingTransferSlotStatusDone:
			return true
		}
		return false
	case RollingTransferSlotStatusDone:
		switch next {
		case RollingTransferSlotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingTransferSlot) MoveTo(next RollingTransferSlotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling transfer slot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RollingTransferSlot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RollingTransferSlot) AdjustedExposure() float64 {
	return math.Round(float64(r.UpdatedAt)*float64(r.Attempts)*100) / 100
}

func (r *RollingTransferSlot) Copy() *RollingTransferSlot {
	return &RollingTransferSlot{
		Code:      r.Code,
		Label:     r.Label,
		UpdatedAt: r.UpdatedAt,
		Pinned:    r.Pinned,
		Approved:  r.Approved,
		Active:    r.Active,
		EndsAt:    r.EndsAt,
		Attempts:  r.Attempts,
		Reviewer:  r.Reviewer,
		Country:   r.Country,
		Status:    r.Status,
	}
}

func (r *RollingTransferSlot) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRollingTransferSlot starts a rolling transfer slot in status new.
func NewRollingTransferSlot(code string, label string) *RollingTransferSlot {
	return &RollingTransferSlot{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Pinned:    false,
		Approved:  false,
		Active:    false,
		EndsAt:    0,
		Attempts:  0,
		Reviewer:  "",
		Country:   "",
		Status:    RollingTransferSlotStatusNew,
	}
}

// RollingTransferSlotRule is a rule a rolling transfer slot must pass. Check returns its problems, or none.
type RollingTransferSlotRule interface {
	Check(item *RollingTransferSlot) []string
}

type RollingTransferSlotReviewerLengthRule struct {
	MaxLength int
}

var _ RollingTransferSlotRule = (*RollingTransferSlotReviewerLengthRule)(nil)

func (r *RollingTransferSlotReviewerLengthRule) Check(item *RollingTransferSlot) []string {
	size := len(item.Reviewer)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingTransferSlotAllowedCodeRule struct {
	Allowed []string
}

var _ RollingTransferSlotRule = (*RollingTransferSlotAllowedCodeRule)(nil)

func (r *RollingTransferSlotAllowedCodeRule) Check(item *RollingTransferSlot) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type RollingTransferSlotRequiredCountryRule struct {
	Message string
}

var _ RollingTransferSlotRule = (*RollingTransferSlotRequiredCountryRule)(nil)

func (r *RollingTransferSlotRequiredCountryRule) Check(item *RollingTransferSlot) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingTransferSlotCodeLengthRule struct {
	MaxLength int
}

var _ RollingTransferSlotRule = (*RollingTransferSlotCodeLengthRule)(nil)

func (r *RollingTransferSlotCodeLengthRule) Check(item *RollingTransferSlot) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingTransferSlotCodePrefixRule struct {
	Prefix string
}

var _ RollingTransferSlotRule = (*RollingTransferSlotCodePrefixRule)(nil)

func (r *RollingTransferSlotCodePrefixRule) Check(item *RollingTransferSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RollingTransferSlotValidator runs every rule of a rolling transfer slot.
type RollingTransferSlotValidator struct {
	Rules []RollingTransferSlotRule
}

func (r *RollingTransferSlotValidator) Validate(item *RollingTransferSlot) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingTransferSlotValidator) RequireValid(item *RollingTransferSlot) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingTransferSlotValidator) ValidateAll(items []*RollingTransferSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingTransferSlotValidator() *RollingTransferSlotValidator {
	return &RollingTransferSlotValidator{
		Rules: []RollingTransferSlotRule{
			&RollingTransferSlotReviewerLengthRule{MaxLength: 86400},
			&RollingTransferSlotAllowedCodeRule{Allowed: []string{"weighted"}},
			&RollingTransferSlotRequiredCountryRule{Message: "rolling transfer slot needs a value"},
			&RollingTransferSlotCodeLengthRule{MaxLength: 3600},
			&RollingTransferSlotCodePrefixRule{Prefix: "Q"},
		},
	}
}

// RollingTransferSlotStore keeps rolling transfer slots by code.
type RollingTransferSlotStore interface {
	Find(code string) (*RollingTransferSlot, bool)
	Save(item *RollingTransferSlot)
	Remove(code string) bool
	List() []*RollingTransferSlot
}

// MemoryRollingTransferSlotStore keeps records in memory, in the order they were first saved.
type MemoryRollingTransferSlotStore struct {
	Items map[string]*RollingTransferSlot
	Order []string
}

var _ RollingTransferSlotStore = (*MemoryRollingTransferSlotStore)(nil)

func (m *MemoryRollingTransferSlotStore) Find(code string) (*RollingTransferSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingTransferSlotStore) Save(item *RollingTransferSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingTransferSlotStore) Remove(code string) bool {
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

func (m *MemoryRollingTransferSlotStore) List() []*RollingTransferSlot {
	out := []*RollingTransferSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingTransferSlotStore() RollingTransferSlotStore {
	return &MemoryRollingTransferSlotStore{Items: map[string]*RollingTransferSlot{}, Order: []string{}}
}

// CachedRollingTransferSlotStore serves reads from a short-lived cache in front of another store.
type CachedRollingTransferSlotStore struct {
	Inner  RollingTransferSlotStore
	Cache  *cache.TTLCache[*RollingTransferSlot]
	Hits   int
	Misses int
}

var _ RollingTransferSlotStore = (*CachedRollingTransferSlotStore)(nil)

func (c *CachedRollingTransferSlotStore) Find(code string) (*RollingTransferSlot, bool) {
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

func (c *CachedRollingTransferSlotStore) Save(item *RollingTransferSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingTransferSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingTransferSlotStore) List() []*RollingTransferSlot {
	return c.Inner.List()
}

func NewCachedRollingTransferSlotStore(inner RollingTransferSlotStore, ttl int, clockValue clock.Clock) RollingTransferSlotStore {
	return &CachedRollingTransferSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingTransferSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingTransferSlotQuery selects rolling transfer slots. Empty fields match all.
type RollingTransferSlotQuery struct {
	Country     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (r *RollingTransferSlotQuery) Matches(item *RollingTransferSlot) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.Attempts < r.MinAttempts {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingTransferSlotQuery) Apply(items []*RollingTransferSlot) []*RollingTransferSlot {
	matched := collections.Filter(items, func(candidate *RollingTransferSlot) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingTransferSlots(store RollingTransferSlotStore, query *RollingTransferSlotQuery) []*RollingTransferSlot {
	return query.Apply(store.List())
}

// RollingTransferSlotView how screens and exports show a rolling transfer slot.
type RollingTransferSlotView struct {
	Code         string
	LabelText    string
	UpdatedAt    string
	Pinned       string
	Approved     string
	ActiveText   string
	EndsAtText   string
	AttemptsText string
	Reviewer     string
	Country      string
	StatusLabel  string
}

func ToRollingTransferSlotView(item *RollingTransferSlot) *RollingTransferSlotView {
	return &RollingTransferSlotView{
		Code:         item.Code,
		LabelText:    item.Label,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Approved:     fmt.Sprintf("%v", item.Approved),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		AttemptsText: strconv.Itoa(item.Attempts),
		Reviewer:     item.Reviewer,
		Country:      item.Country,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingTransferSlotViews(items []*RollingTransferSlot) []*RollingTransferSlotView {
	views := []*RollingTransferSlotView{}
	for _, item := range items {
		views = append(views, ToRollingTransferSlotView(item))
	}
	return views
}

func SumRollingTransferSlotView(view *RollingTransferSlotView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedEndsAt) + float64(parsedAttempts), nil
}

// RollingTransferSlotDesk moves rolling transfer slots through their life cycle and keeps a journal of what
// it did.
type RollingTransferSlotDesk struct {
	Store     RollingTransferSlotStore
	Validator *RollingTransferSlotValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingTransferSlotDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingTransferSlotDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling transfer slot %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingTransferSlotStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingTransferSlotDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling transfer slot %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingTransferSlotStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingTransferSlotDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewRollingTransferSlotDesk(store RollingTransferSlotStore, clockValue clock.Clock) *RollingTransferSlotDesk {
	return &RollingTransferSlotDesk{
		Store:     store,
		Validator: DefaultRollingTransferSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RollingTransferSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RollingTransferSlotBudgetFit counts how many amounts fit in a budget of 98355.0, in order.
func RollingTransferSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98355.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
