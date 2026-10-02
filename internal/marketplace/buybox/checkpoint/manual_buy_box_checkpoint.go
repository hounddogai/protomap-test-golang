// Package checkpoint holds the manual buy box checkpoint records of marketplace's buy box work, and the
// rules, stores, and calculations around them.
package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualBuyBoxCheckpointStatus where a manual buy box checkpoint is in its life cycle.
type ManualBuyBoxCheckpointStatus string

const (
	ManualBuyBoxCheckpointStatusNew     ManualBuyBoxCheckpointStatus = "new"
	ManualBuyBoxCheckpointStatusQueued  ManualBuyBoxCheckpointStatus = "queued"
	ManualBuyBoxCheckpointStatusRunning ManualBuyBoxCheckpointStatus = "running"
	ManualBuyBoxCheckpointStatusDone    ManualBuyBoxCheckpointStatus = "done"
	ManualBuyBoxCheckpointStatusFailed  ManualBuyBoxCheckpointStatus = "failed"
)

// ManualBuyBoxCheckpoint is a manual buy box checkpoint as the buy box team keeps it.
type ManualBuyBoxCheckpoint struct {
	Code       string
	Title      string
	WindowDays int
	Currency   string
	EndsAt     int
	Cost       float64
	Pinned     bool
	Quantity   int
	PromoCode  string
	Unit       string
	Category   string
	Status     ManualBuyBoxCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualBuyBoxCheckpoint) IsTerminal() bool {
	switch m.Status {
	case ManualBuyBoxCheckpointStatusFailed:
		return true
	}
	return false
}

func (m *ManualBuyBoxCheckpoint) CanMoveTo(next ManualBuyBoxCheckpointStatus) bool {
	switch m.Status {
	case ManualBuyBoxCheckpointStatusNew:
		switch next {
		case ManualBuyBoxCheckpointStatusDone, ManualBuyBoxCheckpointStatusFailed:
			return true
		}
		return false
	case ManualBuyBoxCheckpointStatusQueued:
		switch next {
		case ManualBuyBoxCheckpointStatusDone, ManualBuyBoxCheckpointStatusFailed:
			return true
		}
		return false
	case ManualBuyBoxCheckpointStatusRunning:
		switch next {
		case ManualBuyBoxCheckpointStatusDone, ManualBuyBoxCheckpointStatusFailed:
			return true
		}
		return false
	case ManualBuyBoxCheckpointStatusDone:
		return next == ManualBuyBoxCheckpointStatusFailed
	}
	return false
}

func (m *ManualBuyBoxCheckpoint) MoveTo(next ManualBuyBoxCheckpointStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual buy box checkpoint %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.EndsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualBuyBoxCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Title)
}

func (m *ManualBuyBoxCheckpoint) ProjectedExposure() float64 {
	return math.Round((m.Cost-float64(m.Quantity))*100) / 100
}

func (m *ManualBuyBoxCheckpoint) Copy() *ManualBuyBoxCheckpoint {
	return &ManualBuyBoxCheckpoint{
		Code:       m.Code,
		Title:      m.Title,
		WindowDays: m.WindowDays,
		Currency:   m.Currency,
		EndsAt:     m.EndsAt,
		Cost:       m.Cost,
		Pinned:     m.Pinned,
		Quantity:   m.Quantity,
		PromoCode:  m.PromoCode,
		Unit:       m.Unit,
		Category:   m.Category,
		Status:     m.Status,
	}
}

func (m *ManualBuyBoxCheckpoint) GroupKey() string {
	return text.Normalize(m.Unit)
}

// NewManualBuyBoxCheckpoint starts a manual buy box checkpoint in status new.
func NewManualBuyBoxCheckpoint(code string, title string) *ManualBuyBoxCheckpoint {
	return &ManualBuyBoxCheckpoint{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Currency:   "",
		EndsAt:     0,
		Cost:       0.0,
		Pinned:     false,
		Quantity:   0,
		PromoCode:  "",
		Unit:       "",
		Category:   "",
		Status:     ManualBuyBoxCheckpointStatusNew,
	}
}

// ManualBuyBoxCheckpointRule is a rule a manual buy box checkpoint must pass. Check returns its problems, or
// none.
type ManualBuyBoxCheckpointRule interface {
	Check(item *ManualBuyBoxCheckpoint) []string
}

