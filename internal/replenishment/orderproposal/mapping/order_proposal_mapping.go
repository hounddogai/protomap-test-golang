// Package mapping holds the order proposal mapping records of replenishment's order proposal work, and the
// rules, stores, and calculations around them.
package mapping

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

// OrderProposalMappingStatus where a order proposal mapping is in its life cycle.
type OrderProposalMappingStatus string

const (
	OrderProposalMappingStatusRequested OrderProposalMappingStatus = "requested"
	OrderProposalMappingStatusGranted   OrderProposalMappingStatus = "granted"
	OrderProposalMappingStatusRevoked   OrderProposalMappingStatus = "revoked"
	OrderProposalMappingStatusExpired   OrderProposalMappingStatus = "expired"
)

// OrderProposalMapping is the record of a order proposal mapping and its current status.
type OrderProposalMapping struct {
	Code      string
	Title     string
	Maximum   float64
	Brand     string
	PackSize  int
	Retries   int
	UnitPrice float64
	Tags      []string
	Status    OrderProposalMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalMapping) IsTerminal() bool {
	switch o.Status {
	case OrderProposalMappingStatusExpired:
		return true
	}
	return false
}

func (o *OrderProposalMapping) CanMoveTo(next OrderProposalMappingStatus) bool {
	switch o.Status {
	case OrderProposalMappingStatusRequested:
		switch next {
		case OrderProposalMappingStatusGranted, OrderProposalMappingStatusExpired:
			return true
		}
		return false
	case OrderProposalMappingStatusGranted:
		switch next {
		case OrderProposalMappingStatusRevoked, OrderProposalMappingStatusExpired:
			return true
		}
		return false
	case OrderProposalMappingStatusRevoked:
		return next == OrderProposalMappingStatusExpired
	}
	return false
}

