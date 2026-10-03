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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalAgreementStatus where a order proposal agreement is in its life cycle.
type OrderProposalAgreementStatus string

const (
	OrderProposalAgreementStatusPlanned    OrderProposalAgreementStatus = "planned"
	OrderProposalAgreementStatusScheduled  OrderProposalAgreementStatus = "scheduled"
	OrderProposalAgreementStatusInProgress OrderProposalAgreementStatus = "in_progress"
	OrderProposalAgreementStatusCompleted  OrderProposalAgreementStatus = "completed"
	OrderProposalAgreementStatusCancelled  OrderProposalAgreementStatus = "cancelled"
)

// OrderProposalAgreement is a order proposal agreement as the order proposal team keeps it.
type OrderProposalAgreement struct {
	Code       string
	Title      string
	PackSize   int
	Currency   string
	BatchSize  int
	Priority   int
	BasketSize int
	GraceDays  int
	Status     OrderProposalAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalAgreement) IsTerminal() bool {
	switch o.Status {
	case OrderProposalAgreementStatusCancelled:
		return true
	}
	return false
}

func (o *OrderProposalAgreement) CanMoveTo(next OrderProposalAgreementStatus) bool {
	switch o.Status {
	case OrderProposalAgreementStatusPlanned:
		return next == OrderProposalAgreementStatusCompleted
	case OrderProposalAgreementStatusScheduled:
		switch next {
		case OrderProposalAgreementStatusInProgress, OrderProposalAgreementStatusCancelled:
			return true
		}
		return false
	case OrderProposalAgreementStatusInProgress:
		switch next {
		case OrderProposalAgreementStatusCompleted, OrderProposalAgreementStatusCancelled:
			return true
		}
		return false
	case OrderProposalAgreementStatusCompleted:
		switch next {
		case OrderProposalAgreementStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalAgreement) MoveTo(next OrderProposalAgreementStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal agreement %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalAgreement) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OrderProposalAgreement) WeightedVolume() float64 {
	return math.Round(float64(o.PackSize)*float64(o.GraceDays)*100) / 100
}

func (o *OrderProposalAgreement) Copy() *OrderProposalAgreement {
	return &OrderProposalAgreement{
		Code:       o.Code,
		Title:      o.Title,
		PackSize:   o.PackSize,
		Currency:   o.Currency,
		BatchSize:  o.BatchSize,
		Priority:   o.Priority,
		BasketSize: o.BasketSize,
		GraceDays:  o.GraceDays,
		Status:     o.Status,
	}
}

func (o *OrderProposalAgreement) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOrderProposalAgreement starts a order proposal agreement in status planned.
func NewOrderProposalAgreement(code string, title string) *OrderProposalAgreement {
	return &OrderProposalAgreement{
		Code:       code,
		Title:      title,
		PackSize:   0,
		Currency:   "",
		BatchSize:  0,
		Priority:   0,
		BasketSize: 0,
		GraceDays:  0,
		Status:     OrderProposalAgreementStatusPlanned,
	}
}

// OrderProposalAgreementRule is a rule a order proposal agreement must pass. Check returns its problems, or
// none.
type OrderProposalAgreementRule interface {
	Check(item *OrderProposalAgreement) []string
}

type OrderProposalAgreementRequiredTitleRule struct {
	Message string
}

var _ OrderProposalAgreementRule = (*OrderProposalAgreementRequiredTitleRule)(nil)

func (o *OrderProposalAgreementRequiredTitleRule) Check(item *OrderProposalAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalAgreementRequiredCurrencyRule struct {
	Message string
}

var _ OrderProposalAgreementRule = (*OrderProposalAgreementRequiredCurrencyRule)(nil)

func (o *OrderProposalAgreementRequiredCurrencyRule) Check(item *OrderProposalAgreement) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalAgreementPackSizeRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalAgreementRule = (*OrderProposalAgreementPackSizeRangeRule)(nil)

func (o *OrderProposalAgreementPackSizeRangeRule) Check(item *OrderProposalAgreement) []string {
	value := item.PackSize
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalAgreementPriorityRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalAgreementRule = (*OrderProposalAgreementPriorityRangeRule)(nil)

func (o *OrderProposalAgreementPriorityRangeRule) Check(item *OrderProposalAgreement) []string {
	value := item.Priority
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, o.Max))
	}
	return problems
}

// OrderProposalAgreementValidator runs every rule of a order proposal agreement.
type OrderProposalAgreementValidator struct {
	Rules []OrderProposalAgreementRule
}

