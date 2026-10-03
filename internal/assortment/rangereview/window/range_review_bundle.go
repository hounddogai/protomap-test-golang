package window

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

// RangeReviewBundleStatus where a range review bundle is in its life cycle.
type RangeReviewBundleStatus string

const (
	RangeReviewBundleStatusPlanned    RangeReviewBundleStatus = "planned"
	RangeReviewBundleStatusScheduled  RangeReviewBundleStatus = "scheduled"
	RangeReviewBundleStatusInProgress RangeReviewBundleStatus = "in_progress"
	RangeReviewBundleStatusCompleted  RangeReviewBundleStatus = "completed"
	RangeReviewBundleStatusCancelled  RangeReviewBundleStatus = "cancelled"
)

// RangeReviewBundle is a range review bundle. Its code is unique within a tenant.
type RangeReviewBundle struct {
	Code    string
	Title   string
	Unit    string
	SKU     string
	Country string
	Locale  string
	Amount  float64
	Status  RangeReviewBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewBundle) IsTerminal() bool {
	switch r.Status {
	case RangeReviewBundleStatusCancelled:
		return true
	}
	return false
}

func (r *RangeReviewBundle) CanMoveTo(next RangeReviewBundleStatus) bool {
	switch r.Status {
	case RangeReviewBundleStatusPlanned:
		return next == RangeReviewBundleStatusInProgress
	case RangeReviewBundleStatusScheduled:
		return next == RangeReviewBundleStatusInProgress
	case RangeReviewBundleStatusInProgress:
		return next == RangeReviewBundleStatusCompleted || next == RangeReviewBundleStatusCancelled
	case RangeReviewBundleStatusCompleted:
		switch next {
		case RangeReviewBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewBundle) MoveTo(next RangeReviewBundleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review bundle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewBundle) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RangeReviewBundle) MeasuredValue() float64 {
	return r.Amount
}

func (r *RangeReviewBundle) Copy() *RangeReviewBundle {
	return &RangeReviewBundle{
		Code:    r.Code,
		Title:   r.Title,
		Unit:    r.Unit,
		SKU:     r.SKU,
		Country: r.Country,
		Locale:  r.Locale,
		Amount:  r.Amount,
		Status:  r.Status,
	}
}

func (r *RangeReviewBundle) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRangeReviewBundle starts a range review bundle in status planned.
func NewRangeReviewBundle(code string, title string) *RangeReviewBundle {
	return &RangeReviewBundle{
		Code:    code,
		Title:   title,
		Unit:    "",
		SKU:     "",
		Country: "",
		Locale:  "",
		Amount:  0.0,
		Status:  RangeReviewBundleStatusPlanned,
	}
}

// RangeReviewBundleRule is a rule a range review bundle must pass. Check returns its problems, or none.
type RangeReviewBundleRule interface {
	Check(item *RangeReviewBundle) []string
}

type RangeReviewBundleRequiredTitleRule struct {
	Message string
}

var _ RangeReviewBundleRule = (*RangeReviewBundleRequiredTitleRule)(nil)

func (r *RangeReviewBundleRequiredTitleRule) Check(item *RangeReviewBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewBundleCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewBundleRule = (*RangeReviewBundleCodeLengthRule)(nil)

func (r *RangeReviewBundleCodeLengthRule) Check(item *RangeReviewBundle) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewBundleRequiredUnitRule struct {
	Message string
}

var _ RangeReviewBundleRule = (*RangeReviewBundleRequiredUnitRule)(nil)

func (r *RangeReviewBundleRequiredUnitRule) Check(item *RangeReviewBundle) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewBundleCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewBundleRule = (*RangeReviewBundleCodePrefixRule)(nil)

func (r *RangeReviewBundleCodePrefixRule) Check(item *RangeReviewBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewBundleAmountRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewBundleRule = (*RangeReviewBundleAmountRangeRule)(nil)

func (r *RangeReviewBundleAmountRangeRule) Check(item *RangeReviewBundle) []string {
	value := item.Amount
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewBundleSKULengthRule struct {
	MaxLength int
}

var _ RangeReviewBundleRule = (*RangeReviewBundleSKULengthRule)(nil)

func (r *RangeReviewBundleSKULengthRule) Check(item *RangeReviewBundle) []string {
	size := len(item.SKU)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewBundleValidator runs every rule of a range review bundle.
type RangeReviewBundleValidator struct {
	Rules []RangeReviewBundleRule
}

func (r *RangeReviewBundleValidator) Validate(item *RangeReviewBundle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewBundleValidator) RequireValid(item *RangeReviewBundle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewBundleValidator) ValidateAll(items []*RangeReviewBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewBundleValidator() *RangeReviewBundleValidator {
	return &RangeReviewBundleValidator{
		Rules: []RangeReviewBundleRule{
			&RangeReviewBundleRequiredTitleRule{Message: "range review bundle needs an entry"},
			&RangeReviewBundleCodeLengthRule{MaxLength: 32},
			&RangeReviewBundleRequiredUnitRule{Message: "range review bundle needs an entry"},
			&RangeReviewBundleCodePrefixRule{Prefix: "Q"},
			&RangeReviewBundleAmountRangeRule{Min: 6.3, Max: 609.2},
			&RangeReviewBundleSKULengthRule{MaxLength: 1000},
		},
	}
}

// RangeReviewBundleStore keeps range review bundles by code.
type RangeReviewBundleStore interface {
	Find(code string) (*RangeReviewBundle, bool)
	Save(item *RangeReviewBundle)
	Remove(code string) bool
	List() []*RangeReviewBundle
}

// MemoryRangeReviewBundleStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewBundleStore struct {
	Items map[string]*RangeReviewBundle
	Order []string
}

var _ RangeReviewBundleStore = (*MemoryRangeReviewBundleStore)(nil)

func (m *MemoryRangeReviewBundleStore) Find(code string) (*RangeReviewBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewBundleStore) Save(item *RangeReviewBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewBundleStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewBundleStore) List() []*RangeReviewBundle {
	out := []*RangeReviewBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewBundleStore() RangeReviewBundleStore {
	return &MemoryRangeReviewBundleStore{Items: map[string]*RangeReviewBundle{}, Order: []string{}}
}

// CachedRangeReviewBundleStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewBundleStore struct {
	Inner  RangeReviewBundleStore
	Cache  *cache.TTLCache[*RangeReviewBundle]
	Hits   int
	Misses int
}

var _ RangeReviewBundleStore = (*CachedRangeReviewBundleStore)(nil)

func (c *CachedRangeReviewBundleStore) Find(code string) (*RangeReviewBundle, bool) {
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

func (c *CachedRangeReviewBundleStore) Save(item *RangeReviewBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewBundleStore) List() []*RangeReviewBundle {
	return c.Inner.List()
}

func NewCachedRangeReviewBundleStore(inner RangeReviewBundleStore, ttl int, clockValue clock.Clock) RangeReviewBundleStore {
	return &CachedRangeReviewBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewBundleQuery selects range review bundles. Empty fields match all.
type RangeReviewBundleQuery struct {
	Unit      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (r *RangeReviewBundleQuery) Matches(item *RangeReviewBundle) bool {
	if r.Unit != "" && text.Normalize(item.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if item.Amount < r.MinAmount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewBundleQuery) Apply(items []*RangeReviewBundle) []*RangeReviewBundle {
	matched := collections.Filter(items, func(candidate *RangeReviewBundle) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewBundles(store RangeReviewBundleStore, query *RangeReviewBundleQuery) []*RangeReviewBundle {
	return query.Apply(store.List())
}

// RangeReviewBundleStep is one step of the range review bundle calculation.
type RangeReviewBundleStep interface {
	Describe() string
	Adjust(item *RangeReviewBundle, value float64) float64
}

type RangeReviewBundleAmountOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewBundleStep = (*RangeReviewBundleAmountOffsetAdjuster)(nil)

func (r *RangeReviewBundleAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", r.Weight)
}

func (r *RangeReviewBundleAmountOffsetAdjuster) Adjust(item *RangeReviewBundle, value float64) float64 {
	return value + item.Amount*r.Weight
}

type CapRangeReviewBundleAdjuster struct {
	Cap float64
}

var _ RangeReviewBundleStep = (*CapRangeReviewBundleAdjuster)(nil)

func (c *CapRangeReviewBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewBundleAdjuster) Adjust(item *RangeReviewBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRangeReviewBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewBundleStep = (*TieredRangeReviewBundleAdjuster)(nil)

func (trrba *TieredRangeReviewBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrba.Bounds))
}

func (trrba *TieredRangeReviewBundleAdjuster) Adjust(item *RangeReviewBundle, value float64) float64 {
	for index := range len(trrba.Bounds) {
		if value <= trrba.Bounds[index] && index < len(trrba.Rates) {
			return value * trrba.Rates[index]
		}
	}
	return value
}

type RoundingRangeReviewBundleAdjuster struct {
	Step float64
}

var _ RangeReviewBundleStep = (*RoundingRangeReviewBundleAdjuster)(nil)

func (r *RoundingRangeReviewBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewBundleAdjuster) Adjust(item *RangeReviewBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitRangeReviewBundleAdjuster struct {
	Factors map[string]float64
}

var _ RangeReviewBundleStep = (*UnitRangeReviewBundleAdjuster)(nil)

func (u *UnitRangeReviewBundleAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitRangeReviewBundleAdjuster) Adjust(item *RangeReviewBundle, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRangeReviewBundleAdjuster struct {
	Percent float64
}

var _ RangeReviewBundleStep = (*PercentRangeReviewBundleAdjuster)(nil)

func (p *PercentRangeReviewBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewBundleAdjuster) Adjust(item *RangeReviewBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RangeReviewBundleEngine runs the range review bundle steps in order and keeps a trace of each.
type RangeReviewBundleEngine struct {
	Steps   []RangeReviewBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewBundleEngine) Price(item *RangeReviewBundle) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RangeReviewBundleEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewBundleEngine) EvaluateAll(items []*RangeReviewBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRangeReviewBundleEngine() *RangeReviewBundleEngine {
	return &RangeReviewBundleEngine{
		Steps: []RangeReviewBundleStep{
			&RangeReviewBundleAmountOffsetAdjuster{Weight: 1.65},
			&CapRangeReviewBundleAdjuster{Cap: 1814.0},
			&TieredRangeReviewBundleAdjuster{
				Bounds: []float64{597.0, 2012.0, 7630.0, 7932.0},
				Rates:  []float64{1.17, 0.85, 0.92, 1.08},
			},
			&RoundingRangeReviewBundleAdjuster{Step: 0.5},
			&UnitRangeReviewBundleAdjuster{
				Factors: map[string]float64{"retail": 1.3, "west": 0.96, "east": 0.79},
			},
			&PercentRangeReviewBundleAdjuster{Percent: -9.9},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 51965.2,
	}
}

// RangeReviewBundleView how screens and exports show a range review bundle.
type RangeReviewBundleView struct {
	Code        string
	TitleText   string
	Unit        string
	SKU         string
	Country     string
	Locale      string
	Amount      string
	StatusLabel string
}

func ToRangeReviewBundleView(item *RangeReviewBundle) *RangeReviewBundleView {
	return &RangeReviewBundleView{
		Code:        item.Code,
		TitleText:   item.Title,
		Unit:        item.Unit,
		SKU:         item.SKU,
		Country:     item.Country,
		Locale:      text.Truncate(item.Locale, 80),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewBundleViews(items []*RangeReviewBundle) []*RangeReviewBundleView {
	views := []*RangeReviewBundleView{}
	for _, item := range items {
		views = append(views, ToRangeReviewBundleView(item))
	}
	return views
}

func SumRangeReviewBundleView(view *RangeReviewBundleView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// RangeReviewBundleReport totals of range review bundles by unit.
type RangeReviewBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewBundleReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewBundleReport(title string, items []*RangeReviewBundle, clockValue clock.Clock) *RangeReviewBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &RangeReviewBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewBundleDesk moves range review bundles through their life cycle and keeps a journal of what it
// did.
type RangeReviewBundleDesk struct {
	Store     RangeReviewBundleStore
	Validator *RangeReviewBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewBundleEngine
}

func (r *RangeReviewBundleDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewBundleDesk) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review bundle %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RangeReviewBundleDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review bundle %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RangeReviewBundleDesk) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review bundle %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewBundleDesk) ReviewStale(cutoff int) int {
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

func NewRangeReviewBundleDesk(store RangeReviewBundleStore, clockValue clock.Clock) *RangeReviewBundleDesk {
	return &RangeReviewBundleDesk{
		Store:     store,
		Validator: DefaultRangeReviewBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewBundleEngine(),
	}
}

func RangeReviewBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func RangeReviewBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.78
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
