package rule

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

// WeightedVarianceAllocationStatus where a weighted variance allocation is in its life cycle.
type WeightedVarianceAllocationStatus string

const (
	WeightedVarianceAllocationStatusCreated   WeightedVarianceAllocationStatus = "created"
	WeightedVarianceAllocationStatusValidated WeightedVarianceAllocationStatus = "validated"
	WeightedVarianceAllocationStatusPublished WeightedVarianceAllocationStatus = "published"
	WeightedVarianceAllocationStatusRetired   WeightedVarianceAllocationStatus = "retired"
)

// WeightedVarianceAllocation is the record of a weighted variance allocation and its current status.
type WeightedVarianceAllocation struct {
	Code        string
	Title       string
	Description string
	Unit        string
	Active      bool
	Archived    bool
	Quantity    int
	Status      WeightedVarianceAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedVarianceAllocation) IsTerminal() bool {
	switch w.Status {
	case WeightedVarianceAllocationStatusRetired:
		return true
	}
	return false
}

func (w *WeightedVarianceAllocation) CanMoveTo(next WeightedVarianceAllocationStatus) bool {
	switch w.Status {
	case WeightedVarianceAllocationStatusCreated:
		return next == WeightedVarianceAllocationStatusValidated || next == WeightedVarianceAllocationStatusPublished
	case WeightedVarianceAllocationStatusValidated:
		return next == WeightedVarianceAllocationStatusPublished
	case WeightedVarianceAllocationStatusPublished:
		return next == WeightedVarianceAllocationStatusRetired
	}
	return false
}

func (w *WeightedVarianceAllocation) MoveTo(next WeightedVarianceAllocationStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted variance allocation %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedVarianceAllocation) Label() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Title)
}

func (w *WeightedVarianceAllocation) MeasuredValue() float64 {
	return float64(w.Quantity)
}

func (w *WeightedVarianceAllocation) Copy() *WeightedVarianceAllocation {
	return &WeightedVarianceAllocation{
		Code:        w.Code,
		Title:       w.Title,
		Description: w.Description,
		Unit:        w.Unit,
		Active:      w.Active,
		Archived:    w.Archived,
		Quantity:    w.Quantity,
		Status:      w.Status,
	}
}

func (w *WeightedVarianceAllocation) GroupKey() string {
	return text.Normalize(w.Unit)
}

// NewWeightedVarianceAllocation starts a weighted variance allocation in status created.
func NewWeightedVarianceAllocation(code string, title string) *WeightedVarianceAllocation {
	return &WeightedVarianceAllocation{
		Code:        code,
		Title:       title,
		Description: "",
		Unit:        "",
		Active:      false,
		Archived:    false,
		Quantity:    0,
		Status:      WeightedVarianceAllocationStatusCreated,
	}
}

// WeightedVarianceAllocationRule is a rule a weighted variance allocation must pass. Check returns its
// problems, or none.
type WeightedVarianceAllocationRule interface {
	Check(item *WeightedVarianceAllocation) []string
}

type WeightedVarianceAllocationCodeLengthRule struct {
	MaxLength int
}

var _ WeightedVarianceAllocationRule = (*WeightedVarianceAllocationCodeLengthRule)(nil)

func (w *WeightedVarianceAllocationCodeLengthRule) Check(item *WeightedVarianceAllocation) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedVarianceAllocationQuantityRangeRule struct {
	Min int
	Max int
}

var _ WeightedVarianceAllocationRule = (*WeightedVarianceAllocationQuantityRangeRule)(nil)

