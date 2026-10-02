package plan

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

// ReconciliationLedgerStatus where a reconciliation ledger is in its life cycle.
type ReconciliationLedgerStatus string

const (
	ReconciliationLedgerStatusDraft     ReconciliationLedgerStatus = "draft"
	ReconciliationLedgerStatusPending   ReconciliationLedgerStatus = "pending"
	ReconciliationLedgerStatusActive    ReconciliationLedgerStatus = "active"
	ReconciliationLedgerStatusSuspended ReconciliationLedgerStatus = "suspended"
	ReconciliationLedgerStatusClosed    ReconciliationLedgerStatus = "closed"
)

// ReconciliationLedger is one reconciliation ledger, with what the planners need to act on it.
type ReconciliationLedger struct {
	Code      string
	Name      string
	PromoCode string
	StartsAt  int
	Score     float64
	Status    ReconciliationLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationLedger) IsTerminal() bool {
	switch r.Status {
	case ReconciliationLedgerStatusClosed:
		return true
	}
	return false
}

func (r *ReconciliationLedger) CanMoveTo(next ReconciliationLedgerStatus) bool {
	switch r.Status {
	case ReconciliationLedgerStatusDraft:
		switch next {
		case ReconciliationLedgerStatusClosed:
			return true
		}
		return false
	case ReconciliationLedgerStatusPending:
		switch next {
		case ReconciliationLedgerStatusClosed:
			return true
		}
		return false
	case ReconciliationLedgerStatusActive:
		switch next {
		case ReconciliationLedgerStatusClosed:
			return true
		}
		return false
	case ReconciliationLedgerStatusSuspended:
		return next == ReconciliationLedgerStatusClosed
	}
	return false
}

func (r *ReconciliationLedger) MoveTo(next ReconciliationLedgerStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation ledger %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationLedger) Label() string {
	return fmt.Sprintf("%v %v", "reconciliation ledger", r.Code)
}

func (r *ReconciliationLedger) ProjectedValue() float64 {
	return math.Round((float64(r.StartsAt)+r.Score)*100) / 100
}

func (r *ReconciliationLedger) Copy() *ReconciliationLedger {
	return &ReconciliationLedger{
		Code:      r.Code,
		Name:      r.Name,
		PromoCode: r.PromoCode,
		StartsAt:  r.StartsAt,
		Score:     r.Score,
		Status:    r.Status,
	}
}

func (r *ReconciliationLedger) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationLedger starts a reconciliation ledger in status draft.
func NewReconciliationLedger(code string, name string) *ReconciliationLedger {
	return &ReconciliationLedger{
		Code:      code,
		Name:      name,
		PromoCode: "",
		StartsAt:  0,
		Score:     0.0,
		Status:    ReconciliationLedgerStatusDraft,
	}
}

// ReconciliationLedgerRule is a rule a reconciliation ledger must pass. Check returns its problems, or none.
type ReconciliationLedgerRule interface {
	Check(item *ReconciliationLedger) []string
}

type ReconciliationLedgerPromoCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationLedgerRule = (*ReconciliationLedgerPromoCodeLengthRule)(nil)

func (r *ReconciliationLedgerPromoCodeLengthRule) Check(item *ReconciliationLedger) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationLedgerRequiredPromoCodeRule struct {
	Message string
}

var _ ReconciliationLedgerRule = (*ReconciliationLedgerRequiredPromoCodeRule)(nil)

func (r *ReconciliationLedgerRequiredPromoCodeRule) Check(item *ReconciliationLedger) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationLedgerRequiredCodeRule struct {
	Message string
}

var _ ReconciliationLedgerRule = (*ReconciliationLedgerRequiredCodeRule)(nil)

func (r *ReconciliationLedgerRequiredCodeRule) Check(item *ReconciliationLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationLedgerNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationLedgerRule = (*ReconciliationLedgerNameLengthRule)(nil)

func (r *ReconciliationLedgerNameLengthRule) Check(item *ReconciliationLedger) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// ReconciliationLedgerValidator runs every rule of a reconciliation ledger.
type ReconciliationLedgerValidator struct {
	Rules []ReconciliationLedgerRule
}

func (r *ReconciliationLedgerValidator) Validate(item *ReconciliationLedger) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationLedgerValidator) RequireValid(item *ReconciliationLedger) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationLedgerValidator) ValidateAll(items []*ReconciliationLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationLedgerValidator() *ReconciliationLedgerValidator {
	return &ReconciliationLedgerValidator{
		Rules: []ReconciliationLedgerRule{
			&ReconciliationLedgerPromoCodeLengthRule{MaxLength: 86400},
			&ReconciliationLedgerRequiredPromoCodeRule{Message: "reconciliation ledger needs this field"},
			&ReconciliationLedgerRequiredCodeRule{Message: "reconciliation ledger needs this field"},
			&ReconciliationLedgerNameLengthRule{MaxLength: 120},
		},
	}
}

// ReconciliationLedgerStore keeps reconciliation ledgers by code.
type ReconciliationLedgerStore interface {
	Find(code string) (*ReconciliationLedger, bool)
	Save(item *ReconciliationLedger)
	Remove(code string) bool
	List() []*ReconciliationLedger
}

// MemoryReconciliationLedgerStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationLedgerStore struct {
	Items map[string]*ReconciliationLedger
	Order []string
}

