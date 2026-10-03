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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewVarianceStatus where a range review variance is in its life cycle.
type RangeReviewVarianceStatus string

const (
	RangeReviewVarianceStatusProposed  RangeReviewVarianceStatus = "proposed"
	RangeReviewVarianceStatusApproved  RangeReviewVarianceStatus = "approved"
	RangeReviewVarianceStatusRejected  RangeReviewVarianceStatus = "rejected"
	RangeReviewVarianceStatusWithdrawn RangeReviewVarianceStatus = "withdrawn"
)

// RangeReviewVariance is the record of a range review variance and its current status.
type RangeReviewVariance struct {
	Code     string
	Label    string
	Attempts int
	OwnerID  string
	Minimum  float64
	Rate     float64
	Cost     float64
	Budget   float64
	Category string
	Capacity int
	Status   RangeReviewVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewVariance) IsTerminal() bool {
	switch r.Status {
	case RangeReviewVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewVariance) CanMoveTo(next RangeReviewVarianceStatus) bool {
	switch r.Status {
	case RangeReviewVarianceStatusProposed:
		switch next {
		case RangeReviewVarianceStatusRejected:
			return true
		}
		return false
	case RangeReviewVarianceStatusApproved:
		return next == RangeReviewVarianceStatusRejected || next == RangeReviewVarianceStatusWithdrawn
	case RangeReviewVarianceStatusRejected:
		return next == RangeReviewVarianceStatusWithdrawn
	}
	return false
}

func (r *RangeReviewVariance) MoveTo(next RangeReviewVarianceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review variance %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewVariance) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RangeReviewVariance) ProjectedVolume() float64 {
	return math.Round((float64(r.Capacity)-r.Cost)*100) / 100
}

func (r *RangeReviewVariance) Copy() *RangeReviewVariance {
	return &RangeReviewVariance{
		Code:     r.Code,
		Label:    r.Label,
		Attempts: r.Attempts,
		OwnerID:  r.OwnerID,
		Minimum:  r.Minimum,
		Rate:     r.Rate,
		Cost:     r.Cost,
		Budget:   r.Budget,
		Category: r.Category,
		Capacity: r.Capacity,
		Status:   r.Status,
	}
}

func (r *RangeReviewVariance) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRangeReviewVariance starts a range review variance in status proposed.
func NewRangeReviewVariance(code string, label string) *RangeReviewVariance {
	return &RangeReviewVariance{
		Code:     code,
		Label:    label,
		Attempts: 0,
		OwnerID:  "",
		Minimum:  0.0,
		Rate:     0.0,
		Cost:     0.0,
		Budget:   0.0,
		Category: "",
		Capacity: 0,
		Status:   RangeReviewVarianceStatusProposed,
	}
}

// RangeReviewVarianceRule is a rule a range review variance must pass. Check returns its problems, or none.
type RangeReviewVarianceRule interface {
	Check(item *RangeReviewVariance) []string
}

type RangeReviewVarianceLabelLengthRule struct {
	MaxLength int
}

var _ RangeReviewVarianceRule = (*RangeReviewVarianceLabelLengthRule)(nil)

func (r *RangeReviewVarianceLabelLengthRule) Check(item *RangeReviewVariance) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewVarianceAllowedCodeRule struct {
	Allowed []string
}

var _ RangeReviewVarianceRule = (*RangeReviewVarianceAllowedCodeRule)(nil)

func (r *RangeReviewVarianceAllowedCodeRule) Check(item *RangeReviewVariance) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type RangeReviewVarianceCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewVarianceRule = (*RangeReviewVarianceCodeLengthRule)(nil)

func (r *RangeReviewVarianceCodeLengthRule) Check(item *RangeReviewVariance) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewVarianceCostRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewVarianceRule = (*RangeReviewVarianceCostRangeRule)(nil)

