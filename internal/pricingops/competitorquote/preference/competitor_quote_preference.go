// Package preference holds the competitor quote preference records of pricingops's competitor quote work, and
// the rules, stores, and calculations around them.
package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuotePreferenceStatus where a competitor quote preference is in its life cycle.
type CompetitorQuotePreferenceStatus string

const (
	CompetitorQuotePreferenceStatusDraft     CompetitorQuotePreferenceStatus = "draft"
	CompetitorQuotePreferenceStatusPending   CompetitorQuotePreferenceStatus = "pending"
	CompetitorQuotePreferenceStatusActive    CompetitorQuotePreferenceStatus = "active"
	CompetitorQuotePreferenceStatusSuspended CompetitorQuotePreferenceStatus = "suspended"
	CompetitorQuotePreferenceStatusClosed    CompetitorQuotePreferenceStatus = "closed"
)

// CompetitorQuotePreference is a competitor quote preference as the competitor quote team keeps it.
type CompetitorQuotePreference struct {
	Code      string
	Title     string
	UpdatedAt int
	Name      string
	Maximum   float64
	Reviewer  string
	Priority  int
	Active    bool
	Tags      []string
	Status    CompetitorQuotePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuotePreference) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuotePreferenceStatusClosed:
		return true
	}
	return false
}

func (c *CompetitorQuotePreference) CanMoveTo(next CompetitorQuotePreferenceStatus) bool {
	switch c.Status {
	case CompetitorQuotePreferenceStatusDraft:
		switch next {
		case CompetitorQuotePreferenceStatusPending, CompetitorQuotePreferenceStatusSuspended:
			return true
		}
		return false
	case CompetitorQuotePreferenceStatusPending:
		return next == CompetitorQuotePreferenceStatusActive
	case CompetitorQuotePreferenceStatusActive:
		return next == CompetitorQuotePreferenceStatusSuspended || next == CompetitorQuotePreferenceStatusClosed
	case CompetitorQuotePreferenceStatusSuspended:
		switch next {
		case CompetitorQuotePreferenceStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuotePreference) MoveTo(next CompetitorQuotePreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuotePreference) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CompetitorQuotePreference) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CompetitorQuotePreference) ProjectedVolume() float64 {
	return math.Round((c.Maximum-float64(c.UpdatedAt))*100) / 100
}

func (c *CompetitorQuotePreference) Copy() *CompetitorQuotePreference {
	return &CompetitorQuotePreference{
		Code:      c.Code,
		Title:     c.Title,
		UpdatedAt: c.UpdatedAt,
		Name:      c.Name,
		Maximum:   c.Maximum,
		Reviewer:  c.Reviewer,
		Priority:  c.Priority,
		Active:    c.Active,
		Tags:      c.Tags,
		Status:    c.Status,
	}
}

func (c *CompetitorQuotePreference) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCompetitorQuotePreference starts a competitor quote preference in status draft.
func NewCompetitorQuotePreference(code string, title string) *CompetitorQuotePreference {
	return &CompetitorQuotePreference{
		Code:      code,
		Title:     title,
		UpdatedAt: 0,
		Name:      "",
		Maximum:   0.0,
		Reviewer:  "",
		Priority:  0,
		Active:    false,
		Tags:      []string{},
		Status:    CompetitorQuotePreferenceStatusDraft,
	}
}

// CompetitorQuotePreferenceRule is a rule a competitor quote preference must pass. Check returns its
// problems, or none.
type CompetitorQuotePreferenceRule interface {
	Check(item *CompetitorQuotePreference) []string
}

type CompetitorQuotePreferenceAllowedNameRule struct {
	Allowed []string
}

var _ CompetitorQuotePreferenceRule = (*CompetitorQuotePreferenceAllowedNameRule)(nil)

func (c *CompetitorQuotePreferenceAllowedNameRule) Check(item *CompetitorQuotePreference) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type CompetitorQuotePreferencePriorityRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuotePreferenceRule = (*CompetitorQuotePreferencePriorityRangeRule)(nil)

