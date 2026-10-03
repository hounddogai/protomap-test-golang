package proposal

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

// RebateBatchStatus where a rebate batch is in its life cycle.
type RebateBatchStatus string

const (
	RebateBatchStatusCreated   RebateBatchStatus = "created"
	RebateBatchStatusValidated RebateBatchStatus = "validated"
	RebateBatchStatusPublished RebateBatchStatus = "published"
	RebateBatchStatusRetired   RebateBatchStatus = "retired"
)

// RebateBatch is a rebate batch. Its code is unique within a tenant.
type RebateBatch struct {
	Code     string
	Title    string
	Timezone string
	Archived bool
	PackSize int
	Status   RebateBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateBatch) IsTerminal() bool {
	switch r.Status {
	case RebateBatchStatusRetired:
		return true
	}
	return false
}

func (r *RebateBatch) CanMoveTo(next RebateBatchStatus) bool {
	switch r.Status {
	case RebateBatchStatusCreated:
		switch next {
		case RebateBatchStatusValidated, RebateBatchStatusPublished:
			return true
		}
		return false
	case RebateBatchStatusValidated:
		switch next {
		case RebateBatchStatusRetired:
			return true
		}
		return false
	case RebateBatchStatusPublished:
		return next == RebateBatchStatusRetired
	}
	return false
}

func (r *RebateBatch) MoveTo(next RebateBatchStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate batch %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateBatch) Label() string {
	return fmt.Sprintf("%v %v", "rebate batch", r.Code)
}

func (r *RebateBatch) MeasuredValue() float64 {
	return float64(r.PackSize)
}

func (r *RebateBatch) Copy() *RebateBatch {
	return &RebateBatch{
		Code:     r.Code,
		Title:    r.Title,
		Timezone: r.Timezone,
		Archived: r.Archived,
		PackSize: r.PackSize,
		Status:   r.Status,
	}
}

func (r *RebateBatch) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateBatch starts a rebate batch in status created.
func NewRebateBatch(code string, title string) *RebateBatch {
	return &RebateBatch{
		Code:     code,
		Title:    title,
		Timezone: "",
		Archived: false,
		PackSize: 0,
		Status:   RebateBatchStatusCreated,
	}
}

// RebateBatchRule is a rule a rebate batch must pass. Check returns its problems, or none.
type RebateBatchRule interface {
	Check(item *RebateBatch) []string
}

type RebateBatchTitleLengthRule struct {
	MaxLength int
}

var _ RebateBatchRule = (*RebateBatchTitleLengthRule)(nil)

func (r *RebateBatchTitleLengthRule) Check(item *RebateBatch) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateBatchRequiredCodeRule struct {
	Message string
}

var _ RebateBatchRule = (*RebateBatchRequiredCodeRule)(nil)

