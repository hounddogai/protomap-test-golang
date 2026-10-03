// Package mapping holds the variance mapping records of ledgerops's variance work, and the rules, stores, and
// calculations around them.
package mapping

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

// VarianceMappingStatus where a variance mapping is in its life cycle.
type VarianceMappingStatus string

const (
	VarianceMappingStatusPlanned    VarianceMappingStatus = "planned"
	VarianceMappingStatusScheduled  VarianceMappingStatus = "scheduled"
	VarianceMappingStatusInProgress VarianceMappingStatus = "in_progress"
	VarianceMappingStatusCompleted  VarianceMappingStatus = "completed"
	VarianceMappingStatusCancelled  VarianceMappingStatus = "cancelled"
)

// VarianceMapping is one variance mapping, with what the planners need to act on it.
type VarianceMapping struct {
	Code       string
	Label      string
	Amount     float64
	Currency   string
	WindowDays int
	Unit       string
	Attributes map[string]string
	Source     string
	Timezone   string
	BasketSize int
	Status     VarianceMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceMapping) IsTerminal() bool {
	switch v.Status {
	case VarianceMappingStatusCancelled:
		return true
	}
	return false
}

func (v *VarianceMapping) CanMoveTo(next VarianceMappingStatus) bool {
	switch v.Status {
	case VarianceMappingStatusPlanned:
		switch next {
		case VarianceMappingStatusCancelled:
			return true
		}
		return false
	case VarianceMappingStatusScheduled:
		switch next {
		case VarianceMappingStatusCompleted, VarianceMappingStatusCancelled:
			return true
		}
		return false
	case VarianceMappingStatusInProgress:
		switch next {
		case VarianceMappingStatusCompleted:
			return true
		}
		return false
	case VarianceMappingStatusCompleted:
		return next == VarianceMappingStatusCancelled
	}
	return false
}

func (v *VarianceMapping) MoveTo(next VarianceMappingStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance mapping %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceMapping) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", v.Code, v.Label)
}

