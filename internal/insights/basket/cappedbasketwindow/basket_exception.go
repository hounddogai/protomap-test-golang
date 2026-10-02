package cappedbasketwindow

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketExceptionStatus where a basket exception is in its life cycle.
type BasketExceptionStatus string

const (
	BasketExceptionStatusDraft     BasketExceptionStatus = "draft"
	BasketExceptionStatusPending   BasketExceptionStatus = "pending"
	BasketExceptionStatusActive    BasketExceptionStatus = "active"
	BasketExceptionStatusSuspended BasketExceptionStatus = "suspended"
	BasketExceptionStatusClosed    BasketExceptionStatus = "closed"
)

// BasketException is the record of a basket exception and its current status.
type BasketException struct {
	Code         string
	Name         string
	ReorderPoint int
	Margin       float64
	Title        string
	Visible      bool
	Ratio        float64
	SKU          string
	FloorValue   float64
	UpdatedAt    int
	Status       BasketExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketException) IsTerminal() bool {
	switch b.Status {
	case BasketExceptionStatusClosed:
		return true
	}
	return false
}

func (b *BasketException) CanMoveTo(next BasketExceptionStatus) bool {
	switch b.Status {
	case BasketExceptionStatusDraft:
		return next == BasketExceptionStatusSuspended || next == BasketExceptionStatusClosed
	case BasketExceptionStatusPending:
		switch next {
		case BasketExceptionStatusSuspended:
			return true
		}
		return false
	case BasketExceptionStatusActive:
		switch next {
		case BasketExceptionStatusSuspended, BasketExceptionStatusClosed:
			return true
		}
		return false
	case BasketExceptionStatusSuspended:
		return next == BasketExceptionStatusClosed
	}
	return false
}

func (b *BasketException) MoveTo(next BasketExceptionStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket exception %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (b *BasketException) Label() string {
	return fmt.Sprintf("%v %v", "basket exception", b.Code)
}

func (b *BasketException) WeightedValue() float64 {
	return math.Round((float64(b.UpdatedAt)+b.Ratio)*100) / 100
}

func (b *BasketException) Copy() *BasketException {
	return &BasketException{
		Code:         b.Code,
		Name:         b.Name,
		ReorderPoint: b.ReorderPoint,
		Margin:       b.Margin,
		Title:        b.Title,
		Visible:      b.Visible,
		Ratio:        b.Ratio,
		SKU:          b.SKU,
		FloorValue:   b.FloorValue,
		UpdatedAt:    b.UpdatedAt,
		Status:       b.Status,
	}
}

func (b *BasketException) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketException starts a basket exception in status draft.
func NewBasketException(code string, name string) *BasketException {
	return &BasketException{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Margin:       0.0,
		Title:        "",
		Visible:      false,
		Ratio:        0.0,
		SKU:          "",
		FloorValue:   0.0,
		UpdatedAt:    0,
		Status:       BasketExceptionStatusDraft,
	}
}

// BasketExceptionRule is a rule a basket exception must pass. Check returns its problems, or none.
type BasketExceptionRule interface {
	Check(item *BasketException) []string
}

type BasketExceptionVisibleGuardRule struct {
	Limit int
}

var _ BasketExceptionRule = (*BasketExceptionVisibleGuardRule)(nil)

func (b *BasketExceptionVisibleGuardRule) Check(item *BasketException) []string {
	if item.Visible && item.ReorderPoint > b.Limit {
		return []string{fmt.Sprintf("reorder point %v exceeds %v while visible", item.ReorderPoint, b.Limit)}
	}
	return []string{}
}

type BasketExceptionTitleLengthRule struct {
	MaxLength int
}

var _ BasketExceptionRule = (*BasketExceptionTitleLengthRule)(nil)

func (b *BasketExceptionTitleLengthRule) Check(item *BasketException) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketExceptionAllowedSKURule struct {
	Allowed []string
}

var _ BasketExceptionRule = (*BasketExceptionAllowedSKURule)(nil)

func (b *BasketExceptionAllowedSKURule) Check(item *BasketException) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is missing", item.SKU)}
	}
	return []string{}
}

// BasketExceptionValidator runs every rule of a basket exception.
type BasketExceptionValidator struct {
	Rules []BasketExceptionRule
}