func (c *CompetitorQuotePreferencePriorityRangeRule) Check(item *CompetitorQuotePreference) []string {
	value := item.Priority
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuotePreferenceCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuotePreferenceRule = (*CompetitorQuotePreferenceCodePrefixRule)(nil)

func (c *CompetitorQuotePreferenceCodePrefixRule) Check(item *CompetitorQuotePreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuotePreferenceCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuotePreferenceRule = (*CompetitorQuotePreferenceCodeLengthRule)(nil)

func (c *CompetitorQuotePreferenceCodeLengthRule) Check(item *CompetitorQuotePreference) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CompetitorQuotePreferenceValidator runs every rule of a competitor quote preference.
type CompetitorQuotePreferenceValidator struct {
	Rules []CompetitorQuotePreferenceRule
}

func (c *CompetitorQuotePreferenceValidator) Validate(item *CompetitorQuotePreference) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuotePreferenceValidator) RequireValid(item *CompetitorQuotePreference) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuotePreferenceValidator) ValidateAll(items []*CompetitorQuotePreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuotePreferenceValidator() *CompetitorQuotePreferenceValidator {
	return &CompetitorQuotePreferenceValidator{
		Rules: []CompetitorQuotePreferenceRule{
			&CompetitorQuotePreferenceAllowedNameRule{Allowed: []string{"adaptive", "capped", "default"}},
			&CompetitorQuotePreferencePriorityRangeRule{Min: 16, Max: 86400},
			&CompetitorQuotePreferenceCodePrefixRule{Prefix: "X"},
			&CompetitorQuotePreferenceCodeLengthRule{MaxLength: 120},
		},
	}
}

// CompetitorQuotePreferenceStore keeps competitor quote preferences by code.
type CompetitorQuotePreferenceStore interface {
	Find(code string) (*CompetitorQuotePreference, bool)
	Save(item *CompetitorQuotePreference)
	Remove(code string) bool
	List() []*CompetitorQuotePreference
}

// MemoryCompetitorQuotePreferenceStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuotePreferenceStore struct {
	Items map[string]*CompetitorQuotePreference
	Order []string
}

var _ CompetitorQuotePreferenceStore = (*MemoryCompetitorQuotePreferenceStore)(nil)

func (m *MemoryCompetitorQuotePreferenceStore) Find(code string) (*CompetitorQuotePreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuotePreferenceStore) Save(item *CompetitorQuotePreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuotePreferenceStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuotePreferenceStore) List() []*CompetitorQuotePreference {
	out := []*CompetitorQuotePreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuotePreferenceStore() CompetitorQuotePreferenceStore {
	return &MemoryCompetitorQuotePreferenceStore{
		Items: map[string]*CompetitorQuotePreference{},
		Order: []string{},
	}
}

// CachedCompetitorQuotePreferenceStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuotePreferenceStore struct {
	Inner  CompetitorQuotePreferenceStore
	Cache  *cache.TTLCache[*CompetitorQuotePreference]
	Hits   int
	Misses int
}

var _ CompetitorQuotePreferenceStore = (*CachedCompetitorQuotePreferenceStore)(nil)

func (c *CachedCompetitorQuotePreferenceStore) Find(code string) (*CompetitorQuotePreference, bool) {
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

func (c *CachedCompetitorQuotePreferenceStore) Save(item *CompetitorQuotePreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuotePreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuotePreferenceStore) List() []*CompetitorQuotePreference {
	return c.Inner.List()
}

func NewCachedCompetitorQuotePreferenceStore(inner CompetitorQuotePreferenceStore, ttl int, clockValue clock.Clock) CompetitorQuotePreferenceStore {
	return &CachedCompetitorQuotePreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuotePreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuotePreferenceQuery selects competitor quote preferences. Empty fields match all.
type CompetitorQuotePreferenceQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuotePreferenceQuery) Matches(item *CompetitorQuotePreference) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuotePreferenceQuery) Apply(items []*CompetitorQuotePreference) []*CompetitorQuotePreference {
	matched := collections.Filter(items, func(candidate *CompetitorQuotePreference) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuotePreferences(store CompetitorQuotePreferenceStore, query *CompetitorQuotePreferenceQuery) []*CompetitorQuotePreference {
	return query.Apply(store.List())
}

// CompetitorQuotePreferenceModifier is one step of the competitor quote preference calculation.
type CompetitorQuotePreferenceModifier interface {
	Describe() string
	Adjust(item *CompetitorQuotePreference, value float64) float64
}

type TieredCompetitorQuotePreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuotePreferenceModifier = (*TieredCompetitorQuotePreferenceAdjuster)(nil)

func (tcqpa *TieredCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqpa.Bounds))
}

func (tcqpa *TieredCompetitorQuotePreferenceAdjuster) Adjust(item *CompetitorQuotePreference, value float64) float64 {
	for index := range len(tcqpa.Bounds) {
		if value <= tcqpa.Bounds[index] && index < len(tcqpa.Rates) {
			return value * tcqpa.Rates[index]
		}
	}
	return value
}

type MinimumCompetitorQuotePreferenceAdjuster struct {
	Minimum float64
}

var _ CompetitorQuotePreferenceModifier = (*MinimumCompetitorQuotePreferenceAdjuster)(nil)