type ManualBuyBoxCheckpointQuantityRangeRule struct {
	Min int
	Max int
}

var _ ManualBuyBoxCheckpointRule = (*ManualBuyBoxCheckpointQuantityRangeRule)(nil)

func (m *ManualBuyBoxCheckpointQuantityRangeRule) Check(item *ManualBuyBoxCheckpoint) []string {
	value := item.Quantity
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, m.Max))
	}
	return problems
}

type ManualBuyBoxCheckpointRequiredTitleRule struct {
	Message string
}

var _ ManualBuyBoxCheckpointRule = (*ManualBuyBoxCheckpointRequiredTitleRule)(nil)

func (m *ManualBuyBoxCheckpointRequiredTitleRule) Check(item *ManualBuyBoxCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualBuyBoxCheckpointPinnedGuardRule struct {
	Limit int
}

var _ ManualBuyBoxCheckpointRule = (*ManualBuyBoxCheckpointPinnedGuardRule)(nil)

func (m *ManualBuyBoxCheckpointPinnedGuardRule) Check(item *ManualBuyBoxCheckpoint) []string {
	if item.Pinned && item.WindowDays > m.Limit {
		return []string{fmt.Sprintf("window days %v exceeds %v while pinned", item.WindowDays, m.Limit)}
	}
	return []string{}
}

type ManualBuyBoxCheckpointCostRangeRule struct {
	Min float64
	Max float64
}

var _ ManualBuyBoxCheckpointRule = (*ManualBuyBoxCheckpointCostRangeRule)(nil)

func (m *ManualBuyBoxCheckpointCostRangeRule) Check(item *ManualBuyBoxCheckpoint) []string {
	value := item.Cost
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, m.Max))
	}
	return problems
}

type ManualBuyBoxCheckpointAllowedCodeRule struct {
	Allowed []string
}

var _ ManualBuyBoxCheckpointRule = (*ManualBuyBoxCheckpointAllowedCodeRule)(nil)

func (m *ManualBuyBoxCheckpointAllowedCodeRule) Check(item *ManualBuyBoxCheckpoint) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type ManualBuyBoxCheckpointEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ManualBuyBoxCheckpointRule = (*ManualBuyBoxCheckpointEndsAtRangeRule)(nil)

func (m *ManualBuyBoxCheckpointEndsAtRangeRule) Check(item *ManualBuyBoxCheckpoint) []string {
	value := item.EndsAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

// ManualBuyBoxCheckpointValidator runs every rule of a manual buy box checkpoint.
type ManualBuyBoxCheckpointValidator struct {
	Rules []ManualBuyBoxCheckpointRule
}

func (m *ManualBuyBoxCheckpointValidator) Validate(item *ManualBuyBoxCheckpoint) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualBuyBoxCheckpointValidator) RequireValid(item *ManualBuyBoxCheckpoint) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualBuyBoxCheckpointValidator) ValidateAll(items []*ManualBuyBoxCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualBuyBoxCheckpointValidator() *ManualBuyBoxCheckpointValidator {
	return &ManualBuyBoxCheckpointValidator{
		Rules: []ManualBuyBoxCheckpointRule{
			&ManualBuyBoxCheckpointQuantityRangeRule{Min: 16, Max: 64},
			&ManualBuyBoxCheckpointRequiredTitleRule{Message: "manual buy box checkpoint needs an entry"},
			&ManualBuyBoxCheckpointPinnedGuardRule{Limit: 32},
			&ManualBuyBoxCheckpointCostRangeRule{Min: 5.1, Max: 2573.7},
			&ManualBuyBoxCheckpointAllowedCodeRule{Allowed: []string{}},
			&ManualBuyBoxCheckpointEndsAtRangeRule{Min: 64, Max: 3600},
		},
	}
}

// ManualBuyBoxCheckpointStore keeps manual buy box checkpoints by code.
type ManualBuyBoxCheckpointStore interface {
	Find(code string) (*ManualBuyBoxCheckpoint, bool)
	Save(item *ManualBuyBoxCheckpoint)
	Remove(code string) bool
	List() []*ManualBuyBoxCheckpoint
}

// MemoryManualBuyBoxCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryManualBuyBoxCheckpointStore struct {
	Items map[string]*ManualBuyBoxCheckpoint
	Order []string
}