var _ ReconciliationLedgerStore = (*MemoryReconciliationLedgerStore)(nil)

func (m *MemoryReconciliationLedgerStore) Find(code string) (*ReconciliationLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationLedgerStore) Save(item *ReconciliationLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationLedgerStore) Remove(code string) bool {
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

func (m *MemoryReconciliationLedgerStore) List() []*ReconciliationLedger {
	out := []*ReconciliationLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationLedgerStore() ReconciliationLedgerStore {
	return &MemoryReconciliationLedgerStore{Items: map[string]*ReconciliationLedger{}, Order: []string{}}
}

// CachedReconciliationLedgerStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationLedgerStore struct {
	Inner  ReconciliationLedgerStore
	Cache  *cache.TTLCache[*ReconciliationLedger]
	Hits   int
	Misses int
}

var _ ReconciliationLedgerStore = (*CachedReconciliationLedgerStore)(nil)

func (c *CachedReconciliationLedgerStore) Find(code string) (*ReconciliationLedger, bool) {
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

func (c *CachedReconciliationLedgerStore) Save(item *ReconciliationLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationLedgerStore) List() []*ReconciliationLedger {
	return c.Inner.List()
}

func NewCachedReconciliationLedgerStore(inner ReconciliationLedgerStore, ttl int, clockValue clock.Clock) ReconciliationLedgerStore {
	return &CachedReconciliationLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationLedger](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationLedgerQuery selects reconciliation ledgers. Empty fields match all.
type ReconciliationLedgerQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (r *ReconciliationLedgerQuery) Matches(item *ReconciliationLedger) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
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

func (r *ReconciliationLedgerQuery) Apply(items []*ReconciliationLedger) []*ReconciliationLedger {
	matched := collections.Filter(items, func(candidate *ReconciliationLedger) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationLedgers(store ReconciliationLedgerStore, query *ReconciliationLedgerQuery) []*ReconciliationLedger {
	return query.Apply(store.List())
}

// ReconciliationLedgerView how screens and exports show a reconciliation ledger.
type ReconciliationLedgerView struct {
	CodeText     string
	Name         string
	PromoCode    string
	StartsAtText string
	Score        string
	StatusLabel  string
}

func ToReconciliationLedgerView(item *ReconciliationLedger) *ReconciliationLedgerView {
	return &ReconciliationLedgerView{
		CodeText:     item.Code,
		Name:         item.Name,
		PromoCode:    text.Truncate(item.PromoCode, 80),
		StartsAtText: strconv.Itoa(item.StartsAt),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationLedgerViews(items []*ReconciliationLedger) []*ReconciliationLedgerView {
	views := []*ReconciliationLedgerView{}
	for _, item := range items {
		views = append(views, ToReconciliationLedgerView(item))
	}
	return views
}

func SumReconciliationLedgerView(view *ReconciliationLedgerView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedStartsAt) + parsedScore, nil
}

// ReconciliationLedgerDesk moves reconciliation ledgers through their life cycle and keeps a journal of what
// it did.
type ReconciliationLedgerDesk struct {
	Store     ReconciliationLedgerStore
	Validator *ReconciliationLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *ReconciliationLedgerDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationLedgerDesk) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation ledger %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationLedgerStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *ReconciliationLedgerDesk) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation ledger %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationLedgerStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *ReconciliationLedgerDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewReconciliationLedgerDesk(store ReconciliationLedgerStore, clockValue clock.Clock) *ReconciliationLedgerDesk {
	return &ReconciliationLedgerDesk{
		Store:     store,
		Validator: DefaultReconciliationLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyReconciliationLedger names the band a reconciliation ledger score falls in.
func ClassifyReconciliationLedger(score float64) string {
	if score < 53.9 {
		return "elevated"
	}
	if score < 62.6 {
		return "minimal"
	}
	if score < 89.7 {
		return "high"
	}
	return "medium"
}

func ReconciliationLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
