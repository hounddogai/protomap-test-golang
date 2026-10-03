package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalReconciliationAllocationStatus where a regional reconciliation allocation is in its life cycle.
type RegionalReconciliationAllocationStatus string

const (
	RegionalReconciliationAllocationStatusOpen     RegionalReconciliationAllocationStatus = "open"
	RegionalReconciliationAllocationStatusInReview RegionalReconciliationAllocationStatus = "in_review"
	RegionalReconciliationAllocationStatusResolved RegionalReconciliationAllocationStatus = "resolved"
	RegionalReconciliationAllocationStatusReopened RegionalReconciliationAllocationStatus = "reopened"
	RegionalReconciliationAllocationStatusArchived RegionalReconciliationAllocationStatus = "archived"
)

// RegionalReconciliationAllocation is a regional reconciliation allocation. Its code is unique within a
// tenant.
type RegionalReconciliationAllocation struct {
	Code     string
	Label    string
	Ratio    float64
	Archived bool
	Cost     float64
	Attempts int
	Status   RegionalReconciliationAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalReconciliationAllocation) IsTerminal() bool {
	switch r.Status {
	case RegionalReconciliationAllocationStatusArchived:
		return true
	}
	return false
}

func (r *RegionalReconciliationAllocation) CanMoveTo(next RegionalReconciliationAllocationStatus) bool {
	switch r.Status {
	case RegionalReconciliationAllocationStatusOpen:
		switch next {
		case RegionalReconciliationAllocationStatusInReview, RegionalReconciliationAllocationStatusResolved:
			return true
		}
		return false
	case RegionalReconciliationAllocationStatusInReview:
		switch next {
		case RegionalReconciliationAllocationStatusResolved, RegionalReconciliationAllocationStatusReopened:
			return true
		}
		return false
	case RegionalReconciliationAllocationStatusResolved:
		return next == RegionalReconciliationAllocationStatusReopened
	case RegionalReconciliationAllocationStatusReopened:
		return next == RegionalReconciliationAllocationStatusArchived
	}
	return false
}

func (r *RegionalReconciliationAllocation) MoveTo(next RegionalReconciliationAllocationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional reconciliation allocation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalReconciliationAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional reconciliation allocation", r.Code)
}

func (r *RegionalReconciliationAllocation) NetLoad() float64 {
	return math.Round(float64(r.Attempts)*r.Ratio*100) / 100
}

func (r *RegionalReconciliationAllocation) Copy() *RegionalReconciliationAllocation {
	return &RegionalReconciliationAllocation{
		Code:     r.Code,
		Label:    r.Label,
		Ratio:    r.Ratio,
		Archived: r.Archived,
		Cost:     r.Cost,
		Attempts: r.Attempts,
		Status:   r.Status,
	}
}

func (r *RegionalReconciliationAllocation) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalReconciliationAllocation starts a regional reconciliation allocation in status open.
func NewRegionalReconciliationAllocation(code string, label string) *RegionalReconciliationAllocation {
	return &RegionalReconciliationAllocation{
		Code:     code,
		Label:    label,
		Ratio:    0.0,
		Archived: false,
		Cost:     0.0,
		Attempts: 0,
		Status:   RegionalReconciliationAllocationStatusOpen,
	}
}

// RegionalReconciliationAllocationRule is a rule a regional reconciliation allocation must pass. Check
// returns its problems, or none.
type RegionalReconciliationAllocationRule interface {
	Check(item *RegionalReconciliationAllocation) []string
}

type RegionalReconciliationAllocationRequiredCodeRule struct {
	Message string
}

var _ RegionalReconciliationAllocationRule = (*RegionalReconciliationAllocationRequiredCodeRule)(nil)

