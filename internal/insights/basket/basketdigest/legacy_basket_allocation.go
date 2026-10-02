package basketdigest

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

// LegacyBasketAllocationStatus where a legacy basket allocation is in its life cycle.
type LegacyBasketAllocationStatus string

const (
	LegacyBasketAllocationStatusProposed  LegacyBasketAllocationStatus = "proposed"
	LegacyBasketAllocationStatusApproved  LegacyBasketAllocationStatus = "approved"
	LegacyBasketAllocationStatusRejected  LegacyBasketAllocationStatus = "rejected"
	LegacyBasketAllocationStatusWithdrawn LegacyBasketAllocationStatus = "withdrawn"
)

// LegacyBasketAllocation is one legacy basket allocation, with what the planners need to act on it.
type LegacyBasketAllocation struct {
	Code         string
	Name         string
	Ratio        float64
	MarginRate   float64
	Currency     string
	PackSize     int
	VendorID     string
	LeadTimeDays int
	Unit         string
	Status       LegacyBasketAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyBasketAllocation) IsTerminal() bool {
	switch l.Status {
	case LegacyBasketAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyBasketAllocation) CanMoveTo(next LegacyBasketAllocationStatus) bool {
	switch l.Status {
	case LegacyBasketAllocationStatusProposed:
		switch next {
		case LegacyBasketAllocationStatusApproved:
			return true
		}
		return false
	case LegacyBasketAllocationStatusApproved:
		switch next {
		case LegacyBasketAllocationStatusRejected, LegacyBasketAllocationStatusWithdrawn:
			return true
		}
		return false
	case LegacyBasketAllocationStatusRejected:
		switch next {
		case LegacyBasketAllocationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyBasketAllocation) MoveTo(next LegacyBasketAllocationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy basket allocation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyBasketAllocation) Label() string {
	return fmt.Sprintf("%v %v", "legacy basket allocation", l.Code)
}

func (l *LegacyBasketAllocation) AdjustedTotal() float64 {
	return math.Round(float64(l.PackSize)*float64(l.LeadTimeDays)*100) / 100
}

func (l *LegacyBasketAllocation) Copy() *LegacyBasketAllocation {
	return &LegacyBasketAllocation{
		Code:         l.Code,
		Name:         l.Name,
		Ratio:        l.Ratio,
		MarginRate:   l.MarginRate,
		Currency:     l.Currency,
		PackSize:     l.PackSize,
		VendorID:     l.VendorID,
		LeadTimeDays: l.LeadTimeDays,
		Unit:         l.Unit,
		Status:       l.Status,
	}
}

func (l *LegacyBasketAllocation) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLegacyBasketAllocation starts a legacy basket allocation in status proposed.
func NewLegacyBasketAllocation(code string, name string) *LegacyBasketAllocation {
	return &LegacyBasketAllocation{
		Code:         code,
		Name:         name,
		Ratio:        0.0,
		MarginRate:   0.0,
		Currency:     "",
		PackSize:     0,
		VendorID:     "",
		LeadTimeDays: 0,
		Unit:         "",
		Status:       LegacyBasketAllocationStatusProposed,
	}
}

// LegacyBasketAllocationRule is a rule a legacy basket allocation must pass. Check returns its problems, or
// none.
type LegacyBasketAllocationRule interface {
	Check(item *LegacyBasketAllocation) []string
}

type LegacyBasketAllocationCurrencyLengthRule struct {
	MaxLength int
}

var _ LegacyBasketAllocationRule = (*LegacyBasketAllocationCurrencyLengthRule)(nil)

func (l *LegacyBasketAllocationCurrencyLengthRule) Check(item *LegacyBasketAllocation) []string {
	size := len(item.Currency)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyBasketAllocationCodePrefixRule struct {
	Prefix string
}

var _ LegacyBasketAllocationRule = (*LegacyBasketAllocationCodePrefixRule)(nil)

func (l *LegacyBasketAllocationCodePrefixRule) Check(item *LegacyBasketAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyBasketAllocationRequiredCurrencyRule struct {
	Message string
}

var _ LegacyBasketAllocationRule = (*LegacyBasketAllocationRequiredCurrencyRule)(nil)

func (l *LegacyBasketAllocationRequiredCurrencyRule) Check(item *LegacyBasketAllocation) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyBasketAllocationRequiredVendorIDRule struct {
	Message string
}

var _ LegacyBasketAllocationRule = (*LegacyBasketAllocationRequiredVendorIDRule)(nil)

func (l *LegacyBasketAllocationRequiredVendorIDRule) Check(item *LegacyBasketAllocation) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyBasketAllocationMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyBasketAllocationRule = (*LegacyBasketAllocationMarginRateRangeRule)(nil)

func (l *LegacyBasketAllocationMarginRateRangeRule) Check(item *LegacyBasketAllocation) []string {
	value := item.MarginRate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LegacyBasketAllocationValidator runs every rule of a legacy basket allocation.
type LegacyBasketAllocationValidator struct {
	Rules []LegacyBasketAllocationRule
}

func (l *LegacyBasketAllocationValidator) Validate(item *LegacyBasketAllocation) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyBasketAllocationValidator) RequireValid(item *LegacyBasketAllocation) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyBasketAllocationValidator) ValidateAll(items []*LegacyBasketAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyBasketAllocationValidator() *LegacyBasketAllocationValidator {
	return &LegacyBasketAllocationValidator{
		Rules: []LegacyBasketAllocationRule{
			&LegacyBasketAllocationCurrencyLengthRule{MaxLength: 86400},
			&LegacyBasketAllocationCodePrefixRule{Prefix: "OPS"},
			&LegacyBasketAllocationRequiredCurrencyRule{Message: "legacy basket allocation needs an entry"},
			&LegacyBasketAllocationRequiredVendorIDRule{Message: "legacy basket allocation needs this field"},
			&LegacyBasketAllocationMarginRateRangeRule{Min: 8.5, Max: 3195.2},
		},
	}
}

// LegacyBasketAllocationStore keeps legacy basket allocations by code.
type LegacyBasketAllocationStore interface {
	Find(code string) (*LegacyBasketAllocation, bool)
	Save(item *LegacyBasketAllocation)
	Remove(code string) bool
	List() []*LegacyBasketAllocation
}

// MemoryLegacyBasketAllocationStore keeps records in memory, in the order they were first saved.
type MemoryLegacyBasketAllocationStore struct {
	Items map[string]*LegacyBasketAllocation
	Order []string
}

var _ LegacyBasketAllocationStore = (*MemoryLegacyBasketAllocationStore)(nil)

func (m *MemoryLegacyBasketAllocationStore) Find(code string) (*LegacyBasketAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyBasketAllocationStore) Save(item *LegacyBasketAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyBasketAllocationStore) Remove(code string) bool {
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

func (m *MemoryLegacyBasketAllocationStore) List() []*LegacyBasketAllocation {
	out := []*LegacyBasketAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyBasketAllocationStore() LegacyBasketAllocationStore {
	return &MemoryLegacyBasketAllocationStore{Items: map[string]*LegacyBasketAllocation{}, Order: []string{}}
}

// CachedLegacyBasketAllocationStore serves reads from a short-lived cache in front of another store.
type CachedLegacyBasketAllocationStore struct {
	Inner  LegacyBasketAllocationStore
	Cache  *cache.TTLCache[*LegacyBasketAllocation]
	Hits   int
	Misses int
}

var _ LegacyBasketAllocationStore = (*CachedLegacyBasketAllocationStore)(nil)

func (c *CachedLegacyBasketAllocationStore) Find(code string) (*LegacyBasketAllocation, bool) {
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

func (c *CachedLegacyBasketAllocationStore) Save(item *LegacyBasketAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyBasketAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyBasketAllocationStore) List() []*LegacyBasketAllocation {
	return c.Inner.List()
}

func NewCachedLegacyBasketAllocationStore(inner LegacyBasketAllocationStore, ttl int, clockValue clock.Clock) LegacyBasketAllocationStore {
	return &CachedLegacyBasketAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyBasketAllocation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyBasketAllocationQuery selects legacy basket allocations. Empty fields match all.
type LegacyBasketAllocationQuery struct {
	Unit            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (l *LegacyBasketAllocationQuery) Matches(item *LegacyBasketAllocation) bool {
	if l.Unit != "" && text.Normalize(item.Unit) != text.Normalize(l.Unit) {
		return false
	}
	if item.LeadTimeDays < l.MinLeadTimeDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyBasketAllocationQuery) Apply(items []*LegacyBasketAllocation) []*LegacyBasketAllocation {
	matched := collections.Filter(items, func(candidate *LegacyBasketAllocation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyBasketAllocations(store LegacyBasketAllocationStore, query *LegacyBasketAllocationQuery) []*LegacyBasketAllocation {
	return query.Apply(store.List())
}

// LegacyBasketAllocationView how screens and exports show a legacy basket allocation.
type LegacyBasketAllocationView struct {
	Code             string
	Name             string
	Ratio            string
	MarginRateText   string
	CurrencyText     string
	PackSizeText     string
	VendorID         string
	LeadTimeDaysText string
	Unit             string
	StatusLabel      string
}

func ToLegacyBasketAllocationView(item *LegacyBasketAllocation) *LegacyBasketAllocationView {
	return &LegacyBasketAllocationView{
		Code:             item.Code,
		Name:             item.Name,
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		MarginRateText:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		CurrencyText:     item.Currency,
		PackSizeText:     strconv.Itoa(item.PackSize),
		VendorID:         item.VendorID,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Unit:             item.Unit,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyBasketAllocationViews(items []*LegacyBasketAllocation) []*LegacyBasketAllocationView {
	views := []*LegacyBasketAllocationView{}
	for _, item := range items {
		views = append(views, ToLegacyBasketAllocationView(item))
	}
	return views
}

func SumLegacyBasketAllocationView(view *LegacyBasketAllocationView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedRatio + parsedMarginRate + float64(parsedPackSize), nil
}

// LegacyBasketAllocationReport totals of legacy basket allocations by unit.
type LegacyBasketAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyBasketAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyBasketAllocationReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyBasketAllocationReport(title string, items []*LegacyBasketAllocation, clockValue clock.Clock) *LegacyBasketAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &LegacyBasketAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyBasketAllocationService moves legacy basket allocations through their life cycle and keeps a journal
// of what it did.
type LegacyBasketAllocationService struct {
	Store     LegacyBasketAllocationStore
	Validator *LegacyBasketAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LegacyBasketAllocationService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyBasketAllocationService) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy basket allocation %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyBasketAllocationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LegacyBasketAllocationService) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy basket allocation %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyBasketAllocationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LegacyBasketAllocationService) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLegacyBasketAllocationService(store LegacyBasketAllocationStore, clockValue clock.Clock) *LegacyBasketAllocationService {
	return &LegacyBasketAllocationService{
		Store:     store,
		Validator: DefaultLegacyBasketAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// LegacyBasketAllocationBudgetFit counts how many amounts fit in a budget of 70414.0, in order.
func LegacyBasketAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70414.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLegacyBasketAllocation runs the default retry policy against a probe that succeeds late.
func ProbeLegacyBasketAllocation() int {
	policy := retry.DefaultPolicy("legacy-basket-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LegacyBasketAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
