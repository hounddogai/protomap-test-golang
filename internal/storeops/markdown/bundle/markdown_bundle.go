// Package bundle holds the markdown bundle records of storeops's markdown work, and the rules, stores, and
// calculations around them.
package bundle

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

// MarkdownBundleStatus where a markdown bundle is in its life cycle.
type MarkdownBundleStatus string

const (
	MarkdownBundleStatusPlanned    MarkdownBundleStatus = "planned"
	MarkdownBundleStatusScheduled  MarkdownBundleStatus = "scheduled"
	MarkdownBundleStatusInProgress MarkdownBundleStatus = "in_progress"
	MarkdownBundleStatusCompleted  MarkdownBundleStatus = "completed"
	MarkdownBundleStatusCancelled  MarkdownBundleStatus = "cancelled"
)

// MarkdownBundle is a markdown bundle as the markdown team keeps it.
type MarkdownBundle struct {
	Code        string
	Name        string
	Capacity    int
	Approved    bool
	Segment     string
	Cost        float64
	ShelfCode   string
	Budget      float64
	Locale      string
	Description string
	Status      MarkdownBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownBundle) IsTerminal() bool {
	switch m.Status {
	case MarkdownBundleStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownBundle) CanMoveTo(next MarkdownBundleStatus) bool {
	switch m.Status {
	case MarkdownBundleStatusPlanned:
		return next == MarkdownBundleStatusCancelled
	case MarkdownBundleStatusScheduled:
		switch next {
		case MarkdownBundleStatusCompleted:
			return true
		}
		return false
	case MarkdownBundleStatusInProgress:
		switch next {
		case MarkdownBundleStatusCompleted:
			return true
		}
		return false
	case MarkdownBundleStatusCompleted:
		return next == MarkdownBundleStatusCancelled
	}
	return false
}

func (m *MarkdownBundle) MoveTo(next MarkdownBundleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown bundle %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownBundle) Label() string {
	return fmt.Sprintf("%v %v", "markdown bundle", m.Code)
}

func (m *MarkdownBundle) EffectiveVolume() float64 {
	return math.Round((m.Budget-float64(m.Capacity))*100) / 100
}

func (m *MarkdownBundle) Copy() *MarkdownBundle {
	return &MarkdownBundle{
		Code:        m.Code,
		Name:        m.Name,
		Capacity:    m.Capacity,
		Approved:    m.Approved,
		Segment:     m.Segment,
		Cost:        m.Cost,
		ShelfCode:   m.ShelfCode,
		Budget:      m.Budget,
		Locale:      m.Locale,
		Description: m.Description,
		Status:      m.Status,
	}
}

func (m *MarkdownBundle) GroupKey() string {
	return text.Normalize(m.Segment)
}

// NewMarkdownBundle starts a markdown bundle in status planned.
func NewMarkdownBundle(code string, name string) *MarkdownBundle {
	return &MarkdownBundle{
		Code:        code,
		Name:        name,
		Capacity:    0,
		Approved:    false,
		Segment:     "",
		Cost:        0.0,
		ShelfCode:   "",
		Budget:      0.0,
		Locale:      "",
		Description: "",
		Status:      MarkdownBundleStatusPlanned,
	}
}

// MarkdownBundleRule is a rule a markdown bundle must pass. Check returns its problems, or none.
type MarkdownBundleRule interface {
	Check(item *MarkdownBundle) []string
}

type MarkdownBundleRequiredNameRule struct {
	Message string
}

var _ MarkdownBundleRule = (*MarkdownBundleRequiredNameRule)(nil)

func (m *MarkdownBundleRequiredNameRule) Check(item *MarkdownBundle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownBundleAllowedNameRule struct {
	Allowed []string
}

var _ MarkdownBundleRule = (*MarkdownBundleAllowedNameRule)(nil)

func (m *MarkdownBundleAllowedNameRule) Check(item *MarkdownBundle) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type MarkdownBundleCostRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownBundleRule = (*MarkdownBundleCostRangeRule)(nil)

func (m *MarkdownBundleCostRangeRule) Check(item *MarkdownBundle) []string {
	value := item.Cost
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownBundleRequiredSegmentRule struct {
	Message string
}

var _ MarkdownBundleRule = (*MarkdownBundleRequiredSegmentRule)(nil)

func (m *MarkdownBundleRequiredSegmentRule) Check(item *MarkdownBundle) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownBundleCapacityRangeRule struct {
	Min int
	Max int
}

var _ MarkdownBundleRule = (*MarkdownBundleCapacityRangeRule)(nil)

func (m *MarkdownBundleCapacityRangeRule) Check(item *MarkdownBundle) []string {
	value := item.Capacity
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownBundleNameLengthRule struct {
	MaxLength int
}

var _ MarkdownBundleRule = (*MarkdownBundleNameLengthRule)(nil)

func (m *MarkdownBundleNameLengthRule) Check(item *MarkdownBundle) []string {
	size := len(item.Name)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownBundleValidator runs every rule of a markdown bundle.
type MarkdownBundleValidator struct {
	Rules []MarkdownBundleRule
}

func (m *MarkdownBundleValidator) Validate(item *MarkdownBundle) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownBundleValidator) RequireValid(item *MarkdownBundle) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownBundleValidator) ValidateAll(items []*MarkdownBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownBundleValidator() *MarkdownBundleValidator {
	return &MarkdownBundleValidator{
		Rules: []MarkdownBundleRule{
			&MarkdownBundleRequiredNameRule{Message: "markdown bundle needs this field"},
			&MarkdownBundleAllowedNameRule{Allowed: []string{}},
			&MarkdownBundleCostRangeRule{Min: 4.9, Max: 1242.5},
			&MarkdownBundleRequiredSegmentRule{Message: "markdown bundle needs a value"},
			&MarkdownBundleCapacityRangeRule{Min: 32, Max: 86400},
			&MarkdownBundleNameLengthRule{MaxLength: 255},
		},
	}
}

// MarkdownBundleStore keeps markdown bundles by code.
type MarkdownBundleStore interface {
	Find(code string) (*MarkdownBundle, bool)
	Save(item *MarkdownBundle)
	Remove(code string) bool
	List() []*MarkdownBundle
}

// MemoryMarkdownBundleStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownBundleStore struct {
	Items map[string]*MarkdownBundle
	Order []string
}

var _ MarkdownBundleStore = (*MemoryMarkdownBundleStore)(nil)

func (m *MemoryMarkdownBundleStore) Find(code string) (*MarkdownBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownBundleStore) Save(item *MarkdownBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownBundleStore) Remove(code string) bool {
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

func (m *MemoryMarkdownBundleStore) List() []*MarkdownBundle {
	out := []*MarkdownBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownBundleStore() MarkdownBundleStore {
	return &MemoryMarkdownBundleStore{Items: map[string]*MarkdownBundle{}, Order: []string{}}
}

// CachedMarkdownBundleStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownBundleStore struct {
	Inner  MarkdownBundleStore
	Cache  *cache.TTLCache[*MarkdownBundle]
	Hits   int
	Misses int
}

var _ MarkdownBundleStore = (*CachedMarkdownBundleStore)(nil)

func (c *CachedMarkdownBundleStore) Find(code string) (*MarkdownBundle, bool) {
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

func (c *CachedMarkdownBundleStore) Save(item *MarkdownBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownBundleStore) List() []*MarkdownBundle {
	return c.Inner.List()
}

func NewCachedMarkdownBundleStore(inner MarkdownBundleStore, ttl int, clockValue clock.Clock) MarkdownBundleStore {
	return &CachedMarkdownBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownBundleQuery selects markdown bundles. Empty fields match all.
type MarkdownBundleQuery struct {
	Segment     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (m *MarkdownBundleQuery) Matches(item *MarkdownBundle) bool {
	if m.Segment != "" && text.Normalize(item.Segment) != text.Normalize(m.Segment) {
		return false
	}
	if item.Capacity < m.MinCapacity {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownBundleQuery) Apply(items []*MarkdownBundle) []*MarkdownBundle {
	matched := collections.Filter(items, func(candidate *MarkdownBundle) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownBundles(store MarkdownBundleStore, query *MarkdownBundleQuery) []*MarkdownBundle {
	return query.Apply(store.List())
}

// MarkdownBundleModifier is one step of the markdown bundle calculation.
type MarkdownBundleModifier interface {
	Describe() string
	Adjust(item *MarkdownBundle, value float64) float64
}

type FlaggedMarkdownBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownBundleModifier = (*FlaggedMarkdownBundleAdjuster)(nil)

func (f *FlaggedMarkdownBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownBundleAdjuster) Adjust(item *MarkdownBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingMarkdownBundleAdjuster struct {
	Step float64
}

var _ MarkdownBundleModifier = (*RoundingMarkdownBundleAdjuster)(nil)

func (r *RoundingMarkdownBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownBundleAdjuster) Adjust(item *MarkdownBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumMarkdownBundleAdjuster struct {
	Minimum float64
}

var _ MarkdownBundleModifier = (*MinimumMarkdownBundleAdjuster)(nil)

func (m *MinimumMarkdownBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownBundleAdjuster) Adjust(item *MarkdownBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// MarkdownBundleEngine runs the markdown bundle steps in order and keeps a trace of each.
type MarkdownBundleEngine struct {
	Steps   []MarkdownBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownBundleEngine) Run(item *MarkdownBundle) float64 {
	current := item.EffectiveVolume()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *MarkdownBundleEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownBundleEngine) EvaluateAll(items []*MarkdownBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownBundleEngine(flagsValue *flags.Registry) *MarkdownBundleEngine {
	return &MarkdownBundleEngine{
		Steps: []MarkdownBundleModifier{
			&FlaggedMarkdownBundleAdjuster{Flags: flagsValue, Flag: "markdown-bundle-pending", Percent: -4.8},
			&RoundingMarkdownBundleAdjuster{Step: 0.5},
			&MinimumMarkdownBundleAdjuster{Minimum: 16.5},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 44731.0,
	}
}

// MarkdownBundleView how screens and exports show a markdown bundle.
type MarkdownBundleView struct {
	CodeText      string
	NameText      string
	CapacityText  string
	Approved      string
	Segment       string
	CostText      string
	ShelfCodeText string
	Budget        string
	LocaleText    string
	Description   string
	StatusLabel   string
}

func ToMarkdownBundleView(item *MarkdownBundle) *MarkdownBundleView {
	return &MarkdownBundleView{
		CodeText:      text.Truncate(item.Code, 64),
		NameText:      item.Name,
		CapacityText:  strconv.Itoa(item.Capacity),
		Approved:      fmt.Sprintf("%v", item.Approved),
		Segment:       item.Segment,
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ShelfCodeText: item.ShelfCode,
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		LocaleText:    text.Truncate(item.Locale, 80),
		Description:   text.Truncate(item.Description, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownBundleViews(items []*MarkdownBundle) []*MarkdownBundleView {
	views := []*MarkdownBundleView{}
	for _, item := range items {
		views = append(views, ToMarkdownBundleView(item))
	}
	return views
}

func SumMarkdownBundleView(view *MarkdownBundleView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCapacity) + parsedCost + parsedBudget, nil
}

// MarkdownBundleReport totals of markdown bundles by segment.
type MarkdownBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownBundleReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownBundleReport(title string, items []*MarkdownBundle, clockValue clock.Clock) *MarkdownBundleReport {
	groups := collections.GroupBy(items, func(entry *MarkdownBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *MarkdownBundle) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &MarkdownBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownBundleService moves markdown bundles through their life cycle and keeps a journal of what it did.
type MarkdownBundleService struct {
	Store     MarkdownBundleStore
	Validator *MarkdownBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownBundleEngine
}

func (m *MarkdownBundleService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownBundleService) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown bundle %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *MarkdownBundleService) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown bundle %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *MarkdownBundleService) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown bundle %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownBundleService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownBundleService(store MarkdownBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownBundleService {
	return &MarkdownBundleService{
		Store:     store,
		Validator: DefaultMarkdownBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownBundleEngine(flagsValue),
	}
}

func MarkdownBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeMarkdownBundle runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownBundle() int {
	policy := retry.DefaultPolicy("markdown-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// MarkdownBundleBudgetFit counts how many amounts fit in a budget of 26864.0, in order.
func MarkdownBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26864.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MarkdownBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
