package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingAssignmentStatus where a listing assignment is in its life cycle.
type ListingAssignmentStatus string

const (
	ListingAssignmentStatusIdle     ListingAssignmentStatus = "idle"
	ListingAssignmentStatusWarming  ListingAssignmentStatus = "warming"
	ListingAssignmentStatusReady    ListingAssignmentStatus = "ready"
	ListingAssignmentStatusDraining ListingAssignmentStatus = "draining"
	ListingAssignmentStatusStopped  ListingAssignmentStatus = "stopped"
)

// ListingAssignment is one listing assignment, with what the planners need to act on it.
type ListingAssignment struct {
	Code         string
	Label        string
	Unit         string
	Aisle        string
	Approved     bool
	Source       string
	DiscountRate float64
	Status       ListingAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingAssignment) IsTerminal() bool {
	switch l.Status {
	case ListingAssignmentStatusStopped:
		return true
	}
	return false
}

func (l *ListingAssignment) CanMoveTo(next ListingAssignmentStatus) bool {
	switch l.Status {
	case ListingAssignmentStatusIdle:
		switch next {
		case ListingAssignmentStatusDraining, ListingAssignmentStatusStopped:
			return true
		}
		return false
	case ListingAssignmentStatusWarming:
		return next == ListingAssignmentStatusReady || next == ListingAssignmentStatusDraining
	case ListingAssignmentStatusReady:
		return next == ListingAssignmentStatusDraining || next == ListingAssignmentStatusStopped
	case ListingAssignmentStatusDraining:
		switch next {
		case ListingAssignmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *ListingAssignment) MoveTo(next ListingAssignmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing assignment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *ListingAssignment) MeasuredValue() float64 {
	return l.DiscountRate
}

func (l *ListingAssignment) Copy() *ListingAssignment {
	return &ListingAssignment{
		Code:         l.Code,
		Label:        l.Label,
		Unit:         l.Unit,
		Aisle:        l.Aisle,
		Approved:     l.Approved,
		Source:       l.Source,
		DiscountRate: l.DiscountRate,
		Status:       l.Status,
	}
}

func (l *ListingAssignment) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewListingAssignment starts a listing assignment in status idle.
func NewListingAssignment(code string, label string) *ListingAssignment {
	return &ListingAssignment{
		Code:         code,
		Label:        label,
		Unit:         "",
		Aisle:        "",
		Approved:     false,
		Source:       "",
		DiscountRate: 0.0,
		Status:       ListingAssignmentStatusIdle,
	}
}

// ListingAssignmentRule is a rule a listing assignment must pass. Check returns its problems, or none.
type ListingAssignmentRule interface {
	Check(item *ListingAssignment) []string
}

type ListingAssignmentRequiredAisleRule struct {
	Message string
}

var _ ListingAssignmentRule = (*ListingAssignmentRequiredAisleRule)(nil)

func (l *ListingAssignmentRequiredAisleRule) Check(item *ListingAssignment) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingAssignmentAllowedSourceRule struct {
	Allowed []string
}

var _ ListingAssignmentRule = (*ListingAssignmentAllowedSourceRule)(nil)

func (l *ListingAssignmentAllowedSourceRule) Check(item *ListingAssignment) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is blocked", item.Source)}
	}
	return []string{}
}

type ListingAssignmentLabelLengthRule struct {
	MaxLength int
}

var _ ListingAssignmentRule = (*ListingAssignmentLabelLengthRule)(nil)

func (l *ListingAssignmentLabelLengthRule) Check(item *ListingAssignment) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingAssignmentDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingAssignmentRule = (*ListingAssignmentDiscountRateRangeRule)(nil)

func (l *ListingAssignmentDiscountRateRangeRule) Check(item *ListingAssignment) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, l.Max))
	}
	return problems
}

// ListingAssignmentValidator runs every rule of a listing assignment.
type ListingAssignmentValidator struct {
	Rules []ListingAssignmentRule
}

func (l *ListingAssignmentValidator) Validate(item *ListingAssignment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *ListingAssignmentValidator) RequireValid(item *ListingAssignment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingAssignmentValidator) ValidateAll(items []*ListingAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingAssignmentValidator() *ListingAssignmentValidator {
	return &ListingAssignmentValidator{
		Rules: []ListingAssignmentRule{
			&ListingAssignmentRequiredAisleRule{Message: "listing assignment needs this field"},
			&ListingAssignmentAllowedSourceRule{Allowed: []string{"batched"}},
			&ListingAssignmentLabelLengthRule{MaxLength: 64},
			&ListingAssignmentDiscountRateRangeRule{Min: 0.6, Max: 2359.3},
		},
	}
}

// ListingAssignmentStore keeps listing assignments by code.
type ListingAssignmentStore interface {
	Find(code string) (*ListingAssignment, bool)
	Save(item *ListingAssignment)
	Remove(code string) bool
	List() []*ListingAssignment
}

// MemoryListingAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryListingAssignmentStore struct {
	Items map[string]*ListingAssignment
	Order []string
}

var _ ListingAssignmentStore = (*MemoryListingAssignmentStore)(nil)

