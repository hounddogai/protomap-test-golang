package adjustment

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

// WeightedPayoutHoldTargetStatus where a weighted payout hold target is in its life cycle.
type WeightedPayoutHoldTargetStatus string

const (
	WeightedPayoutHoldTargetStatusRequested WeightedPayoutHoldTargetStatus = "requested"
	WeightedPayoutHoldTargetStatusGranted   WeightedPayoutHoldTargetStatus = "granted"
	WeightedPayoutHoldTargetStatusRevoked   WeightedPayoutHoldTargetStatus = "revoked"
	WeightedPayoutHoldTargetStatusExpired   WeightedPayoutHoldTargetStatus = "expired"
)

// WeightedPayoutHoldTarget is a weighted payout hold target. Its code is unique within a tenant.
type WeightedPayoutHoldTarget struct {
	Code         string
	Title        string
	CreatedAt    int
	Revision     int
	ShelfCode    string
	Currency     string
	ContactEmail string
	Approved     bool
	Status       WeightedPayoutHoldTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPayoutHoldTarget) IsTerminal() bool {
	switch w.Status {
	case WeightedPayoutHoldTargetStatusExpired:
		return true
	}
	return false
}

func (w *WeightedPayoutHoldTarget) CanMoveTo(next WeightedPayoutHoldTargetStatus) bool {
	switch w.Status {
	case WeightedPayoutHoldTargetStatusRequested:
		return next == WeightedPayoutHoldTargetStatusGranted || next == WeightedPayoutHoldTargetStatusRevoked
	case WeightedPayoutHoldTargetStatusGranted:
		switch next {
		case WeightedPayoutHoldTargetStatusRevoked, WeightedPayoutHoldTargetStatusExpired:
			return true
		}
		return false
	case WeightedPayoutHoldTargetStatusRevoked:
		return next == WeightedPayoutHoldTargetStatusExpired
	}
	return false
}

func (w *WeightedPayoutHoldTarget) MoveTo(next WeightedPayoutHoldTargetStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted payout hold target %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.CreatedAt = int(time.Now().Unix())
	w.Revision += 1
	return nil
}

func (w *WeightedPayoutHoldTarget) Label() string {
	return fmt.Sprintf("%v %v", "weighted payout hold target", w.Code)
}

func (w *WeightedPayoutHoldTarget) NetValue() float64 {
	return math.Round((float64(w.Revision)+float64(w.CreatedAt))*100) / 100
}

func (w *WeightedPayoutHoldTarget) Copy() *WeightedPayoutHoldTarget {
	return &WeightedPayoutHoldTarget{
		Code:         w.Code,
		Title:        w.Title,
		CreatedAt:    w.CreatedAt,
		Revision:     w.Revision,
		ShelfCode:    w.ShelfCode,
		Currency:     w.Currency,
		ContactEmail: w.ContactEmail,
		Approved:     w.Approved,
		Status:       w.Status,
	}
}

func (w *WeightedPayoutHoldTarget) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedPayoutHoldTarget starts a weighted payout hold target in status requested.
func NewWeightedPayoutHoldTarget(code string, title string) *WeightedPayoutHoldTarget {
	return &WeightedPayoutHoldTarget{
		Code:         code,
		Title:        title,
		CreatedAt:    0,
		Revision:     0,
		ShelfCode:    "",
		Currency:     "",
		ContactEmail: "",
		Approved:     false,
		Status:       WeightedPayoutHoldTargetStatusRequested,
	}
}

// WeightedPayoutHoldTargetRule is a rule a weighted payout hold target must pass. Check returns its problems,
// or none.
type WeightedPayoutHoldTargetRule interface {
	Check(item *WeightedPayoutHoldTarget) []string
}

type WeightedPayoutHoldTargetCodePrefixRule struct {
	Prefix string
}

var _ WeightedPayoutHoldTargetRule = (*WeightedPayoutHoldTargetCodePrefixRule)(nil)

func (w *WeightedPayoutHoldTargetCodePrefixRule) Check(item *WeightedPayoutHoldTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedPayoutHoldTargetAllowedTitleRule struct {
	Allowed []string
}

var _ WeightedPayoutHoldTargetRule = (*WeightedPayoutHoldTargetAllowedTitleRule)(nil)

func (w *WeightedPayoutHoldTargetAllowedTitleRule) Check(item *WeightedPayoutHoldTarget) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is too long", item.Title)}
	}
	return []string{}
}

type WeightedPayoutHoldTargetRequiredCodeRule struct {
	Message string
}

var _ WeightedPayoutHoldTargetRule = (*WeightedPayoutHoldTargetRequiredCodeRule)(nil)

