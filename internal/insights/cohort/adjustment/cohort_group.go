package adjustment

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

// CohortGroupStatus where a cohort group is in its life cycle.
type CohortGroupStatus string

const (
	CohortGroupStatusNew     CohortGroupStatus = "new"
	CohortGroupStatusQueued  CohortGroupStatus = "queued"
	CohortGroupStatusRunning CohortGroupStatus = "running"
	CohortGroupStatusDone    CohortGroupStatus = "done"
	CohortGroupStatusFailed  CohortGroupStatus = "failed"
)

// CohortGroup is a cohort group. Its code is unique within a tenant.
type CohortGroup struct {
	Code         string
	Label        string
	Minimum      float64
	LeadTimeDays int
	CreatedAt    int
	Status       CohortGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortGroup) IsTerminal() bool {
	switch c.Status {
	case CohortGroupStatusFailed:
		return true
	}
	return false
}

func (c *CohortGroup) CanMoveTo(next CohortGroupStatus) bool {
	switch c.Status {
	case CohortGroupStatusNew:
		return next == CohortGroupStatusDone
	case CohortGroupStatusQueued:
		switch next {
		case CohortGroupStatusFailed:
			return true
		}
		return false
	case CohortGroupStatusRunning:
		return next == CohortGroupStatusDone || next == CohortGroupStatusFailed
	case CohortGroupStatusDone:
		return next == CohortGroupStatusFailed
	}
	return false
}

func (c *CohortGroup) MoveTo(next CohortGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CohortGroup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CohortGroup) WeightedValue() float64 {
	return math.Round(c.Minimum*float64(c.CreatedAt)*100) / 100
}

func (c *CohortGroup) Copy() *CohortGroup {
	return &CohortGroup{
		Code:         c.Code,
		Label:        c.Label,
		Minimum:      c.Minimum,
		LeadTimeDays: c.LeadTimeDays,
		CreatedAt:    c.CreatedAt,
		Status:       c.Status,
	}
}

func (c *CohortGroup) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortGroup starts a cohort group in status new.
func NewCohortGroup(code string, label string) *CohortGroup {
	return &CohortGroup{
		Code:         code,
		Label:        label,
		Minimum:      0.0,
		LeadTimeDays: 0,
		CreatedAt:    0,
		Status:       CohortGroupStatusNew,
	}
}

// CohortGroupRule is a rule a cohort group must pass. Check returns its problems, or none.
type CohortGroupRule interface {
	Check(item *CohortGroup) []string
}

type CohortGroupCodeLengthRule struct {
	MaxLength int
}

var _ CohortGroupRule = (*CohortGroupCodeLengthRule)(nil)