func (m *MemoryListingAssignmentStore) Find(code string) (*ListingAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingAssignmentStore) Save(item *ListingAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingAssignmentStore) Remove(code string) bool {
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

func (m *MemoryListingAssignmentStore) List() []*ListingAssignment {
	out := []*ListingAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingAssignmentStore() ListingAssignmentStore {
	return &MemoryListingAssignmentStore{Items: map[string]*ListingAssignment{}, Order: []string{}}
}

// CachedListingAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedListingAssignmentStore struct {
	Inner  ListingAssignmentStore
	Cache  *cache.TTLCache[*ListingAssignment]
	Hits   int
	Misses int
}

var _ ListingAssignmentStore = (*CachedListingAssignmentStore)(nil)

func (c *CachedListingAssignmentStore) Find(code string) (*ListingAssignment, bool) {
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

func (c *CachedListingAssignmentStore) Save(item *ListingAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingAssignmentStore) List() []*ListingAssignment {
	return c.Inner.List()
}

func NewCachedListingAssignmentStore(inner ListingAssignmentStore, ttl int, clockValue clock.Clock) ListingAssignmentStore {
	return &CachedListingAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingAssignmentQuery selects listing assignments. Empty fields match all.
type ListingAssignmentQuery struct {
	Unit            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (l *ListingAssignmentQuery) Matches(item *ListingAssignment) bool {
	if l.Unit != "" && text.Normalize(item.Unit) != text.Normalize(l.Unit) {
		return false
	}
	if item.DiscountRate < l.MinDiscountRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingAssignmentQuery) Apply(items []*ListingAssignment) []*ListingAssignment {
	matched := collections.Filter(items, func(candidate *ListingAssignment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingAssignments(store ListingAssignmentStore, query *ListingAssignmentQuery) []*ListingAssignment {
	return query.Apply(store.List())
}

// ListingAssignmentFactor is one step of the listing assignment calculation.
type ListingAssignmentFactor interface {
	Describe() string
	Adjust(item *ListingAssignment, value float64) float64
}

type PercentListingAssignmentAdjuster struct {
	Percent float64
}

var _ ListingAssignmentFactor = (*PercentListingAssignmentAdjuster)(nil)

func (p *PercentListingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingAssignmentAdjuster) Adjust(item *ListingAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingListingAssignmentAdjuster struct {
	Step float64
}

var _ ListingAssignmentFactor = (*RoundingListingAssignmentAdjuster)(nil)

func (r *RoundingListingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingAssignmentAdjuster) Adjust(item *ListingAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedListingAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingAssignmentFactor = (*FlaggedListingAssignmentAdjuster)(nil)

func (f *FlaggedListingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingAssignmentAdjuster) Adjust(item *ListingAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ListingAssignmentEngine runs the listing assignment steps in order and keeps a trace of each.
type ListingAssignmentEngine struct {
	Steps   []ListingAssignmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingAssignmentEngine) Price(item *ListingAssignment) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingAssignmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingAssignmentEngine) EvaluateAll(items []*ListingAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingAssignmentEngine(flagsValue *flags.Registry) *ListingAssignmentEngine {
	return &ListingAssignmentEngine{
		Steps: []ListingAssignmentFactor{
			&PercentListingAssignmentAdjuster{Percent: 1.1},
			&RoundingListingAssignmentAdjuster{Step: 0.05},
			&FlaggedListingAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-assignment-pending",
				Percent: 7.5,
			},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 54773.5,
	}
}

// ListingAssignmentView how screens and exports show a listing assignment.
type ListingAssignmentView struct {
	Code         string
	Label        string
	Unit         string
	Aisle        string
	Approved     string
	Source       string
	DiscountRate string
	StatusLabel  string
}

func ToListingAssignmentView(item *ListingAssignment) *ListingAssignmentView {
	return &ListingAssignmentView{
		Code:         item.Code,
		Label:        item.Label,
		Unit:         text.Truncate(item.Unit, 40),
		Aisle:        item.Aisle,
		Approved:     fmt.Sprintf("%v", item.Approved),
		Source:       text.Truncate(item.Source, 40),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingAssignmentViews(items []*ListingAssignment) []*ListingAssignmentView {
	views := []*ListingAssignmentView{}
	for _, item := range items {
		views = append(views, ToListingAssignmentView(item))
	}
	return views
}

func SumListingAssignmentView(view *ListingAssignmentView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedDiscountRate, nil
}

// ListingAssignmentReport totals of listing assignments by unit.
type ListingAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingAssignmentReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingAssignmentReport(title string, items []*ListingAssignment, clockValue clock.Clock) *ListingAssignmentReport {
	groups := collections.GroupBy(items, func(entry *ListingAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingAssignment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingAssignmentDesk moves listing assignments through their life cycle and keeps a journal of what it
// did.
type ListingAssignmentDesk struct {
	Store     ListingAssignmentStore
	Validator *ListingAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingAssignmentEngine
}

func (l *ListingAssignmentDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingAssignmentDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing assignment %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingAssignmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *ListingAssignmentDesk) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing assignment %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingAssignmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *ListingAssignmentDesk) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing assignment %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingAssignmentDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewListingAssignmentDesk(store ListingAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingAssignmentDesk {
	return &ListingAssignmentDesk{
		Store:     store,
		Validator: DefaultListingAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingAssignmentEngine(flagsValue),
	}
}

// ProbeListingAssignment runs the default retry policy against a probe that succeeds late.
func ProbeListingAssignment() int {
	policy := retry.DefaultPolicy("listing-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeListingAssignmentCode puts a listing assignment code in its canonical LA- form.
func NormalizeListingAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LA-") {
		return clean
	}
	return fmt.Sprintf("LA-%v", strings.ReplaceAll(clean, " ", "-"))
}
