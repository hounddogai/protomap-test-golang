package reservation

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

// PromoPlanAdjustmentStatus where a promo plan adjustment is in its life cycle.
type PromoPlanAdjustmentStatus string

const (
	PromoPlanAdjustmentStatusPlanned    PromoPlanAdjustmentStatus = "planned"
	PromoPlanAdjustmentStatusScheduled  PromoPlanAdjustmentStatus = "scheduled"
	PromoPlanAdjustmentStatusInProgress PromoPlanAdjustmentStatus = "in_progress"
	PromoPlanAdjustmentStatusCompleted  PromoPlanAdjustmentStatus = "completed"
	PromoPlanAdjustmentStatusCancelled  PromoPlanAdjustmentStatus = "cancelled"
)

// PromoPlanAdjustment is one promo plan adjustment, with what the planners need to act on it.
type PromoPlanAdjustment struct {
	Code       string
	Label      string
	Pinned     bool
	Amount     float64
	Rate       float64
	BasketSize int
	Unit       string
	Brand      string
	Minimum    float64
	Segment    string
	Status     PromoPlanAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanAdjustment) IsTerminal() bool {
	switch p.Status {
	case PromoPlanAdjustmentStatusCancelled:
		return true
	}
	return false
}

func (p *PromoPlanAdjustment) CanMoveTo(next PromoPlanAdjustmentStatus) bool {
	switch p.Status {
	case PromoPlanAdjustmentStatusPlanned:
		return next == PromoPlanAdjustmentStatusInProgress
	case PromoPlanAdjustmentStatusScheduled:
		switch next {
		case PromoPlanAdjustmentStatusInProgress:
			return true
		}
		return false
	case PromoPlanAdjustmentStatusInProgress:
		switch next {
		case PromoPlanAdjustmentStatusCompleted:
			return true
		}
		return false
	case PromoPlanAdjustmentStatusCompleted:
		return next == PromoPlanAdjustmentStatusCancelled
	}
	return false
}

func (p *PromoPlanAdjustment) MoveTo(next PromoPlanAdjustmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan adjustment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "promo plan adjustment", p.Code)
}

func (p *PromoPlanAdjustment) EffectiveExposure() float64 {
	return math.Round((p.Minimum-p.Amount)*100) / 100
}

func (p *PromoPlanAdjustment) Copy() *PromoPlanAdjustment {
	return &PromoPlanAdjustment{
		Code:       p.Code,
		Label:      p.Label,
		Pinned:     p.Pinned,
		Amount:     p.Amount,
		Rate:       p.Rate,
		BasketSize: p.BasketSize,
		Unit:       p.Unit,
		Brand:      p.Brand,
		Minimum:    p.Minimum,
		Segment:    p.Segment,
		Status:     p.Status,
	}
}

func (p *PromoPlanAdjustment) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPromoPlanAdjustment starts a promo plan adjustment in status planned.
func NewPromoPlanAdjustment(code string, label string) *PromoPlanAdjustment {
	return &PromoPlanAdjustment{
		Code:       code,
		Label:      label,
		Pinned:     false,
		Amount:     0.0,
		Rate:       0.0,
		BasketSize: 0,
		Unit:       "",
		Brand:      "",
		Minimum:    0.0,
		Segment:    "",
		Status:     PromoPlanAdjustmentStatusPlanned,
	}
}

// PromoPlanAdjustmentRule is a rule a promo plan adjustment must pass. Check returns its problems, or none.
type PromoPlanAdjustmentRule interface {
	Check(item *PromoPlanAdjustment) []string
}

type PromoPlanAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ PromoPlanAdjustmentRule = (*PromoPlanAdjustmentLabelLengthRule)(nil)

func (p *PromoPlanAdjustmentLabelLengthRule) Check(item *PromoPlanAdjustment) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanAdjustmentRateRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanAdjustmentRule = (*PromoPlanAdjustmentRateRangeRule)(nil)

