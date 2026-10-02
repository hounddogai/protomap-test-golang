package request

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

// OrderProposalExceptionStatus where a order proposal exception is in its life cycle.
type OrderProposalExceptionStatus string

const (
	OrderProposalExceptionStatusCreated   OrderProposalExceptionStatus = "created"
	OrderProposalExceptionStatusValidated OrderProposalExceptionStatus = "validated"
	OrderProposalExceptionStatusPublished OrderProposalExceptionStatus = "published"
	OrderProposalExceptionStatusRetired   OrderProposalExceptionStatus = "retired"
)

// OrderProposalException is a order proposal exception as the order proposal team keeps it.
type OrderProposalException struct {
	Code      string
	Title     string
	Sequence  int
	ShelfCode string
	ListPrice float64
	Status    OrderProposalExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalException) IsTerminal() bool {
	switch o.Status {
	case OrderProposalExceptionStatusRetired:
		return true
	}
	return false
}

func (o *OrderProposalException) CanMoveTo(next OrderProposalExceptionStatus) bool {
	switch o.Status {
	case OrderProposalExceptionStatusCreated:
		return next == OrderProposalExceptionStatusRetired
	case OrderProposalExceptionStatusValidated:
		switch next {
		case OrderProposalExceptionStatusPublished, OrderProposalExceptionStatusRetired:
			return true
		}
		return false
	case OrderProposalExceptionStatusPublished:
		switch next {
		case OrderProposalExceptionStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalException) MoveTo(next OrderProposalExceptionStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal exception %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalException) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OrderProposalException) NetExposure() float64 {
	return math.Round((float64(o.Sequence)-o.ListPrice)*100) / 100
}

func (o *OrderProposalException) Copy() *OrderProposalException {
	return &OrderProposalException{
		Code:      o.Code,
		Title:     o.Title,
		Sequence:  o.Sequence,
		ShelfCode: o.ShelfCode,
		ListPrice: o.ListPrice,
		Status:    o.Status,
	}
}

func (o *OrderProposalException) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOrderProposalException starts a order proposal exception in status created.
func NewOrderProposalException(code string, title string) *OrderProposalException {
	return &OrderProposalException{
		Code:      code,
		Title:     title,
		Sequence:  0,
		ShelfCode: "",
		ListPrice: 0.0,
		Status:    OrderProposalExceptionStatusCreated,
	}
}

// OrderProposalExceptionRule is a rule a order proposal exception must pass. Check returns its problems, or
// none.
type OrderProposalExceptionRule interface {
	Check(item *OrderProposalException) []string
}

type OrderProposalExceptionRequiredTitleRule struct {
	Message string
}

var _ OrderProposalExceptionRule = (*OrderProposalExceptionRequiredTitleRule)(nil)

func (o *OrderProposalExceptionRequiredTitleRule) Check(item *OrderProposalException) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalExceptionListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalExceptionRule = (*OrderProposalExceptionListPriceRangeRule)(nil)

func (o *OrderProposalExceptionListPriceRangeRule) Check(item *OrderProposalException) []string {
	value := item.ListPrice
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalExceptionRequiredCodeRule struct {
	Message string
}

var _ OrderProposalExceptionRule = (*OrderProposalExceptionRequiredCodeRule)(nil)

func (o *OrderProposalExceptionRequiredCodeRule) Check(item *OrderProposalException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalExceptionSequenceRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalExceptionRule = (*OrderProposalExceptionSequenceRangeRule)(nil)

func (o *OrderProposalExceptionSequenceRangeRule) Check(item *OrderProposalException) []string {
	value := item.Sequence
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OrderProposalExceptionValidator runs every rule of a order proposal exception.
type OrderProposalExceptionValidator struct {
	Rules []OrderProposalExceptionRule
}

func (o *OrderProposalExceptionValidator) Validate(item *OrderProposalException) []string {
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

func (o *OrderProposalExceptionValidator) RequireValid(item *OrderProposalException) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalExceptionValidator) ValidateAll(items []*OrderProposalException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalExceptionValidator() *OrderProposalExceptionValidator {
	return &OrderProposalExceptionValidator{
		Rules: []OrderProposalExceptionRule{
			&OrderProposalExceptionRequiredTitleRule{Message: "order proposal exception needs an entry"},
			&OrderProposalExceptionListPriceRangeRule{Min: 0.8, Max: 3549.8},
			&OrderProposalExceptionRequiredCodeRule{Message: "order proposal exception needs an entry"},
			&OrderProposalExceptionSequenceRangeRule{Min: 80, Max: 255},
		},
	}
}

// OrderProposalExceptionStore keeps order proposal exceptions by code.
type OrderProposalExceptionStore interface {
	Find(code string) (*OrderProposalException, bool)
	Save(item *OrderProposalException)
	Remove(code string) bool
	List() []*OrderProposalException
}

// MemoryOrderProposalExceptionStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalExceptionStore struct {
	Items map[string]*OrderProposalException
	Order []string
}

var _ OrderProposalExceptionStore = (*MemoryOrderProposalExceptionStore)(nil)

func (m *MemoryOrderProposalExceptionStore) Find(code string) (*OrderProposalException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalExceptionStore) Save(item *OrderProposalException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalExceptionStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalExceptionStore) List() []*OrderProposalException {
	out := []*OrderProposalException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalExceptionStore() OrderProposalExceptionStore {
	return &MemoryOrderProposalExceptionStore{Items: map[string]*OrderProposalException{}, Order: []string{}}
}

// CachedOrderProposalExceptionStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalExceptionStore struct {
	Inner  OrderProposalExceptionStore
	Cache  *cache.TTLCache[*OrderProposalException]
	Hits   int
	Misses int
}

var _ OrderProposalExceptionStore = (*CachedOrderProposalExceptionStore)(nil)

func (c *CachedOrderProposalExceptionStore) Find(code string) (*OrderProposalException, bool) {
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

func (c *CachedOrderProposalExceptionStore) Save(item *OrderProposalException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalExceptionStore) List() []*OrderProposalException {
	return c.Inner.List()
}

func NewCachedOrderProposalExceptionStore(inner OrderProposalExceptionStore, ttl int, clockValue clock.Clock) OrderProposalExceptionStore {
	return &CachedOrderProposalExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalExceptionQuery selects order proposal exceptions. Empty fields match all.
type OrderProposalExceptionQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (o *OrderProposalExceptionQuery) Matches(item *OrderProposalException) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.ListPrice < o.MinListPrice {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalExceptionQuery) Apply(items []*OrderProposalException) []*OrderProposalException {
	matched := collections.Filter(items, func(candidate *OrderProposalException) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalExceptions(store OrderProposalExceptionStore, query *OrderProposalExceptionQuery) []*OrderProposalException {
	return query.Apply(store.List())
}

// OrderProposalExceptionView how screens and exports show a order proposal exception.
type OrderProposalExceptionView struct {
	CodeText      string
	Title         string
	SequenceText  string
	ShelfCode     string
	ListPriceText string
	StatusLabel   string
}

func ToOrderProposalExceptionView(item *OrderProposalException) *OrderProposalExceptionView {
	return &OrderProposalExceptionView{
		CodeText:      item.Code,
		Title:         text.Truncate(item.Title, 80),
		SequenceText:  strconv.Itoa(item.Sequence),
		ShelfCode:     text.Truncate(item.ShelfCode, 64),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalExceptionViews(items []*OrderProposalException) []*OrderProposalExceptionView {
	views := []*OrderProposalExceptionView{}
	for _, item := range items {
		views = append(views, ToOrderProposalExceptionView(item))
	}
	return views
}

func SumOrderProposalExceptionView(view *OrderProposalExceptionView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedSequence) + parsedListPrice, nil
}

// OrderProposalExceptionWorkflow moves order proposal exceptions through their life cycle and keeps a journal
// of what it did.
type OrderProposalExceptionWorkflow struct {
	Store     OrderProposalExceptionStore
	Validator *OrderProposalExceptionValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalExceptionWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalExceptionWorkflow) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal exception %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalExceptionStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OrderProposalExceptionWorkflow) Retire(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal exception %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalExceptionStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OrderProposalExceptionWorkflow) Audit(cutoff int) int {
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

func NewOrderProposalExceptionWorkflow(store OrderProposalExceptionStore, clockValue clock.Clock) *OrderProposalExceptionWorkflow {
	return &OrderProposalExceptionWorkflow{
		Store:     store,
		Validator: DefaultOrderProposalExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// OrderProposalExceptionBudgetFit counts how many amounts fit in a budget of 62972.0, in order.
func OrderProposalExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62972.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeOrderProposalException runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalException() int {
	policy := retry.DefaultPolicy("order-proposal-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyOrderProposalException names the band a order proposal exception score falls in.
func ClassifyOrderProposalException(score float64) string {
	if score < 10.9 {
		return "ok"
	}
	if score < 36.3 {
		return "high"
	}
	if score < 77.8 {
		return "critical"
	}
	return "low"
}
