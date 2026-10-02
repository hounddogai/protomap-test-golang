package quota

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

// OrderProposalDigestStatus where a order proposal digest is in its life cycle.
type OrderProposalDigestStatus string

const (
	OrderProposalDigestStatusRequested OrderProposalDigestStatus = "requested"
	OrderProposalDigestStatusGranted   OrderProposalDigestStatus = "granted"
	OrderProposalDigestStatusRevoked   OrderProposalDigestStatus = "revoked"
	OrderProposalDigestStatusExpired   OrderProposalDigestStatus = "expired"
)

// OrderProposalDigest is the record of a order proposal digest and its current status.
type OrderProposalDigest struct {
	Code      string
	Label     string
	Notes     string
	Threshold float64
	Retries   int
	Amount    float64
	CreatedAt int
	Rate      float64
	Status    OrderProposalDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalDigest) IsTerminal() bool {
	switch o.Status {
	case OrderProposalDigestStatusExpired:
		return true
	}
	return false
}

func (o *OrderProposalDigest) CanMoveTo(next OrderProposalDigestStatus) bool {
	switch o.Status {
	case OrderProposalDigestStatusRequested:
		return next == OrderProposalDigestStatusGranted || next == OrderProposalDigestStatusRevoked
	case OrderProposalDigestStatusGranted:
		return next == OrderProposalDigestStatusRevoked
	case OrderProposalDigestStatusRevoked:
		switch next {
		case OrderProposalDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalDigest) MoveTo(next OrderProposalDigestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal digest %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OrderProposalDigest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OrderProposalDigest) AdjustedExposure() float64 {
	return math.Round((o.Rate-o.Amount)*100) / 100
}

func (o *OrderProposalDigest) Copy() *OrderProposalDigest {
	return &OrderProposalDigest{
		Code:      o.Code,
		Label:     o.Label,
		Notes:     o.Notes,
		Threshold: o.Threshold,
		Retries:   o.Retries,
		Amount:    o.Amount,
		CreatedAt: o.CreatedAt,
		Rate:      o.Rate,
		Status:    o.Status,
	}
}

func (o *OrderProposalDigest) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOrderProposalDigest starts a order proposal digest in status requested.
func NewOrderProposalDigest(code string, label string) *OrderProposalDigest {
	return &OrderProposalDigest{
		Code:      code,
		Label:     label,
		Notes:     "",
		Threshold: 0.0,
		Retries:   0,
		Amount:    0.0,
		CreatedAt: 0,
		Rate:      0.0,
		Status:    OrderProposalDigestStatusRequested,
	}
}

// OrderProposalDigestRule is a rule a order proposal digest must pass. Check returns its problems, or none.
type OrderProposalDigestRule interface {
	Check(item *OrderProposalDigest) []string
}

type OrderProposalDigestAllowedLabelRule struct {
	Allowed []string
}

var _ OrderProposalDigestRule = (*OrderProposalDigestAllowedLabelRule)(nil)

func (o *OrderProposalDigestAllowedLabelRule) Check(item *OrderProposalDigest) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

type OrderProposalDigestRequiredLabelRule struct {
	Message string
}

var _ OrderProposalDigestRule = (*OrderProposalDigestRequiredLabelRule)(nil)

func (o *OrderProposalDigestRequiredLabelRule) Check(item *OrderProposalDigest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalDigestLabelLengthRule struct {
	MaxLength int
}

var _ OrderProposalDigestRule = (*OrderProposalDigestLabelLengthRule)(nil)

func (o *OrderProposalDigestLabelLengthRule) Check(item *OrderProposalDigest) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalDigestCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalDigestRule = (*OrderProposalDigestCreatedAtRangeRule)(nil)

func (o *OrderProposalDigestCreatedAtRangeRule) Check(item *OrderProposalDigest) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, o.Max))
	}
	return problems
}

// OrderProposalDigestValidator runs every rule of a order proposal digest.
type OrderProposalDigestValidator struct {
	Rules []OrderProposalDigestRule
}

