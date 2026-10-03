package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingBasketEstimateStatus where a rolling basket estimate is in its life cycle.
type RollingBasketEstimateStatus string

const (
	RollingBasketEstimateStatusDraft     RollingBasketEstimateStatus = "draft"
	RollingBasketEstimateStatusPending   RollingBasketEstimateStatus = "pending"
	RollingBasketEstimateStatusActive    RollingBasketEstimateStatus = "active"
	RollingBasketEstimateStatusSuspended RollingBasketEstimateStatus = "suspended"
	RollingBasketEstimateStatusClosed    RollingBasketEstimateStatus = "closed"
)

// RollingBasketEstimate is one rolling basket estimate, with what the planners need to act on it.
type RollingBasketEstimate struct {
	Code      string
	Label     string
	Active    bool
	Segment   string
	UpdatedAt int
	Approved  bool
	Status    RollingBasketEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingBasketEstimate) IsTerminal() bool {
	switch r.Status {
	case RollingBasketEstimateStatusClosed:
		return true
	}
	return false
}

func (r *RollingBasketEstimate) CanMoveTo(next RollingBasketEstimateStatus) bool {
	switch r.Status {
	case RollingBasketEstimateStatusDraft:
		return next == RollingBasketEstimateStatusPending || next == RollingBasketEstimateStatusActive
	case RollingBasketEstimateStatusPending:
		switch next {
		case RollingBasketEstimateStatusActive, RollingBasketEstimateStatusClosed:
			return true
		}
		return false
	case RollingBasketEstimateStatusActive:
		switch next {
		case RollingBasketEstimateStatusSuspended, RollingBasketEstimateStatusClosed:
			return true
		}
		return false
	case RollingBasketEstimateStatusSuspended:
		return next == RollingBasketEstimateStatusClosed
	}
	return false
}

func (r *RollingBasketEstimate) MoveTo(next RollingBasketEstimateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling basket estimate %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RollingBasketEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rolling basket estimate", r.Code)
}

func (r *RollingBasketEstimate) MeasuredValue() float64 {
	return float64(r.UpdatedAt)
}

func (r *RollingBasketEstimate) Copy() *RollingBasketEstimate {
	return &RollingBasketEstimate{
		Code:      r.Code,
		Label:     r.Label,
		Active:    r.Active,
		Segment:   r.Segment,
		UpdatedAt: r.UpdatedAt,
		Approved:  r.Approved,
		Status:    r.Status,
	}
}

func (r *RollingBasketEstimate) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRollingBasketEstimate starts a rolling basket estimate in status draft.
func NewRollingBasketEstimate(code string, label string) *RollingBasketEstimate {
	return &RollingBasketEstimate{
		Code:      code,
		Label:     label,
		Active:    false,
		Segment:   "",
		UpdatedAt: 0,
		Approved:  false,
		Status:    RollingBasketEstimateStatusDraft,
	}
}

// RollingBasketEstimateRule is a rule a rolling basket estimate must pass. Check returns its problems, or
// none.
type RollingBasketEstimateRule interface {
	Check(item *RollingBasketEstimate) []string
}

type RollingBasketEstimateLabelLengthRule struct {
	MaxLength int
}

var _ RollingBasketEstimateRule = (*RollingBasketEstimateLabelLengthRule)(nil)

func (r *RollingBasketEstimateLabelLengthRule) Check(item *RollingBasketEstimate) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingBasketEstimateRequiredSegmentRule struct {
	Message string
}

var _ RollingBasketEstimateRule = (*RollingBasketEstimateRequiredSegmentRule)(nil)

func (r *RollingBasketEstimateRequiredSegmentRule) Check(item *RollingBasketEstimate) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingBasketEstimateSegmentLengthRule struct {
	MaxLength int
}

var _ RollingBasketEstimateRule = (*RollingBasketEstimateSegmentLengthRule)(nil)