func (r *RegionalReconciliationAllocationRequiredCodeRule) Check(item *RegionalReconciliationAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalReconciliationAllocationAllowedLabelRule struct {
	Allowed []string
}

var _ RegionalReconciliationAllocationRule = (*RegionalReconciliationAllocationAllowedLabelRule)(nil)

func (r *RegionalReconciliationAllocationAllowedLabelRule) Check(item *RegionalReconciliationAllocation) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type RegionalReconciliationAllocationLabelLengthRule struct {
	MaxLength int
}

var _ RegionalReconciliationAllocationRule = (*RegionalReconciliationAllocationLabelLengthRule)(nil)

func (r *RegionalReconciliationAllocationLabelLengthRule) Check(item *RegionalReconciliationAllocation) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalReconciliationAllocationCostRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalReconciliationAllocationRule = (*RegionalReconciliationAllocationCostRangeRule)(nil)

func (r *RegionalReconciliationAllocationCostRangeRule) Check(item *RegionalReconciliationAllocation) []string {
	value := item.Cost
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalReconciliationAllocationValidator runs every rule of a regional reconciliation allocation.
type RegionalReconciliationAllocationValidator struct {
	Rules []RegionalReconciliationAllocationRule
}

func (r *RegionalReconciliationAllocationValidator) Validate(item *RegionalReconciliationAllocation) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalReconciliationAllocationValidator) RequireValid(item *RegionalReconciliationAllocation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalReconciliationAllocationValidator) ValidateAll(items []*RegionalReconciliationAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalReconciliationAllocationValidator() *RegionalReconciliationAllocationValidator {
	return &RegionalReconciliationAllocationValidator{
		Rules: []RegionalReconciliationAllocationRule{
			&RegionalReconciliationAllocationRequiredCodeRule{
				Message: "regional reconciliation allocation needs an entry",
			},
			&RegionalReconciliationAllocationAllowedLabelRule{Allowed: []string{"tiered"}},
			&RegionalReconciliationAllocationLabelLengthRule{MaxLength: 86400},
			&RegionalReconciliationAllocationCostRangeRule{Min: 6.5, Max: 2506.5},
		},
	}
}

// RegionalReconciliationAllocationStore keeps regional reconciliation allocations by code.
type RegionalReconciliationAllocationStore interface {
	Find(code string) (*RegionalReconciliationAllocation, bool)
	Save(item *RegionalReconciliationAllocation)
	Remove(code string) bool
	List() []*RegionalReconciliationAllocation
}

// MemoryRegionalReconciliationAllocationStore keeps records in memory, in the order they were first saved.
type MemoryRegionalReconciliationAllocationStore struct {
	Items map[string]*RegionalReconciliationAllocation
	Order []string
}

var _ RegionalReconciliationAllocationStore = (*MemoryRegionalReconciliationAllocationStore)(nil)

func (m *MemoryRegionalReconciliationAllocationStore) Find(code string) (*RegionalReconciliationAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalReconciliationAllocationStore) Save(item *RegionalReconciliationAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalReconciliationAllocationStore) Remove(code string) bool {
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

func (m *MemoryRegionalReconciliationAllocationStore) List() []*RegionalReconciliationAllocation {
	out := []*RegionalReconciliationAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalReconciliationAllocationStore() RegionalReconciliationAllocationStore {
	return &MemoryRegionalReconciliationAllocationStore{
		Items: map[string]*RegionalReconciliationAllocation{},
		Order: []string{},
	}
}

// CachedRegionalReconciliationAllocationStore serves reads from a short-lived cache in front of another
// store.
type CachedRegionalReconciliationAllocationStore struct {
	Inner  RegionalReconciliationAllocationStore
	Cache  *cache.TTLCache[*RegionalReconciliationAllocation]
	Hits   int
	Misses int
}

var _ RegionalReconciliationAllocationStore = (*CachedRegionalReconciliationAllocationStore)(nil)

func (c *CachedRegionalReconciliationAllocationStore) Find(code string) (*RegionalReconciliationAllocation, bool) {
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

func (c *CachedRegionalReconciliationAllocationStore) Save(item *RegionalReconciliationAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalReconciliationAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalReconciliationAllocationStore) List() []*RegionalReconciliationAllocation {
	return c.Inner.List()
}

func NewCachedRegionalReconciliationAllocationStore(inner RegionalReconciliationAllocationStore, ttl int, clockValue clock.Clock) RegionalReconciliationAllocationStore {
	return &CachedRegionalReconciliationAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalReconciliationAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalReconciliationAllocationQuery selects regional reconciliation allocations. Empty fields match all.
type RegionalReconciliationAllocationQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (r *RegionalReconciliationAllocationQuery) Matches(item *RegionalReconciliationAllocation) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Cost < r.MinCost {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalReconciliationAllocationQuery) Apply(items []*RegionalReconciliationAllocation) []*RegionalReconciliationAllocation {
	matched := collections.Filter(items, func(candidate *RegionalReconciliationAllocation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalReconciliationAllocations(store RegionalReconciliationAllocationStore, query *RegionalReconciliationAllocationQuery) []*RegionalReconciliationAllocation {
	return query.Apply(store.List())
}

// RegionalReconciliationAllocationStep is one step of the regional reconciliation allocation calculation.
type RegionalReconciliationAllocationStep interface {
	Describe() string
	Adjust(item *RegionalReconciliationAllocation, value float64) float64
}

type LabelRegionalReconciliationAllocationAdjuster struct {
	Factors map[string]float64
}

var _ RegionalReconciliationAllocationStep = (*LabelRegionalReconciliationAllocationAdjuster)(nil)

func (l *LabelRegionalReconciliationAllocationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRegionalReconciliationAllocationAdjuster) Adjust(item *RegionalReconciliationAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRegionalReconciliationAllocationAdjuster struct {
	Percent float64
}

var _ RegionalReconciliationAllocationStep = (*PercentRegionalReconciliationAllocationAdjuster)(nil)

func (p *PercentRegionalReconciliationAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalReconciliationAllocationAdjuster) Adjust(item *RegionalReconciliationAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRegionalReconciliationAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalReconciliationAllocationStep = (*TieredRegionalReconciliationAllocationAdjuster)(nil)

func (trraa *TieredRegionalReconciliationAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trraa.Bounds))
}

func (trraa *TieredRegionalReconciliationAllocationAdjuster) Adjust(item *RegionalReconciliationAllocation, value float64) float64 {
	for index := range len(trraa.Bounds) {
		if value <= trraa.Bounds[index] && index < len(trraa.Rates) {
			return value * trraa.Rates[index]
		}
	}
	return value
}

type RoundingRegionalReconciliationAllocationAdjuster struct {
	Step float64
}

var _ RegionalReconciliationAllocationStep = (*RoundingRegionalReconciliationAllocationAdjuster)(nil)

func (r *RoundingRegionalReconciliationAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalReconciliationAllocationAdjuster) Adjust(item *RegionalReconciliationAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RegionalReconciliationAllocationEngine runs the regional reconciliation allocation steps in order and keeps
// a trace of each.
type RegionalReconciliationAllocationEngine struct {
	Steps   []RegionalReconciliationAllocationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalReconciliationAllocationEngine) Price(item *RegionalReconciliationAllocation) float64 {
	current := item.NetLoad()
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

func (r *RegionalReconciliationAllocationEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalReconciliationAllocationEngine) EvaluateAll(items []*RegionalReconciliationAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRegionalReconciliationAllocationEngine() *RegionalReconciliationAllocationEngine {
	return &RegionalReconciliationAllocationEngine{
		Steps: []RegionalReconciliationAllocationStep{
			&LabelRegionalReconciliationAllocationAdjuster{
				Factors: map[string]float64{"east": 1.15, "north": 1.34},
			},
			&PercentRegionalReconciliationAllocationAdjuster{Percent: 3.7},
			&TieredRegionalReconciliationAllocationAdjuster{
				Bounds: []float64{266.0, 1011.0},
				Rates:  []float64{0.9, 0.85},
			},
			&RoundingRegionalReconciliationAllocationAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 17954.1,
	}
}

// RegionalReconciliationAllocationView how screens and exports show a regional reconciliation allocation.
type RegionalReconciliationAllocationView struct {
	Code         string
	Label        string
	Ratio        string
	ArchivedText string
	Cost         string
	AttemptsText string
	StatusLabel  string
}

func ToRegionalReconciliationAllocationView(item *RegionalReconciliationAllocation) *RegionalReconciliationAllocationView {
	return &RegionalReconciliationAllocationView{
		Code:         item.Code,
		Label:        item.Label,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		AttemptsText: strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalReconciliationAllocationViews(items []*RegionalReconciliationAllocation) []*RegionalReconciliationAllocationView {
	views := []*RegionalReconciliationAllocationView{}
	for _, item := range items {
		views = append(views, ToRegionalReconciliationAllocationView(item))
	}
	return views
}

func SumRegionalReconciliationAllocationView(view *RegionalReconciliationAllocationView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedRatio + parsedCost + float64(parsedAttempts), nil
}

// RegionalReconciliationAllocationReport totals of regional reconciliation allocations by label.
type RegionalReconciliationAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalReconciliationAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalReconciliationAllocationReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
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

func BuildRegionalReconciliationAllocationReport(title string, items []*RegionalReconciliationAllocation, clockValue clock.Clock) *RegionalReconciliationAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &RegionalReconciliationAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalReconciliationAllocationWorkflow moves regional reconciliation allocations through their life cycle
// and keeps a journal of what it did.
type RegionalReconciliationAllocationWorkflow struct {
	Store     RegionalReconciliationAllocationStore
	Validator *RegionalReconciliationAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalReconciliationAllocationEngine
}

func (r *RegionalReconciliationAllocationWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalReconciliationAllocationWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional reconciliation allocation %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalReconciliationAllocationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RegionalReconciliationAllocationWorkflow) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional reconciliation allocation %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalReconciliationAllocationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RegionalReconciliationAllocationWorkflow) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional reconciliation allocation %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalReconciliationAllocationWorkflow) ReviewStale(cutoff int) int {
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

func NewRegionalReconciliationAllocationWorkflow(store RegionalReconciliationAllocationStore, clockValue clock.Clock) *RegionalReconciliationAllocationWorkflow {
	return &RegionalReconciliationAllocationWorkflow{
		Store:     store,
		Validator: DefaultRegionalReconciliationAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalReconciliationAllocationEngine(),
	}
}

// ProbeRegionalReconciliationAllocation runs the default retry policy against a probe that succeeds late.
func ProbeRegionalReconciliationAllocation() int {
	policy := retry.DefaultPolicy("regional-reconciliation-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyRegionalReconciliationAllocation names the band a regional reconciliation allocation score falls
// in.
func ClassifyRegionalReconciliationAllocation(score float64) string {
	if score < 14.6 {
		return "minimal"
	}
	if score < 28.2 {
		return "ok"
	}
	if score < 38.5 {
		return "low"
	}
	if score < 67.8 {
		return "medium"
	}
	return "watch"
}

func RegionalReconciliationAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// RegionalReconciliationAllocationBudgetFit counts how many amounts fit in a budget of 47016.0, in order.
func RegionalReconciliationAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47016.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