func (o *OrderProposalDigestValidator) Validate(item *OrderProposalDigest) []string {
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

func (o *OrderProposalDigestValidator) RequireValid(item *OrderProposalDigest) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalDigestValidator) ValidateAll(items []*OrderProposalDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalDigestValidator() *OrderProposalDigestValidator {
	return &OrderProposalDigestValidator{
		Rules: []OrderProposalDigestRule{
			&OrderProposalDigestAllowedLabelRule{Allowed: []string{"global", "regional", "batched"}},
			&OrderProposalDigestRequiredLabelRule{Message: "order proposal digest needs a value"},
			&OrderProposalDigestLabelLengthRule{MaxLength: 255},
			&OrderProposalDigestCreatedAtRangeRule{Min: 32, Max: 120},
		},
	}
}

// OrderProposalDigestStore keeps order proposal digests by code.
type OrderProposalDigestStore interface {
	Find(code string) (*OrderProposalDigest, bool)
	Save(item *OrderProposalDigest)
	Remove(code string) bool
	List() []*OrderProposalDigest
}

// MemoryOrderProposalDigestStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalDigestStore struct {
	Items map[string]*OrderProposalDigest
	Order []string
}

var _ OrderProposalDigestStore = (*MemoryOrderProposalDigestStore)(nil)

func (m *MemoryOrderProposalDigestStore) Find(code string) (*OrderProposalDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalDigestStore) Save(item *OrderProposalDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalDigestStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalDigestStore) List() []*OrderProposalDigest {
	out := []*OrderProposalDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalDigestStore() OrderProposalDigestStore {
	return &MemoryOrderProposalDigestStore{Items: map[string]*OrderProposalDigest{}, Order: []string{}}
}

// CachedOrderProposalDigestStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalDigestStore struct {
	Inner  OrderProposalDigestStore
	Cache  *cache.TTLCache[*OrderProposalDigest]
	Hits   int
	Misses int
}

var _ OrderProposalDigestStore = (*CachedOrderProposalDigestStore)(nil)