func (c *CohortGroupCodeLengthRule) Check(item *CohortGroup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortGroupAllowedLabelRule struct {
	Allowed []string
}

var _ CohortGroupRule = (*CohortGroupAllowedLabelRule)(nil)

func (c *CohortGroupAllowedLabelRule) Check(item *CohortGroup) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type CohortGroupRequiredCodeRule struct {
	Message string
}

var _ CohortGroupRule = (*CohortGroupRequiredCodeRule)(nil)

func (c *CohortGroupRequiredCodeRule) Check(item *CohortGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortGroupLabelLengthRule struct {
	MaxLength int
}

var _ CohortGroupRule = (*CohortGroupLabelLengthRule)(nil)

func (c *CohortGroupLabelLengthRule) Check(item *CohortGroup) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortGroupMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CohortGroupRule = (*CohortGroupMinimumRangeRule)(nil)

func (c *CohortGroupMinimumRangeRule) Check(item *CohortGroup) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

type CohortGroupRequiredLabelRule struct {
	Message string
}

var _ CohortGroupRule = (*CohortGroupRequiredLabelRule)(nil)

func (c *CohortGroupRequiredLabelRule) Check(item *CohortGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortGroupValidator runs every rule of a cohort group.
type CohortGroupValidator struct {
	Rules []CohortGroupRule
}

func (c *CohortGroupValidator) Validate(item *CohortGroup) []string {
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

func (c *CohortGroupValidator) RequireValid(item *CohortGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortGroupValidator) ValidateAll(items []*CohortGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortGroupValidator() *CohortGroupValidator {
	return &CohortGroupValidator{
		Rules: []CohortGroupRule{
			&CohortGroupCodeLengthRule{MaxLength: 80},
			&CohortGroupAllowedLabelRule{Allowed: []string{}},
			&CohortGroupRequiredCodeRule{Message: "cohort group needs a value"},
			&CohortGroupLabelLengthRule{MaxLength: 32},
			&CohortGroupMinimumRangeRule{Min: 1.7, Max: 1546.5},
			&CohortGroupRequiredLabelRule{Message: "cohort group needs this field"},
		},
	}
}

// CohortGroupStore keeps cohort groups by code.
type CohortGroupStore interface {
	Find(code string) (*CohortGroup, bool)
	Save(item *CohortGroup)
	Remove(code string) bool
	List() []*CohortGroup
}

// MemoryCohortGroupStore keeps records in memory, in the order they were first saved.
type MemoryCohortGroupStore struct {
	Items map[string]*CohortGroup
	Order []string
}

var _ CohortGroupStore = (*MemoryCohortGroupStore)(nil)

func (m *MemoryCohortGroupStore) Find(code string) (*CohortGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortGroupStore) Save(item *CohortGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortGroupStore) Remove(code string) bool {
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

func (m *MemoryCohortGroupStore) List() []*CohortGroup {
	out := []*CohortGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortGroupStore() CohortGroupStore {
	return &MemoryCohortGroupStore{Items: map[string]*CohortGroup{}, Order: []string{}}
}

// CachedCohortGroupStore serves reads from a short-lived cache in front of another store.
type CachedCohortGroupStore struct {
	Inner  CohortGroupStore
	Cache  *cache.TTLCache[*CohortGroup]
	Hits   int
	Misses int
}

var _ CohortGroupStore = (*CachedCohortGroupStore)(nil)

func (c *CachedCohortGroupStore) Find(code string) (*CohortGroup, bool) {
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

func (c *CachedCohortGroupStore) Save(item *CohortGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortGroupStore) List() []*CohortGroup {
	return c.Inner.List()
}

func NewCachedCohortGroupStore(inner CohortGroupStore, ttl int, clockValue clock.Clock) CohortGroupStore {
	return &CachedCohortGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortGroupQuery selects cohort groups. Empty fields match all.
type CohortGroupQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *CohortGroupQuery) Matches(item *CohortGroup) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortGroupQuery) Apply(items []*CohortGroup) []*CohortGroup {
	matched := collections.Filter(items, func(candidate *CohortGroup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortGroups(store CohortGroupStore, query *CohortGroupQuery) []*CohortGroup {
	return query.Apply(store.List())
}

// CohortGroupModifier is one step of the cohort group calculation.
type CohortGroupModifier interface {
	Describe() string
	Adjust(item *CohortGroup, value float64) float64
}

type PercentCohortGroupAdjuster struct {
	Percent float64
}

var _ CohortGroupModifier = (*PercentCohortGroupAdjuster)(nil)

func (p *PercentCohortGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCohortGroupAdjuster) Adjust(item *CohortGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapCohortGroupAdjuster struct {
	Cap float64
}

var _ CohortGroupModifier = (*CapCohortGroupAdjuster)(nil)

func (c *CapCohortGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortGroupAdjuster) Adjust(item *CohortGroup, value float64) float64 {
	return min(value, c.Cap)
}

type LabelCohortGroupAdjuster struct {
	Factors map[string]float64
}

var _ CohortGroupModifier = (*LabelCohortGroupAdjuster)(nil)

func (l *LabelCohortGroupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCohortGroupAdjuster) Adjust(item *CohortGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedCohortGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortGroupModifier = (*FlaggedCohortGroupAdjuster)(nil)

func (f *FlaggedCohortGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortGroupAdjuster) Adjust(item *CohortGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCohortGroupAdjuster struct {
	Minimum float64
}

var _ CohortGroupModifier = (*MinimumCohortGroupAdjuster)(nil)

func (m *MinimumCohortGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCohortGroupAdjuster) Adjust(item *CohortGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCohortGroupAdjuster struct {
	Step float64
}

var _ CohortGroupModifier = (*RoundingCohortGroupAdjuster)(nil)

func (r *RoundingCohortGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortGroupAdjuster) Adjust(item *CohortGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CohortGroupEngine runs the cohort group steps in order and keeps a trace of each.
type CohortGroupEngine struct {
	Steps   []CohortGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortGroupEngine) Compute(item *CohortGroup) float64 {
	current := item.WeightedValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CohortGroupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortGroupEngine) EvaluateAll(items []*CohortGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCohortGroupEngine(flagsValue *flags.Registry) *CohortGroupEngine {
	return &CohortGroupEngine{
		Steps: []CohortGroupModifier{
			&PercentCohortGroupAdjuster{Percent: 2.6},
			&CapCohortGroupAdjuster{Cap: 1909.0},
			&LabelCohortGroupAdjuster{Factors: map[string]float64{"retail": 1.06}},
			&FlaggedCohortGroupAdjuster{Flags: flagsValue, Flag: "cohort-group-seasonal", Percent: -1.2},
			&MinimumCohortGroupAdjuster{Minimum: 41.8},
			&RoundingCohortGroupAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 69960.2,
	}
}

// CohortGroupReport totals of cohort groups by label.
type CohortGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortGroupReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCohortGroupReport(title string, items []*CohortGroup, clockValue clock.Clock) *CohortGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &CohortGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CohortGroupDesk moves cohort groups through their life cycle and keeps a journal of what it did.
type CohortGroupDesk struct {
	Store     CohortGroupStore
	Validator *CohortGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortGroupEngine
}

func (c *CohortGroupDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortGroupDesk) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort group %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortGroupStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CohortGroupDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort group %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortGroupStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CohortGroupDesk) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort group %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortGroupDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewCohortGroupDesk(store CohortGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortGroupDesk {
	return &CohortGroupDesk{
		Store:     store,
		Validator: DefaultCohortGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortGroupEngine(flagsValue),
	}
}

func CohortGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyCohortGroup names the band a cohort group score falls in.
func ClassifyCohortGroup(score float64) string {
	if score < 10.4 {
		return "watch"
	}
	if score < 31.8 {
		return "ok"
	}
	if score < 48.0 {
		return "elevated"
	}
	if score < 73.2 {
		return "high"
	}
	return "low"
}

// ProbeCohortGroup runs the default retry policy against a probe that succeeds late.
func ProbeCohortGroup() int {
	policy := retry.DefaultPolicy("cohort-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeCohortGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