func (r *RangeReviewVarianceCostRangeRule) Check(item *RangeReviewVariance) []string {
	value := item.Cost
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewVarianceRequiredCodeRule struct {
	Message string
}

var _ RangeReviewVarianceRule = (*RangeReviewVarianceRequiredCodeRule)(nil)

func (r *RangeReviewVarianceRequiredCodeRule) Check(item *RangeReviewVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewVarianceValidator runs every rule of a range review variance.
type RangeReviewVarianceValidator struct {
	Rules []RangeReviewVarianceRule
}

func (r *RangeReviewVarianceValidator) Validate(item *RangeReviewVariance) []string {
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

func (r *RangeReviewVarianceValidator) RequireValid(item *RangeReviewVariance) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewVarianceValidator) ValidateAll(items []*RangeReviewVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewVarianceValidator() *RangeReviewVarianceValidator {
	return &RangeReviewVarianceValidator{
		Rules: []RangeReviewVarianceRule{
			&RangeReviewVarianceLabelLengthRule{MaxLength: 86400},
			&RangeReviewVarianceAllowedCodeRule{Allowed: []string{}},
			&RangeReviewVarianceCodeLengthRule{MaxLength: 1000},
			&RangeReviewVarianceCostRangeRule{Min: 4.1, Max: 1576.5},
			&RangeReviewVarianceRequiredCodeRule{Message: "range review variance needs an entry"},
		},
	}
}

// RangeReviewVarianceStore keeps range review variances by code.
type RangeReviewVarianceStore interface {
	Find(code string) (*RangeReviewVariance, bool)
	Save(item *RangeReviewVariance)
	Remove(code string) bool
	List() []*RangeReviewVariance
}

// MemoryRangeReviewVarianceStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewVarianceStore struct {
	Items map[string]*RangeReviewVariance
	Order []string
}

var _ RangeReviewVarianceStore = (*MemoryRangeReviewVarianceStore)(nil)

func (m *MemoryRangeReviewVarianceStore) Find(code string) (*RangeReviewVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewVarianceStore) Save(item *RangeReviewVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewVarianceStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewVarianceStore) List() []*RangeReviewVariance {
	out := []*RangeReviewVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewVarianceStore() RangeReviewVarianceStore {
	return &MemoryRangeReviewVarianceStore{Items: map[string]*RangeReviewVariance{}, Order: []string{}}
}

// CachedRangeReviewVarianceStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewVarianceStore struct {
	Inner  RangeReviewVarianceStore
	Cache  *cache.TTLCache[*RangeReviewVariance]
	Hits   int
	Misses int
}

var _ RangeReviewVarianceStore = (*CachedRangeReviewVarianceStore)(nil)

func (c *CachedRangeReviewVarianceStore) Find(code string) (*RangeReviewVariance, bool) {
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

func (c *CachedRangeReviewVarianceStore) Save(item *RangeReviewVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewVarianceStore) List() []*RangeReviewVariance {
	return c.Inner.List()
}

func NewCachedRangeReviewVarianceStore(inner RangeReviewVarianceStore, ttl int, clockValue clock.Clock) RangeReviewVarianceStore {
	return &CachedRangeReviewVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewVarianceQuery selects range review variances. Empty fields match all.
type RangeReviewVarianceQuery struct {
	Category    string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewVarianceQuery) Matches(item *RangeReviewVariance) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.Capacity < r.MinCapacity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewVarianceQuery) Apply(items []*RangeReviewVariance) []*RangeReviewVariance {
	matched := collections.Filter(items, func(candidate *RangeReviewVariance) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewVariances(store RangeReviewVarianceStore, query *RangeReviewVarianceQuery) []*RangeReviewVariance {
	return query.Apply(store.List())
}

// RangeReviewVarianceFactor is one step of the range review variance calculation.
type RangeReviewVarianceFactor interface {
	Describe() string
	Adjust(item *RangeReviewVariance, value float64) float64
}

type FlaggedRangeReviewVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewVarianceFactor = (*FlaggedRangeReviewVarianceAdjuster)(nil)

func (f *FlaggedRangeReviewVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewVarianceAdjuster) Adjust(item *RangeReviewVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentRangeReviewVarianceAdjuster struct {
	Percent float64
}

var _ RangeReviewVarianceFactor = (*PercentRangeReviewVarianceAdjuster)(nil)

func (p *PercentRangeReviewVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewVarianceAdjuster) Adjust(item *RangeReviewVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRangeReviewVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewVarianceFactor = (*TieredRangeReviewVarianceAdjuster)(nil)

func (trrva *TieredRangeReviewVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrva.Bounds))
}

func (trrva *TieredRangeReviewVarianceAdjuster) Adjust(item *RangeReviewVariance, value float64) float64 {
	for index := range len(trrva.Bounds) {
		if value <= trrva.Bounds[index] && index < len(trrva.Rates) {
			return value * trrva.Rates[index]
		}
	}
	return value
}

type RangeReviewVarianceMinimumOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewVarianceFactor = (*RangeReviewVarianceMinimumOffsetAdjuster)(nil)

func (r *RangeReviewVarianceMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", r.Weight)
}

func (r *RangeReviewVarianceMinimumOffsetAdjuster) Adjust(item *RangeReviewVariance, value float64) float64 {
	return value + item.Minimum*r.Weight
}

// RangeReviewVarianceEngine runs the range review variance steps in order and keeps a trace of each.
type RangeReviewVarianceEngine struct {
	Steps   []RangeReviewVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewVarianceEngine) Evaluate(item *RangeReviewVariance) float64 {
	current := item.ProjectedVolume()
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

func (r *RangeReviewVarianceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewVarianceEngine) EvaluateAll(items []*RangeReviewVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRangeReviewVarianceEngine(flagsValue *flags.Registry) *RangeReviewVarianceEngine {
	return &RangeReviewVarianceEngine{
		Steps: []RangeReviewVarianceFactor{
			&FlaggedRangeReviewVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-variance-default",
				Percent: 6.7,
			},
			&PercentRangeReviewVarianceAdjuster{Percent: 5.3},
			&TieredRangeReviewVarianceAdjuster{
				Bounds: []float64{970.0, 2191.0, 9413.0},
				Rates:  []float64{1.13, 1.08, 1.19},
			},
			&RangeReviewVarianceMinimumOffsetAdjuster{Weight: 0.71},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 24890.1,
	}
}

// RangeReviewVarianceView how screens and exports show a range review variance.
type RangeReviewVarianceView struct {
	Code        string
	LabelText   string
	Attempts    string
	OwnerID     string
	MinimumText string
	Rate        string
	CostText    string
	Budget      string
	Category    string
	Capacity    string
	StatusLabel string
}

func ToRangeReviewVarianceView(item *RangeReviewVariance) *RangeReviewVarianceView {
	return &RangeReviewVarianceView{
		Code:        text.Truncate(item.Code, 80),
		LabelText:   item.Label,
		Attempts:    strconv.Itoa(item.Attempts),
		OwnerID:     item.OwnerID,
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Category:    item.Category,
		Capacity:    strconv.Itoa(item.Capacity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewVarianceViews(items []*RangeReviewVariance) []*RangeReviewVarianceView {
	views := []*RangeReviewVarianceView{}
	for _, item := range items {
		views = append(views, ToRangeReviewVarianceView(item))
	}
	return views
}

func SumRangeReviewVarianceView(view *RangeReviewVarianceView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedAttempts) + parsedMinimum + parsedRate, nil
}

// RangeReviewVarianceReport totals of range review variances by category.
type RangeReviewVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewVarianceReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"category", "count", "total", "share"})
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

func BuildRangeReviewVarianceReport(title string, items []*RangeReviewVariance, clockValue clock.Clock) *RangeReviewVarianceReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewVariance) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewVarianceDesk moves range review variances through their life cycle and keeps a journal of what
// it did.
type RangeReviewVarianceDesk struct {
	Store     RangeReviewVarianceStore
	Validator *RangeReviewVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewVarianceEngine
}

func (r *RangeReviewVarianceDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewVarianceDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review variance %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewVarianceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RangeReviewVarianceDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review variance %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewVarianceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RangeReviewVarianceDesk) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review variance %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewVarianceDesk) ReviewStale(cutoff int) int {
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

func NewRangeReviewVarianceDesk(store RangeReviewVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *RangeReviewVarianceDesk {
	return &RangeReviewVarianceDesk{
		Store:     store,
		Validator: DefaultRangeReviewVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewVarianceEngine(flagsValue),
	}
}

func RangeReviewVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeRangeReviewVarianceCode puts a range review variance code in its canonical RRV- form.
func NormalizeRangeReviewVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRV-") {
		return clean
	}
	return fmt.Sprintf("RRV-%v", strings.ReplaceAll(clean, " ", "-"))
}