var _ ManualBuyBoxCheckpointStore = (*MemoryManualBuyBoxCheckpointStore)(nil)

func (m *MemoryManualBuyBoxCheckpointStore) Find(code string) (*ManualBuyBoxCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualBuyBoxCheckpointStore) Save(item *ManualBuyBoxCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualBuyBoxCheckpointStore) Remove(code string) bool {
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

func (m *MemoryManualBuyBoxCheckpointStore) List() []*ManualBuyBoxCheckpoint {
	out := []*ManualBuyBoxCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualBuyBoxCheckpointStore() ManualBuyBoxCheckpointStore {
	return &MemoryManualBuyBoxCheckpointStore{Items: map[string]*ManualBuyBoxCheckpoint{}, Order: []string{}}
}

// CachedManualBuyBoxCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedManualBuyBoxCheckpointStore struct {
	Inner  ManualBuyBoxCheckpointStore
	Cache  *cache.TTLCache[*ManualBuyBoxCheckpoint]
	Hits   int
	Misses int
}

var _ ManualBuyBoxCheckpointStore = (*CachedManualBuyBoxCheckpointStore)(nil)

func (c *CachedManualBuyBoxCheckpointStore) Find(code string) (*ManualBuyBoxCheckpoint, bool) {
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

func (c *CachedManualBuyBoxCheckpointStore) Save(item *ManualBuyBoxCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualBuyBoxCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualBuyBoxCheckpointStore) List() []*ManualBuyBoxCheckpoint {
	return c.Inner.List()
}

func NewCachedManualBuyBoxCheckpointStore(inner ManualBuyBoxCheckpointStore, ttl int, clockValue clock.Clock) ManualBuyBoxCheckpointStore {
	return &CachedManualBuyBoxCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualBuyBoxCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualBuyBoxCheckpointQuery selects manual buy box checkpoints. Empty fields match all.
type ManualBuyBoxCheckpointQuery struct {
	Unit        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (m *ManualBuyBoxCheckpointQuery) Matches(item *ManualBuyBoxCheckpoint) bool {
	if m.Unit != "" && text.Normalize(item.Unit) != text.Normalize(m.Unit) {
		return false
	}
	if item.Quantity < m.MinQuantity {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualBuyBoxCheckpointQuery) Apply(items []*ManualBuyBoxCheckpoint) []*ManualBuyBoxCheckpoint {
	matched := collections.Filter(items, func(candidate *ManualBuyBoxCheckpoint) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualBuyBoxCheckpoints(store ManualBuyBoxCheckpointStore, query *ManualBuyBoxCheckpointQuery) []*ManualBuyBoxCheckpoint {
	return query.Apply(store.List())
}

// ManualBuyBoxCheckpointWorkflow moves manual buy box checkpoints through their life cycle and keeps a
// journal of what it did.
type ManualBuyBoxCheckpointWorkflow struct {
	Store     ManualBuyBoxCheckpointStore
	Validator *ManualBuyBoxCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (m *ManualBuyBoxCheckpointWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualBuyBoxCheckpointWorkflow) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual buy box checkpoint %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualBuyBoxCheckpointStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (m *ManualBuyBoxCheckpointWorkflow) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual buy box checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualBuyBoxCheckpointStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (m *ManualBuyBoxCheckpointWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualBuyBoxCheckpointWorkflow(store ManualBuyBoxCheckpointStore, clockValue clock.Clock) *ManualBuyBoxCheckpointWorkflow {
	return &ManualBuyBoxCheckpointWorkflow{
		Store:     store,
		Validator: DefaultManualBuyBoxCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyManualBuyBoxCheckpoint names the band a manual buy box checkpoint score falls in.
func ClassifyManualBuyBoxCheckpoint(score float64) string {
	if score < 27.4 {
		return "high"
	}
	if score < 64.0 {
		return "minimal"
	}
	if score < 94.2 {
		return "elevated"
	}
	return "low"
}

// NormalizeManualBuyBoxCheckpointCode puts a manual buy box checkpoint code in its canonical MBBC- form.
func NormalizeManualBuyBoxCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MBBC-") {
		return clean
	}
	return fmt.Sprintf("MBBC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ManualBuyBoxCheckpointBudgetFit counts how many amounts fit in a budget of 96227.0, in order.
func ManualBuyBoxCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 96227.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
