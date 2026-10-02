// Package plan holds the preference plan records of clienteling's preference work, and the rules, stores, and
// calculations around them.
package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferencePlanStatus where a preference plan is in its life cycle.
type PreferencePlanStatus string

const (
	PreferencePlanStatusRequested PreferencePlanStatus = "requested"
	PreferencePlanStatusGranted   PreferencePlanStatus = "granted"
	PreferencePlanStatusRevoked   PreferencePlanStatus = "revoked"
	PreferencePlanStatusExpired   PreferencePlanStatus = "expired"
)

// PreferencePlan is the record of a preference plan and its current status.
type PreferencePlan struct {
	Code       string
	Label      string
	Summary    string
	Attributes map[string]string
	FloorValue float64
	BasketSize int
	Amount     float64
	Status     PreferencePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferencePlan) IsTerminal() bool {
	switch p.Status {
	case PreferencePlanStatusExpired:
		return true
	}
	return false
}

func (p *PreferencePlan) CanMoveTo(next PreferencePlanStatus) bool {
	switch p.Status {
	case PreferencePlanStatusRequested:
		return next == PreferencePlanStatusRevoked || next == PreferencePlanStatusExpired
	case PreferencePlanStatusGranted:
		switch next {
		case PreferencePlanStatusRevoked:
			return true
		}
		return false
	case PreferencePlanStatusRevoked:
		switch next {
		case PreferencePlanStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PreferencePlan) MoveTo(next PreferencePlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferencePlan) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PreferencePlan) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PreferencePlan) AdjustedVolume() float64 {
	return math.Round((p.FloorValue-p.Amount)*100) / 100
}

func (p *PreferencePlan) Copy() *PreferencePlan {
	return &PreferencePlan{
		Code:       p.Code,
		Label:      p.Label,
		Summary:    p.Summary,
		Attributes: p.Attributes,
		FloorValue: p.FloorValue,
		BasketSize: p.BasketSize,
		Amount:     p.Amount,
		Status:     p.Status,
	}
}

func (p *PreferencePlan) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPreferencePlan starts a preference plan in status requested.
func NewPreferencePlan(code string, label string) *PreferencePlan {
	return &PreferencePlan{
		Code:       code,
		Label:      label,
		Summary:    "",
		Attributes: map[string]string{},
		FloorValue: 0.0,
		BasketSize: 0,
		Amount:     0.0,
		Status:     PreferencePlanStatusRequested,
	}
}

// PreferencePlanRule is a rule a preference plan must pass. Check returns its problems, or none.
type PreferencePlanRule interface {
	Check(item *PreferencePlan) []string
}

type PreferencePlanBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PreferencePlanRule = (*PreferencePlanBasketSizeRangeRule)(nil)

func (p *PreferencePlanBasketSizeRangeRule) Check(item *PreferencePlan) []string {
	value := item.BasketSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferencePlanAmountRangeRule struct {
	Min float64
	Max float64
}

var _ PreferencePlanRule = (*PreferencePlanAmountRangeRule)(nil)

func (p *PreferencePlanAmountRangeRule) Check(item *PreferencePlan) []string {
	value := item.Amount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, p.Max))
	}
	return problems
}

type PreferencePlanFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PreferencePlanRule = (*PreferencePlanFloorValueRangeRule)(nil)

func (p *PreferencePlanFloorValueRangeRule) Check(item *PreferencePlan) []string {
	value := item.FloorValue
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, p.Max))
	}
	return problems
}

type PreferencePlanSummaryLengthRule struct {
	MaxLength int
}

var _ PreferencePlanRule = (*PreferencePlanSummaryLengthRule)(nil)

