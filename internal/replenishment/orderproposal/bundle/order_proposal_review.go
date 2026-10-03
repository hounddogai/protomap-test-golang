package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalReviewStatus where a order proposal review is in its life cycle.
type OrderProposalReviewStatus string

const (
	OrderProposalReviewStatusPlanned    OrderProposalReviewStatus = "planned"
	OrderProposalReviewStatusScheduled  OrderProposalReviewStatus = "scheduled"
	OrderProposalReviewStatusInProgress OrderProposalReviewStatus = "in_progress"
	OrderProposalReviewStatusCompleted  OrderProposalReviewStatus = "completed"
	OrderProposalReviewStatusCancelled  OrderProposalReviewStatus = "cancelled"
)

// OrderProposalReview is a order proposal review as the order proposal team keeps it.
type OrderProposalReview struct {
	Code         string
	Label        string
	Capacity     int
	Category     string
	Aisle        string
	DiscountRate float64
	Weight       float64
	Maximum      float64
	Status       OrderProposalReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalReview) IsTerminal() bool {
	switch o.Status {
	case OrderProposalReviewStatusCancelled:
		return true
	}
	return false
}

func (o *OrderProposalReview) CanMoveTo(next OrderProposalReviewStatus) bool {
	switch o.Status {
	case OrderProposalReviewStatusPlanned:
		return next == OrderProposalReviewStatusInProgress
	case OrderProposalReviewStatusScheduled:
		return next == OrderProposalReviewStatusInProgress || next == OrderProposalReviewStatusCompleted
	case OrderProposalReviewStatusInProgress:
		return next == OrderProposalReviewStatusCompleted || next == OrderProposalReviewStatusCancelled
	case OrderProposalReviewStatusCompleted:
		switch next {
		case OrderProposalReviewStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalReview) MoveTo(next OrderProposalReviewStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal review %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "order proposal review", o.Code)
}

func (o *OrderProposalReview) WeightedExposure() float64 {
	return math.Round(float64(o.Capacity)*o.Weight*100) / 100
}

func (o *OrderProposalReview) Copy() *OrderProposalReview {
	return &OrderProposalReview{
		Code:         o.Code,
		Label:        o.Label,
		Capacity:     o.Capacity,
		Category:     o.Category,
		Aisle:        o.Aisle,
		DiscountRate: o.DiscountRate,
		Weight:       o.Weight,
		Maximum:      o.Maximum,
		Status:       o.Status,
	}
}

func (o *OrderProposalReview) GroupKey() string {
	return text.Normalize(o.Category)
}

// NewOrderProposalReview starts a order proposal review in status planned.
func NewOrderProposalReview(code string, label string) *OrderProposalReview {
	return &OrderProposalReview{
		Code:         code,
		Label:        label,
		Capacity:     0,
		Category:     "",
		Aisle:        "",
		DiscountRate: 0.0,
		Weight:       0.0,
		Maximum:      0.0,
		Status:       OrderProposalReviewStatusPlanned,
	}
}

// OrderProposalReviewRule is a rule a order proposal review must pass. Check returns its problems, or none.
type OrderProposalReviewRule interface {
	Check(item *OrderProposalReview) []string
}

type OrderProposalReviewLabelLengthRule struct {
	MaxLength int
}

var _ OrderProposalReviewRule = (*OrderProposalReviewLabelLengthRule)(nil)

func (o *OrderProposalReviewLabelLengthRule) Check(item *OrderProposalReview) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalReviewAllowedCodeRule struct {
	Allowed []string
}

var _ OrderProposalReviewRule = (*OrderProposalReviewAllowedCodeRule)(nil)

func (o *OrderProposalReviewAllowedCodeRule) Check(item *OrderProposalReview) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type OrderProposalReviewCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalReviewRule = (*OrderProposalReviewCodePrefixRule)(nil)

func (o *OrderProposalReviewCodePrefixRule) Check(item *OrderProposalReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

// OrderProposalReviewValidator runs every rule of a order proposal review.
type OrderProposalReviewValidator struct {
	Rules []OrderProposalReviewRule
}

func (o *OrderProposalReviewValidator) Validate(item *OrderProposalReview) []string {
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

func (o *OrderProposalReviewValidator) RequireValid(item *OrderProposalReview) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalReviewValidator) ValidateAll(items []*OrderProposalReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalReviewValidator() *OrderProposalReviewValidator {
	return &OrderProposalReviewValidator{
		Rules: []OrderProposalReviewRule{
			&OrderProposalReviewLabelLengthRule{MaxLength: 3600},
			&OrderProposalReviewAllowedCodeRule{Allowed: []string{"legacy"}},
			&OrderProposalReviewCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// OrderProposalReviewStore keeps order proposal reviews by code.
type OrderProposalReviewStore interface {
	Find(code string) (*OrderProposalReview, bool)
	Save(item *OrderProposalReview)
	Remove(code string) bool
	List() []*OrderProposalReview
}

// MemoryOrderProposalReviewStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalReviewStore struct {
	Items map[string]*OrderProposalReview
	Order []string
}

var _ OrderProposalReviewStore = (*MemoryOrderProposalReviewStore)(nil)

func (m *MemoryOrderProposalReviewStore) Find(code string) (*OrderProposalReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalReviewStore) Save(item *OrderProposalReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalReviewStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalReviewStore) List() []*OrderProposalReview {
	out := []*OrderProposalReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalReviewStore() OrderProposalReviewStore {
	return &MemoryOrderProposalReviewStore{Items: map[string]*OrderProposalReview{}, Order: []string{}}
}

// CachedOrderProposalReviewStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalReviewStore struct {
	Inner  OrderProposalReviewStore
	Cache  *cache.TTLCache[*OrderProposalReview]
	Hits   int
	Misses int
}

var _ OrderProposalReviewStore = (*CachedOrderProposalReviewStore)(nil)

func (c *CachedOrderProposalReviewStore) Find(code string) (*OrderProposalReview, bool) {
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

func (c *CachedOrderProposalReviewStore) Save(item *OrderProposalReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalReviewStore) List() []*OrderProposalReview {
	return c.Inner.List()
}

func NewCachedOrderProposalReviewStore(inner OrderProposalReviewStore, ttl int, clockValue clock.Clock) OrderProposalReviewStore {
	return &CachedOrderProposalReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalReview](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalReviewQuery selects order proposal reviews. Empty fields match all.
type OrderProposalReviewQuery struct {
	Category    string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (o *OrderProposalReviewQuery) Matches(item *OrderProposalReview) bool {
	if o.Category != "" && text.Normalize(item.Category) != text.Normalize(o.Category) {
		return false
	}
	if item.Capacity < o.MinCapacity {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalReviewQuery) Apply(items []*OrderProposalReview) []*OrderProposalReview {
	matched := collections.Filter(items, func(candidate *OrderProposalReview) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalReviews(store OrderProposalReviewStore, query *OrderProposalReviewQuery) []*OrderProposalReview {
	return query.Apply(store.List())
}

// OrderProposalReviewView how screens and exports show a order proposal review.
type OrderProposalReviewView struct {
	CodeText     string
	Label        string
	Capacity     string
	CategoryText string
	Aisle        string
	DiscountRate string
	WeightText   string
	Maximum      string
	StatusLabel  string
}

func ToOrderProposalReviewView(item *OrderProposalReview) *OrderProposalReviewView {
	return &OrderProposalReviewView{
		CodeText:     item.Code,
		Label:        text.Truncate(item.Label, 120),
		Capacity:     strconv.Itoa(item.Capacity),
		CategoryText: text.Truncate(item.Category, 80),
		Aisle:        item.Aisle,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalReviewViews(items []*OrderProposalReview) []*OrderProposalReviewView {
	views := []*OrderProposalReviewView{}
	for _, item := range items {
		views = append(views, ToOrderProposalReviewView(item))
	}
	return views
}

func SumOrderProposalReviewView(view *OrderProposalReviewView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedCapacity) + parsedDiscountRate + parsedWeight, nil
}

// OrderProposalReviewDesk moves order proposal reviews through their life cycle and keeps a journal of what
// it did.
type OrderProposalReviewDesk struct {
	Store     OrderProposalReviewStore
	Validator *OrderProposalReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalReviewDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalReviewDesk) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal review %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalReviewStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (o *OrderProposalReviewDesk) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal review %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalReviewStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (o *OrderProposalReviewDesk) Scan(cutoff int) int {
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

func NewOrderProposalReviewDesk(store OrderProposalReviewStore, clockValue clock.Clock) *OrderProposalReviewDesk {
	return &OrderProposalReviewDesk{
		Store:     store,
		Validator: DefaultOrderProposalReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyOrderProposalReview names the band a order proposal review score falls in.
func ClassifyOrderProposalReview(score float64) string {
	if score < 21.0 {
		return "high"
	}
	if score < 26.1 {
		return "low"
	}
	if score < 61.1 {
		return "minimal"
	}
	if score < 63.4 {
		return "watch"
	}
	return "medium"
}

// ProbeOrderProposalReview runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalReview() int {
	policy := retry.DefaultPolicy("order-proposal-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
