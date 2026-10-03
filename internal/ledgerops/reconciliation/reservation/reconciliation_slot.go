package reservation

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

// ReconciliationSlotStatus where a reconciliation slot is in its life cycle.
type ReconciliationSlotStatus string

const (
	ReconciliationSlotStatusNew     ReconciliationSlotStatus = "new"
	ReconciliationSlotStatusQueued  ReconciliationSlotStatus = "queued"
	ReconciliationSlotStatusRunning ReconciliationSlotStatus = "running"
	ReconciliationSlotStatusDone    ReconciliationSlotStatus = "done"
	ReconciliationSlotStatusFailed  ReconciliationSlotStatus = "failed"
)

// ReconciliationSlot is a reconciliation slot. Its code is unique within a tenant.
type ReconciliationSlot struct {
	Code            string
	Title           string
	StoreID         string
	Attempts        int
	Checksum        string
	DurationMinutes int
	BasketSize      int
	Version         int
	PackSize        int
	Ratio           float64
	DiscountRate    float64
	Status          ReconciliationSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationSlot) IsTerminal() bool {
	switch r.Status {
	case ReconciliationSlotStatusFailed:
		return true
	}
	return false
}

func (r *ReconciliationSlot) CanMoveTo(next ReconciliationSlotStatus) bool {
	switch r.Status {
	case ReconciliationSlotStatusNew:
		return next == ReconciliationSlotStatusQueued
	case ReconciliationSlotStatusQueued:
		switch next {
		case ReconciliationSlotStatusDone:
			return true
		}
		return false
	case ReconciliationSlotStatusRunning:
		return next == ReconciliationSlotStatusDone || next == ReconciliationSlotStatusFailed
	case ReconciliationSlotStatusDone:
		switch next {
		case ReconciliationSlotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationSlot) MoveTo(next ReconciliationSlotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation slot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *ReconciliationSlot) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *ReconciliationSlot) AdjustedTotal() float64 {
	return math.Round((float64(r.BasketSize)+r.Ratio)*100) / 100
}

func (r *ReconciliationSlot) Copy() *ReconciliationSlot {
	return &ReconciliationSlot{
		Code:            r.Code,
		Title:           r.Title,
		StoreID:         r.StoreID,
		Attempts:        r.Attempts,
		Checksum:        r.Checksum,
		DurationMinutes: r.DurationMinutes,
		BasketSize:      r.BasketSize,
		Version:         r.Version,
		PackSize:        r.PackSize,
		Ratio:           r.Ratio,
		DiscountRate:    r.DiscountRate,
		Status:          r.Status,
	}
}

func (r *ReconciliationSlot) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewReconciliationSlot starts a reconciliation slot in status new.
func NewReconciliationSlot(code string, title string) *ReconciliationSlot {
	return &ReconciliationSlot{
		Code:            code,
		Title:           title,
		StoreID:         "",
		Attempts:        0,
		Checksum:        "",
		DurationMinutes: 0,
		BasketSize:      0,
		Version:         0,
		PackSize:        0,
		Ratio:           0.0,
		DiscountRate:    0.0,
		Status:          ReconciliationSlotStatusNew,
	}
}

// ReconciliationSlotRule is a rule a reconciliation slot must pass. Check returns its problems, or none.
type ReconciliationSlotRule interface {
	Check(item *ReconciliationSlot) []string
}

type ReconciliationSlotTitleLengthRule struct {
	MaxLength int
}

var _ ReconciliationSlotRule = (*ReconciliationSlotTitleLengthRule)(nil)

func (r *ReconciliationSlotTitleLengthRule) Check(item *ReconciliationSlot) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationSlotAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationSlotRule = (*ReconciliationSlotAttemptsRangeRule)(nil)

func (r *ReconciliationSlotAttemptsRangeRule) Check(item *ReconciliationSlot) []string {
	value := item.Attempts
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationSlotStoreIDLengthRule struct {
	MaxLength int
}

var _ ReconciliationSlotRule = (*ReconciliationSlotStoreIDLengthRule)(nil)

func (r *ReconciliationSlotStoreIDLengthRule) Check(item *ReconciliationSlot) []string {
	size := len(item.StoreID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationSlotVersionRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationSlotRule = (*ReconciliationSlotVersionRangeRule)(nil)

func (r *ReconciliationSlotVersionRangeRule) Check(item *ReconciliationSlot) []string {
	value := item.Version
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationSlotRequiredCodeRule struct {
	Message string
}

var _ ReconciliationSlotRule = (*ReconciliationSlotRequiredCodeRule)(nil)

func (r *ReconciliationSlotRequiredCodeRule) Check(item *ReconciliationSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationSlotRequiredChecksumRule struct {
	Message string
}

var _ ReconciliationSlotRule = (*ReconciliationSlotRequiredChecksumRule)(nil)

func (r *ReconciliationSlotRequiredChecksumRule) Check(item *ReconciliationSlot) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationSlotValidator runs every rule of a reconciliation slot.
type ReconciliationSlotValidator struct {
	Rules []ReconciliationSlotRule
}

func (r *ReconciliationSlotValidator) Validate(item *ReconciliationSlot) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationSlotValidator) RequireValid(item *ReconciliationSlot) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationSlotValidator) ValidateAll(items []*ReconciliationSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationSlotValidator() *ReconciliationSlotValidator {
	return &ReconciliationSlotValidator{
		Rules: []ReconciliationSlotRule{
			&ReconciliationSlotTitleLengthRule{MaxLength: 64},
			&ReconciliationSlotAttemptsRangeRule{Min: 120, Max: 1000},
			&ReconciliationSlotStoreIDLengthRule{MaxLength: 86400},
			&ReconciliationSlotVersionRangeRule{Min: 255, Max: 86400},
			&ReconciliationSlotRequiredCodeRule{Message: "reconciliation slot needs an entry"},
			&ReconciliationSlotRequiredChecksumRule{Message: "reconciliation slot needs an entry"},
		},
	}
}

// ReconciliationSlotStore keeps reconciliation slots by code.
type ReconciliationSlotStore interface {
	Find(code string) (*ReconciliationSlot, bool)
	Save(item *ReconciliationSlot)
	Remove(code string) bool
	List() []*ReconciliationSlot
}

// MemoryReconciliationSlotStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationSlotStore struct {
	Items map[string]*ReconciliationSlot
	Order []string
}

var _ ReconciliationSlotStore = (*MemoryReconciliationSlotStore)(nil)

func (m *MemoryReconciliationSlotStore) Find(code string) (*ReconciliationSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationSlotStore) Save(item *ReconciliationSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationSlotStore) Remove(code string) bool {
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

func (m *MemoryReconciliationSlotStore) List() []*ReconciliationSlot {
	out := []*ReconciliationSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationSlotStore() ReconciliationSlotStore {
	return &MemoryReconciliationSlotStore{Items: map[string]*ReconciliationSlot{}, Order: []string{}}
}

// CachedReconciliationSlotStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationSlotStore struct {
	Inner  ReconciliationSlotStore
	Cache  *cache.TTLCache[*ReconciliationSlot]
	Hits   int
	Misses int
}

var _ ReconciliationSlotStore = (*CachedReconciliationSlotStore)(nil)

func (c *CachedReconciliationSlotStore) Find(code string) (*ReconciliationSlot, bool) {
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

func (c *CachedReconciliationSlotStore) Save(item *ReconciliationSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationSlotStore) List() []*ReconciliationSlot {
	return c.Inner.List()
}

func NewCachedReconciliationSlotStore(inner ReconciliationSlotStore, ttl int, clockValue clock.Clock) ReconciliationSlotStore {
	return &CachedReconciliationSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationSlot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationSlotQuery selects reconciliation slots. Empty fields match all.
type ReconciliationSlotQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (r *ReconciliationSlotQuery) Matches(item *ReconciliationSlot) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Attempts < r.MinAttempts {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationSlotQuery) Apply(items []*ReconciliationSlot) []*ReconciliationSlot {
	matched := collections.Filter(items, func(candidate *ReconciliationSlot) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationSlots(store ReconciliationSlotStore, query *ReconciliationSlotQuery) []*ReconciliationSlot {
	return query.Apply(store.List())
}

// ReconciliationSlotStep is one step of the reconciliation slot calculation.
type ReconciliationSlotStep interface {
	Describe() string
	Adjust(item *ReconciliationSlot, value float64) float64
}

type PercentReconciliationSlotAdjuster struct {
	Percent float64
}

var _ ReconciliationSlotStep = (*PercentReconciliationSlotAdjuster)(nil)

func (p *PercentReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationSlotAdjuster) Adjust(item *ReconciliationSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleReconciliationSlotAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationSlotStep = (*TitleReconciliationSlotAdjuster)(nil)

func (trsa *TitleReconciliationSlotAdjuster) Describe() string {
	return "by title"
}

func (trsa *TitleReconciliationSlotAdjuster) Adjust(item *ReconciliationSlot, value float64) float64 {
	factor, ok := trsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumReconciliationSlotAdjuster struct {
	Minimum float64
}

var _ ReconciliationSlotStep = (*MinimumReconciliationSlotAdjuster)(nil)

func (m *MinimumReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationSlotAdjuster) Adjust(item *ReconciliationSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ReconciliationSlotEngine runs the reconciliation slot steps in order and keeps a trace of each.
type ReconciliationSlotEngine struct {
	Steps   []ReconciliationSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationSlotEngine) Compute(item *ReconciliationSlot) float64 {
	current := item.AdjustedTotal()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *ReconciliationSlotEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationSlotEngine) EvaluateAll(items []*ReconciliationSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultReconciliationSlotEngine() *ReconciliationSlotEngine {
	return &ReconciliationSlotEngine{
		Steps: []ReconciliationSlotStep{
			&PercentReconciliationSlotAdjuster{Percent: 9.6},
			&TitleReconciliationSlotAdjuster{Factors: map[string]float64{"east": 0.95}},
			&MinimumReconciliationSlotAdjuster{Minimum: 44.8},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 94882.6,
	}
}

// ReconciliationSlotView how screens and exports show a reconciliation slot.
type ReconciliationSlotView struct {
	Code             string
	Title            string
	StoreIDText      string
	Attempts         string
	Checksum         string
	DurationMinutes  string
	BasketSize       string
	VersionText      string
	PackSize         string
	Ratio            string
	DiscountRateText string
	StatusLabel      string
}

func ToReconciliationSlotView(item *ReconciliationSlot) *ReconciliationSlotView {
	return &ReconciliationSlotView{
		Code:             item.Code,
		Title:            item.Title,
		StoreIDText:      item.StoreID,
		Attempts:         strconv.Itoa(item.Attempts),
		Checksum:         item.Checksum,
		DurationMinutes:  strconv.Itoa(item.DurationMinutes),
		BasketSize:       strconv.Itoa(item.BasketSize),
		VersionText:      strconv.Itoa(item.Version),
		PackSize:         strconv.Itoa(item.PackSize),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationSlotViews(items []*ReconciliationSlot) []*ReconciliationSlotView {
	views := []*ReconciliationSlotView{}
	for _, item := range items {
		views = append(views, ToReconciliationSlotView(item))
	}
	return views
}

func SumReconciliationSlotView(view *ReconciliationSlotView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedDurationMinutes) + float64(parsedBasketSize), nil
}

// ReconciliationSlotManager moves reconciliation slots through their life cycle and keeps a journal of what
// it did.
type ReconciliationSlotManager struct {
	Store     ReconciliationSlotStore
	Validator *ReconciliationSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationSlotEngine
}

func (r *ReconciliationSlotManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationSlotManager) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation slot %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationSlotStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *ReconciliationSlotManager) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation slot %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationSlotStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *ReconciliationSlotManager) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation slot %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationSlotManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationSlotManager(store ReconciliationSlotStore, clockValue clock.Clock) *ReconciliationSlotManager {
	return &ReconciliationSlotManager{
		Store:     store,
		Validator: DefaultReconciliationSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationSlotEngine(),
	}
}

// ReconciliationSlotBudgetFit counts how many amounts fit in a budget of 7048.0, in order.
func ReconciliationSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7048.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ReconciliationSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
