// Package item holds the order proposal item records of replenishment's order proposal work, and the rules,
// stores, and calculations around them.
package item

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

// OrderProposalItemStatus where a order proposal item is in its life cycle.
type OrderProposalItemStatus string

const (
	OrderProposalItemStatusDraft     OrderProposalItemStatus = "draft"
	OrderProposalItemStatusPending   OrderProposalItemStatus = "pending"
	OrderProposalItemStatusActive    OrderProposalItemStatus = "active"
	OrderProposalItemStatusSuspended OrderProposalItemStatus = "suspended"
	OrderProposalItemStatusClosed    OrderProposalItemStatus = "closed"
)

// OrderProposalItem is a order proposal item as the order proposal team keeps it.
type OrderProposalItem struct {
	Code       string
	Name       string
	TaxCode    string
	Budget     float64
	Priority   int
	Phone      string
	WindowDays int
	Maximum    float64
	Status     OrderProposalItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalItem) IsTerminal() bool {
	switch o.Status {
	case OrderProposalItemStatusClosed:
		return true
	}
	return false
}

func (o *OrderProposalItem) CanMoveTo(next OrderProposalItemStatus) bool {
	switch o.Status {
	case OrderProposalItemStatusDraft:
		switch next {
		case OrderProposalItemStatusPending, OrderProposalItemStatusSuspended:
			return true
		}
		return false
	case OrderProposalItemStatusPending:
		return next == OrderProposalItemStatusClosed
	case OrderProposalItemStatusActive:
		switch next {
		case OrderProposalItemStatusSuspended:
			return true
		}
		return false
	case OrderProposalItemStatusSuspended:
		switch next {
		case OrderProposalItemStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalItem) MoveTo(next OrderProposalItemStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal item %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalItem) Label() string {
	return fmt.Sprintf("%v %v", "order proposal item", o.Code)
}

func (o *OrderProposalItem) NetVolume() float64 {
	return math.Round((float64(o.WindowDays)+o.Budget)*100) / 100
}

func (o *OrderProposalItem) Copy() *OrderProposalItem {
	return &OrderProposalItem{
		Code:       o.Code,
		Name:       o.Name,
		TaxCode:    o.TaxCode,
		Budget:     o.Budget,
		Priority:   o.Priority,
		Phone:      o.Phone,
		WindowDays: o.WindowDays,
		Maximum:    o.Maximum,
		Status:     o.Status,
	}
}

func (o *OrderProposalItem) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOrderProposalItem starts a order proposal item in status draft.
func NewOrderProposalItem(code string, name string) *OrderProposalItem {
	return &OrderProposalItem{
		Code:       code,
		Name:       name,
		TaxCode:    "",
		Budget:     0.0,
		Priority:   0,
		Phone:      "",
		WindowDays: 0,
		Maximum:    0.0,
		Status:     OrderProposalItemStatusDraft,
	}
}

// OrderProposalItemRule is a rule a order proposal item must pass. Check returns its problems, or none.
type OrderProposalItemRule interface {
	Check(itemValue *OrderProposalItem) []string
}

type OrderProposalItemTaxCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalItemRule = (*OrderProposalItemTaxCodeLengthRule)(nil)

func (o *OrderProposalItemTaxCodeLengthRule) Check(itemValue *OrderProposalItem) []string {
	size := len(itemValue.TaxCode)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalItemPriorityRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalItemRule = (*OrderProposalItemPriorityRangeRule)(nil)

func (o *OrderProposalItemPriorityRangeRule) Check(itemValue *OrderProposalItem) []string {
	value := itemValue.Priority
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalItemRequiredCodeRule struct {
	Message string
}

var _ OrderProposalItemRule = (*OrderProposalItemRequiredCodeRule)(nil)

func (o *OrderProposalItemRequiredCodeRule) Check(itemValue *OrderProposalItem) []string {
	if strings.TrimSpace(itemValue.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalItemRequiredPhoneRule struct {
	Message string
}

var _ OrderProposalItemRule = (*OrderProposalItemRequiredPhoneRule)(nil)

func (o *OrderProposalItemRequiredPhoneRule) Check(itemValue *OrderProposalItem) []string {
	if strings.TrimSpace(itemValue.Phone) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalItemValidator runs every rule of a order proposal item.
type OrderProposalItemValidator struct {
	Rules []OrderProposalItemRule
}

func (o *OrderProposalItemValidator) Validate(itemValue *OrderProposalItem) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		found := rule.Check(itemValue)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", itemValue.Code, problem))
		}
	}
	return problems
}

func (o *OrderProposalItemValidator) RequireValid(itemValue *OrderProposalItem) error {
	problems := o.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalItemValidator) ValidateAll(items []*OrderProposalItem) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := o.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalItemValidator() *OrderProposalItemValidator {
	return &OrderProposalItemValidator{
		Rules: []OrderProposalItemRule{
			&OrderProposalItemTaxCodeLengthRule{MaxLength: 32},
			&OrderProposalItemPriorityRangeRule{Min: 120, Max: 86400},
			&OrderProposalItemRequiredCodeRule{Message: "order proposal item needs this field"},
			&OrderProposalItemRequiredPhoneRule{Message: "order proposal item needs a value"},
		},
	}
}

// OrderProposalItemStore keeps order proposal items by code.
type OrderProposalItemStore interface {
	Find(code string) (*OrderProposalItem, bool)
	Save(itemValue *OrderProposalItem)
	Remove(code string) bool
	List() []*OrderProposalItem
}

// MemoryOrderProposalItemStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalItemStore struct {
	Items map[string]*OrderProposalItem
	Order []string
}

var _ OrderProposalItemStore = (*MemoryOrderProposalItemStore)(nil)

func (m *MemoryOrderProposalItemStore) Find(code string) (*OrderProposalItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalItemStore) Save(itemValue *OrderProposalItem) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryOrderProposalItemStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalItemStore) List() []*OrderProposalItem {
	out := []*OrderProposalItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalItemStore() OrderProposalItemStore {
	return &MemoryOrderProposalItemStore{Items: map[string]*OrderProposalItem{}, Order: []string{}}
}

// CachedOrderProposalItemStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalItemStore struct {
	Inner  OrderProposalItemStore
	Cache  *cache.TTLCache[*OrderProposalItem]
	Hits   int
	Misses int
}

var _ OrderProposalItemStore = (*CachedOrderProposalItemStore)(nil)

func (c *CachedOrderProposalItemStore) Find(code string) (*OrderProposalItem, bool) {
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

func (c *CachedOrderProposalItemStore) Save(itemValue *OrderProposalItem) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedOrderProposalItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalItemStore) List() []*OrderProposalItem {
	return c.Inner.List()
}

func NewCachedOrderProposalItemStore(inner OrderProposalItemStore, ttl int, clockValue clock.Clock) OrderProposalItemStore {
	return &CachedOrderProposalItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalItem](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalItemQuery selects order proposal items. Empty fields match all.
type OrderProposalItemQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (o *OrderProposalItemQuery) Matches(itemValue *OrderProposalItem) bool {
	if o.Name != "" && text.Normalize(itemValue.Name) != text.Normalize(o.Name) {
		return false
	}
	if itemValue.Budget < o.MinBudget {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalItemQuery) Apply(items []*OrderProposalItem) []*OrderProposalItem {
	matched := collections.Filter(items, func(candidate *OrderProposalItem) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalItems(store OrderProposalItemStore, query *OrderProposalItemQuery) []*OrderProposalItem {
	return query.Apply(store.List())
}

// OrderProposalItemView how screens and exports show a order proposal item.
type OrderProposalItemView struct {
	Code           string
	Name           string
	TaxCode        string
	BudgetText     string
	Priority       string
	Phone          string
	WindowDaysText string
	MaximumText    string
	StatusLabel    string
}

func ToOrderProposalItemView(itemValue *OrderProposalItem) *OrderProposalItemView {
	return &OrderProposalItemView{
		Code:           itemValue.Code,
		Name:           text.Truncate(itemValue.Name, 64),
		TaxCode:        text.Truncate(itemValue.TaxCode, 80),
		BudgetText:     strconv.FormatFloat(itemValue.Budget, 'f', 2, 64),
		Priority:       strconv.Itoa(itemValue.Priority),
		Phone:          itemValue.Phone,
		WindowDaysText: strconv.Itoa(itemValue.WindowDays),
		MaximumText:    strconv.FormatFloat(itemValue.Maximum, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(itemValue.Status)),
	}
}

func ToOrderProposalItemViews(items []*OrderProposalItem) []*OrderProposalItemView {
	views := []*OrderProposalItemView{}
	for _, itemValue := range items {
		views = append(views, ToOrderProposalItemView(itemValue))
	}
	return views
}

func SumOrderProposalItemView(view *OrderProposalItemView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedBudget + float64(parsedPriority) + float64(parsedWindowDays), nil
}

// OrderProposalItemWorkflow moves order proposal items through their life cycle and keeps a journal of what
// it did.
type OrderProposalItemWorkflow struct {
	Store     OrderProposalItemStore
	Validator *OrderProposalItemValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalItemWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalItemWorkflow) Start(code string) error {
	itemValue, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal item %v not found", code)
	}
	if err := o.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(OrderProposalItemStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(itemValue)
	o.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (o *OrderProposalItemWorkflow) Finish(code string, reason string) error {
	itemValue, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal item %v not found", code)
	}
	if itemValue.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(OrderProposalItemStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(itemValue)
	o.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (o *OrderProposalItemWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, itemValue := range o.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOrderProposalItemWorkflow(store OrderProposalItemStore, clockValue clock.Clock) *OrderProposalItemWorkflow {
	return &OrderProposalItemWorkflow{
		Store:     store,
		Validator: DefaultOrderProposalItemValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func OrderProposalItemSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func OrderProposalItemWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.09
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeOrderProposalItemLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyOrderProposalItem names the band a order proposal item score falls in.
func ClassifyOrderProposalItem(score float64) string {
	if score < 2.1 {
		return "elevated"
	}
	if score < 83.9 {
		return "critical"
	}
	return "ok"
}
