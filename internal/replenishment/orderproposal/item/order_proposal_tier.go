package item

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

// OrderProposalTierStatus where a order proposal tier is in its life cycle.
type OrderProposalTierStatus string

const (
	OrderProposalTierStatusOpen     OrderProposalTierStatus = "open"
	OrderProposalTierStatusInReview OrderProposalTierStatus = "in_review"
	OrderProposalTierStatusResolved OrderProposalTierStatus = "resolved"
	OrderProposalTierStatusReopened OrderProposalTierStatus = "reopened"
	OrderProposalTierStatusArchived OrderProposalTierStatus = "archived"
)

// OrderProposalTier is the record of a order proposal tier and its current status.
type OrderProposalTier struct {
	Code            string
	Title           string
	OwnerID         string
	GraceDays       int
	DurationMinutes int
	Visible         bool
	Description     string
	PackSize        int
	Region          string
	Status          OrderProposalTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalTier) IsTerminal() bool {
	switch o.Status {
	case OrderProposalTierStatusArchived:
		return true
	}
	return false
}

func (o *OrderProposalTier) CanMoveTo(next OrderProposalTierStatus) bool {
	switch o.Status {
	case OrderProposalTierStatusOpen:
		switch next {
		case OrderProposalTierStatusResolved:
			return true
		}
		return false
	case OrderProposalTierStatusInReview:
		switch next {
		case OrderProposalTierStatusResolved, OrderProposalTierStatusArchived:
			return true
		}
		return false
	case OrderProposalTierStatusResolved:
		return next == OrderProposalTierStatusReopened
	case OrderProposalTierStatusReopened:
		switch next {
		case OrderProposalTierStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalTier) MoveTo(next OrderProposalTierStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal tier %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalTier) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OrderProposalTier) NetLoad() float64 {
	return math.Round((float64(o.GraceDays)-float64(o.DurationMinutes))*100) / 100
}

func (o *OrderProposalTier) Copy() *OrderProposalTier {
	return &OrderProposalTier{
		Code:            o.Code,
		Title:           o.Title,
		OwnerID:         o.OwnerID,
		GraceDays:       o.GraceDays,
		DurationMinutes: o.DurationMinutes,
		Visible:         o.Visible,
		Description:     o.Description,
		PackSize:        o.PackSize,
		Region:          o.Region,
		Status:          o.Status,
	}
}

func (o *OrderProposalTier) GroupKey() string {
	return text.Normalize(o.Region)
}

// NewOrderProposalTier starts a order proposal tier in status open.
func NewOrderProposalTier(code string, title string) *OrderProposalTier {
	return &OrderProposalTier{
		Code:            code,
		Title:           title,
		OwnerID:         "",
		GraceDays:       0,
		DurationMinutes: 0,
		Visible:         false,
		Description:     "",
		PackSize:        0,
		Region:          "",
		Status:          OrderProposalTierStatusOpen,
	}
}

// OrderProposalTierRule is a rule a order proposal tier must pass. Check returns its problems, or none.
type OrderProposalTierRule interface {
	Check(itemValue *OrderProposalTier) []string
}

type OrderProposalTierRequiredDescriptionRule struct {
	Message string
}

var _ OrderProposalTierRule = (*OrderProposalTierRequiredDescriptionRule)(nil)

func (o *OrderProposalTierRequiredDescriptionRule) Check(itemValue *OrderProposalTier) []string {
	if strings.TrimSpace(itemValue.Description) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalTierRequiredCodeRule struct {
	Message string
}

var _ OrderProposalTierRule = (*OrderProposalTierRequiredCodeRule)(nil)

func (o *OrderProposalTierRequiredCodeRule) Check(itemValue *OrderProposalTier) []string {
	if strings.TrimSpace(itemValue.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalTierDescriptionLengthRule struct {
	MaxLength int
}

var _ OrderProposalTierRule = (*OrderProposalTierDescriptionLengthRule)(nil)

func (o *OrderProposalTierDescriptionLengthRule) Check(itemValue *OrderProposalTier) []string {
	size := len(itemValue.Description)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalTierRequiredOwnerIDRule struct {
	Message string
}

var _ OrderProposalTierRule = (*OrderProposalTierRequiredOwnerIDRule)(nil)

func (o *OrderProposalTierRequiredOwnerIDRule) Check(itemValue *OrderProposalTier) []string {
	if strings.TrimSpace(itemValue.OwnerID) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalTierValidator runs every rule of a order proposal tier.
type OrderProposalTierValidator struct {
	Rules []OrderProposalTierRule
}

func (o *OrderProposalTierValidator) Validate(itemValue *OrderProposalTier) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		found := rule.Check(itemValue)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", itemValue.Code, problem))
		}
	}
	return problems
}

func (o *OrderProposalTierValidator) RequireValid(itemValue *OrderProposalTier) error {
	problems := o.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalTierValidator) ValidateAll(items []*OrderProposalTier) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := o.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalTierValidator() *OrderProposalTierValidator {
	return &OrderProposalTierValidator{
		Rules: []OrderProposalTierRule{
			&OrderProposalTierRequiredDescriptionRule{Message: "order proposal tier needs an entry"},
			&OrderProposalTierRequiredCodeRule{Message: "order proposal tier needs an entry"},
			&OrderProposalTierDescriptionLengthRule{MaxLength: 64},
			&OrderProposalTierRequiredOwnerIDRule{Message: "order proposal tier needs an entry"},
		},
	}
}

// OrderProposalTierStore keeps order proposal tiers by code.
type OrderProposalTierStore interface {
	Find(code string) (*OrderProposalTier, bool)
	Save(itemValue *OrderProposalTier)
	Remove(code string) bool
	List() []*OrderProposalTier
}

// MemoryOrderProposalTierStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalTierStore struct {
	Items map[string]*OrderProposalTier
	Order []string
}

var _ OrderProposalTierStore = (*MemoryOrderProposalTierStore)(nil)

func (m *MemoryOrderProposalTierStore) Find(code string) (*OrderProposalTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalTierStore) Save(itemValue *OrderProposalTier) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryOrderProposalTierStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalTierStore) List() []*OrderProposalTier {
	out := []*OrderProposalTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalTierStore() OrderProposalTierStore {
	return &MemoryOrderProposalTierStore{Items: map[string]*OrderProposalTier{}, Order: []string{}}
}

// CachedOrderProposalTierStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalTierStore struct {
	Inner  OrderProposalTierStore
	Cache  *cache.TTLCache[*OrderProposalTier]
	Hits   int
	Misses int
}

var _ OrderProposalTierStore = (*CachedOrderProposalTierStore)(nil)

func (c *CachedOrderProposalTierStore) Find(code string) (*OrderProposalTier, bool) {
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

func (c *CachedOrderProposalTierStore) Save(itemValue *OrderProposalTier) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedOrderProposalTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalTierStore) List() []*OrderProposalTier {
	return c.Inner.List()
}

func NewCachedOrderProposalTierStore(inner OrderProposalTierStore, ttl int, clockValue clock.Clock) OrderProposalTierStore {
	return &CachedOrderProposalTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalTierQuery selects order proposal tiers. Empty fields match all.
type OrderProposalTierQuery struct {
	Region       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (o *OrderProposalTierQuery) Matches(itemValue *OrderProposalTier) bool {
	if o.Region != "" && text.Normalize(itemValue.Region) != text.Normalize(o.Region) {
		return false
	}
	if itemValue.GraceDays < o.MinGraceDays {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalTierQuery) Apply(items []*OrderProposalTier) []*OrderProposalTier {
	matched := collections.Filter(items, func(candidate *OrderProposalTier) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalTiers(store OrderProposalTierStore, query *OrderProposalTierQuery) []*OrderProposalTier {
	return query.Apply(store.List())
}

// OrderProposalTierAdjuster is one step of the order proposal tier calculation.
type OrderProposalTierAdjuster interface {
	Describe() string
	Adjust(itemValue *OrderProposalTier, value float64) float64
}

type MinimumOrderProposalTierAdjuster struct {
	Minimum float64
}

var _ OrderProposalTierAdjuster = (*MinimumOrderProposalTierAdjuster)(nil)

func (m *MinimumOrderProposalTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalTierAdjuster) Adjust(itemValue *OrderProposalTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionOrderProposalTierAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalTierAdjuster = (*RegionOrderProposalTierAdjuster)(nil)

func (r *RegionOrderProposalTierAdjuster) Describe() string {
	return "by region"
}

func (r *RegionOrderProposalTierAdjuster) Adjust(itemValue *OrderProposalTier, value float64) float64 {
	factor, ok := r.Factors[itemValue.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredOrderProposalTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalTierAdjuster = (*TieredOrderProposalTierAdjuster)(nil)

func (topta *TieredOrderProposalTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topta.Bounds))
}

func (topta *TieredOrderProposalTierAdjuster) Adjust(itemValue *OrderProposalTier, value float64) float64 {
	for index := range len(topta.Bounds) {
		if value <= topta.Bounds[index] && index < len(topta.Rates) {
			return value * topta.Rates[index]
		}
	}
	return value
}

type RoundingOrderProposalTierAdjuster struct {
	Step float64
}

var _ OrderProposalTierAdjuster = (*RoundingOrderProposalTierAdjuster)(nil)

func (r *RoundingOrderProposalTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalTierAdjuster) Adjust(itemValue *OrderProposalTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentOrderProposalTierAdjuster struct {
	Percent float64
}

var _ OrderProposalTierAdjuster = (*PercentOrderProposalTierAdjuster)(nil)

func (p *PercentOrderProposalTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalTierAdjuster) Adjust(itemValue *OrderProposalTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OrderProposalTierEngine runs the order proposal tier steps in order and keeps a trace of each.
type OrderProposalTierEngine struct {
	Steps   []OrderProposalTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalTierEngine) Compute(itemValue *OrderProposalTier) float64 {
	current := itemValue.NetLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(itemValue, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OrderProposalTierEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalTierEngine) EvaluateAll(items []*OrderProposalTier) map[string]float64 {
	results := map[string]float64{}
	for _, itemValue := range items {
		results[itemValue.Code] = o.Compute(itemValue)
	}
	return results
}

func DefaultOrderProposalTierEngine() *OrderProposalTierEngine {
	return &OrderProposalTierEngine{
		Steps: []OrderProposalTierAdjuster{
			&MinimumOrderProposalTierAdjuster{Minimum: 10.2},
			&RegionOrderProposalTierAdjuster{
				Factors: map[string]float64{"west": 0.88, "central": 1.3, "south": 0.81},
			},
			&TieredOrderProposalTierAdjuster{Bounds: []float64{1244.0, 5603.0}, Rates: []float64{1.09, 1.01}},
			&RoundingOrderProposalTierAdjuster{Step: 0.1},
			&PercentOrderProposalTierAdjuster{Percent: -24.7},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 33933.7,
	}
}

// OrderProposalTierView how screens and exports show a order proposal tier.
type OrderProposalTierView struct {
	Code            string
	Title           string
	OwnerID         string
	GraceDays       string
	DurationMinutes string
	Visible         string
	Description     string
	PackSize        string
	Region          string
	StatusLabel     string
}

func ToOrderProposalTierView(itemValue *OrderProposalTier) *OrderProposalTierView {
	return &OrderProposalTierView{
		Code:            itemValue.Code,
		Title:           itemValue.Title,
		OwnerID:         text.Truncate(itemValue.OwnerID, 120),
		GraceDays:       strconv.Itoa(itemValue.GraceDays),
		DurationMinutes: strconv.Itoa(itemValue.DurationMinutes),
		Visible:         fmt.Sprintf("%v", itemValue.Visible),
		Description:     itemValue.Description,
		PackSize:        strconv.Itoa(itemValue.PackSize),
		Region:          text.Truncate(itemValue.Region, 40),
		StatusLabel:     strings.ToUpper(string(itemValue.Status)),
	}
}

func ToOrderProposalTierViews(items []*OrderProposalTier) []*OrderProposalTierView {
	views := []*OrderProposalTierView{}
	for _, itemValue := range items {
		views = append(views, ToOrderProposalTierView(itemValue))
	}
	return views
}

func SumOrderProposalTierView(view *OrderProposalTierView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedDurationMinutes) + float64(parsedPackSize), nil
}

// OrderProposalTierReport totals of order proposal tiers by region.
type OrderProposalTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalTierReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"region", "count", "total", "share"})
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

func BuildOrderProposalTierReport(title string, items []*OrderProposalTier, clockValue clock.Clock) *OrderProposalTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, itemValue := range items {
		if itemValue.IsTerminal() {
			continue
		}
		key := itemValue.GroupKey()
		totals[key] += itemValue.NetLoad()
		counts[key] += 1
	}
	return &OrderProposalTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalTierManager moves order proposal tiers through their life cycle and keeps a journal of what it
// did.
type OrderProposalTierManager struct {
	Store     OrderProposalTierStore
	Validator *OrderProposalTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OrderProposalTierEngine
}

func (o *OrderProposalTierManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalTierManager) Open(code string) error {
	itemValue, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal tier %v not found", code)
	}
	if err := o.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(OrderProposalTierStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(itemValue)
	o.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (o *OrderProposalTierManager) Complete(code string, reason string) error {
	itemValue, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal tier %v not found", code)
	}
	if itemValue.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(OrderProposalTierStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(itemValue)
	o.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (o *OrderProposalTierManager) Score(code string) (float64, error) {
	itemValue, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("order proposal tier %v not found", code)
	}
	result := o.Engine.Compute(itemValue)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OrderProposalTierManager) Audit(cutoff int) int {
	changed := 0
	for _, itemValue := range o.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOrderProposalTierManager(store OrderProposalTierStore, clockValue clock.Clock) *OrderProposalTierManager {
	return &OrderProposalTierManager{
		Store:     store,
		Validator: DefaultOrderProposalTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOrderProposalTierEngine(),
	}
}

func OrderProposalTierBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyOrderProposalTier names the band a order proposal tier score falls in.
func ClassifyOrderProposalTier(score float64) string {
	if score < 22.3 {
		return "low"
	}
	if score < 33.2 {
		return "minimal"
	}
	if score < 51.8 {
		return "medium"
	}
	if score < 59.6 {
		return "elevated"
	}
	return "high"
}