func (b *BasketExceptionValidator) Validate(item *BasketException) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketExceptionValidator) RequireValid(item *BasketException) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketExceptionValidator) ValidateAll(items []*BasketException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketExceptionValidator() *BasketExceptionValidator {
	return &BasketExceptionValidator{
		Rules: []BasketExceptionRule{
			&BasketExceptionVisibleGuardRule{Limit: 16},
			&BasketExceptionTitleLengthRule{MaxLength: 64},
			&BasketExceptionAllowedSKURule{Allowed: []string{"tiered"}},
		},
	}
}

// BasketExceptionStore keeps basket exceptions by code.
type BasketExceptionStore interface {
	Find(code string) (*BasketException, bool)
	Save(item *BasketException)
	Remove(code string) bool
	List() []*BasketException
}

// MemoryBasketExceptionStore keeps records in memory, in the order they were first saved.
type MemoryBasketExceptionStore struct {
	Items map[string]*BasketException
	Order []string
}

var _ BasketExceptionStore = (*MemoryBasketExceptionStore)(nil)

func (m *MemoryBasketExceptionStore) Find(code string) (*BasketException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketExceptionStore) Save(item *BasketException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketExceptionStore) Remove(code string) bool {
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

func (m *MemoryBasketExceptionStore) List() []*BasketException {
	out := []*BasketException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketExceptionStore() BasketExceptionStore {
	return &MemoryBasketExceptionStore{Items: map[string]*BasketException{}, Order: []string{}}
}

// CachedBasketExceptionStore serves reads from a short-lived cache in front of another store.
type CachedBasketExceptionStore struct {
	Inner  BasketExceptionStore
	Cache  *cache.TTLCache[*BasketException]
	Hits   int
	Misses int
}

var _ BasketExceptionStore = (*CachedBasketExceptionStore)(nil)

func (c *CachedBasketExceptionStore) Find(code string) (*BasketException, bool) {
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

func (c *CachedBasketExceptionStore) Save(item *BasketException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketExceptionStore) List() []*BasketException {
	return c.Inner.List()
}

func NewCachedBasketExceptionStore(inner BasketExceptionStore, ttl int, clockValue clock.Clock) BasketExceptionStore {
	return &CachedBasketExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketExceptionQuery selects basket exceptions. Empty fields match all.
type BasketExceptionQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (b *BasketExceptionQuery) Matches(item *BasketException) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.UpdatedAt < b.MinUpdatedAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketExceptionQuery) Apply(items []*BasketException) []*BasketException {
	matched := collections.Filter(items, func(candidate *BasketException) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketExceptions(store BasketExceptionStore, query *BasketExceptionQuery) []*BasketException {
	return query.Apply(store.List())
}

// BasketExceptionAdjuster is one step of the basket exception calculation.
type BasketExceptionAdjuster interface {
	Describe() string
	Adjust(item *BasketException, value float64) float64
}

type MinimumBasketExceptionAdjuster struct {
	Minimum float64
}

var _ BasketExceptionAdjuster = (*MinimumBasketExceptionAdjuster)(nil)

func (m *MinimumBasketExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketExceptionAdjuster) Adjust(item *BasketException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingBasketExceptionAdjuster struct {
	Step float64
}

var _ BasketExceptionAdjuster = (*RoundingBasketExceptionAdjuster)(nil)

func (r *RoundingBasketExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketExceptionAdjuster) Adjust(item *BasketException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapBasketExceptionAdjuster struct {
	Cap float64
}

var _ BasketExceptionAdjuster = (*CapBasketExceptionAdjuster)(nil)

func (c *CapBasketExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketExceptionAdjuster) Adjust(item *BasketException, value float64) float64 {
	return min(value, c.Cap)
}

type BasketExceptionRatioOffsetAdjuster struct {
	Weight float64
}

var _ BasketExceptionAdjuster = (*BasketExceptionRatioOffsetAdjuster)(nil)

func (b *BasketExceptionRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", b.Weight)
}

func (b *BasketExceptionRatioOffsetAdjuster) Adjust(item *BasketException, value float64) float64 {
	return value + item.Ratio*b.Weight
}

type PercentBasketExceptionAdjuster struct {
	Percent float64
}

var _ BasketExceptionAdjuster = (*PercentBasketExceptionAdjuster)(nil)

func (p *PercentBasketExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketExceptionAdjuster) Adjust(item *BasketException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredBasketExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketExceptionAdjuster = (*TieredBasketExceptionAdjuster)(nil)

func (tbea *TieredBasketExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbea.Bounds))
}

func (tbea *TieredBasketExceptionAdjuster) Adjust(item *BasketException, value float64) float64 {
	for index := range len(tbea.Bounds) {
		if value <= tbea.Bounds[index] && index < len(tbea.Rates) {
			return value * tbea.Rates[index]
		}
	}
	return value
}

// BasketExceptionEngine runs the basket exception steps in order and keeps a trace of each.
type BasketExceptionEngine struct {
	Steps   []BasketExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketExceptionEngine) Price(item *BasketException) float64 {
	current := item.WeightedValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketExceptionEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketExceptionEngine) EvaluateAll(items []*BasketException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBasketExceptionEngine() *BasketExceptionEngine {
	return &BasketExceptionEngine{
		Steps: []BasketExceptionAdjuster{
			&MinimumBasketExceptionAdjuster{Minimum: 4.9},
			&RoundingBasketExceptionAdjuster{Step: 0.25},
			&CapBasketExceptionAdjuster{Cap: 24603.0},
			&BasketExceptionRatioOffsetAdjuster{Weight: 1.5},
			&PercentBasketExceptionAdjuster{Percent: -4.0},
			&TieredBasketExceptionAdjuster{
				Bounds: []float64{4040.0, 4466.0, 8238.0},
				Rates:  []float64{1.06, 1.16, 1.04},
			},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 44486.4,
	}
}

// BasketExceptionReport totals of basket exceptions by name.
type BasketExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketExceptionReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketExceptionReport(title string, items []*BasketException, clockValue clock.Clock) *BasketExceptionReport {
	groups := collections.GroupBy(items, func(entry *BasketException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BasketException) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &BasketExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BasketExceptionManager moves basket exceptions through their life cycle and keeps a journal of what it did.
type BasketExceptionManager struct {
	Store     BasketExceptionStore
	Validator *BasketExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketExceptionEngine
}

func (b *BasketExceptionManager) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketExceptionManager) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket exception %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketExceptionStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (b *BasketExceptionManager) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket exception %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketExceptionStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (b *BasketExceptionManager) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket exception %v not found", code)
	}
	result := b.Engine.Price(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketExceptionManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketExceptionManager(store BasketExceptionStore, clockValue clock.Clock) *BasketExceptionManager {
	return &BasketExceptionManager{
		Store:     store,
		Validator: DefaultBasketExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketExceptionEngine(),
	}
}

// NormalizeBasketExceptionCode puts a basket exception code in its canonical BE- form.
func NormalizeBasketExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BE-") {
		return clean
	}
	return fmt.Sprintf("BE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeBasketExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