func (o *OrderProposalMapping) MoveTo(next OrderProposalMappingStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal mapping %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalMapping) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OrderProposalMapping) HasTag(tag string) bool {
	for _, candidate := range o.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (o *OrderProposalMapping) ProjectedExposure() float64 {
	return math.Round((float64(o.Retries)+o.UnitPrice)*100) / 100
}

func (o *OrderProposalMapping) Copy() *OrderProposalMapping {
	return &OrderProposalMapping{
		Code:      o.Code,
		Title:     o.Title,
		Maximum:   o.Maximum,
		Brand:     o.Brand,
		PackSize:  o.PackSize,
		Retries:   o.Retries,
		UnitPrice: o.UnitPrice,
		Tags:      o.Tags,
		Status:    o.Status,
	}
}

func (o *OrderProposalMapping) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOrderProposalMapping starts a order proposal mapping in status requested.
func NewOrderProposalMapping(code string, title string) *OrderProposalMapping {
	return &OrderProposalMapping{
		Code:      code,
		Title:     title,
		Maximum:   0.0,
		Brand:     "",
		PackSize:  0,
		Retries:   0,
		UnitPrice: 0.0,
		Tags:      []string{},
		Status:    OrderProposalMappingStatusRequested,
	}
}

// OrderProposalMappingRule is a rule a order proposal mapping must pass. Check returns its problems, or none.
type OrderProposalMappingRule interface {
	Check(item *OrderProposalMapping) []string
}

type OrderProposalMappingRequiredTitleRule struct {
	Message string
}

var _ OrderProposalMappingRule = (*OrderProposalMappingRequiredTitleRule)(nil)

func (o *OrderProposalMappingRequiredTitleRule) Check(item *OrderProposalMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalMappingUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalMappingRule = (*OrderProposalMappingUnitPriceRangeRule)(nil)

func (o *OrderProposalMappingUnitPriceRangeRule) Check(item *OrderProposalMapping) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalMappingRequiredCodeRule struct {
	Message string
}

var _ OrderProposalMappingRule = (*OrderProposalMappingRequiredCodeRule)(nil)

func (o *OrderProposalMappingRequiredCodeRule) Check(item *OrderProposalMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalMappingValidator runs every rule of a order proposal mapping.
type OrderProposalMappingValidator struct {
	Rules []OrderProposalMappingRule
}

func (o *OrderProposalMappingValidator) Validate(item *OrderProposalMapping) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OrderProposalMappingValidator) RequireValid(item *OrderProposalMapping) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalMappingValidator) ValidateAll(items []*OrderProposalMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalMappingValidator() *OrderProposalMappingValidator {
	return &OrderProposalMappingValidator{
		Rules: []OrderProposalMappingRule{
			&OrderProposalMappingRequiredTitleRule{Message: "order proposal mapping needs this field"},
			&OrderProposalMappingUnitPriceRangeRule{Min: 2.2, Max: 1024.7},
			&OrderProposalMappingRequiredCodeRule{Message: "order proposal mapping needs this field"},
		},
	}
}

// OrderProposalMappingStore keeps order proposal mappings by code.
type OrderProposalMappingStore interface {
	Find(code string) (*OrderProposalMapping, bool)
	Save(item *OrderProposalMapping)
	Remove(code string) bool
	List() []*OrderProposalMapping
}

// MemoryOrderProposalMappingStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalMappingStore struct {
	Items map[string]*OrderProposalMapping
	Order []string
}

var _ OrderProposalMappingStore = (*MemoryOrderProposalMappingStore)(nil)

func (m *MemoryOrderProposalMappingStore) Find(code string) (*OrderProposalMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalMappingStore) Save(item *OrderProposalMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalMappingStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalMappingStore) List() []*OrderProposalMapping {
	out := []*OrderProposalMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalMappingStore() OrderProposalMappingStore {
	return &MemoryOrderProposalMappingStore{Items: map[string]*OrderProposalMapping{}, Order: []string{}}
}

// CachedOrderProposalMappingStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalMappingStore struct {
	Inner  OrderProposalMappingStore
	Cache  *cache.TTLCache[*OrderProposalMapping]
	Hits   int
	Misses int
}

var _ OrderProposalMappingStore = (*CachedOrderProposalMappingStore)(nil)

func (c *CachedOrderProposalMappingStore) Find(code string) (*OrderProposalMapping, bool) {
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

func (c *CachedOrderProposalMappingStore) Save(item *OrderProposalMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalMappingStore) List() []*OrderProposalMapping {
	return c.Inner.List()
}

func NewCachedOrderProposalMappingStore(inner OrderProposalMappingStore, ttl int, clockValue clock.Clock) OrderProposalMappingStore {
	return &CachedOrderProposalMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalMappingQuery selects order proposal mappings. Empty fields match all.
type OrderProposalMappingQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (o *OrderProposalMappingQuery) Matches(item *OrderProposalMapping) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Maximum < o.MinMaximum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalMappingQuery) Apply(items []*OrderProposalMapping) []*OrderProposalMapping {
	matched := collections.Filter(items, func(candidate *OrderProposalMapping) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalMappings(store OrderProposalMappingStore, query *OrderProposalMappingQuery) []*OrderProposalMapping {
	return query.Apply(store.List())
}

// OrderProposalMappingView how screens and exports show a order proposal mapping.
type OrderProposalMappingView struct {
	Code        string
	Title       string
	Maximum     string
	Brand       string
	PackSize    string
	Retries     string
	UnitPrice   string
	StatusLabel string
}

func ToOrderProposalMappingView(item *OrderProposalMapping) *OrderProposalMappingView {
	return &OrderProposalMappingView{
		Code:        text.Truncate(item.Code, 64),
		Title:       text.Truncate(item.Title, 64),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Brand:       text.Truncate(item.Brand, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		Retries:     strconv.Itoa(item.Retries),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalMappingViews(items []*OrderProposalMapping) []*OrderProposalMappingView {
	views := []*OrderProposalMappingView{}
	for _, item := range items {
		views = append(views, ToOrderProposalMappingView(item))
	}
	return views
}

func SumOrderProposalMappingView(view *OrderProposalMappingView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedMaximum + float64(parsedPackSize) + float64(parsedRetries), nil
}

// OrderProposalMappingCoordinator moves order proposal mappings through their life cycle and keeps a journal
// of what it did.
type OrderProposalMappingCoordinator struct {
	Store     OrderProposalMappingStore
	Validator *OrderProposalMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalMappingCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalMappingCoordinator) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal mapping %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalMappingStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OrderProposalMappingCoordinator) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal mapping %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalMappingStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OrderProposalMappingCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOrderProposalMappingCoordinator(store OrderProposalMappingStore, clockValue clock.Clock) *OrderProposalMappingCoordinator {
	return &OrderProposalMappingCoordinator{
		Store:     store,
		Validator: DefaultOrderProposalMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func OrderProposalMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.64
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// OrderProposalMappingBudgetFit counts how many amounts fit in a budget of 39892.0, in order.
func OrderProposalMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39892.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