func (p *PromoPlanAdjustmentRateRangeRule) Check(item *PromoPlanAdjustment) []string {
	value := item.Rate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanAdjustmentBrandLengthRule struct {
	MaxLength int
}

var _ PromoPlanAdjustmentRule = (*PromoPlanAdjustmentBrandLengthRule)(nil)

func (p *PromoPlanAdjustmentBrandLengthRule) Check(item *PromoPlanAdjustment) []string {
	size := len(item.Brand)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanAdjustmentAllowedCodeRule struct {
	Allowed []string
}

var _ PromoPlanAdjustmentRule = (*PromoPlanAdjustmentAllowedCodeRule)(nil)

func (p *PromoPlanAdjustmentAllowedCodeRule) Check(item *PromoPlanAdjustment) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type PromoPlanAdjustmentUnitLengthRule struct {
	MaxLength int
}

var _ PromoPlanAdjustmentRule = (*PromoPlanAdjustmentUnitLengthRule)(nil)

func (p *PromoPlanAdjustmentUnitLengthRule) Check(item *PromoPlanAdjustment) []string {
	size := len(item.Unit)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanAdjustmentRule = (*PromoPlanAdjustmentCodePrefixRule)(nil)

func (p *PromoPlanAdjustmentCodePrefixRule) Check(item *PromoPlanAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PromoPlanAdjustmentValidator runs every rule of a promo plan adjustment.
type PromoPlanAdjustmentValidator struct {
	Rules []PromoPlanAdjustmentRule
}

func (p *PromoPlanAdjustmentValidator) Validate(item *PromoPlanAdjustment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PromoPlanAdjustmentValidator) RequireValid(item *PromoPlanAdjustment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanAdjustmentValidator) ValidateAll(items []*PromoPlanAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanAdjustmentValidator() *PromoPlanAdjustmentValidator {
	return &PromoPlanAdjustmentValidator{
		Rules: []PromoPlanAdjustmentRule{
			&PromoPlanAdjustmentLabelLengthRule{MaxLength: 32},
			&PromoPlanAdjustmentRateRangeRule{Min: 8.0, Max: 3717.3},
			&PromoPlanAdjustmentBrandLengthRule{MaxLength: 1000},
			&PromoPlanAdjustmentAllowedCodeRule{Allowed: []string{}},
			&PromoPlanAdjustmentUnitLengthRule{MaxLength: 86400},
			&PromoPlanAdjustmentCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// PromoPlanAdjustmentStore keeps promo plan adjustments by code.
type PromoPlanAdjustmentStore interface {
	Find(code string) (*PromoPlanAdjustment, bool)
	Save(item *PromoPlanAdjustment)
	Remove(code string) bool
	List() []*PromoPlanAdjustment
}

// MemoryPromoPlanAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanAdjustmentStore struct {
	Items map[string]*PromoPlanAdjustment
	Order []string
}

var _ PromoPlanAdjustmentStore = (*MemoryPromoPlanAdjustmentStore)(nil)

func (m *MemoryPromoPlanAdjustmentStore) Find(code string) (*PromoPlanAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanAdjustmentStore) Save(item *PromoPlanAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanAdjustmentStore) List() []*PromoPlanAdjustment {
	out := []*PromoPlanAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanAdjustmentStore() PromoPlanAdjustmentStore {
	return &MemoryPromoPlanAdjustmentStore{Items: map[string]*PromoPlanAdjustment{}, Order: []string{}}
}

// CachedPromoPlanAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanAdjustmentStore struct {
	Inner  PromoPlanAdjustmentStore
	Cache  *cache.TTLCache[*PromoPlanAdjustment]
	Hits   int
	Misses int
}

var _ PromoPlanAdjustmentStore = (*CachedPromoPlanAdjustmentStore)(nil)

func (c *CachedPromoPlanAdjustmentStore) Find(code string) (*PromoPlanAdjustment, bool) {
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

func (c *CachedPromoPlanAdjustmentStore) Save(item *PromoPlanAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanAdjustmentStore) List() []*PromoPlanAdjustment {
	return c.Inner.List()
}

func NewCachedPromoPlanAdjustmentStore(inner PromoPlanAdjustmentStore, ttl int, clockValue clock.Clock) PromoPlanAdjustmentStore {
	return &CachedPromoPlanAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanAdjustmentQuery selects promo plan adjustments. Empty fields match all.
type PromoPlanAdjustmentQuery struct {
	Unit     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PromoPlanAdjustmentQuery) Matches(item *PromoPlanAdjustment) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanAdjustmentQuery) Apply(items []*PromoPlanAdjustment) []*PromoPlanAdjustment {
	matched := collections.Filter(items, func(candidate *PromoPlanAdjustment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanAdjustments(store PromoPlanAdjustmentStore, query *PromoPlanAdjustmentQuery) []*PromoPlanAdjustment {
	return query.Apply(store.List())
}

// PromoPlanAdjustmentView how screens and exports show a promo plan adjustment.
type PromoPlanAdjustmentView struct {
	Code        string
	Label       string
	PinnedText  string
	AmountText  string
	Rate        string
	BasketSize  string
	Unit        string
	BrandText   string
	Minimum     string
	Segment     string
	StatusLabel string
}

func ToPromoPlanAdjustmentView(item *PromoPlanAdjustment) *PromoPlanAdjustmentView {
	return &PromoPlanAdjustmentView{
		Code:        text.Truncate(item.Code, 64),
		Label:       item.Label,
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		BasketSize:  strconv.Itoa(item.BasketSize),
		Unit:        text.Truncate(item.Unit, 80),
		BrandText:   item.Brand,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Segment:     item.Segment,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanAdjustmentViews(items []*PromoPlanAdjustment) []*PromoPlanAdjustmentView {
	views := []*PromoPlanAdjustmentView{}
	for _, item := range items {
		views = append(views, ToPromoPlanAdjustmentView(item))
	}
	return views
}

func SumPromoPlanAdjustmentView(view *PromoPlanAdjustmentView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedAmount + parsedRate + float64(parsedBasketSize), nil
}

// PromoPlanAdjustmentReport totals of promo plan adjustments by unit.
type PromoPlanAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanAdjustmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanAdjustmentReport(title string, items []*PromoPlanAdjustment, clockValue clock.Clock) *PromoPlanAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanAdjustment) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PromoPlanAdjustmentService moves promo plan adjustments through their life cycle and keeps a journal of
// what it did.
type PromoPlanAdjustmentService struct {
	Store     PromoPlanAdjustmentStore
	Validator *PromoPlanAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PromoPlanAdjustmentService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanAdjustmentService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan adjustment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanAdjustmentStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PromoPlanAdjustmentService) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan adjustment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanAdjustmentStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PromoPlanAdjustmentService) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPromoPlanAdjustmentService(store PromoPlanAdjustmentStore, clockValue clock.Clock) *PromoPlanAdjustmentService {
	return &PromoPlanAdjustmentService{
		Store:     store,
		Validator: DefaultPromoPlanAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PromoPlanAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// PromoPlanAdjustmentBudgetFit counts how many amounts fit in a budget of 80890.0, in order.
func PromoPlanAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80890.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PromoPlanAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
