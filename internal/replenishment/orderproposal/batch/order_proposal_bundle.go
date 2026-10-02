package batch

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

// OrderProposalBundleStatus where a order proposal bundle is in its life cycle.
type OrderProposalBundleStatus string

const (
	OrderProposalBundleStatusRequested OrderProposalBundleStatus = "requested"
	OrderProposalBundleStatusGranted   OrderProposalBundleStatus = "granted"
	OrderProposalBundleStatusRevoked   OrderProposalBundleStatus = "revoked"
	OrderProposalBundleStatusExpired   OrderProposalBundleStatus = "expired"
)

// OrderProposalBundle is a order proposal bundle. Its code is unique within a tenant.
type OrderProposalBundle struct {
	Code        string
	Title       string
	Budget      float64
	Brand       string
	Unit        string
	Attempts    int
	ExternalRef string
	Status      OrderProposalBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalBundle) IsTerminal() bool {
	switch o.Status {
	case OrderProposalBundleStatusExpired:
		return true
	}
	return false
}

func (o *OrderProposalBundle) CanMoveTo(next OrderProposalBundleStatus) bool {
	switch o.Status {
	case OrderProposalBundleStatusRequested:
		switch next {
		case OrderProposalBundleStatusGranted, OrderProposalBundleStatusExpired:
			return true
		}
		return false
	case OrderProposalBundleStatusGranted:
		return next == OrderProposalBundleStatusRevoked || next == OrderProposalBundleStatusExpired
	case OrderProposalBundleStatusRevoked:
		switch next {
		case OrderProposalBundleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalBundle) MoveTo(next OrderProposalBundleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal bundle %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalBundle) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Title)
}

func (o *OrderProposalBundle) EffectiveLoad() float64 {
	return math.Round(float64(o.Attempts)*o.Budget*100) / 100
}

func (o *OrderProposalBundle) Copy() *OrderProposalBundle {
	return &OrderProposalBundle{
		Code:        o.Code,
		Title:       o.Title,
		Budget:      o.Budget,
		Brand:       o.Brand,
		Unit:        o.Unit,
		Attempts:    o.Attempts,
		ExternalRef: o.ExternalRef,
		Status:      o.Status,
	}
}

func (o *OrderProposalBundle) GroupKey() string {
	return text.Normalize(o.Unit)
}

// NewOrderProposalBundle starts a order proposal bundle in status requested.
func NewOrderProposalBundle(code string, title string) *OrderProposalBundle {
	return &OrderProposalBundle{
		Code:        code,
		Title:       title,
		Budget:      0.0,
		Brand:       "",
		Unit:        "",
		Attempts:    0,
		ExternalRef: "",
		Status:      OrderProposalBundleStatusRequested,
	}
}

// OrderProposalBundleRule is a rule a order proposal bundle must pass. Check returns its problems, or none.
type OrderProposalBundleRule interface {
	Check(item *OrderProposalBundle) []string
}

type OrderProposalBundleCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalBundleRule = (*OrderProposalBundleCodeLengthRule)(nil)

func (o *OrderProposalBundleCodeLengthRule) Check(item *OrderProposalBundle) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalBundleBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalBundleRule = (*OrderProposalBundleBudgetRangeRule)(nil)

