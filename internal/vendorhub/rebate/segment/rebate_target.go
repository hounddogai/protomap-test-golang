package segment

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

// RebateTargetStatus where a rebate target is in its life cycle.
type RebateTargetStatus string

const (
	RebateTargetStatusProposed  RebateTargetStatus = "proposed"
	RebateTargetStatusApproved  RebateTargetStatus = "approved"
	RebateTargetStatusRejected  RebateTargetStatus = "rejected"
	RebateTargetStatusWithdrawn RebateTargetStatus = "withdrawn"
)

// RebateTarget is one rebate target, with what the planners need to act on it.
type RebateTarget struct {
	Code        string
	Label       string
	OwnerID     string
	MarginRate  float64
	WindowDays  int
	FloorValue  float64
	ExternalRef string
	Brand       string
	Cost        float64
	Summary     string
	Locale      string
	Status      RebateTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateTarget) IsTerminal() bool {
	switch r.Status {
	case RebateTargetStatusWithdrawn:
		return true
	}
	return false
}

func (r *RebateTarget) CanMoveTo(next RebateTargetStatus) bool {
	switch r.Status {
	case RebateTargetStatusProposed:
		return next == RebateTargetStatusRejected || next == RebateTargetStatusWithdrawn
	case RebateTargetStatusApproved:
		return next == RebateTargetStatusRejected || next == RebateTargetStatusWithdrawn
	case RebateTargetStatusRejected:
		switch next {
		case RebateTargetStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RebateTarget) MoveTo(next RebateTargetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate target %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateTarget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RebateTarget) ProjectedTotal() float64 {
	return math.Round((r.MarginRate-r.Cost)*100) / 100
}

func (r *RebateTarget) Copy() *RebateTarget {
	return &RebateTarget{
		Code:        r.Code,
		Label:       r.Label,
		OwnerID:     r.OwnerID,
		MarginRate:  r.MarginRate,
		WindowDays:  r.WindowDays,
		FloorValue:  r.FloorValue,
		ExternalRef: r.ExternalRef,
		Brand:       r.Brand,
		Cost:        r.Cost,
		Summary:     r.Summary,
		Locale:      r.Locale,
		Status:      r.Status,
	}
}

func (r *RebateTarget) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRebateTarget starts a rebate target in status proposed.
func NewRebateTarget(code string, label string) *RebateTarget {
	return &RebateTarget{
		Code:        code,
		Label:       label,
		OwnerID:     "",
		MarginRate:  0.0,
		WindowDays:  0,
		FloorValue:  0.0,
		ExternalRef: "",
		Brand:       "",
		Cost:        0.0,
		Summary:     "",
		Locale:      "",
		Status:      RebateTargetStatusProposed,
	}
}

// RebateTargetRule is a rule a rebate target must pass. Check returns its problems, or none.
type RebateTargetRule interface {
	Check(item *RebateTarget) []string
}

type RebateTargetRequiredExternalRefRule struct {
	Message string
}

var _ RebateTargetRule = (*RebateTargetRequiredExternalRefRule)(nil)

func (r *RebateTargetRequiredExternalRefRule) Check(item *RebateTarget) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateTargetOwnerIDLengthRule struct {
	MaxLength int
}

var _ RebateTargetRule = (*RebateTargetOwnerIDLengthRule)(nil)

func (r *RebateTargetOwnerIDLengthRule) Check(item *RebateTarget) []string {
	size := len(item.OwnerID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateTargetRequiredCodeRule struct {
	Message string
}

var _ RebateTargetRule = (*RebateTargetRequiredCodeRule)(nil)

func (r *RebateTargetRequiredCodeRule) Check(item *RebateTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateTargetFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ RebateTargetRule = (*RebateTargetFloorValueRangeRule)(nil)

func (r *RebateTargetFloorValueRangeRule) Check(item *RebateTarget) []string {
	value := item.FloorValue
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, r.Max))
	}
	return problems
}

type RebateTargetRequiredOwnerIDRule struct {
	Message string
}

var _ RebateTargetRule = (*RebateTargetRequiredOwnerIDRule)(nil)

func (r *RebateTargetRequiredOwnerIDRule) Check(item *RebateTarget) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateTargetCodePrefixRule struct {
	Prefix string
}

var _ RebateTargetRule = (*RebateTargetCodePrefixRule)(nil)

func (r *RebateTargetCodePrefixRule) Check(item *RebateTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RebateTargetValidator runs every rule of a rebate target.
type RebateTargetValidator struct {
	Rules []RebateTargetRule
}

func (r *RebateTargetValidator) Validate(item *RebateTarget) []string {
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

func (r *RebateTargetValidator) RequireValid(item *RebateTarget) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateTargetValidator) ValidateAll(items []*RebateTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateTargetValidator() *RebateTargetValidator {
	return &RebateTargetValidator{
		Rules: []RebateTargetRule{
			&RebateTargetRequiredExternalRefRule{Message: "rebate target needs this field"},
			&RebateTargetOwnerIDLengthRule{MaxLength: 64},
			&RebateTargetRequiredCodeRule{Message: "rebate target needs this field"},
			&RebateTargetFloorValueRangeRule{Min: 4.5, Max: 1540.1},
			&RebateTargetRequiredOwnerIDRule{Message: "rebate target needs an entry"},
			&RebateTargetCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// RebateTargetStore keeps rebate targets by code.
type RebateTargetStore interface {
	Find(code string) (*RebateTarget, bool)
	Save(item *RebateTarget)
	Remove(code string) bool
	List() []*RebateTarget
}

// MemoryRebateTargetStore keeps records in memory, in the order they were first saved.
type MemoryRebateTargetStore struct {
	Items map[string]*RebateTarget
	Order []string
}

var _ RebateTargetStore = (*MemoryRebateTargetStore)(nil)

func (m *MemoryRebateTargetStore) Find(code string) (*RebateTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateTargetStore) Save(item *RebateTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateTargetStore) Remove(code string) bool {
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

func (m *MemoryRebateTargetStore) List() []*RebateTarget {
	out := []*RebateTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateTargetStore() RebateTargetStore {
	return &MemoryRebateTargetStore{Items: map[string]*RebateTarget{}, Order: []string{}}
}

// CachedRebateTargetStore serves reads from a short-lived cache in front of another store.
type CachedRebateTargetStore struct {
	Inner  RebateTargetStore
	Cache  *cache.TTLCache[*RebateTarget]
	Hits   int
	Misses int
}

var _ RebateTargetStore = (*CachedRebateTargetStore)(nil)

func (c *CachedRebateTargetStore) Find(code string) (*RebateTarget, bool) {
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

func (c *CachedRebateTargetStore) Save(item *RebateTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateTargetStore) List() []*RebateTarget {
	return c.Inner.List()
}

func NewCachedRebateTargetStore(inner RebateTargetStore, ttl int, clockValue clock.Clock) RebateTargetStore {
	return &CachedRebateTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateTargetQuery selects rebate targets. Empty fields match all.
type RebateTargetQuery struct {
	Locale        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *RebateTargetQuery) Matches(item *RebateTarget) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateTargetQuery) Apply(items []*RebateTarget) []*RebateTarget {
	matched := collections.Filter(items, func(candidate *RebateTarget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateTargets(store RebateTargetStore, query *RebateTargetQuery) []*RebateTarget {
	return query.Apply(store.List())
}

// RebateTargetFactor is one step of the rebate target calculation.
type RebateTargetFactor interface {
	Describe() string
	Adjust(item *RebateTarget, value float64) float64
}

type RebateTargetWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ RebateTargetFactor = (*RebateTargetWindowDaysOffsetAdjuster)(nil)

func (r *RebateTargetWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", r.Weight)
}

func (r *RebateTargetWindowDaysOffsetAdjuster) Adjust(item *RebateTarget, value float64) float64 {
	return value + float64(item.WindowDays)*r.Weight
}

type PercentRebateTargetAdjuster struct {
	Percent float64
}

var _ RebateTargetFactor = (*PercentRebateTargetAdjuster)(nil)

func (p *PercentRebateTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateTargetAdjuster) Adjust(item *RebateTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRebateTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateTargetFactor = (*FlaggedRebateTargetAdjuster)(nil)

func (f *FlaggedRebateTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateTargetAdjuster) Adjust(item *RebateTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RebateTargetEngine runs the rebate target steps in order and keeps a trace of each.
type RebateTargetEngine struct {
	Steps   []RebateTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateTargetEngine) Evaluate(item *RebateTarget) float64 {
	current := item.ProjectedTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateTargetEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateTargetEngine) EvaluateAll(items []*RebateTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateTargetEngine(flagsValue *flags.Registry) *RebateTargetEngine {
	return &RebateTargetEngine{
		Steps: []RebateTargetFactor{
			&RebateTargetWindowDaysOffsetAdjuster{Weight: 1.08},
			&PercentRebateTargetAdjuster{Percent: -17.7},
			&FlaggedRebateTargetAdjuster{Flags: flagsValue, Flag: "rebate-target-adaptive", Percent: -1.4},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 91763.6,
	}
}

// RebateTargetView how screens and exports show a rebate target.
type RebateTargetView struct {
	Code           string
	Label          string
	OwnerID        string
	MarginRate     string
	WindowDays     string
	FloorValueText string
	ExternalRef    string
	BrandText      string
	Cost           string
	Summary        string
	Locale         string
	StatusLabel    string
}

func ToRebateTargetView(item *RebateTarget) *RebateTargetView {
	return &RebateTargetView{
		Code:           item.Code,
		Label:          item.Label,
		OwnerID:        text.Truncate(item.OwnerID, 120),
		MarginRate:     strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		WindowDays:     strconv.Itoa(item.WindowDays),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ExternalRef:    item.ExternalRef,
		BrandText:      item.Brand,
		Cost:           strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Summary:        text.Truncate(item.Summary, 80),
		Locale:         text.Truncate(item.Locale, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRebateTargetViews(items []*RebateTarget) []*RebateTargetView {
	views := []*RebateTargetView{}
	for _, item := range items {
		views = append(views, ToRebateTargetView(item))
	}
	return views
}

func SumRebateTargetView(view *RebateTargetView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedMarginRate + float64(parsedWindowDays) + parsedFloorValue, nil
}

// RebateTargetReport totals of rebate targets by locale.
type RebateTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateTargetReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"locale", "count", "total", "share"})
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

func BuildRebateTargetReport(title string, items []*RebateTarget, clockValue clock.Clock) *RebateTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &RebateTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateTargetCoordinator moves rebate targets through their life cycle and keeps a journal of what it did.
type RebateTargetCoordinator struct {
	Store     RebateTargetStore
	Validator *RebateTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateTargetEngine
}

func (r *RebateTargetCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateTargetCoordinator) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate target %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateTargetStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RebateTargetCoordinator) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate target %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateTargetStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RebateTargetCoordinator) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate target %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateTargetCoordinator) ReviewStale(cutoff int) int {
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

func NewRebateTargetCoordinator(store RebateTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateTargetCoordinator {
	return &RebateTargetCoordinator{
		Store:     store,
		Validator: DefaultRebateTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateTargetEngine(flagsValue),
	}
}

func RebateTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MergeRebateTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// RebateTargetBudgetFit counts how many amounts fit in a budget of 71494.0, in order.
func RebateTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71494.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeRebateTargetCode puts a rebate target code in its canonical RT- form.
func NormalizeRebateTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RT-") {
		return clean
	}
	return fmt.Sprintf("RT-%v", strings.ReplaceAll(clean, " ", "-"))
}
