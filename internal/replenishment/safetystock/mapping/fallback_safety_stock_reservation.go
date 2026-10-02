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

// FallbackSafetyStockReservationStatus where a fallback safety stock reservation is in its life cycle.
type FallbackSafetyStockReservationStatus string

const (
	FallbackSafetyStockReservationStatusPlanned    FallbackSafetyStockReservationStatus = "planned"
	FallbackSafetyStockReservationStatusScheduled  FallbackSafetyStockReservationStatus = "scheduled"
	FallbackSafetyStockReservationStatusInProgress FallbackSafetyStockReservationStatus = "in_progress"
	FallbackSafetyStockReservationStatusCompleted  FallbackSafetyStockReservationStatus = "completed"
	FallbackSafetyStockReservationStatusCancelled  FallbackSafetyStockReservationStatus = "cancelled"
)

// FallbackSafetyStockReservation is the record of a fallback safety stock reservation and its current status.
type FallbackSafetyStockReservation struct {
	Code     string
	Label    string
	Title    string
	Tags     []string
	Discount float64
	Status   FallbackSafetyStockReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackSafetyStockReservation) IsTerminal() bool {
	switch f.Status {
	case FallbackSafetyStockReservationStatusCancelled:
		return true
	}
	return false
}

func (f *FallbackSafetyStockReservation) CanMoveTo(next FallbackSafetyStockReservationStatus) bool {
	switch f.Status {
	case FallbackSafetyStockReservationStatusPlanned:
		switch next {
		case FallbackSafetyStockReservationStatusInProgress, FallbackSafetyStockReservationStatusCompleted:
			return true
		}
		return false
	case FallbackSafetyStockReservationStatusScheduled:
		return next == FallbackSafetyStockReservationStatusCompleted || next == FallbackSafetyStockReservationStatusCancelled
	case FallbackSafetyStockReservationStatusInProgress:
		switch next {
		case FallbackSafetyStockReservationStatusCancelled:
			return true
		}
		return false
	case FallbackSafetyStockReservationStatusCompleted:
		switch next {
		case FallbackSafetyStockReservationStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackSafetyStockReservation) MoveTo(next FallbackSafetyStockReservationStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback safety stock reservation %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackSafetyStockReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fallback safety stock reservation", f.Code)
}

func (f *FallbackSafetyStockReservation) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FallbackSafetyStockReservation) MeasuredValue() float64 {
	return f.Discount
}

func (f *FallbackSafetyStockReservation) Copy() *FallbackSafetyStockReservation {
	return &FallbackSafetyStockReservation{
		Code:     f.Code,
		Label:    f.Label,
		Title:    f.Title,
		Tags:     f.Tags,
		Discount: f.Discount,
		Status:   f.Status,
	}
}

func (f *FallbackSafetyStockReservation) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackSafetyStockReservation starts a fallback safety stock reservation in status planned.
func NewFallbackSafetyStockReservation(code string, label string) *FallbackSafetyStockReservation {
	return &FallbackSafetyStockReservation{
		Code:     code,
		Label:    label,
		Title:    "",
		Tags:     []string{},
		Discount: 0.0,
		Status:   FallbackSafetyStockReservationStatusPlanned,
	}
}

// FallbackSafetyStockReservationRule is a rule a fallback safety stock reservation must pass. Check returns
// its problems, or none.
type FallbackSafetyStockReservationRule interface {
	Check(item *FallbackSafetyStockReservation) []string
}

type FallbackSafetyStockReservationLabelLengthRule struct {
	MaxLength int
}

var _ FallbackSafetyStockReservationRule = (*FallbackSafetyStockReservationLabelLengthRule)(nil)

func (f *FallbackSafetyStockReservationLabelLengthRule) Check(item *FallbackSafetyStockReservation) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackSafetyStockReservationRequiredCodeRule struct {
	Message string
}

var _ FallbackSafetyStockReservationRule = (*FallbackSafetyStockReservationRequiredCodeRule)(nil)

func (f *FallbackSafetyStockReservationRequiredCodeRule) Check(item *FallbackSafetyStockReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackSafetyStockReservationTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ FallbackSafetyStockReservationRule = (*FallbackSafetyStockReservationTagsLimitRule)(nil)

func (f *FallbackSafetyStockReservationTagsLimitRule) Check(item *FallbackSafetyStockReservation) []string {
	problems := []string{}
	if len(item.Tags) > f.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), f.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(f.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type FallbackSafetyStockReservationRequiredLabelRule struct {
	Message string
}

var _ FallbackSafetyStockReservationRule = (*FallbackSafetyStockReservationRequiredLabelRule)(nil)

func (f *FallbackSafetyStockReservationRequiredLabelRule) Check(item *FallbackSafetyStockReservation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FallbackSafetyStockReservationValidator runs every rule of a fallback safety stock reservation.
type FallbackSafetyStockReservationValidator struct {
	Rules []FallbackSafetyStockReservationRule
}

func (f *FallbackSafetyStockReservationValidator) Validate(item *FallbackSafetyStockReservation) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackSafetyStockReservationValidator) RequireValid(item *FallbackSafetyStockReservation) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackSafetyStockReservationValidator) ValidateAll(items []*FallbackSafetyStockReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackSafetyStockReservationValidator() *FallbackSafetyStockReservationValidator {
	return &FallbackSafetyStockReservationValidator{
		Rules: []FallbackSafetyStockReservationRule{
			&FallbackSafetyStockReservationLabelLengthRule{MaxLength: 1000},
			&FallbackSafetyStockReservationRequiredCodeRule{
				Message: "fallback safety stock reservation needs this field",
			},
			&FallbackSafetyStockReservationTagsLimitRule{
				MaxCount: 86400,
				Banned:   []string{"tiered", "weighted"},
			},
			&FallbackSafetyStockReservationRequiredLabelRule{
				Message: "fallback safety stock reservation needs a value",
			},
		},
	}
}

// FallbackSafetyStockReservationStore keeps fallback safety stock reservations by code.
type FallbackSafetyStockReservationStore interface {
	Find(code string) (*FallbackSafetyStockReservation, bool)
	Save(item *FallbackSafetyStockReservation)
	Remove(code string) bool
	List() []*FallbackSafetyStockReservation
}

// MemoryFallbackSafetyStockReservationStore keeps records in memory, in the order they were first saved.
type MemoryFallbackSafetyStockReservationStore struct {
	Items map[string]*FallbackSafetyStockReservation
	Order []string
}

var _ FallbackSafetyStockReservationStore = (*MemoryFallbackSafetyStockReservationStore)(nil)

func (m *MemoryFallbackSafetyStockReservationStore) Find(code string) (*FallbackSafetyStockReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackSafetyStockReservationStore) Save(item *FallbackSafetyStockReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackSafetyStockReservationStore) Remove(code string) bool {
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

func (m *MemoryFallbackSafetyStockReservationStore) List() []*FallbackSafetyStockReservation {
	out := []*FallbackSafetyStockReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackSafetyStockReservationStore() FallbackSafetyStockReservationStore {
	return &MemoryFallbackSafetyStockReservationStore{
		Items: map[string]*FallbackSafetyStockReservation{},
		Order: []string{},
	}
}

// CachedFallbackSafetyStockReservationStore serves reads from a short-lived cache in front of another store.
type CachedFallbackSafetyStockReservationStore struct {
	Inner  FallbackSafetyStockReservationStore
	Cache  *cache.TTLCache[*FallbackSafetyStockReservation]
	Hits   int
	Misses int
}

var _ FallbackSafetyStockReservationStore = (*CachedFallbackSafetyStockReservationStore)(nil)

func (c *CachedFallbackSafetyStockReservationStore) Find(code string) (*FallbackSafetyStockReservation, bool) {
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

func (c *CachedFallbackSafetyStockReservationStore) Save(item *FallbackSafetyStockReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackSafetyStockReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackSafetyStockReservationStore) List() []*FallbackSafetyStockReservation {
	return c.Inner.List()
}

func NewCachedFallbackSafetyStockReservationStore(inner FallbackSafetyStockReservationStore, ttl int, clockValue clock.Clock) FallbackSafetyStockReservationStore {
	return &CachedFallbackSafetyStockReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackSafetyStockReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackSafetyStockReservationQuery selects fallback safety stock reservations. Empty fields match all.
type FallbackSafetyStockReservationQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (f *FallbackSafetyStockReservationQuery) Matches(item *FallbackSafetyStockReservation) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Discount < f.MinDiscount {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackSafetyStockReservationQuery) Apply(items []*FallbackSafetyStockReservation) []*FallbackSafetyStockReservation {
	matched := collections.Filter(items, func(candidate *FallbackSafetyStockReservation) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackSafetyStockReservations(store FallbackSafetyStockReservationStore, query *FallbackSafetyStockReservationQuery) []*FallbackSafetyStockReservation {
	return query.Apply(store.List())
}

// FallbackSafetyStockReservationStep is one step of the fallback safety stock reservation calculation.
type FallbackSafetyStockReservationStep interface {
	Describe() string
	Adjust(item *FallbackSafetyStockReservation, value float64) float64
}

type CapFallbackSafetyStockReservationAdjuster struct {
	Cap float64
}

var _ FallbackSafetyStockReservationStep = (*CapFallbackSafetyStockReservationAdjuster)(nil)

func (c *CapFallbackSafetyStockReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackSafetyStockReservationAdjuster) Adjust(item *FallbackSafetyStockReservation, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFallbackSafetyStockReservationAdjuster struct {
	Percent float64
}

var _ FallbackSafetyStockReservationStep = (*PercentFallbackSafetyStockReservationAdjuster)(nil)

func (p *PercentFallbackSafetyStockReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackSafetyStockReservationAdjuster) Adjust(item *FallbackSafetyStockReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FallbackSafetyStockReservationDiscountOffsetAdjuster struct {
	Weight float64
}

var _ FallbackSafetyStockReservationStep = (*FallbackSafetyStockReservationDiscountOffsetAdjuster)(nil)

func (f *FallbackSafetyStockReservationDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", f.Weight)
}

func (f *FallbackSafetyStockReservationDiscountOffsetAdjuster) Adjust(item *FallbackSafetyStockReservation, value float64) float64 {
	return value + item.Discount*f.Weight
}

// FallbackSafetyStockReservationEngine runs the fallback safety stock reservation steps in order and keeps a
// trace of each.
type FallbackSafetyStockReservationEngine struct {
	Steps   []FallbackSafetyStockReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackSafetyStockReservationEngine) Run(item *FallbackSafetyStockReservation) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackSafetyStockReservationEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackSafetyStockReservationEngine) EvaluateAll(items []*FallbackSafetyStockReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackSafetyStockReservationEngine() *FallbackSafetyStockReservationEngine {
	return &FallbackSafetyStockReservationEngine{
		Steps: []FallbackSafetyStockReservationStep{
			&CapFallbackSafetyStockReservationAdjuster{Cap: 22206.0},
			&PercentFallbackSafetyStockReservationAdjuster{Percent: -4.8},
			&FallbackSafetyStockReservationDiscountOffsetAdjuster{Weight: 1.24},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 84965.6,
	}
}

// FallbackSafetyStockReservationView how screens and exports show a fallback safety stock reservation.
type FallbackSafetyStockReservationView struct {
	Code        string
	Label       string
	TitleText   string
	Discount    string
	StatusLabel string
}

func ToFallbackSafetyStockReservationView(item *FallbackSafetyStockReservation) *FallbackSafetyStockReservationView {
	return &FallbackSafetyStockReservationView{
		Code:        item.Code,
		Label:       item.Label,
		TitleText:   text.Truncate(item.Title, 64),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackSafetyStockReservationViews(items []*FallbackSafetyStockReservation) []*FallbackSafetyStockReservationView {
	views := []*FallbackSafetyStockReservationView{}
	for _, item := range items {
		views = append(views, ToFallbackSafetyStockReservationView(item))
	}
	return views
}

func SumFallbackSafetyStockReservationView(view *FallbackSafetyStockReservationView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

// FallbackSafetyStockReservationReport totals of fallback safety stock reservations by label.
type FallbackSafetyStockReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackSafetyStockReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackSafetyStockReservationReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackSafetyStockReservationReport(title string, items []*FallbackSafetyStockReservation, clockValue clock.Clock) *FallbackSafetyStockReservationReport {
	groups := collections.GroupBy(items, func(entry *FallbackSafetyStockReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackSafetyStockReservation) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackSafetyStockReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackSafetyStockReservationDesk moves fallback safety stock reservations through their life cycle and
// keeps a journal of what it did.
type FallbackSafetyStockReservationDesk struct {
	Store     FallbackSafetyStockReservationStore
	Validator *FallbackSafetyStockReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackSafetyStockReservationEngine
}

func (f *FallbackSafetyStockReservationDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackSafetyStockReservationDesk) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback safety stock reservation %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackSafetyStockReservationStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *FallbackSafetyStockReservationDesk) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback safety stock reservation %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackSafetyStockReservationStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *FallbackSafetyStockReservationDesk) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback safety stock reservation %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackSafetyStockReservationDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackSafetyStockReservationDesk(store FallbackSafetyStockReservationStore, clockValue clock.Clock) *FallbackSafetyStockReservationDesk {
	return &FallbackSafetyStockReservationDesk{
		Store:     store,
		Validator: DefaultFallbackSafetyStockReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackSafetyStockReservationEngine(),
	}
}

// NormalizeFallbackSafetyStockReservationCode puts a fallback safety stock reservation code in its canonical
// FSSR- form.
func NormalizeFallbackSafetyStockReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FSSR-") {
		return clean
	}
	return fmt.Sprintf("FSSR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// FallbackSafetyStockReservationBudgetFit counts how many amounts fit in a budget of 37542.0, in order.
func FallbackSafetyStockReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 37542.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
