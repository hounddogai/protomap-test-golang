// Package rollup holds the wishlist rollup records of clienteling's wishlist work, and the rules, stores, and
// calculations around them.
package rollup

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistRollupStatus where a wishlist rollup is in its life cycle.
type WishlistRollupStatus string

const (
	WishlistRollupStatusPlanned    WishlistRollupStatus = "planned"
	WishlistRollupStatusScheduled  WishlistRollupStatus = "scheduled"
	WishlistRollupStatusInProgress WishlistRollupStatus = "in_progress"
	WishlistRollupStatusCompleted  WishlistRollupStatus = "completed"
	WishlistRollupStatusCancelled  WishlistRollupStatus = "cancelled"
)

// WishlistRollup is a wishlist rollup. Its code is unique within a tenant.
type WishlistRollup struct {
	Code         string
	Title        string
	Phone        string
	LeadTimeDays int
	BasketSize   int
	Pinned       bool
	SKU          string
	DiscountRate float64
	StoreID      string
	Amount       float64
	Status       WishlistRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistRollup) IsTerminal() bool {
	switch w.Status {
	case WishlistRollupStatusCancelled:
		return true
	}
	return false
}

func (w *WishlistRollup) CanMoveTo(next WishlistRollupStatus) bool {
	switch w.Status {
	case WishlistRollupStatusPlanned:
		switch next {
		case WishlistRollupStatusInProgress, WishlistRollupStatusCancelled:
			return true
		}
		return false
	case WishlistRollupStatusScheduled:
		return next == WishlistRollupStatusInProgress || next == WishlistRollupStatusCancelled
	case WishlistRollupStatusInProgress:
		switch next {
		case WishlistRollupStatusCompleted, WishlistRollupStatusCancelled:
			return true
		}
		return false
	case WishlistRollupStatusCompleted:
		switch next {
		case WishlistRollupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistRollup) MoveTo(next WishlistRollupStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist rollup %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistRollup) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Title)
}

func (w *WishlistRollup) AdjustedValue() float64 {
	return math.Round((w.Amount-float64(w.LeadTimeDays))*100) / 100
}

func (w *WishlistRollup) Copy() *WishlistRollup {
	return &WishlistRollup{
		Code:         w.Code,
		Title:        w.Title,
		Phone:        w.Phone,
		LeadTimeDays: w.LeadTimeDays,
		BasketSize:   w.BasketSize,
		Pinned:       w.Pinned,
		SKU:          w.SKU,
		DiscountRate: w.DiscountRate,
		StoreID:      w.StoreID,
		Amount:       w.Amount,
		Status:       w.Status,
	}
}

func (w *WishlistRollup) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWishlistRollup starts a wishlist rollup in status planned.
func NewWishlistRollup(code string, title string) *WishlistRollup {
	return &WishlistRollup{
		Code:         code,
		Title:        title,
		Phone:        "",
		LeadTimeDays: 0,
		BasketSize:   0,
		Pinned:       false,
		SKU:          "",
		DiscountRate: 0.0,
		StoreID:      "",
		Amount:       0.0,
		Status:       WishlistRollupStatusPlanned,
	}
}

// WishlistRollupRule is a rule a wishlist rollup must pass. Check returns its problems, or none.
type WishlistRollupRule interface {
	Check(item *WishlistRollup) []string
}

type WishlistRollupRequiredCodeRule struct {
	Message string
}

var _ WishlistRollupRule = (*WishlistRollupRequiredCodeRule)(nil)

