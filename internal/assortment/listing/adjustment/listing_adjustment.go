// Package adjustment holds the listing adjustment records of assortment's listing work, and the rules,
// stores, and calculations around them.
package adjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingAdjustmentStatus where a listing adjustment is in its life cycle.
type ListingAdjustmentStatus string

const (
	ListingAdjustmentStatusIdle     ListingAdjustmentStatus = "idle"
	ListingAdjustmentStatusWarming  ListingAdjustmentStatus = "warming"
	ListingAdjustmentStatusReady    ListingAdjustmentStatus = "ready"
	ListingAdjustmentStatusDraining ListingAdjustmentStatus = "draining"
	ListingAdjustmentStatusStopped  ListingAdjustmentStatus = "stopped"
)

// ListingAdjustment is a listing adjustment. Its code is unique within a tenant.
type ListingAdjustment struct {
	Code      string
	Title     string
	Attempts  int
	Rate      float64
	CreatedAt int
	StoreID   string
	UpdatedAt int
	Active    bool
	Status    ListingAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingAdjustment) IsTerminal() bool {
	switch l.Status {
	case ListingAdjustmentStatusStopped:
		return true
	}
	return false
}

func (l *ListingAdjustment) CanMoveTo(next ListingAdjustmentStatus) bool {
	switch l.Status {
	case ListingAdjustmentStatusIdle:
		return next == ListingAdjustmentStatusDraining
	case ListingAdjustmentStatusWarming:
		return next == ListingAdjustmentStatusReady || next == ListingAdjustmentStatusStopped
	case ListingAdjustmentStatusReady:
		switch next {
		case ListingAdjustmentStatusDraining:
			return true
		}
		return false
	case ListingAdjustmentStatusDraining:
		switch next {
		case ListingAdjustmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *ListingAdjustment) MoveTo(next ListingAdjustmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing adjustment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingAdjustment) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *ListingAdjustment) WeightedTotal() float64 {
	return math.Round(float64(l.CreatedAt)*float64(l.UpdatedAt)*100) / 100
}

func (l *ListingAdjustment) Copy() *ListingAdjustment {
	return &ListingAdjustment{
		Code:      l.Code,
		Title:     l.Title,
		Attempts:  l.Attempts,
		Rate:      l.Rate,
		CreatedAt: l.CreatedAt,
		StoreID:   l.StoreID,
		UpdatedAt: l.UpdatedAt,
		Active:    l.Active,
		Status:    l.Status,
	}
}

func (l *ListingAdjustment) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingAdjustment starts a listing adjustment in status idle.
func NewListingAdjustment(code string, title string) *ListingAdjustment {
	return &ListingAdjustment{
		Code:      code,
		Title:     title,
		Attempts:  0,
		Rate:      0.0,
		CreatedAt: 0,
		StoreID:   "",
		UpdatedAt: 0,
		Active:    false,
		Status:    ListingAdjustmentStatusIdle,
	}
}

// ListingAdjustmentRule is a rule a listing adjustment must pass. Check returns its problems, or none.
type ListingAdjustmentRule interface {
	Check(item *ListingAdjustment) []string
}

type ListingAdjustmentStoreIDLengthRule struct {
	MaxLength int
}

var _ ListingAdjustmentRule = (*ListingAdjustmentStoreIDLengthRule)(nil)

func (l *ListingAdjustmentStoreIDLengthRule) Check(item *ListingAdjustment) []string {
	size := len(item.StoreID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingAdjustmentActiveGuardRule struct {
	Limit int
}

var _ ListingAdjustmentRule = (*ListingAdjustmentActiveGuardRule)(nil)

func (l *ListingAdjustmentActiveGuardRule) Check(item *ListingAdjustment) []string {
	if item.Active && item.Attempts > l.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while active", item.Attempts, l.Limit)}
	}
	return []string{}
}

type ListingAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ ListingAdjustmentRule = (*ListingAdjustmentTitleLengthRule)(nil)

func (l *ListingAdjustmentTitleLengthRule) Check(item *ListingAdjustment) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingAdjustmentValidator runs every rule of a listing adjustment.
type ListingAdjustmentValidator struct {
	Rules []ListingAdjustmentRule
}

func (l *ListingAdjustmentValidator) Validate(item *ListingAdjustment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingAdjustmentValidator) RequireValid(item *ListingAdjustment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingAdjustmentValidator) ValidateAll(items []*ListingAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingAdjustmentValidator() *ListingAdjustmentValidator {
	return &ListingAdjustmentValidator{
		Rules: []ListingAdjustmentRule{
			&ListingAdjustmentStoreIDLengthRule{MaxLength: 80},
			&ListingAdjustmentActiveGuardRule{Limit: 64},
			&ListingAdjustmentTitleLengthRule{MaxLength: 16},
		},
	}
}

// ListingAdjustmentStore keeps listing adjustments by code.
type ListingAdjustmentStore interface {
	Find(code string) (*ListingAdjustment, bool)
	Save(item *ListingAdjustment)
	Remove(code string) bool
	List() []*ListingAdjustment
}

// MemoryListingAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryListingAdjustmentStore struct {
	Items map[string]*ListingAdjustment
	Order []string
}

var _ ListingAdjustmentStore = (*MemoryListingAdjustmentStore)(nil)

func (m *MemoryListingAdjustmentStore) Find(code string) (*ListingAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingAdjustmentStore) Save(item *ListingAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryListingAdjustmentStore) List() []*ListingAdjustment {
	out := []*ListingAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingAdjustmentStore() ListingAdjustmentStore {
	return &MemoryListingAdjustmentStore{Items: map[string]*ListingAdjustment{}, Order: []string{}}
}

// CachedListingAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedListingAdjustmentStore struct {
	Inner  ListingAdjustmentStore
	Cache  *cache.TTLCache[*ListingAdjustment]
	Hits   int
	Misses int
}

var _ ListingAdjustmentStore = (*CachedListingAdjustmentStore)(nil)

func (c *CachedListingAdjustmentStore) Find(code string) (*ListingAdjustment, bool) {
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

func (c *CachedListingAdjustmentStore) Save(item *ListingAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingAdjustmentStore) List() []*ListingAdjustment {
	return c.Inner.List()
}

func NewCachedListingAdjustmentStore(inner ListingAdjustmentStore, ttl int, clockValue clock.Clock) ListingAdjustmentStore {
	return &CachedListingAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingAdjustmentQuery selects listing adjustments. Empty fields match all.
type ListingAdjustmentQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (l *ListingAdjustmentQuery) Matches(item *ListingAdjustment) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Rate < l.MinRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingAdjustmentQuery) Apply(items []*ListingAdjustment) []*ListingAdjustment {
	matched := collections.Filter(items, func(candidate *ListingAdjustment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingAdjustments(store ListingAdjustmentStore, query *ListingAdjustmentQuery) []*ListingAdjustment {
	return query.Apply(store.List())
}

// ListingAdjustmentView how screens and exports show a listing adjustment.
type ListingAdjustmentView struct {
	Code        string
	TitleText   string
	Attempts    string
	Rate        string
	CreatedAt   string
	StoreID     string
	UpdatedAt   string
	ActiveText  string
	StatusLabel string
}

func ToListingAdjustmentView(item *ListingAdjustment) *ListingAdjustmentView {
	return &ListingAdjustmentView{
		Code:        item.Code,
		TitleText:   item.Title,
		Attempts:    strconv.Itoa(item.Attempts),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		StoreID:     text.Truncate(item.StoreID, 120),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingAdjustmentViews(items []*ListingAdjustment) []*ListingAdjustmentView {
	views := []*ListingAdjustmentView{}
	for _, item := range items {
		views = append(views, ToListingAdjustmentView(item))
	}
	return views
}

func SumListingAdjustmentView(view *ListingAdjustmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedAttempts) + parsedRate + float64(parsedCreatedAt), nil
}

// ListingAdjustmentCoordinator moves listing adjustments through their life cycle and keeps a journal of what
// it did.
type ListingAdjustmentCoordinator struct {
	Store     ListingAdjustmentStore
	Validator *ListingAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingAdjustmentCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingAdjustmentCoordinator) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing adjustment %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingAdjustmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *ListingAdjustmentCoordinator) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing adjustment %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingAdjustmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *ListingAdjustmentCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewListingAdjustmentCoordinator(store ListingAdjustmentStore, clockValue clock.Clock) *ListingAdjustmentCoordinator {
	return &ListingAdjustmentCoordinator{
		Store:     store,
		Validator: DefaultListingAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ListingAdjustmentBudgetFit counts how many amounts fit in a budget of 50568.0, in order.
func ListingAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50568.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ListingAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