func (o *OrderProposalBundleBudgetRangeRule) Check(item *OrderProposalBundle) []string {
	value := item.Budget
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalBundleUnitLengthRule struct {
	MaxLength int
}

var _ OrderProposalBundleRule = (*OrderProposalBundleUnitLengthRule)(nil)

func (o *OrderProposalBundleUnitLengthRule) Check(item *OrderProposalBundle) []string {
	size := len(item.Unit)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalBundleCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalBundleRule = (*OrderProposalBundleCodePrefixRule)(nil)

func (o *OrderProposalBundleCodePrefixRule) Check(item *OrderProposalBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OrderProposalBundleRequiredBrandRule struct {
	Message string
}

var _ OrderProposalBundleRule = (*OrderProposalBundleRequiredBrandRule)(nil)

func (o *OrderProposalBundleRequiredBrandRule) Check(item *OrderProposalBundle) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalBundleValidator runs every rule of a order proposal bundle.
type OrderProposalBundleValidator struct {
	Rules []OrderProposalBundleRule
}

func (o *OrderProposalBundleValidator) Validate(item *OrderProposalBundle) []string {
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

func (o *OrderProposalBundleValidator) RequireValid(item *OrderProposalBundle) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalBundleValidator) ValidateAll(items []*OrderProposalBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalBundleValidator() *OrderProposalBundleValidator {
	return &OrderProposalBundleValidator{
		Rules: []OrderProposalBundleRule{
			&OrderProposalBundleCodeLengthRule{MaxLength: 1000},
			&OrderProposalBundleBudgetRangeRule{Min: 0.0, Max: 2106.7},
			&OrderProposalBundleUnitLengthRule{MaxLength: 3600},
			&OrderProposalBundleCodePrefixRule{Prefix: "Q"},
			&OrderProposalBundleRequiredBrandRule{Message: "order proposal bundle needs an entry"},
		},
	}
}

// OrderProposalBundleStore keeps order proposal bundles by code.
type OrderProposalBundleStore interface {
	Find(code string) (*OrderProposalBundle, bool)
	Save(item *OrderProposalBundle)
	Remove(code string) bool
	List() []*OrderProposalBundle
}

// MemoryOrderProposalBundleStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalBundleStore struct {
	Items map[string]*OrderProposalBundle
	Order []string
}

var _ OrderProposalBundleStore = (*MemoryOrderProposalBundleStore)(nil)

func (m *MemoryOrderProposalBundleStore) Find(code string) (*OrderProposalBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalBundleStore) Save(item *OrderProposalBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalBundleStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalBundleStore) List() []*OrderProposalBundle {
	out := []*OrderProposalBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalBundleStore() OrderProposalBundleStore {
	return &MemoryOrderProposalBundleStore{Items: map[string]*OrderProposalBundle{}, Order: []string{}}
}

// CachedOrderProposalBundleStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalBundleStore struct {
	Inner  OrderProposalBundleStore
	Cache  *cache.TTLCache[*OrderProposalBundle]
	Hits   int
	Misses int
}

var _ OrderProposalBundleStore = (*CachedOrderProposalBundleStore)(nil)

func (c *CachedOrderProposalBundleStore) Find(code string) (*OrderProposalBundle, bool) {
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

func (c *CachedOrderProposalBundleStore) Save(item *OrderProposalBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalBundleStore) List() []*OrderProposalBundle {
	return c.Inner.List()
}

func NewCachedOrderProposalBundleStore(inner OrderProposalBundleStore, ttl int, clockValue clock.Clock) OrderProposalBundleStore {
	return &CachedOrderProposalBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalBundleQuery selects order proposal bundles. Empty fields match all.
type OrderProposalBundleQuery struct {
	Unit        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (o *OrderProposalBundleQuery) Matches(item *OrderProposalBundle) bool {
	if o.Unit != "" && text.Normalize(item.Unit) != text.Normalize(o.Unit) {
		return false
	}
	if item.Attempts < o.MinAttempts {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalBundleQuery) Apply(items []*OrderProposalBundle) []*OrderProposalBundle {
	matched := collections.Filter(items, func(candidate *OrderProposalBundle) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalBundles(store OrderProposalBundleStore, query *OrderProposalBundleQuery) []*OrderProposalBundle {
	return query.Apply(store.List())
}

// OrderProposalBundleReport totals of order proposal bundles by unit.
type OrderProposalBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalBundleReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"unit", "count", "total", "share"})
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

func BuildOrderProposalBundleReport(title string, items []*OrderProposalBundle, clockValue clock.Clock) *OrderProposalBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &OrderProposalBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalBundleService moves order proposal bundles through their life cycle and keeps a journal of
// what it did.
type OrderProposalBundleService struct {
	Store     OrderProposalBundleStore
	Validator *OrderProposalBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalBundleService) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalBundleService) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal bundle %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OrderProposalBundleService) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal bundle %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OrderProposalBundleService) Scan(cutoff int) int {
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

func NewOrderProposalBundleService(store OrderProposalBundleStore, clockValue clock.Clock) *OrderProposalBundleService {
	return &OrderProposalBundleService{
		Store:     store,
		Validator: DefaultOrderProposalBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// OrderProposalBundleBudgetFit counts how many amounts fit in a budget of 58175.0, in order.
func OrderProposalBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 58175.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OrderProposalBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