func (w *WishlistRollupRequiredCodeRule) Check(item *WishlistRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistRollupPhoneLengthRule struct {
	MaxLength int
}

var _ WishlistRollupRule = (*WishlistRollupPhoneLengthRule)(nil)

func (w *WishlistRollupPhoneLengthRule) Check(item *WishlistRollup) []string {
	size := len(item.Phone)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistRollupLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ WishlistRollupRule = (*WishlistRollupLeadTimeDaysRangeRule)(nil)

func (w *WishlistRollupLeadTimeDaysRangeRule) Check(item *WishlistRollup) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistRollupPinnedGuardRule struct {
	Limit int
}

var _ WishlistRollupRule = (*WishlistRollupPinnedGuardRule)(nil)

func (w *WishlistRollupPinnedGuardRule) Check(item *WishlistRollup) []string {
	if item.Pinned && item.LeadTimeDays > w.Limit {
		return []string{fmt.Sprintf("lead time days %v exceeds %v while pinned", item.LeadTimeDays, w.Limit)}
	}
	return []string{}
}

type WishlistRollupTitleLengthRule struct {
	MaxLength int
}

var _ WishlistRollupRule = (*WishlistRollupTitleLengthRule)(nil)

func (w *WishlistRollupTitleLengthRule) Check(item *WishlistRollup) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistRollupValidator runs every rule of a wishlist rollup.
type WishlistRollupValidator struct {
	Rules []WishlistRollupRule
}

func (w *WishlistRollupValidator) Validate(item *WishlistRollup) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WishlistRollupValidator) RequireValid(item *WishlistRollup) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistRollupValidator) ValidateAll(items []*WishlistRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistRollupValidator() *WishlistRollupValidator {
	return &WishlistRollupValidator{
		Rules: []WishlistRollupRule{
			&WishlistRollupRequiredCodeRule{Message: "wishlist rollup needs a value"},
			&WishlistRollupPhoneLengthRule{MaxLength: 64},
			&WishlistRollupLeadTimeDaysRangeRule{Min: 32, Max: 1000},
			&WishlistRollupPinnedGuardRule{Limit: 32},
			&WishlistRollupTitleLengthRule{MaxLength: 80},
		},
	}
}

// WishlistRollupStore keeps wishlist rollups by code.
type WishlistRollupStore interface {
	Find(code string) (*WishlistRollup, bool)
	Save(item *WishlistRollup)
	Remove(code string) bool
	List() []*WishlistRollup
}

// MemoryWishlistRollupStore keeps records in memory, in the order they were first saved.
type MemoryWishlistRollupStore struct {
	Items map[string]*WishlistRollup
	Order []string
}

var _ WishlistRollupStore = (*MemoryWishlistRollupStore)(nil)

func (m *MemoryWishlistRollupStore) Find(code string) (*WishlistRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistRollupStore) Save(item *WishlistRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistRollupStore) Remove(code string) bool {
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

func (m *MemoryWishlistRollupStore) List() []*WishlistRollup {
	out := []*WishlistRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistRollupStore() WishlistRollupStore {
	return &MemoryWishlistRollupStore{Items: map[string]*WishlistRollup{}, Order: []string{}}
}

// CachedWishlistRollupStore serves reads from a short-lived cache in front of another store.
type CachedWishlistRollupStore struct {
	Inner  WishlistRollupStore
	Cache  *cache.TTLCache[*WishlistRollup]
	Hits   int
	Misses int
}

var _ WishlistRollupStore = (*CachedWishlistRollupStore)(nil)

func (c *CachedWishlistRollupStore) Find(code string) (*WishlistRollup, bool) {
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

func (c *CachedWishlistRollupStore) Save(item *WishlistRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistRollupStore) List() []*WishlistRollup {
	return c.Inner.List()
}

func NewCachedWishlistRollupStore(inner WishlistRollupStore, ttl int, clockValue clock.Clock) WishlistRollupStore {
	return &CachedWishlistRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistRollupQuery selects wishlist rollups. Empty fields match all.
type WishlistRollupQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (w *WishlistRollupQuery) Matches(item *WishlistRollup) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.LeadTimeDays < w.MinLeadTimeDays {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistRollupQuery) Apply(items []*WishlistRollup) []*WishlistRollup {
	matched := collections.Filter(items, func(candidate *WishlistRollup) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistRollups(store WishlistRollupStore, query *WishlistRollupQuery) []*WishlistRollup {
	return query.Apply(store.List())
}

// WishlistRollupView how screens and exports show a wishlist rollup.
type WishlistRollupView struct {
	CodeText         string
	Title            string
	Phone            string
	LeadTimeDaysText string
	BasketSize       string
	PinnedText       string
	SKU              string
	DiscountRate     string
	StoreID          string
	Amount           string
	StatusLabel      string
}

func ToWishlistRollupView(item *WishlistRollup) *WishlistRollupView {
	return &WishlistRollupView{
		CodeText:         item.Code,
		Title:            text.Truncate(item.Title, 120),
		Phone:            item.Phone,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		BasketSize:       strconv.Itoa(item.BasketSize),
		PinnedText:       fmt.Sprintf("%v", item.Pinned),
		SKU:              item.SKU,
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StoreID:          item.StoreID,
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistRollupViews(items []*WishlistRollup) []*WishlistRollupView {
	views := []*WishlistRollupView{}
	for _, item := range items {
		views = append(views, ToWishlistRollupView(item))
	}
	return views
}

func SumWishlistRollupView(view *WishlistRollupView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedBasketSize) + parsedDiscountRate, nil
}

// WishlistRollupWorkflow moves wishlist rollups through their life cycle and keeps a journal of what it did.
type WishlistRollupWorkflow struct {
	Store     WishlistRollupStore
	Validator *WishlistRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WishlistRollupWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistRollupWorkflow) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist rollup %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistRollupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (w *WishlistRollupWorkflow) Retire(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist rollup %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistRollupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (w *WishlistRollupWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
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

func NewWishlistRollupWorkflow(store WishlistRollupStore, clockValue clock.Clock) *WishlistRollupWorkflow {
	return &WishlistRollupWorkflow{
		Store:     store,
		Validator: DefaultWishlistRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// WishlistRollupBudgetFit counts how many amounts fit in a budget of 16061.0, in order.
func WishlistRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16061.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeWishlistRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func WishlistRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