func (r *RollingBasketEstimateSegmentLengthRule) Check(item *RollingBasketEstimate) []string {
	size := len(item.Segment)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingBasketEstimateCodePrefixRule struct {
	Prefix string
}

var _ RollingBasketEstimateRule = (*RollingBasketEstimateCodePrefixRule)(nil)

func (r *RollingBasketEstimateCodePrefixRule) Check(item *RollingBasketEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingBasketEstimateUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RollingBasketEstimateRule = (*RollingBasketEstimateUpdatedAtRangeRule)(nil)

func (r *RollingBasketEstimateUpdatedAtRangeRule) Check(item *RollingBasketEstimate) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

// RollingBasketEstimateValidator runs every rule of a rolling basket estimate.
type RollingBasketEstimateValidator struct {
	Rules []RollingBasketEstimateRule
}

func (r *RollingBasketEstimateValidator) Validate(item *RollingBasketEstimate) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingBasketEstimateValidator) RequireValid(item *RollingBasketEstimate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingBasketEstimateValidator) ValidateAll(items []*RollingBasketEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingBasketEstimateValidator() *RollingBasketEstimateValidator {
	return &RollingBasketEstimateValidator{
		Rules: []RollingBasketEstimateRule{
			&RollingBasketEstimateLabelLengthRule{MaxLength: 16},
			&RollingBasketEstimateRequiredSegmentRule{Message: "rolling basket estimate needs an entry"},
			&RollingBasketEstimateSegmentLengthRule{MaxLength: 32},
			&RollingBasketEstimateCodePrefixRule{Prefix: "OPS"},
			&RollingBasketEstimateUpdatedAtRangeRule{Min: 255, Max: 1000},
		},
	}
}

// RollingBasketEstimateStore keeps rolling basket estimates by code.
type RollingBasketEstimateStore interface {
	Find(code string) (*RollingBasketEstimate, bool)
	Save(item *RollingBasketEstimate)
	Remove(code string) bool
	List() []*RollingBasketEstimate
}

// MemoryRollingBasketEstimateStore keeps records in memory, in the order they were first saved.
type MemoryRollingBasketEstimateStore struct {
	Items map[string]*RollingBasketEstimate
	Order []string
}

var _ RollingBasketEstimateStore = (*MemoryRollingBasketEstimateStore)(nil)

func (m *MemoryRollingBasketEstimateStore) Find(code string) (*RollingBasketEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingBasketEstimateStore) Save(item *RollingBasketEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingBasketEstimateStore) Remove(code string) bool {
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

func (m *MemoryRollingBasketEstimateStore) List() []*RollingBasketEstimate {
	out := []*RollingBasketEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingBasketEstimateStore() RollingBasketEstimateStore {
	return &MemoryRollingBasketEstimateStore{Items: map[string]*RollingBasketEstimate{}, Order: []string{}}
}

// CachedRollingBasketEstimateStore serves reads from a short-lived cache in front of another store.
type CachedRollingBasketEstimateStore struct {
	Inner  RollingBasketEstimateStore
	Cache  *cache.TTLCache[*RollingBasketEstimate]
	Hits   int
	Misses int
}

var _ RollingBasketEstimateStore = (*CachedRollingBasketEstimateStore)(nil)

func (c *CachedRollingBasketEstimateStore) Find(code string) (*RollingBasketEstimate, bool) {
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

func (c *CachedRollingBasketEstimateStore) Save(item *RollingBasketEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingBasketEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingBasketEstimateStore) List() []*RollingBasketEstimate {
	return c.Inner.List()
}

func NewCachedRollingBasketEstimateStore(inner RollingBasketEstimateStore, ttl int, clockValue clock.Clock) RollingBasketEstimateStore {
	return &CachedRollingBasketEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingBasketEstimate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingBasketEstimateQuery selects rolling basket estimates. Empty fields match all.
type RollingBasketEstimateQuery struct {
	Segment      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (r *RollingBasketEstimateQuery) Matches(item *RollingBasketEstimate) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.UpdatedAt < r.MinUpdatedAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingBasketEstimateQuery) Apply(items []*RollingBasketEstimate) []*RollingBasketEstimate {
	matched := collections.Filter(items, func(candidate *RollingBasketEstimate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingBasketEstimates(store RollingBasketEstimateStore, query *RollingBasketEstimateQuery) []*RollingBasketEstimate {
	return query.Apply(store.List())
}

// RollingBasketEstimateModifier is one step of the rolling basket estimate calculation.
type RollingBasketEstimateModifier interface {
	Describe() string
	Adjust(item *RollingBasketEstimate, value float64) float64
}

type FlaggedRollingBasketEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingBasketEstimateModifier = (*FlaggedRollingBasketEstimateAdjuster)(nil)

func (f *FlaggedRollingBasketEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingBasketEstimateAdjuster) Adjust(item *RollingBasketEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredRollingBasketEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingBasketEstimateModifier = (*TieredRollingBasketEstimateAdjuster)(nil)

func (trbea *TieredRollingBasketEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trbea.Bounds))
}

func (trbea *TieredRollingBasketEstimateAdjuster) Adjust(item *RollingBasketEstimate, value float64) float64 {
	for index := range len(trbea.Bounds) {
		if value <= trbea.Bounds[index] && index < len(trbea.Rates) {
			return value * trbea.Rates[index]
		}
	}
	return value
}

type SegmentRollingBasketEstimateAdjuster struct {
	Factors map[string]float64
}

var _ RollingBasketEstimateModifier = (*SegmentRollingBasketEstimateAdjuster)(nil)

func (s *SegmentRollingBasketEstimateAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentRollingBasketEstimateAdjuster) Adjust(item *RollingBasketEstimate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingRollingBasketEstimateAdjuster struct {
	Step float64
}

var _ RollingBasketEstimateModifier = (*RoundingRollingBasketEstimateAdjuster)(nil)

func (r *RoundingRollingBasketEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingBasketEstimateAdjuster) Adjust(item *RollingBasketEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRollingBasketEstimateAdjuster struct {
	Cap float64
}

var _ RollingBasketEstimateModifier = (*CapRollingBasketEstimateAdjuster)(nil)

func (c *CapRollingBasketEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingBasketEstimateAdjuster) Adjust(item *RollingBasketEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRollingBasketEstimateAdjuster struct {
	Percent float64
}

var _ RollingBasketEstimateModifier = (*PercentRollingBasketEstimateAdjuster)(nil)

func (p *PercentRollingBasketEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingBasketEstimateAdjuster) Adjust(item *RollingBasketEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RollingBasketEstimateEngine runs the rolling basket estimate steps in order and keeps a trace of each.
type RollingBasketEstimateEngine struct {
	Steps   []RollingBasketEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingBasketEstimateEngine) Evaluate(item *RollingBasketEstimate) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingBasketEstimateEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingBasketEstimateEngine) EvaluateAll(items []*RollingBasketEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRollingBasketEstimateEngine(flagsValue *flags.Registry) *RollingBasketEstimateEngine {
	return &RollingBasketEstimateEngine{
		Steps: []RollingBasketEstimateModifier{
			&FlaggedRollingBasketEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-basket-estimate-batched",
				Percent: 9.8,
			},
			&TieredRollingBasketEstimateAdjuster{Bounds: []float64{5585.0, 8218.0}, Rates: []float64{1.1, 0.89}},
			&SegmentRollingBasketEstimateAdjuster{Factors: map[string]float64{"retail": 1.14}},
			&RoundingRollingBasketEstimateAdjuster{Step: 0.1},
			&CapRollingBasketEstimateAdjuster{Cap: 1590.0},
			&PercentRollingBasketEstimateAdjuster{Percent: -6.5},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 56918.5,
	}
}

// RollingBasketEstimateView how screens and exports show a rolling basket estimate.
type RollingBasketEstimateView struct {
	CodeText    string
	Label       string
	ActiveText  string
	Segment     string
	UpdatedAt   string
	Approved    string
	StatusLabel string
}

func ToRollingBasketEstimateView(item *RollingBasketEstimate) *RollingBasketEstimateView {
	return &RollingBasketEstimateView{
		CodeText:    item.Code,
		Label:       text.Truncate(item.Label, 40),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		Segment:     text.Truncate(item.Segment, 40),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Approved:    fmt.Sprintf("%v", item.Approved),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingBasketEstimateViews(items []*RollingBasketEstimate) []*RollingBasketEstimateView {
	views := []*RollingBasketEstimateView{}
	for _, item := range items {
		views = append(views, ToRollingBasketEstimateView(item))
	}
	return views
}

func SumRollingBasketEstimateView(view *RollingBasketEstimateView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedUpdatedAt), nil
}

// RollingBasketEstimateReport totals of rolling basket estimates by segment.
type RollingBasketEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingBasketEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingBasketEstimateReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"segment", "count", "total", "share"})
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

func BuildRollingBasketEstimateReport(title string, items []*RollingBasketEstimate, clockValue clock.Clock) *RollingBasketEstimateReport {
	groups := collections.GroupBy(items, func(entry *RollingBasketEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingBasketEstimate) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingBasketEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingBasketEstimateCoordinator moves rolling basket estimates through their life cycle and keeps a
// journal of what it did.
type RollingBasketEstimateCoordinator struct {
	Store     RollingBasketEstimateStore
	Validator *RollingBasketEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingBasketEstimateEngine
}

func (r *RollingBasketEstimateCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingBasketEstimateCoordinator) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling basket estimate %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingBasketEstimateStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RollingBasketEstimateCoordinator) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling basket estimate %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingBasketEstimateStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RollingBasketEstimateCoordinator) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling basket estimate %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingBasketEstimateCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewRollingBasketEstimateCoordinator(store RollingBasketEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *RollingBasketEstimateCoordinator {
	return &RollingBasketEstimateCoordinator{
		Store:     store,
		Validator: DefaultRollingBasketEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingBasketEstimateEngine(flagsValue),
	}
}

// NormalizeRollingBasketEstimateCode puts a rolling basket estimate code in its canonical RBE- form.
func NormalizeRollingBasketEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RBE-") {
		return clean
	}
	return fmt.Sprintf("RBE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRollingBasketEstimate names the band a rolling basket estimate score falls in.
func ClassifyRollingBasketEstimate(score float64) string {
	if score < 11.5 {
		return "elevated"
	}
	if score < 31.2 {
		return "watch"
	}
	if score < 81.4 {
		return "low"
	}
	return "ok"
}

func MergeRollingBasketEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingBasketEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