func (r *RebateBatchRequiredCodeRule) Check(item *RebateBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateBatchTimezoneLengthRule struct {
	MaxLength int
}

var _ RebateBatchRule = (*RebateBatchTimezoneLengthRule)(nil)

func (r *RebateBatchTimezoneLengthRule) Check(item *RebateBatch) []string {
	size := len(item.Timezone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateBatchValidator runs every rule of a rebate batch.
type RebateBatchValidator struct {
	Rules []RebateBatchRule
}

func (r *RebateBatchValidator) Validate(item *RebateBatch) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateBatchValidator) RequireValid(item *RebateBatch) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateBatchValidator) ValidateAll(items []*RebateBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateBatchValidator() *RebateBatchValidator {
	return &RebateBatchValidator{
		Rules: []RebateBatchRule{
			&RebateBatchTitleLengthRule{MaxLength: 255},
			&RebateBatchRequiredCodeRule{Message: "rebate batch needs an entry"},
			&RebateBatchTimezoneLengthRule{MaxLength: 255},
		},
	}
}

// RebateBatchStore keeps rebate batches by code.
type RebateBatchStore interface {
	Find(code string) (*RebateBatch, bool)
	Save(item *RebateBatch)
	Remove(code string) bool
	List() []*RebateBatch
}

// MemoryRebateBatchStore keeps records in memory, in the order they were first saved.
type MemoryRebateBatchStore struct {
	Items map[string]*RebateBatch
	Order []string
}

var _ RebateBatchStore = (*MemoryRebateBatchStore)(nil)

func (m *MemoryRebateBatchStore) Find(code string) (*RebateBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateBatchStore) Save(item *RebateBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateBatchStore) Remove(code string) bool {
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

func (m *MemoryRebateBatchStore) List() []*RebateBatch {
	out := []*RebateBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateBatchStore() RebateBatchStore {
	return &MemoryRebateBatchStore{Items: map[string]*RebateBatch{}, Order: []string{}}
}

// CachedRebateBatchStore serves reads from a short-lived cache in front of another store.
type CachedRebateBatchStore struct {
	Inner  RebateBatchStore
	Cache  *cache.TTLCache[*RebateBatch]
	Hits   int
	Misses int
}

var _ RebateBatchStore = (*CachedRebateBatchStore)(nil)

func (c *CachedRebateBatchStore) Find(code string) (*RebateBatch, bool) {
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

func (c *CachedRebateBatchStore) Save(item *RebateBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateBatchStore) List() []*RebateBatch {
	return c.Inner.List()
}

func NewCachedRebateBatchStore(inner RebateBatchStore, ttl int, clockValue clock.Clock) RebateBatchStore {
	return &CachedRebateBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateBatchQuery selects rebate batches. Empty fields match all.
type RebateBatchQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RebateBatchQuery) Matches(item *RebateBatch) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateBatchQuery) Apply(items []*RebateBatch) []*RebateBatch {
	matched := collections.Filter(items, func(candidate *RebateBatch) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateBatches(store RebateBatchStore, query *RebateBatchQuery) []*RebateBatch {
	return query.Apply(store.List())
}

// RebateBatchModifier is one step of the rebate batch calculation.
type RebateBatchModifier interface {
	Describe() string
	Adjust(item *RebateBatch, value float64) float64
}

type RebateBatchPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ RebateBatchModifier = (*RebateBatchPackSizeOffsetAdjuster)(nil)

func (r *RebateBatchPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", r.Weight)
}

func (r *RebateBatchPackSizeOffsetAdjuster) Adjust(item *RebateBatch, value float64) float64 {
	return value + float64(item.PackSize)*r.Weight
}

type TitleRebateBatchAdjuster struct {
	Factors map[string]float64
}

var _ RebateBatchModifier = (*TitleRebateBatchAdjuster)(nil)

func (trba *TitleRebateBatchAdjuster) Describe() string {
	return "by title"
}

func (trba *TitleRebateBatchAdjuster) Adjust(item *RebateBatch, value float64) float64 {
	factor, ok := trba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapRebateBatchAdjuster struct {
	Cap float64
}

var _ RebateBatchModifier = (*CapRebateBatchAdjuster)(nil)

func (c *CapRebateBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateBatchAdjuster) Adjust(item *RebateBatch, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRebateBatchAdjuster struct {
	Minimum float64
}

var _ RebateBatchModifier = (*MinimumRebateBatchAdjuster)(nil)

func (m *MinimumRebateBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateBatchAdjuster) Adjust(item *RebateBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentRebateBatchAdjuster struct {
	Percent float64
}

var _ RebateBatchModifier = (*PercentRebateBatchAdjuster)(nil)

func (p *PercentRebateBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateBatchAdjuster) Adjust(item *RebateBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RebateBatchEngine runs the rebate batch steps in order and keeps a trace of each.
type RebateBatchEngine struct {
	Steps   []RebateBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateBatchEngine) Evaluate(item *RebateBatch) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateBatchEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateBatchEngine) EvaluateAll(items []*RebateBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateBatchEngine() *RebateBatchEngine {
	return &RebateBatchEngine{
		Steps: []RebateBatchModifier{
			&RebateBatchPackSizeOffsetAdjuster{Weight: 1.55},
			&TitleRebateBatchAdjuster{Factors: map[string]float64{"online": 1.04, "north": 1.05, "east": 1.27}},
			&CapRebateBatchAdjuster{Cap: 42234.0},
			&MinimumRebateBatchAdjuster{Minimum: 8.3},
			&PercentRebateBatchAdjuster{Percent: 22.3},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 86264.1,
	}
}

// RebateBatchView how screens and exports show a rebate batch.
type RebateBatchView struct {
	Code        string
	Title       string
	Timezone    string
	Archived    string
	PackSize    string
	StatusLabel string
}

func ToRebateBatchView(item *RebateBatch) *RebateBatchView {
	return &RebateBatchView{
		Code:        item.Code,
		Title:       item.Title,
		Timezone:    text.Truncate(item.Timezone, 64),
		Archived:    fmt.Sprintf("%v", item.Archived),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRebateBatchViews(items []*RebateBatch) []*RebateBatchView {
	views := []*RebateBatchView{}
	for _, item := range items {
		views = append(views, ToRebateBatchView(item))
	}
	return views
}

func SumRebateBatchView(view *RebateBatchView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedPackSize), nil
}

// RebateBatchReport totals of rebate batches by title.
type RebateBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateBatchReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildRebateBatchReport(title string, items []*RebateBatch, clockValue clock.Clock) *RebateBatchReport {
	groups := collections.GroupBy(items, func(entry *RebateBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateBatch) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateBatchManager moves rebate batches through their life cycle and keeps a journal of what it did.
type RebateBatchManager struct {
	Store     RebateBatchStore
	Validator *RebateBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateBatchEngine
}

func (r *RebateBatchManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateBatchManager) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate batch %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateBatchStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RebateBatchManager) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate batch %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateBatchStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RebateBatchManager) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate batch %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateBatchManager) Sweep(cutoff int) int {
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

func NewRebateBatchManager(store RebateBatchStore, clockValue clock.Clock) *RebateBatchManager {
	return &RebateBatchManager{
		Store:     store,
		Validator: DefaultRebateBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateBatchEngine(),
	}
}

func RebateBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RebateBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeRebateBatch runs the default retry policy against a probe that succeeds late.
func ProbeRebateBatch() int {
	policy := retry.DefaultPolicy("rebate-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RebateBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