func (c *CachedOrderProposalDigestStore) Find(code string) (*OrderProposalDigest, bool) {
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

func (c *CachedOrderProposalDigestStore) Save(item *OrderProposalDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalDigestStore) List() []*OrderProposalDigest {
	return c.Inner.List()
}

func NewCachedOrderProposalDigestStore(inner OrderProposalDigestStore, ttl int, clockValue clock.Clock) OrderProposalDigestStore {
	return &CachedOrderProposalDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalDigestQuery selects order proposal digests. Empty fields match all.
type OrderProposalDigestQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (o *OrderProposalDigestQuery) Matches(item *OrderProposalDigest) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Rate < o.MinRate {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalDigestQuery) Apply(items []*OrderProposalDigest) []*OrderProposalDigest {
	matched := collections.Filter(items, func(candidate *OrderProposalDigest) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalDigests(store OrderProposalDigestStore, query *OrderProposalDigestQuery) []*OrderProposalDigest {
	return query.Apply(store.List())
}

// OrderProposalDigestModifier is one step of the order proposal digest calculation.
type OrderProposalDigestModifier interface {
	Describe() string
	Adjust(item *OrderProposalDigest, value float64) float64
}

type MinimumOrderProposalDigestAdjuster struct {
	Minimum float64
}

var _ OrderProposalDigestModifier = (*MinimumOrderProposalDigestAdjuster)(nil)

func (m *MinimumOrderProposalDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalDigestAdjuster) Adjust(item *OrderProposalDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapOrderProposalDigestAdjuster struct {
	Cap float64
}

var _ OrderProposalDigestModifier = (*CapOrderProposalDigestAdjuster)(nil)

func (c *CapOrderProposalDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOrderProposalDigestAdjuster) Adjust(item *OrderProposalDigest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingOrderProposalDigestAdjuster struct {
	Step float64
}

var _ OrderProposalDigestModifier = (*RoundingOrderProposalDigestAdjuster)(nil)

func (r *RoundingOrderProposalDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalDigestAdjuster) Adjust(item *OrderProposalDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentOrderProposalDigestAdjuster struct {
	Percent float64
}

var _ OrderProposalDigestModifier = (*PercentOrderProposalDigestAdjuster)(nil)

func (p *PercentOrderProposalDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalDigestAdjuster) Adjust(item *OrderProposalDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type OrderProposalDigestRetriesOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalDigestModifier = (*OrderProposalDigestRetriesOffsetAdjuster)(nil)

func (o *OrderProposalDigestRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", o.Weight)
}

func (o *OrderProposalDigestRetriesOffsetAdjuster) Adjust(item *OrderProposalDigest, value float64) float64 {
	return value + float64(item.Retries)*o.Weight
}

// OrderProposalDigestEngine runs the order proposal digest steps in order and keeps a trace of each.
type OrderProposalDigestEngine struct {
	Steps   []OrderProposalDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalDigestEngine) Price(item *OrderProposalDigest) float64 {
	current := item.AdjustedExposure()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OrderProposalDigestEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalDigestEngine) EvaluateAll(items []*OrderProposalDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOrderProposalDigestEngine() *OrderProposalDigestEngine {
	return &OrderProposalDigestEngine{
		Steps: []OrderProposalDigestModifier{
			&MinimumOrderProposalDigestAdjuster{Minimum: 39.1},
			&CapOrderProposalDigestAdjuster{Cap: 10705.0},
			&RoundingOrderProposalDigestAdjuster{Step: 5.0},
			&PercentOrderProposalDigestAdjuster{Percent: 20.8},
			&OrderProposalDigestRetriesOffsetAdjuster{Weight: 0.01},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 54596.2,
	}
}

// OrderProposalDigestView how screens and exports show a order proposal digest.
type OrderProposalDigestView struct {
	CodeText    string
	Label       string
	Notes       string
	Threshold   string
	Retries     string
	AmountText  string
	CreatedAt   string
	Rate        string
	StatusLabel string
}

func ToOrderProposalDigestView(item *OrderProposalDigest) *OrderProposalDigestView {
	return &OrderProposalDigestView{
		CodeText:    item.Code,
		Label:       item.Label,
		Notes:       item.Notes,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Retries:     strconv.Itoa(item.Retries),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalDigestViews(items []*OrderProposalDigest) []*OrderProposalDigestView {
	views := []*OrderProposalDigestView{}
	for _, item := range items {
		views = append(views, ToOrderProposalDigestView(item))
	}
	return views
}

func SumOrderProposalDigestView(view *OrderProposalDigestView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedThreshold + float64(parsedRetries) + parsedAmount, nil
}

// OrderProposalDigestReport totals of order proposal digests by label.
type OrderProposalDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalDigestReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"label", "count", "total", "share"})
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

func BuildOrderProposalDigestReport(title string, items []*OrderProposalDigest, clockValue clock.Clock) *OrderProposalDigestReport {
	groups := collections.GroupBy(items, func(entry *OrderProposalDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OrderProposalDigest) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &OrderProposalDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalDigestDesk moves order proposal digests through their life cycle and keeps a journal of what
// it did.
type OrderProposalDigestDesk struct {
	Store     OrderProposalDigestStore
	Validator *OrderProposalDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalDigestEngine
}

func (o *OrderProposalDigestDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalDigestDesk) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal digest %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalDigestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OrderProposalDigestDesk) Retire(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal digest %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalDigestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OrderProposalDigestDesk) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal digest %v not found", code)
	}
	result := o.Engine.Price(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalDigestDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewOrderProposalDigestDesk(store OrderProposalDigestStore, clockValue clock.Clock) *OrderProposalDigestDesk {
	return &OrderProposalDigestDesk{
		Store:     store,
		Validator: DefaultOrderProposalDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalDigestEngine(),
	}
}

func OrderProposalDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func OrderProposalDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