func (w *WeightedPayoutHoldTargetRequiredCodeRule) Check(item *WeightedPayoutHoldTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedPayoutHoldTargetTitleLengthRule struct {
	MaxLength int
}

var _ WeightedPayoutHoldTargetRule = (*WeightedPayoutHoldTargetTitleLengthRule)(nil)

func (w *WeightedPayoutHoldTargetTitleLengthRule) Check(item *WeightedPayoutHoldTarget) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedPayoutHoldTargetValidator runs every rule of a weighted payout hold target.
type WeightedPayoutHoldTargetValidator struct {
	Rules []WeightedPayoutHoldTargetRule
}

func (w *WeightedPayoutHoldTargetValidator) Validate(item *WeightedPayoutHoldTarget) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedPayoutHoldTargetValidator) RequireValid(item *WeightedPayoutHoldTarget) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedPayoutHoldTargetValidator) ValidateAll(items []*WeightedPayoutHoldTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedPayoutHoldTargetValidator() *WeightedPayoutHoldTargetValidator {
	return &WeightedPayoutHoldTargetValidator{
		Rules: []WeightedPayoutHoldTargetRule{
			&WeightedPayoutHoldTargetCodePrefixRule{Prefix: "Q"},
			&WeightedPayoutHoldTargetAllowedTitleRule{Allowed: []string{"capped", "batched", "adaptive"}},
			&WeightedPayoutHoldTargetRequiredCodeRule{Message: "weighted payout hold target needs this field"},
			&WeightedPayoutHoldTargetTitleLengthRule{MaxLength: 1000},
		},
	}
}

// WeightedPayoutHoldTargetStore keeps weighted payout hold targets by code.
type WeightedPayoutHoldTargetStore interface {
	Find(code string) (*WeightedPayoutHoldTarget, bool)
	Save(item *WeightedPayoutHoldTarget)
	Remove(code string) bool
	List() []*WeightedPayoutHoldTarget
}

// MemoryWeightedPayoutHoldTargetStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPayoutHoldTargetStore struct {
	Items map[string]*WeightedPayoutHoldTarget
	Order []string
}

var _ WeightedPayoutHoldTargetStore = (*MemoryWeightedPayoutHoldTargetStore)(nil)

func (m *MemoryWeightedPayoutHoldTargetStore) Find(code string) (*WeightedPayoutHoldTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPayoutHoldTargetStore) Save(item *WeightedPayoutHoldTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPayoutHoldTargetStore) Remove(code string) bool {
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

func (m *MemoryWeightedPayoutHoldTargetStore) List() []*WeightedPayoutHoldTarget {
	out := []*WeightedPayoutHoldTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPayoutHoldTargetStore() WeightedPayoutHoldTargetStore {
	return &MemoryWeightedPayoutHoldTargetStore{
		Items: map[string]*WeightedPayoutHoldTarget{},
		Order: []string{},
	}
}

// CachedWeightedPayoutHoldTargetStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPayoutHoldTargetStore struct {
	Inner  WeightedPayoutHoldTargetStore
	Cache  *cache.TTLCache[*WeightedPayoutHoldTarget]
	Hits   int
	Misses int
}

var _ WeightedPayoutHoldTargetStore = (*CachedWeightedPayoutHoldTargetStore)(nil)

func (c *CachedWeightedPayoutHoldTargetStore) Find(code string) (*WeightedPayoutHoldTarget, bool) {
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

func (c *CachedWeightedPayoutHoldTargetStore) Save(item *WeightedPayoutHoldTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPayoutHoldTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPayoutHoldTargetStore) List() []*WeightedPayoutHoldTarget {
	return c.Inner.List()
}

func NewCachedWeightedPayoutHoldTargetStore(inner WeightedPayoutHoldTargetStore, ttl int, clockValue clock.Clock) WeightedPayoutHoldTargetStore {
	return &CachedWeightedPayoutHoldTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPayoutHoldTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPayoutHoldTargetQuery selects weighted payout hold targets. Empty fields match all.
type WeightedPayoutHoldTargetQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (w *WeightedPayoutHoldTargetQuery) Matches(item *WeightedPayoutHoldTarget) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.Revision < w.MinRevision {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPayoutHoldTargetQuery) Apply(items []*WeightedPayoutHoldTarget) []*WeightedPayoutHoldTarget {
	matched := collections.Filter(items, func(candidate *WeightedPayoutHoldTarget) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPayoutHoldTargets(store WeightedPayoutHoldTargetStore, query *WeightedPayoutHoldTargetQuery) []*WeightedPayoutHoldTarget {
	return query.Apply(store.List())
}

// WeightedPayoutHoldTargetWorkflow moves weighted payout hold targets through their life cycle and keeps a
// journal of what it did.
type WeightedPayoutHoldTargetWorkflow struct {
	Store     WeightedPayoutHoldTargetStore
	Validator *WeightedPayoutHoldTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedPayoutHoldTargetWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedPayoutHoldTargetWorkflow) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted payout hold target %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedPayoutHoldTargetStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WeightedPayoutHoldTargetWorkflow) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted payout hold target %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedPayoutHoldTargetStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WeightedPayoutHoldTargetWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedPayoutHoldTargetWorkflow(store WeightedPayoutHoldTargetStore, clockValue clock.Clock) *WeightedPayoutHoldTargetWorkflow {
	return &WeightedPayoutHoldTargetWorkflow{
		Store:     store,
		Validator: DefaultWeightedPayoutHoldTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeWeightedPayoutHoldTargetCode puts a weighted payout hold target code in its canonical WPHT- form.
func NormalizeWeightedPayoutHoldTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WPHT-") {
		return clean
	}
	return fmt.Sprintf("WPHT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// WeightedPayoutHoldTargetBudgetFit counts how many amounts fit in a budget of 39198.0, in order.
func WeightedPayoutHoldTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39198.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyWeightedPayoutHoldTarget names the band a weighted payout hold target score falls in.
func ClassifyWeightedPayoutHoldTarget(score float64) string {
	if score < 58.7 {
		return "ok"
	}
	if score < 88.6 {
		return "minimal"
	}
	if score < 90.7 {
		return "medium"
	}
	return "high"
}

func WeightedPayoutHoldTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