func (m *MinimumCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuotePreferenceAdjuster) Adjust(item *CompetitorQuotePreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CompetitorQuotePreferenceMaximumOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuotePreferenceModifier = (*CompetitorQuotePreferenceMaximumOffsetAdjuster)(nil)

func (c *CompetitorQuotePreferenceMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", c.Weight)
}

func (c *CompetitorQuotePreferenceMaximumOffsetAdjuster) Adjust(item *CompetitorQuotePreference, value float64) float64 {
	return value + item.Maximum*c.Weight
}

type FlaggedCompetitorQuotePreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuotePreferenceModifier = (*FlaggedCompetitorQuotePreferenceAdjuster)(nil)

func (f *FlaggedCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuotePreferenceAdjuster) Adjust(item *CompetitorQuotePreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCompetitorQuotePreferenceAdjuster struct {
	Cap float64
}

var _ CompetitorQuotePreferenceModifier = (*CapCompetitorQuotePreferenceAdjuster)(nil)

func (c *CapCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuotePreferenceAdjuster) Adjust(item *CompetitorQuotePreference, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCompetitorQuotePreferenceAdjuster struct {
	Step float64
}

var _ CompetitorQuotePreferenceModifier = (*RoundingCompetitorQuotePreferenceAdjuster)(nil)

func (r *RoundingCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuotePreferenceAdjuster) Adjust(item *CompetitorQuotePreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CompetitorQuotePreferenceEngine runs the competitor quote preference steps in order and keeps a trace of
// each.
type CompetitorQuotePreferenceEngine struct {
	Steps   []CompetitorQuotePreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuotePreferenceEngine) Run(item *CompetitorQuotePreference) float64 {
	current := item.ProjectedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuotePreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuotePreferenceEngine) EvaluateAll(items []*CompetitorQuotePreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuotePreferenceEngine(flagsValue *flags.Registry) *CompetitorQuotePreferenceEngine {
	return &CompetitorQuotePreferenceEngine{
		Steps: []CompetitorQuotePreferenceModifier{
			&TieredCompetitorQuotePreferenceAdjuster{
				Bounds: []float64{2168.0, 6737.0},
				Rates:  []float64{0.88, 1.15},
			},
			&MinimumCompetitorQuotePreferenceAdjuster{Minimum: 29.1},
			&CompetitorQuotePreferenceMaximumOffsetAdjuster{Weight: 1.55},
			&FlaggedCompetitorQuotePreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-preference-regional",
				Percent: -6.1,
			},
			&CapCompetitorQuotePreferenceAdjuster{Cap: 10712.0},
			&RoundingCompetitorQuotePreferenceAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 29610.3,
	}
}

// CompetitorQuotePreferenceView how screens and exports show a competitor quote preference.
type CompetitorQuotePreferenceView struct {
	Code        string
	Title       string
	UpdatedAt   string
	Name        string
	Maximum     string
	Reviewer    string
	Priority    string
	ActiveText  string
	StatusLabel string
}

func ToCompetitorQuotePreferenceView(item *CompetitorQuotePreference) *CompetitorQuotePreferenceView {
	return &CompetitorQuotePreferenceView{
		Code:        item.Code,
		Title:       item.Title,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Name:        item.Name,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Reviewer:    text.Truncate(item.Reviewer, 80),
		Priority:    strconv.Itoa(item.Priority),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuotePreferenceViews(items []*CompetitorQuotePreference) []*CompetitorQuotePreferenceView {
	views := []*CompetitorQuotePreferenceView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuotePreferenceView(item))
	}
	return views
}

func SumCompetitorQuotePreferenceView(view *CompetitorQuotePreferenceView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedMaximum + float64(parsedPriority), nil
}

// CompetitorQuotePreferenceReport totals of competitor quote preferences by title.
type CompetitorQuotePreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuotePreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuotePreferenceReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCompetitorQuotePreferenceReport(title string, items []*CompetitorQuotePreference, clockValue clock.Clock) *CompetitorQuotePreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &CompetitorQuotePreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuotePreferenceDesk moves competitor quote preferences through their life cycle and keeps a
// journal of what it did.
type CompetitorQuotePreferenceDesk struct {
	Store     CompetitorQuotePreferenceStore
	Validator *CompetitorQuotePreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuotePreferenceEngine
}

func (c *CompetitorQuotePreferenceDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuotePreferenceDesk) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote preference %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuotePreferenceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CompetitorQuotePreferenceDesk) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote preference %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuotePreferenceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CompetitorQuotePreferenceDesk) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote preference %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuotePreferenceDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCompetitorQuotePreferenceDesk(store CompetitorQuotePreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuotePreferenceDesk {
	return &CompetitorQuotePreferenceDesk{
		Store:     store,
		Validator: DefaultCompetitorQuotePreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuotePreferenceEngine(flagsValue),
	}
}

func CompetitorQuotePreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func MergeCompetitorQuotePreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeCompetitorQuotePreference runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuotePreference() int {
	policy := retry.DefaultPolicy("competitor-quote-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