func (w *WeightedVarianceAllocationQuantityRangeRule) Check(item *WeightedVarianceAllocation) []string {
	value := item.Quantity
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedVarianceAllocationTitleLengthRule struct {
	MaxLength int
}

var _ WeightedVarianceAllocationRule = (*WeightedVarianceAllocationTitleLengthRule)(nil)

func (w *WeightedVarianceAllocationTitleLengthRule) Check(item *WeightedVarianceAllocation) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedVarianceAllocationValidator runs every rule of a weighted variance allocation.
type WeightedVarianceAllocationValidator struct {
	Rules []WeightedVarianceAllocationRule
}

func (w *WeightedVarianceAllocationValidator) Validate(item *WeightedVarianceAllocation) []string {
	problems := []string{}
	for _, ruleValue := range w.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (w *WeightedVarianceAllocationValidator) RequireValid(item *WeightedVarianceAllocation) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedVarianceAllocationValidator) ValidateAll(items []*WeightedVarianceAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedVarianceAllocationValidator() *WeightedVarianceAllocationValidator {
	return &WeightedVarianceAllocationValidator{
		Rules: []WeightedVarianceAllocationRule{
			&WeightedVarianceAllocationCodeLengthRule{MaxLength: 32},
			&WeightedVarianceAllocationQuantityRangeRule{Min: 255, Max: 86400},
			&WeightedVarianceAllocationTitleLengthRule{MaxLength: 86400},
		},
	}
}

// WeightedVarianceAllocationStore keeps weighted variance allocations by code.
type WeightedVarianceAllocationStore interface {
	Find(code string) (*WeightedVarianceAllocation, bool)
	Save(item *WeightedVarianceAllocation)
	Remove(code string) bool
	List() []*WeightedVarianceAllocation
}

// MemoryWeightedVarianceAllocationStore keeps records in memory, in the order they were first saved.
type MemoryWeightedVarianceAllocationStore struct {
	Items map[string]*WeightedVarianceAllocation
	Order []string
}

var _ WeightedVarianceAllocationStore = (*MemoryWeightedVarianceAllocationStore)(nil)

func (m *MemoryWeightedVarianceAllocationStore) Find(code string) (*WeightedVarianceAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedVarianceAllocationStore) Save(item *WeightedVarianceAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedVarianceAllocationStore) Remove(code string) bool {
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

func (m *MemoryWeightedVarianceAllocationStore) List() []*WeightedVarianceAllocation {
	out := []*WeightedVarianceAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedVarianceAllocationStore() WeightedVarianceAllocationStore {
	return &MemoryWeightedVarianceAllocationStore{
		Items: map[string]*WeightedVarianceAllocation{},
		Order: []string{},
	}
}

// CachedWeightedVarianceAllocationStore serves reads from a short-lived cache in front of another store.
type CachedWeightedVarianceAllocationStore struct {
	Inner  WeightedVarianceAllocationStore
	Cache  *cache.TTLCache[*WeightedVarianceAllocation]
	Hits   int
	Misses int
}

var _ WeightedVarianceAllocationStore = (*CachedWeightedVarianceAllocationStore)(nil)

func (c *CachedWeightedVarianceAllocationStore) Find(code string) (*WeightedVarianceAllocation, bool) {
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

func (c *CachedWeightedVarianceAllocationStore) Save(item *WeightedVarianceAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedVarianceAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedVarianceAllocationStore) List() []*WeightedVarianceAllocation {
	return c.Inner.List()
}

func NewCachedWeightedVarianceAllocationStore(inner WeightedVarianceAllocationStore, ttl int, clockValue clock.Clock) WeightedVarianceAllocationStore {
	return &CachedWeightedVarianceAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedVarianceAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedVarianceAllocationQuery selects weighted variance allocations. Empty fields match all.
type WeightedVarianceAllocationQuery struct {
	Unit        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (w *WeightedVarianceAllocationQuery) Matches(item *WeightedVarianceAllocation) bool {
	if w.Unit != "" && text.Normalize(item.Unit) != text.Normalize(w.Unit) {
		return false
	}
	if item.Quantity < w.MinQuantity {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedVarianceAllocationQuery) Apply(items []*WeightedVarianceAllocation) []*WeightedVarianceAllocation {
	matched := collections.Filter(items, func(candidate *WeightedVarianceAllocation) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedVarianceAllocations(store WeightedVarianceAllocationStore, query *WeightedVarianceAllocationQuery) []*WeightedVarianceAllocation {
	return query.Apply(store.List())
}

// WeightedVarianceAllocationView how screens and exports show a weighted variance allocation.
type WeightedVarianceAllocationView struct {
	Code        string
	TitleText   string
	Description string
	UnitText    string
	Active      string
	Archived    string
	Quantity    string
	StatusLabel string
}

func ToWeightedVarianceAllocationView(item *WeightedVarianceAllocation) *WeightedVarianceAllocationView {
	return &WeightedVarianceAllocationView{
		Code:        text.Truncate(item.Code, 120),
		TitleText:   item.Title,
		Description: text.Truncate(item.Description, 80),
		UnitText:    item.Unit,
		Active:      fmt.Sprintf("%v", item.Active),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedVarianceAllocationViews(items []*WeightedVarianceAllocation) []*WeightedVarianceAllocationView {
	views := []*WeightedVarianceAllocationView{}
	for _, item := range items {
		views = append(views, ToWeightedVarianceAllocationView(item))
	}
	return views
}

func SumWeightedVarianceAllocationView(view *WeightedVarianceAllocationView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// WeightedVarianceAllocationWorkflow moves weighted variance allocations through their life cycle and keeps a
// journal of what it did.
type WeightedVarianceAllocationWorkflow struct {
	Store     WeightedVarianceAllocationStore
	Validator *WeightedVarianceAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedVarianceAllocationWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedVarianceAllocationWorkflow) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted variance allocation %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedVarianceAllocationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (w *WeightedVarianceAllocationWorkflow) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted variance allocation %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedVarianceAllocationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (w *WeightedVarianceAllocationWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedVarianceAllocationWorkflow(store WeightedVarianceAllocationStore, clockValue clock.Clock) *WeightedVarianceAllocationWorkflow {
	return &WeightedVarianceAllocationWorkflow{
		Store:     store,
		Validator: DefaultWeightedVarianceAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeWeightedVarianceAllocationCode puts a weighted variance allocation code in its canonical WVA-
// form.
func NormalizeWeightedVarianceAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WVA-") {
		return clean
	}
	return fmt.Sprintf("WVA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func WeightedVarianceAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// WeightedVarianceAllocationBudgetFit counts how many amounts fit in a budget of 91280.0, in order.
func WeightedVarianceAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91280.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyWeightedVarianceAllocation names the band a weighted variance allocation score falls in.
func ClassifyWeightedVarianceAllocation(score float64) string {
	if score < 63.5 {
		return "minimal"
	}
	if score < 69.8 {
		return "critical"
	}
	if score < 77.3 {
		return "medium"
	}
	return "watch"
}
