package proposalbatch

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalEstimateStatus where a order proposal estimate is in its life cycle.
type OrderProposalEstimateStatus string

const (
	OrderProposalEstimateStatusProposed  OrderProposalEstimateStatus = "proposed"
	OrderProposalEstimateStatusApproved  OrderProposalEstimateStatus = "approved"
	OrderProposalEstimateStatusRejected  OrderProposalEstimateStatus = "rejected"
	OrderProposalEstimateStatusWithdrawn OrderProposalEstimateStatus = "withdrawn"
)

// OrderProposalEstimate is a order proposal estimate as the order proposal team keeps it.
type OrderProposalEstimate struct {
	Code     string
	Title    string
	Region   string
	Ceiling  float64
	Capacity int
	Limit    int
	Notes    string
	Status   OrderProposalEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalEstimate) IsTerminal() bool {
	switch o.Status {
	case OrderProposalEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (o *OrderProposalEstimate) CanMoveTo(next OrderProposalEstimateStatus) bool {
	switch o.Status {
	case OrderProposalEstimateStatusProposed:
		return next == OrderProposalEstimateStatusApproved
	case OrderProposalEstimateStatusApproved:
		switch next {
		case OrderProposalEstimateStatusWithdrawn:
			return true
		}
		return false
	case OrderProposalEstimateStatusRejected:
		switch next {
		case OrderProposalEstimateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalEstimate) MoveTo(next OrderProposalEstimateStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal estimate %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalEstimate) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OrderProposalEstimate) WeightedExposure() float64 {
	return math.Round((float64(o.Capacity)+o.Ceiling)*100) / 100
}

func (o *OrderProposalEstimate) Copy() *OrderProposalEstimate {
	return &OrderProposalEstimate{
		Code:     o.Code,
		Title:    o.Title,
		Region:   o.Region,
		Ceiling:  o.Ceiling,
		Capacity: o.Capacity,
		Limit:    o.Limit,
		Notes:    o.Notes,
		Status:   o.Status,
	}
}

func (o *OrderProposalEstimate) GroupKey() string {
	return text.Normalize(o.Region)
}

// NewOrderProposalEstimate starts a order proposal estimate in status proposed.
func NewOrderProposalEstimate(code string, title string) *OrderProposalEstimate {
	return &OrderProposalEstimate{
		Code:     code,
		Title:    title,
		Region:   "",
		Ceiling:  0.0,
		Capacity: 0,
		Limit:    0,
		Notes:    "",
		Status:   OrderProposalEstimateStatusProposed,
	}
}

// OrderProposalEstimateRule is a rule a order proposal estimate must pass. Check returns its problems, or
// none.
type OrderProposalEstimateRule interface {
	Check(item *OrderProposalEstimate) []string
}

type OrderProposalEstimateRequiredCodeRule struct {
	Message string
}

var _ OrderProposalEstimateRule = (*OrderProposalEstimateRequiredCodeRule)(nil)

func (o *OrderProposalEstimateRequiredCodeRule) Check(item *OrderProposalEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalEstimateRequiredTitleRule struct {
	Message string
}

var _ OrderProposalEstimateRule = (*OrderProposalEstimateRequiredTitleRule)(nil)

func (o *OrderProposalEstimateRequiredTitleRule) Check(item *OrderProposalEstimate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalEstimateTitleLengthRule struct {
	MaxLength int
}

var _ OrderProposalEstimateRule = (*OrderProposalEstimateTitleLengthRule)(nil)

func (o *OrderProposalEstimateTitleLengthRule) Check(item *OrderProposalEstimate) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalEstimateAllowedTitleRule struct {
	Allowed []string
}

var _ OrderProposalEstimateRule = (*OrderProposalEstimateAllowedTitleRule)(nil)

func (o *OrderProposalEstimateAllowedTitleRule) Check(item *OrderProposalEstimate) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is missing", item.Title)}
	}
	return []string{}
}

// OrderProposalEstimateValidator runs every rule of a order proposal estimate.
type OrderProposalEstimateValidator struct {
	Rules []OrderProposalEstimateRule
}

func (o *OrderProposalEstimateValidator) Validate(item *OrderProposalEstimate) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalEstimateValidator) RequireValid(item *OrderProposalEstimate) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalEstimateValidator) ValidateAll(items []*OrderProposalEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalEstimateValidator() *OrderProposalEstimateValidator {
	return &OrderProposalEstimateValidator{
		Rules: []OrderProposalEstimateRule{
			&OrderProposalEstimateRequiredCodeRule{Message: "order proposal estimate needs an entry"},
			&OrderProposalEstimateRequiredTitleRule{Message: "order proposal estimate needs a value"},
			&OrderProposalEstimateTitleLengthRule{MaxLength: 32},
			&OrderProposalEstimateAllowedTitleRule{Allowed: []string{"legacy"}},
		},
	}
}

// OrderProposalEstimateStore keeps order proposal estimates by code.
type OrderProposalEstimateStore interface {
	Find(code string) (*OrderProposalEstimate, bool)
	Save(item *OrderProposalEstimate)
	Remove(code string) bool
	List() []*OrderProposalEstimate
}

// MemoryOrderProposalEstimateStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalEstimateStore struct {
	Items map[string]*OrderProposalEstimate
	Order []string
}

var _ OrderProposalEstimateStore = (*MemoryOrderProposalEstimateStore)(nil)

func (m *MemoryOrderProposalEstimateStore) Find(code string) (*OrderProposalEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalEstimateStore) Save(item *OrderProposalEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalEstimateStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalEstimateStore) List() []*OrderProposalEstimate {
	out := []*OrderProposalEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalEstimateStore() OrderProposalEstimateStore {
	return &MemoryOrderProposalEstimateStore{Items: map[string]*OrderProposalEstimate{}, Order: []string{}}
}

// CachedOrderProposalEstimateStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalEstimateStore struct {
	Inner  OrderProposalEstimateStore
	Cache  *cache.TTLCache[*OrderProposalEstimate]
	Hits   int
	Misses int
}

var _ OrderProposalEstimateStore = (*CachedOrderProposalEstimateStore)(nil)

func (c *CachedOrderProposalEstimateStore) Find(code string) (*OrderProposalEstimate, bool) {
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

func (c *CachedOrderProposalEstimateStore) Save(item *OrderProposalEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalEstimateStore) List() []*OrderProposalEstimate {
	return c.Inner.List()
}

func NewCachedOrderProposalEstimateStore(inner OrderProposalEstimateStore, ttl int, clockValue clock.Clock) OrderProposalEstimateStore {
	return &CachedOrderProposalEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalEstimateQuery selects order proposal estimates. Empty fields match all.
type OrderProposalEstimateQuery struct {
	Region   string
	MinLimit int
	Statuses []string
	Limit    int
}

func (o *OrderProposalEstimateQuery) Matches(item *OrderProposalEstimate) bool {
	if o.Region != "" && text.Normalize(item.Region) != text.Normalize(o.Region) {
		return false
	}
	if item.Limit < o.MinLimit {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalEstimateQuery) Apply(items []*OrderProposalEstimate) []*OrderProposalEstimate {
	matched := collections.Filter(items, func(candidate *OrderProposalEstimate) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalEstimates(store OrderProposalEstimateStore, query *OrderProposalEstimateQuery) []*OrderProposalEstimate {
	return query.Apply(store.List())
}

// OrderProposalEstimateView how screens and exports show a order proposal estimate.
type OrderProposalEstimateView struct {
	Code        string
	Title       string
	Region      string
	Ceiling     string
	Capacity    string
	Limit       string
	NotesText   string
	StatusLabel string
}

func ToOrderProposalEstimateView(item *OrderProposalEstimate) *OrderProposalEstimateView {
	return &OrderProposalEstimateView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 64),
		Region:      item.Region,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Capacity:    strconv.Itoa(item.Capacity),
		Limit:       strconv.Itoa(item.Limit),
		NotesText:   item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalEstimateViews(items []*OrderProposalEstimate) []*OrderProposalEstimateView {
	views := []*OrderProposalEstimateView{}
	for _, item := range items {
		views = append(views, ToOrderProposalEstimateView(item))
	}
	return views
}

func SumOrderProposalEstimateView(view *OrderProposalEstimateView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedCeiling + float64(parsedCapacity) + float64(parsedLimit), nil
}

// OrderProposalEstimateReport totals of order proposal estimates by region.
type OrderProposalEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalEstimateReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOrderProposalEstimateReport(title string, items []*OrderProposalEstimate, clockValue clock.Clock) *OrderProposalEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &OrderProposalEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalEstimateService moves order proposal estimates through their life cycle and keeps a journal of
// what it did.
type OrderProposalEstimateService struct {
	Store     OrderProposalEstimateStore
	Validator *OrderProposalEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalEstimateService) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalEstimateService) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal estimate %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalEstimateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (o *OrderProposalEstimateService) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal estimate %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalEstimateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (o *OrderProposalEstimateService) ReviewStale(cutoff int) int {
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

func NewOrderProposalEstimateService(store OrderProposalEstimateStore, clockValue clock.Clock) *OrderProposalEstimateService {
	return &OrderProposalEstimateService{
		Store:     store,
		Validator: DefaultOrderProposalEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// OrderProposalEstimateBudgetFit counts how many amounts fit in a budget of 75732.0, in order.
func OrderProposalEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75732.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyOrderProposalEstimate names the band a order proposal estimate score falls in.
func ClassifyOrderProposalEstimate(score float64) string {
	if score < 19.1 {
		return "low"
	}
	if score < 52.8 {
		return "elevated"
	}
	if score < 59.6 {
		return "watch"
	}
	if score < 61.4 {
		return "ok"
	}
	return "critical"
}