func (p *PreferencePlanSummaryLengthRule) Check(item *PreferencePlan) []string {
	size := len(item.Summary)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferencePlanValidator runs every rule of a preference plan.
type PreferencePlanValidator struct {
	Rules []PreferencePlanRule
}

func (p *PreferencePlanValidator) Validate(item *PreferencePlan) []string {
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

func (p *PreferencePlanValidator) RequireValid(item *PreferencePlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferencePlanValidator) ValidateAll(items []*PreferencePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferencePlanValidator() *PreferencePlanValidator {
	return &PreferencePlanValidator{
		Rules: []PreferencePlanRule{
			&PreferencePlanBasketSizeRangeRule{Min: 80, Max: 1000},
			&PreferencePlanAmountRangeRule{Min: 1.6, Max: 2491.8},
			&PreferencePlanFloorValueRangeRule{Min: 3.7, Max: 887.7},
			&PreferencePlanSummaryLengthRule{MaxLength: 120},
		},
	}
}

// PreferencePlanStore keeps preference plans by code.
type PreferencePlanStore interface {
	Find(code string) (*PreferencePlan, bool)
	Save(item *PreferencePlan)
	Remove(code string) bool
	List() []*PreferencePlan
}

// MemoryPreferencePlanStore keeps records in memory, in the order they were first saved.
type MemoryPreferencePlanStore struct {
	Items map[string]*PreferencePlan
	Order []string
}

var _ PreferencePlanStore = (*MemoryPreferencePlanStore)(nil)

func (m *MemoryPreferencePlanStore) Find(code string) (*PreferencePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferencePlanStore) Save(item *PreferencePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferencePlanStore) Remove(code string) bool {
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

func (m *MemoryPreferencePlanStore) List() []*PreferencePlan {
	out := []*PreferencePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferencePlanStore() PreferencePlanStore {
	return &MemoryPreferencePlanStore{Items: map[string]*PreferencePlan{}, Order: []string{}}
}

// CachedPreferencePlanStore serves reads from a short-lived cache in front of another store.
type CachedPreferencePlanStore struct {
	Inner  PreferencePlanStore
	Cache  *cache.TTLCache[*PreferencePlan]
	Hits   int
	Misses int
}

var _ PreferencePlanStore = (*CachedPreferencePlanStore)(nil)

func (c *CachedPreferencePlanStore) Find(code string) (*PreferencePlan, bool) {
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

func (c *CachedPreferencePlanStore) Save(item *PreferencePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferencePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferencePlanStore) List() []*PreferencePlan {
	return c.Inner.List()
}

func NewCachedPreferencePlanStore(inner PreferencePlanStore, ttl int, clockValue clock.Clock) PreferencePlanStore {
	return &CachedPreferencePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferencePlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferencePlanQuery selects preference plans. Empty fields match all.
type PreferencePlanQuery struct {
	Label         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (p *PreferencePlanQuery) Matches(item *PreferencePlan) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.BasketSize < p.MinBasketSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferencePlanQuery) Apply(items []*PreferencePlan) []*PreferencePlan {
	matched := collections.Filter(items, func(candidate *PreferencePlan) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferencePlans(store PreferencePlanStore, query *PreferencePlanQuery) []*PreferencePlan {
	return query.Apply(store.List())
}

// PreferencePlanAdjuster is one step of the preference plan calculation.
type PreferencePlanAdjuster interface {
	Describe() string
	Adjust(item *PreferencePlan, value float64) float64
}

type TieredPreferencePlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferencePlanAdjuster = (*TieredPreferencePlanAdjuster)(nil)

func (tppa *TieredPreferencePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppa.Bounds))
}

func (tppa *TieredPreferencePlanAdjuster) Adjust(item *PreferencePlan, value float64) float64 {
	for index := range len(tppa.Bounds) {
		if value <= tppa.Bounds[index] && index < len(tppa.Rates) {
			return value * tppa.Rates[index]
		}
	}
	return value
}

type FlaggedPreferencePlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferencePlanAdjuster = (*FlaggedPreferencePlanAdjuster)(nil)

func (f *FlaggedPreferencePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferencePlanAdjuster) Adjust(item *PreferencePlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPreferencePlanAdjuster struct {
	Cap float64
}

var _ PreferencePlanAdjuster = (*CapPreferencePlanAdjuster)(nil)

func (c *CapPreferencePlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferencePlanAdjuster) Adjust(item *PreferencePlan, value float64) float64 {
	return min(value, c.Cap)
}

// PreferencePlanEngine runs the preference plan steps in order and keeps a trace of each.
type PreferencePlanEngine struct {
	Steps   []PreferencePlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferencePlanEngine) Price(item *PreferencePlan) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PreferencePlanEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferencePlanEngine) EvaluateAll(items []*PreferencePlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPreferencePlanEngine(flagsValue *flags.Registry) *PreferencePlanEngine {
	return &PreferencePlanEngine{
		Steps: []PreferencePlanAdjuster{
			&TieredPreferencePlanAdjuster{Bounds: []float64{953.0, 6524.0}, Rates: []float64{0.94, 0.91}},
			&FlaggedPreferencePlanAdjuster{Flags: flagsValue, Flag: "preference-plan-capped", Percent: -7.6},
			&CapPreferencePlanAdjuster{Cap: 20656.0},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 24249.8,
	}
}

// PreferencePlanView how screens and exports show a preference plan.
type PreferencePlanView struct {
	Code        string
	Label       string
	SummaryText string
	FloorValue  string
	BasketSize  string
	Amount      string
	StatusLabel string
}

func ToPreferencePlanView(item *PreferencePlan) *PreferencePlanView {
	return &PreferencePlanView{
		Code:        item.Code,
		Label:       item.Label,
		SummaryText: item.Summary,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		BasketSize:  strconv.Itoa(item.BasketSize),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPreferencePlanViews(items []*PreferencePlan) []*PreferencePlanView {
	views := []*PreferencePlanView{}
	for _, item := range items {
		views = append(views, ToPreferencePlanView(item))
	}
	return views
}

func SumPreferencePlanView(view *PreferencePlanView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedFloorValue + float64(parsedBasketSize) + parsedAmount, nil
}

// PreferencePlanReport totals of preference plans by label.
type PreferencePlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferencePlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferencePlanReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPreferencePlanReport(title string, items []*PreferencePlan, clockValue clock.Clock) *PreferencePlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &PreferencePlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PreferencePlanCoordinator moves preference plans through their life cycle and keeps a journal of what it
// did.
type PreferencePlanCoordinator struct {
	Store     PreferencePlanStore
	Validator *PreferencePlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PreferencePlanEngine
}

func (p *PreferencePlanCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferencePlanCoordinator) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference plan %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferencePlanStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PreferencePlanCoordinator) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference plan %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferencePlanStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PreferencePlanCoordinator) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("preference plan %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PreferencePlanCoordinator) Sweep(cutoff int) int {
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

func NewPreferencePlanCoordinator(store PreferencePlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *PreferencePlanCoordinator {
	return &PreferencePlanCoordinator{
		Store:     store,
		Validator: DefaultPreferencePlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPreferencePlanEngine(flagsValue),
	}
}

func MergePreferencePlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PreferencePlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// PreferencePlanBudgetFit counts how many amounts fit in a budget of 82112.0, in order.
func PreferencePlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82112.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
