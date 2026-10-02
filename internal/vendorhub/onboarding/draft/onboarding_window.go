package draft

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

// OnboardingWindowStatus where a onboarding window is in its life cycle.
type OnboardingWindowStatus string

const (
	OnboardingWindowStatusProposed  OnboardingWindowStatus = "proposed"
	OnboardingWindowStatusApproved  OnboardingWindowStatus = "approved"
	OnboardingWindowStatusRejected  OnboardingWindowStatus = "rejected"
	OnboardingWindowStatusWithdrawn OnboardingWindowStatus = "withdrawn"
)

// OnboardingWindow is a onboarding window. Its code is unique within a tenant.
type OnboardingWindow struct {
	Code      string
	Name      string
	Phone     string
	Threshold float64
	Label     string
	Capacity  int
	Brand     string
	UpdatedAt int
	Status    OnboardingWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingWindow) IsTerminal() bool {
	switch o.Status {
	case OnboardingWindowStatusWithdrawn:
		return true
	}
	return false
}

func (o *OnboardingWindow) CanMoveTo(next OnboardingWindowStatus) bool {
	switch o.Status {
	case OnboardingWindowStatusProposed:
		switch next {
		case OnboardingWindowStatusApproved, OnboardingWindowStatusWithdrawn:
			return true
		}
		return false
	case OnboardingWindowStatusApproved:
		return next == OnboardingWindowStatusRejected || next == OnboardingWindowStatusWithdrawn
	case OnboardingWindowStatusRejected:
		switch next {
		case OnboardingWindowStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingWindow) MoveTo(next OnboardingWindowStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding window %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Name)
}

func (o *OnboardingWindow) WeightedLoad() float64 {
	return math.Round(o.Threshold*float64(o.Capacity)*100) / 100
}

func (o *OnboardingWindow) Copy() *OnboardingWindow {
	return &OnboardingWindow{
		Code:      o.Code,
		Name:      o.Name,
		Phone:     o.Phone,
		Threshold: o.Threshold,
		Label:     o.Label,
		Capacity:  o.Capacity,
		Brand:     o.Brand,
		UpdatedAt: o.UpdatedAt,
		Status:    o.Status,
	}
}

func (o *OnboardingWindow) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOnboardingWindow starts a onboarding window in status proposed.
func NewOnboardingWindow(code string, name string) *OnboardingWindow {
	return &OnboardingWindow{
		Code:      code,
		Name:      name,
		Phone:     "",
		Threshold: 0.0,
		Label:     "",
		Capacity:  0,
		Brand:     "",
		UpdatedAt: 0,
		Status:    OnboardingWindowStatusProposed,
	}
}

// OnboardingWindowRule is a rule a onboarding window must pass. Check returns its problems, or none.
type OnboardingWindowRule interface {
	Check(item *OnboardingWindow) []string
}

type OnboardingWindowThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingWindowRule = (*OnboardingWindowThresholdRangeRule)(nil)

func (o *OnboardingWindowThresholdRangeRule) Check(item *OnboardingWindow) []string {
	value := item.Threshold
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingWindowUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ OnboardingWindowRule = (*OnboardingWindowUpdatedAtRangeRule)(nil)

func (o *OnboardingWindowUpdatedAtRangeRule) Check(item *OnboardingWindow) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingWindowCapacityRangeRule struct {
	Min int
	Max int
}

var _ OnboardingWindowRule = (*OnboardingWindowCapacityRangeRule)(nil)

func (o *OnboardingWindowCapacityRangeRule) Check(item *OnboardingWindow) []string {
	value := item.Capacity
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OnboardingWindowValidator runs every rule of a onboarding window.
type OnboardingWindowValidator struct {
	Rules []OnboardingWindowRule
}

func (o *OnboardingWindowValidator) Validate(item *OnboardingWindow) []string {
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

func (o *OnboardingWindowValidator) RequireValid(item *OnboardingWindow) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingWindowValidator) ValidateAll(items []*OnboardingWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingWindowValidator() *OnboardingWindowValidator {
	return &OnboardingWindowValidator{
		Rules: []OnboardingWindowRule{
			&OnboardingWindowThresholdRangeRule{Min: 2.3, Max: 4916.5},
			&OnboardingWindowUpdatedAtRangeRule{Min: 3600, Max: 86400},
			&OnboardingWindowCapacityRangeRule{Min: 16, Max: 86400},
		},
	}
}

// OnboardingWindowStore keeps onboarding windows by code.
type OnboardingWindowStore interface {
	Find(code string) (*OnboardingWindow, bool)
	Save(item *OnboardingWindow)
	Remove(code string) bool
	List() []*OnboardingWindow
}

// MemoryOnboardingWindowStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingWindowStore struct {
	Items map[string]*OnboardingWindow
	Order []string
}

var _ OnboardingWindowStore = (*MemoryOnboardingWindowStore)(nil)

func (m *MemoryOnboardingWindowStore) Find(code string) (*OnboardingWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingWindowStore) Save(item *OnboardingWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingWindowStore) Remove(code string) bool {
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

func (m *MemoryOnboardingWindowStore) List() []*OnboardingWindow {
	out := []*OnboardingWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingWindowStore() OnboardingWindowStore {
	return &MemoryOnboardingWindowStore{Items: map[string]*OnboardingWindow{}, Order: []string{}}
}

// CachedOnboardingWindowStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingWindowStore struct {
	Inner  OnboardingWindowStore
	Cache  *cache.TTLCache[*OnboardingWindow]
	Hits   int
	Misses int
}

var _ OnboardingWindowStore = (*CachedOnboardingWindowStore)(nil)

func (c *CachedOnboardingWindowStore) Find(code string) (*OnboardingWindow, bool) {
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

func (c *CachedOnboardingWindowStore) Save(item *OnboardingWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingWindowStore) List() []*OnboardingWindow {
	return c.Inner.List()
}

func NewCachedOnboardingWindowStore(inner OnboardingWindowStore, ttl int, clockValue clock.Clock) OnboardingWindowStore {
	return &CachedOnboardingWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingWindowQuery selects onboarding windows. Empty fields match all.
type OnboardingWindowQuery struct {
	Name         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (o *OnboardingWindowQuery) Matches(item *OnboardingWindow) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.Threshold < o.MinThreshold {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingWindowQuery) Apply(items []*OnboardingWindow) []*OnboardingWindow {
	matched := collections.Filter(items, func(candidate *OnboardingWindow) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingWindows(store OnboardingWindowStore, query *OnboardingWindowQuery) []*OnboardingWindow {
	return query.Apply(store.List())
}

// OnboardingWindowModifier is one step of the onboarding window calculation.
type OnboardingWindowModifier interface {
	Describe() string
	Adjust(item *OnboardingWindow, value float64) float64
}

type RoundingOnboardingWindowAdjuster struct {
	Step float64
}

var _ OnboardingWindowModifier = (*RoundingOnboardingWindowAdjuster)(nil)

func (r *RoundingOnboardingWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingWindowAdjuster) Adjust(item *OnboardingWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapOnboardingWindowAdjuster struct {
	Cap float64
}

var _ OnboardingWindowModifier = (*CapOnboardingWindowAdjuster)(nil)

func (c *CapOnboardingWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingWindowAdjuster) Adjust(item *OnboardingWindow, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumOnboardingWindowAdjuster struct {
	Minimum float64
}

var _ OnboardingWindowModifier = (*MinimumOnboardingWindowAdjuster)(nil)

func (m *MinimumOnboardingWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingWindowAdjuster) Adjust(item *OnboardingWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OnboardingWindowCapacityOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingWindowModifier = (*OnboardingWindowCapacityOffsetAdjuster)(nil)

func (o *OnboardingWindowCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", o.Weight)
}

func (o *OnboardingWindowCapacityOffsetAdjuster) Adjust(item *OnboardingWindow, value float64) float64 {
	return value + float64(item.Capacity)*o.Weight
}

type NameOnboardingWindowAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingWindowModifier = (*NameOnboardingWindowAdjuster)(nil)

func (n *NameOnboardingWindowAdjuster) Describe() string {
	return "by name"
}

func (n *NameOnboardingWindowAdjuster) Adjust(item *OnboardingWindow, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OnboardingWindowEngine runs the onboarding window steps in order and keeps a trace of each.
type OnboardingWindowEngine struct {
	Steps   []OnboardingWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingWindowEngine) Run(item *OnboardingWindow) float64 {
	current := item.WeightedLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingWindowEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingWindowEngine) EvaluateAll(items []*OnboardingWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOnboardingWindowEngine() *OnboardingWindowEngine {
	return &OnboardingWindowEngine{
		Steps: []OnboardingWindowModifier{
			&RoundingOnboardingWindowAdjuster{Step: 0.25},
			&CapOnboardingWindowAdjuster{Cap: 21056.0},
			&MinimumOnboardingWindowAdjuster{Minimum: 27.7},
			&OnboardingWindowCapacityOffsetAdjuster{Weight: 1.11},
			&NameOnboardingWindowAdjuster{Factors: map[string]float64{"west": 0.92, "central": 1.32}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 64855.2,
	}
}

// OnboardingWindowView how screens and exports show a onboarding window.
type OnboardingWindowView struct {
	CodeText      string
	Name          string
	Phone         string
	ThresholdText string
	LabelText     string
	Capacity      string
	Brand         string
	UpdatedAt     string
	StatusLabel   string
}

func ToOnboardingWindowView(item *OnboardingWindow) *OnboardingWindowView {
	return &OnboardingWindowView{
		CodeText:      item.Code,
		Name:          item.Name,
		Phone:         item.Phone,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		LabelText:     item.Label,
		Capacity:      strconv.Itoa(item.Capacity),
		Brand:         item.Brand,
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingWindowViews(items []*OnboardingWindow) []*OnboardingWindowView {
	views := []*OnboardingWindowView{}
	for _, item := range items {
		views = append(views, ToOnboardingWindowView(item))
	}
	return views
}

func SumOnboardingWindowView(view *OnboardingWindowView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedThreshold + float64(parsedCapacity) + float64(parsedUpdatedAt), nil
}

// OnboardingWindowReport totals of onboarding windows by name.
type OnboardingWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingWindowReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"name", "count", "total", "share"})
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

func BuildOnboardingWindowReport(title string, items []*OnboardingWindow, clockValue clock.Clock) *OnboardingWindowReport {
	groups := collections.GroupBy(items, func(entry *OnboardingWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingWindow) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OnboardingWindowDesk moves onboarding windows through their life cycle and keeps a journal of what it did.
type OnboardingWindowDesk struct {
	Store     OnboardingWindowStore
	Validator *OnboardingWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingWindowEngine
}

func (o *OnboardingWindowDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingWindowDesk) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding window %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingWindowStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (o *OnboardingWindowDesk) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding window %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingWindowStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (o *OnboardingWindowDesk) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding window %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingWindowDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewOnboardingWindowDesk(store OnboardingWindowStore, clockValue clock.Clock) *OnboardingWindowDesk {
	return &OnboardingWindowDesk{
		Store:     store,
		Validator: DefaultOnboardingWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingWindowEngine(),
	}
}

func OnboardingWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func OnboardingWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeOnboardingWindow runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingWindow() int {
	policy := retry.DefaultPolicy("onboarding-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