func (o *OrderProposalAgreementValidator) Validate(item *OrderProposalAgreement) []string {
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

func (o *OrderProposalAgreementValidator) RequireValid(item *OrderProposalAgreement) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalAgreementValidator) ValidateAll(items []*OrderProposalAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalAgreementValidator() *OrderProposalAgreementValidator {
	return &OrderProposalAgreementValidator{
		Rules: []OrderProposalAgreementRule{
			&OrderProposalAgreementRequiredTitleRule{Message: "order proposal agreement needs this field"},
			&OrderProposalAgreementRequiredCurrencyRule{Message: "order proposal agreement needs a value"},
			&OrderProposalAgreementPackSizeRangeRule{Min: 1000, Max: 3600},
			&OrderProposalAgreementPriorityRangeRule{Min: 32, Max: 3600},
		},
	}
}

// OrderProposalAgreementStore keeps order proposal agreements by code.
type OrderProposalAgreementStore interface {
	Find(code string) (*OrderProposalAgreement, bool)
	Save(item *OrderProposalAgreement)
	Remove(code string) bool
	List() []*OrderProposalAgreement
}

// MemoryOrderProposalAgreementStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalAgreementStore struct {
	Items map[string]*OrderProposalAgreement
	Order []string
}

var _ OrderProposalAgreementStore = (*MemoryOrderProposalAgreementStore)(nil)

func (m *MemoryOrderProposalAgreementStore) Find(code string) (*OrderProposalAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalAgreementStore) Save(item *OrderProposalAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalAgreementStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalAgreementStore) List() []*OrderProposalAgreement {
	out := []*OrderProposalAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalAgreementStore() OrderProposalAgreementStore {
	return &MemoryOrderProposalAgreementStore{Items: map[string]*OrderProposalAgreement{}, Order: []string{}}
}

// CachedOrderProposalAgreementStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalAgreementStore struct {
	Inner  OrderProposalAgreementStore
	Cache  *cache.TTLCache[*OrderProposalAgreement]
	Hits   int
	Misses int
}

var _ OrderProposalAgreementStore = (*CachedOrderProposalAgreementStore)(nil)

func (c *CachedOrderProposalAgreementStore) Find(code string) (*OrderProposalAgreement, bool) {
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

func (c *CachedOrderProposalAgreementStore) Save(item *OrderProposalAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalAgreementStore) List() []*OrderProposalAgreement {
	return c.Inner.List()
}

func NewCachedOrderProposalAgreementStore(inner OrderProposalAgreementStore, ttl int, clockValue clock.Clock) OrderProposalAgreementStore {
	return &CachedOrderProposalAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalAgreementQuery selects order proposal agreements. Empty fields match all.
type OrderProposalAgreementQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (o *OrderProposalAgreementQuery) Matches(item *OrderProposalAgreement) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.BatchSize < o.MinBatchSize {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalAgreementQuery) Apply(items []*OrderProposalAgreement) []*OrderProposalAgreement {
	matched := collections.Filter(items, func(candidate *OrderProposalAgreement) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalAgreements(store OrderProposalAgreementStore, query *OrderProposalAgreementQuery) []*OrderProposalAgreement {
	return query.Apply(store.List())
}

// OrderProposalAgreementView how screens and exports show a order proposal agreement.
type OrderProposalAgreementView struct {
	Code          string
	Title         string
	PackSize      string
	CurrencyText  string
	BatchSizeText string
	PriorityText  string
	BasketSize    string
	GraceDaysText string
	StatusLabel   string
}

func ToOrderProposalAgreementView(item *OrderProposalAgreement) *OrderProposalAgreementView {
	return &OrderProposalAgreementView{
		Code:          item.Code,
		Title:         item.Title,
		PackSize:      strconv.Itoa(item.PackSize),
		CurrencyText:  item.Currency,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		PriorityText:  strconv.Itoa(item.Priority),
		BasketSize:    strconv.Itoa(item.BasketSize),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalAgreementViews(items []*OrderProposalAgreement) []*OrderProposalAgreementView {
	views := []*OrderProposalAgreementView{}
	for _, item := range items {
		views = append(views, ToOrderProposalAgreementView(item))
	}
	return views
}

func SumOrderProposalAgreementView(view *OrderProposalAgreementView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedBatchSize) + float64(parsedPriority), nil
}

// OrderProposalAgreementReport totals of order proposal agreements by title.
type OrderProposalAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalAgreementReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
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

func BuildOrderProposalAgreementReport(title string, items []*OrderProposalAgreement, clockValue clock.Clock) *OrderProposalAgreementReport {
	groups := collections.GroupBy(items, func(entry *OrderProposalAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OrderProposalAgreement) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &OrderProposalAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalAgreementService moves order proposal agreements through their life cycle and keeps a journal
// of what it did.
type OrderProposalAgreementService struct {
	Store     OrderProposalAgreementStore
	Validator *OrderProposalAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalAgreementService) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalAgreementService) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal agreement %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalAgreementStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (o *OrderProposalAgreementService) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal agreement %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalAgreementStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (o *OrderProposalAgreementService) ReviewStale(cutoff int) int {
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

func NewOrderProposalAgreementService(store OrderProposalAgreementStore, clockValue clock.Clock) *OrderProposalAgreementService {
	return &OrderProposalAgreementService{
		Store:     store,
		Validator: DefaultOrderProposalAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeOrderProposalAgreement runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalAgreement() int {
	policy := retry.DefaultPolicy("order-proposal-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeOrderProposalAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OrderProposalAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
