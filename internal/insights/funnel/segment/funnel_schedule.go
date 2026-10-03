package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelScheduleStatus where a funnel schedule is in its life cycle.
type FunnelScheduleStatus string

const (
	FunnelScheduleStatusProposed  FunnelScheduleStatus = "proposed"
	FunnelScheduleStatusApproved  FunnelScheduleStatus = "approved"
	FunnelScheduleStatusRejected  FunnelScheduleStatus = "rejected"
	FunnelScheduleStatusWithdrawn FunnelScheduleStatus = "withdrawn"
)

// FunnelSchedule is the record of a funnel schedule and its current status.
type FunnelSchedule struct {
	Code      string
	Title     string
	UpdatedAt int
	Quantity  int
	BatchSize int
	Status    FunnelScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelSchedule) IsTerminal() bool {
	switch f.Status {
	case FunnelScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (f *FunnelSchedule) CanMoveTo(next FunnelScheduleStatus) bool {
	switch f.Status {
	case FunnelScheduleStatusProposed:
		switch next {
		case FunnelScheduleStatusApproved, FunnelScheduleStatusWithdrawn:
			return true
		}
		return false
	case FunnelScheduleStatusApproved:
		switch next {
		case FunnelScheduleStatusWithdrawn:
			return true
		}
		return false
	case FunnelScheduleStatusRejected:
		switch next {
		case FunnelScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelSchedule) MoveTo(next FunnelScheduleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel schedule %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelSchedule) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FunnelSchedule) EffectiveLoad() float64 {
	return math.Round((float64(f.BatchSize)-float64(f.Quantity))*100) / 100
}

func (f *FunnelSchedule) Copy() *FunnelSchedule {
	return &FunnelSchedule{
		Code:      f.Code,
		Title:     f.Title,
		UpdatedAt: f.UpdatedAt,
		Quantity:  f.Quantity,
		BatchSize: f.BatchSize,
		Status:    f.Status,
	}
}

func (f *FunnelSchedule) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelSchedule starts a funnel schedule in status proposed.
func NewFunnelSchedule(code string, title string) *FunnelSchedule {
	return &FunnelSchedule{
		Code:      code,
		Title:     title,
		UpdatedAt: 0,
		Quantity:  0,
		BatchSize: 0,
		Status:    FunnelScheduleStatusProposed,
	}
}

// FunnelScheduleRule is a rule a funnel schedule must pass. Check returns its problems, or none.
type FunnelScheduleRule interface {
	Check(item *FunnelSchedule) []string
}

type FunnelScheduleRequiredTitleRule struct {
	Message string
}

var _ FunnelScheduleRule = (*FunnelScheduleRequiredTitleRule)(nil)

func (f *FunnelScheduleRequiredTitleRule) Check(item *FunnelSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelScheduleUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ FunnelScheduleRule = (*FunnelScheduleUpdatedAtRangeRule)(nil)

func (f *FunnelScheduleUpdatedAtRangeRule) Check(item *FunnelSchedule) []string {
	value := item.UpdatedAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelScheduleTitleLengthRule struct {
	MaxLength int
}

var _ FunnelScheduleRule = (*FunnelScheduleTitleLengthRule)(nil)

func (f *FunnelScheduleTitleLengthRule) Check(item *FunnelSchedule) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelScheduleAllowedCodeRule struct {
	Allowed []string
}

var _ FunnelScheduleRule = (*FunnelScheduleAllowedCodeRule)(nil)

func (f *FunnelScheduleAllowedCodeRule) Check(item *FunnelSchedule) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type FunnelScheduleQuantityRangeRule struct {
	Min int
	Max int
}

var _ FunnelScheduleRule = (*FunnelScheduleQuantityRangeRule)(nil)

func (f *FunnelScheduleQuantityRangeRule) Check(item *FunnelSchedule) []string {
	value := item.Quantity
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, f.Max))
	}
	return problems
}

// FunnelScheduleValidator runs every rule of a funnel schedule.
type FunnelScheduleValidator struct {
	Rules []FunnelScheduleRule
}

func (f *FunnelScheduleValidator) Validate(item *FunnelSchedule) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelScheduleValidator) RequireValid(item *FunnelSchedule) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelScheduleValidator) ValidateAll(items []*FunnelSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelScheduleValidator() *FunnelScheduleValidator {
	return &FunnelScheduleValidator{
		Rules: []FunnelScheduleRule{
			&FunnelScheduleRequiredTitleRule{Message: "funnel schedule needs a value"},
			&FunnelScheduleUpdatedAtRangeRule{Min: 120, Max: 1000},
			&FunnelScheduleTitleLengthRule{MaxLength: 120},
			&FunnelScheduleAllowedCodeRule{Allowed: []string{"batched", "default", "pending"}},
			&FunnelScheduleQuantityRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// FunnelScheduleStore keeps funnel schedules by code.
type FunnelScheduleStore interface {
	Find(code string) (*FunnelSchedule, bool)
	Save(item *FunnelSchedule)
	Remove(code string) bool
	List() []*FunnelSchedule
}

// MemoryFunnelScheduleStore keeps records in memory, in the order they were first saved.
type MemoryFunnelScheduleStore struct {
	Items map[string]*FunnelSchedule
	Order []string
}

var _ FunnelScheduleStore = (*MemoryFunnelScheduleStore)(nil)

func (m *MemoryFunnelScheduleStore) Find(code string) (*FunnelSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelScheduleStore) Save(item *FunnelSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelScheduleStore) Remove(code string) bool {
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

func (m *MemoryFunnelScheduleStore) List() []*FunnelSchedule {
	out := []*FunnelSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelScheduleStore() FunnelScheduleStore {
	return &MemoryFunnelScheduleStore{Items: map[string]*FunnelSchedule{}, Order: []string{}}
}

// CachedFunnelScheduleStore serves reads from a short-lived cache in front of another store.
type CachedFunnelScheduleStore struct {
	Inner  FunnelScheduleStore
	Cache  *cache.TTLCache[*FunnelSchedule]
	Hits   int
	Misses int
}

var _ FunnelScheduleStore = (*CachedFunnelScheduleStore)(nil)

func (c *CachedFunnelScheduleStore) Find(code string) (*FunnelSchedule, bool) {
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

func (c *CachedFunnelScheduleStore) Save(item *FunnelSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelScheduleStore) List() []*FunnelSchedule {
	return c.Inner.List()
}

func NewCachedFunnelScheduleStore(inner FunnelScheduleStore, ttl int, clockValue clock.Clock) FunnelScheduleStore {
	return &CachedFunnelScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelSchedule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelScheduleQuery selects funnel schedules. Empty fields match all.
type FunnelScheduleQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (f *FunnelScheduleQuery) Matches(item *FunnelSchedule) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Quantity < f.MinQuantity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelScheduleQuery) Apply(items []*FunnelSchedule) []*FunnelSchedule {
	matched := collections.Filter(items, func(candidate *FunnelSchedule) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelSchedules(store FunnelScheduleStore, query *FunnelScheduleQuery) []*FunnelSchedule {
	return query.Apply(store.List())
}

// FunnelScheduleStep is one step of the funnel schedule calculation.
type FunnelScheduleStep interface {
	Describe() string
	Adjust(item *FunnelSchedule, value float64) float64
}

type TieredFunnelScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelScheduleStep = (*TieredFunnelScheduleAdjuster)(nil)

func (tfsa *TieredFunnelScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfsa.Bounds))
}

func (tfsa *TieredFunnelScheduleAdjuster) Adjust(item *FunnelSchedule, value float64) float64 {
	for index := range len(tfsa.Bounds) {
		if value <= tfsa.Bounds[index] && index < len(tfsa.Rates) {
			return value * tfsa.Rates[index]
		}
	}
	return value
}

type PercentFunnelScheduleAdjuster struct {
	Percent float64
}

var _ FunnelScheduleStep = (*PercentFunnelScheduleAdjuster)(nil)

func (p *PercentFunnelScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelScheduleAdjuster) Adjust(item *FunnelSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FunnelScheduleQuantityOffsetAdjuster struct {
	Weight float64
}

var _ FunnelScheduleStep = (*FunnelScheduleQuantityOffsetAdjuster)(nil)

func (f *FunnelScheduleQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", f.Weight)
}

func (f *FunnelScheduleQuantityOffsetAdjuster) Adjust(item *FunnelSchedule, value float64) float64 {
	return value + float64(item.Quantity)*f.Weight
}

type RoundingFunnelScheduleAdjuster struct {
	Step float64
}

var _ FunnelScheduleStep = (*RoundingFunnelScheduleAdjuster)(nil)

func (r *RoundingFunnelScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFunnelScheduleAdjuster) Adjust(item *FunnelSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FunnelScheduleEngine runs the funnel schedule steps in order and keeps a trace of each.
type FunnelScheduleEngine struct {
	Steps   []FunnelScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelScheduleEngine) Evaluate(item *FunnelSchedule) float64 {
	current := item.EffectiveLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelScheduleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelScheduleEngine) EvaluateAll(items []*FunnelSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFunnelScheduleEngine() *FunnelScheduleEngine {
	return &FunnelScheduleEngine{
		Steps: []FunnelScheduleStep{
			&TieredFunnelScheduleAdjuster{Bounds: []float64{6078.0, 7526.0}, Rates: []float64{1.18, 1.08}},
			&PercentFunnelScheduleAdjuster{Percent: 20.4},
			&FunnelScheduleQuantityOffsetAdjuster{Weight: 0.44},
			&RoundingFunnelScheduleAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 15897.7,
	}
}

// FunnelScheduleView how screens and exports show a funnel schedule.
type FunnelScheduleView struct {
	Code        string
	TitleText   string
	UpdatedAt   string
	Quantity    string
	BatchSize   string
	StatusLabel string
}

func ToFunnelScheduleView(item *FunnelSchedule) *FunnelScheduleView {
	return &FunnelScheduleView{
		Code:        item.Code,
		TitleText:   item.Title,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Quantity:    strconv.Itoa(item.Quantity),
		BatchSize:   strconv.Itoa(item.BatchSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelScheduleViews(items []*FunnelSchedule) []*FunnelScheduleView {
	views := []*FunnelScheduleView{}
	for _, item := range items {
		views = append(views, ToFunnelScheduleView(item))
	}
	return views
}

func SumFunnelScheduleView(view *FunnelScheduleView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedQuantity) + float64(parsedBatchSize), nil
}

// FunnelScheduleReport totals of funnel schedules by title.
type FunnelScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelScheduleReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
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

func BuildFunnelScheduleReport(title string, items []*FunnelSchedule, clockValue clock.Clock) *FunnelScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &FunnelScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FunnelScheduleService moves funnel schedules through their life cycle and keeps a journal of what it did.
type FunnelScheduleService struct {
	Store     FunnelScheduleStore
	Validator *FunnelScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelScheduleEngine
}

func (f *FunnelScheduleService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelScheduleService) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel schedule %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelScheduleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FunnelScheduleService) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel schedule %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelScheduleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FunnelScheduleService) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel schedule %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelScheduleService) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewFunnelScheduleService(store FunnelScheduleStore, clockValue clock.Clock) *FunnelScheduleService {
	return &FunnelScheduleService{
		Store:     store,
		Validator: DefaultFunnelScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelScheduleEngine(),
	}
}

// ProbeFunnelSchedule runs the default retry policy against a probe that succeeds late.
func ProbeFunnelSchedule() int {
	policy := retry.DefaultPolicy("funnel-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FunnelScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeFunnelScheduleCode puts a funnel schedule code in its canonical FS- form.
func NormalizeFunnelScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFunnelScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