func (v *VarianceMapping) Attribute(key string, fallback string) string {
	found, ok := v.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (v *VarianceMapping) EffectiveExposure() float64 {
	return math.Round((v.Amount-float64(v.BasketSize))*100) / 100
}

func (v *VarianceMapping) Copy() *VarianceMapping {
	return &VarianceMapping{
		Code:       v.Code,
		Label:      v.Label,
		Amount:     v.Amount,
		Currency:   v.Currency,
		WindowDays: v.WindowDays,
		Unit:       v.Unit,
		Attributes: v.Attributes,
		Source:     v.Source,
		Timezone:   v.Timezone,
		BasketSize: v.BasketSize,
		Status:     v.Status,
	}
}

func (v *VarianceMapping) GroupKey() string {
	return text.Normalize(v.Unit)
}

// NewVarianceMapping starts a variance mapping in status planned.
func NewVarianceMapping(code string, label string) *VarianceMapping {
	return &VarianceMapping{
		Code:       code,
		Label:      label,
		Amount:     0.0,
		Currency:   "",
		WindowDays: 0,
		Unit:       "",
		Attributes: map[string]string{},
		Source:     "",
		Timezone:   "",
		BasketSize: 0,
		Status:     VarianceMappingStatusPlanned,
	}
}

// VarianceMappingRule is a rule a variance mapping must pass. Check returns its problems, or none.
type VarianceMappingRule interface {
	Check(item *VarianceMapping) []string
}

type VarianceMappingAmountRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceMappingRule = (*VarianceMappingAmountRangeRule)(nil)

func (v *VarianceMappingAmountRangeRule) Check(item *VarianceMapping) []string {
	value := item.Amount
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceMappingWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ VarianceMappingRule = (*VarianceMappingWindowDaysRangeRule)(nil)

func (v *VarianceMappingWindowDaysRangeRule) Check(item *VarianceMapping) []string {
	value := item.WindowDays
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceMappingRequiredCurrencyRule struct {
	Message string
}

var _ VarianceMappingRule = (*VarianceMappingRequiredCurrencyRule)(nil)

func (v *VarianceMappingRequiredCurrencyRule) Check(item *VarianceMapping) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceMappingCodeLengthRule struct {
	MaxLength int
}

var _ VarianceMappingRule = (*VarianceMappingCodeLengthRule)(nil)

func (v *VarianceMappingCodeLengthRule) Check(item *VarianceMapping) []string {
	size := len(item.Code)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceMappingBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ VarianceMappingRule = (*VarianceMappingBasketSizeRangeRule)(nil)

func (v *VarianceMappingBasketSizeRangeRule) Check(item *VarianceMapping) []string {
	value := item.BasketSize
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceMappingCurrencyLengthRule struct {
	MaxLength int
}

var _ VarianceMappingRule = (*VarianceMappingCurrencyLengthRule)(nil)

func (v *VarianceMappingCurrencyLengthRule) Check(item *VarianceMapping) []string {
	size := len(item.Currency)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceMappingValidator runs every rule of a variance mapping.
type VarianceMappingValidator struct {
	Rules []VarianceMappingRule
}

func (v *VarianceMappingValidator) Validate(item *VarianceMapping) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceMappingValidator) RequireValid(item *VarianceMapping) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceMappingValidator) ValidateAll(items []*VarianceMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceMappingValidator() *VarianceMappingValidator {
	return &VarianceMappingValidator{
		Rules: []VarianceMappingRule{
			&VarianceMappingAmountRangeRule{Min: 8.7, Max: 1730.4},
			&VarianceMappingWindowDaysRangeRule{Min: 16, Max: 86400},
			&VarianceMappingRequiredCurrencyRule{Message: "variance mapping needs an entry"},
			&VarianceMappingCodeLengthRule{MaxLength: 1000},
			&VarianceMappingBasketSizeRangeRule{Min: 255, Max: 1000},
			&VarianceMappingCurrencyLengthRule{MaxLength: 255},
		},
	}
}

// VarianceMappingStore keeps variance mappings by code.
type VarianceMappingStore interface {
	Find(code string) (*VarianceMapping, bool)
	Save(item *VarianceMapping)
	Remove(code string) bool
	List() []*VarianceMapping
}

// MemoryVarianceMappingStore keeps records in memory, in the order they were first saved.
type MemoryVarianceMappingStore struct {
	Items map[string]*VarianceMapping
	Order []string
}

var _ VarianceMappingStore = (*MemoryVarianceMappingStore)(nil)

func (m *MemoryVarianceMappingStore) Find(code string) (*VarianceMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceMappingStore) Save(item *VarianceMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceMappingStore) Remove(code string) bool {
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

func (m *MemoryVarianceMappingStore) List() []*VarianceMapping {
	out := []*VarianceMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceMappingStore() VarianceMappingStore {
	return &MemoryVarianceMappingStore{Items: map[string]*VarianceMapping{}, Order: []string{}}
}

// CachedVarianceMappingStore serves reads from a short-lived cache in front of another store.
type CachedVarianceMappingStore struct {
	Inner  VarianceMappingStore
	Cache  *cache.TTLCache[*VarianceMapping]
	Hits   int
	Misses int
}

var _ VarianceMappingStore = (*CachedVarianceMappingStore)(nil)

func (c *CachedVarianceMappingStore) Find(code string) (*VarianceMapping, bool) {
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

func (c *CachedVarianceMappingStore) Save(item *VarianceMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceMappingStore) List() []*VarianceMapping {
	return c.Inner.List()
}

func NewCachedVarianceMappingStore(inner VarianceMappingStore, ttl int, clockValue clock.Clock) VarianceMappingStore {
	return &CachedVarianceMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceMapping](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceMappingQuery selects variance mappings. Empty fields match all.
type VarianceMappingQuery struct {
	Unit          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (v *VarianceMappingQuery) Matches(item *VarianceMapping) bool {
	if v.Unit != "" && text.Normalize(item.Unit) != text.Normalize(v.Unit) {
		return false
	}
	if item.WindowDays < v.MinWindowDays {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceMappingQuery) Apply(items []*VarianceMapping) []*VarianceMapping {
	matched := collections.Filter(items, func(candidate *VarianceMapping) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceMappings(store VarianceMappingStore, query *VarianceMappingQuery) []*VarianceMapping {
	return query.Apply(store.List())
}

// VarianceMappingView how screens and exports show a variance mapping.
type VarianceMappingView struct {
	Code           string
	Label          string
	Amount         string
	Currency       string
	WindowDaysText string
	Unit           string
	Source         string
	Timezone       string
	BasketSize     string
	StatusLabel    string
}

func ToVarianceMappingView(item *VarianceMapping) *VarianceMappingView {
	return &VarianceMappingView{
		Code:           item.Code,
		Label:          item.Label,
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Currency:       item.Currency,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Unit:           item.Unit,
		Source:         item.Source,
		Timezone:       item.Timezone,
		BasketSize:     strconv.Itoa(item.BasketSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceMappingViews(items []*VarianceMapping) []*VarianceMappingView {
	views := []*VarianceMappingView{}
	for _, item := range items {
		views = append(views, ToVarianceMappingView(item))
	}
	return views
}

func SumVarianceMappingView(view *VarianceMappingView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedAmount + float64(parsedWindowDays) + float64(parsedBasketSize), nil
}

// VarianceMappingReport totals of variance mappings by unit.
type VarianceMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceMappingReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceMappingReport(title string, items []*VarianceMapping, clockValue clock.Clock) *VarianceMappingReport {
	groups := collections.GroupBy(items, func(entry *VarianceMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceMapping) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceMappingService moves variance mappings through their life cycle and keeps a journal of what it did.
type VarianceMappingService struct {
	Store     VarianceMappingStore
	Validator *VarianceMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceMappingService) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceMappingService) Open(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance mapping %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceMappingStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (v *VarianceMappingService) Settle(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance mapping %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceMappingStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (v *VarianceMappingService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceMappingService(store VarianceMappingStore, clockValue clock.Clock) *VarianceMappingService {
	return &VarianceMappingService{
		Store:     store,
		Validator: DefaultVarianceMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// VarianceMappingBudgetFit counts how many amounts fit in a budget of 23150.0, in order.
func VarianceMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23150.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func VarianceMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizeVarianceMappingCode puts a variance mapping code in its canonical VM- form.
func NormalizeVarianceMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VM-") {
		return clean
	}
	return fmt.Sprintf("VM-%v", strings.ReplaceAll(clean, " ", "-"))
}
