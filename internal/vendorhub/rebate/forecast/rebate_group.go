package forecast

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

// RebateGroupStatus where a rebate group is in its life cycle.
type RebateGroupStatus string

const (
	RebateGroupStatusNew     RebateGroupStatus = "new"
	RebateGroupStatusQueued  RebateGroupStatus = "queued"
	RebateGroupStatusRunning RebateGroupStatus = "running"
	RebateGroupStatusDone    RebateGroupStatus = "done"
	RebateGroupStatusFailed  RebateGroupStatus = "failed"
)

// RebateGroup is the record of a rebate group and its current status.
type RebateGroup struct {
	Code      string
	Name      string
	Amount    float64
	Discount  float64
	Margin    float64
	Retries   int
	BatchSize int
	Tags      []string
	Status    RebateGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateGroup) IsTerminal() bool {
	switch r.Status {
	case RebateGroupStatusFailed:
		return true
	}
	return false
}

func (r *RebateGroup) CanMoveTo(next RebateGroupStatus) bool {
	switch r.Status {
	case RebateGroupStatusNew:
		switch next {
		case RebateGroupStatusRunning:
			return true
		}
		return false
	case RebateGroupStatusQueued:
		switch next {
		case RebateGroupStatusRunning, RebateGroupStatusFailed:
			return true
		}
		return false
	case RebateGroupStatusRunning:
		return next == RebateGroupStatusDone || next == RebateGroupStatusFailed
	case RebateGroupStatusDone:
		switch next {
		case RebateGroupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RebateGroup) MoveTo(next RebateGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateGroup) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RebateGroup) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RebateGroup) EffectiveExposure() float64 {
	return math.Round((float64(r.BatchSize)+r.Amount)*100) / 100
}

func (r *RebateGroup) Copy() *RebateGroup {
	return &RebateGroup{
		Code:      r.Code,
		Name:      r.Name,
		Amount:    r.Amount,
		Discount:  r.Discount,
		Margin:    r.Margin,
		Retries:   r.Retries,
		BatchSize: r.BatchSize,
		Tags:      r.Tags,
		Status:    r.Status,
	}
}

func (r *RebateGroup) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebateGroup starts a rebate group in status new.
func NewRebateGroup(code string, name string) *RebateGroup {
	return &RebateGroup{
		Code:      code,
		Name:      name,
		Amount:    0.0,
		Discount:  0.0,
		Margin:    0.0,
		Retries:   0,
		BatchSize: 0,
		Tags:      []string{},
		Status:    RebateGroupStatusNew,
	}
}

// RebateGroupRule is a rule a rebate group must pass. Check returns its problems, or none.
type RebateGroupRule interface {
	Check(item *RebateGroup) []string
}

type RebateGroupNameLengthRule struct {
	MaxLength int
}

var _ RebateGroupRule = (*RebateGroupNameLengthRule)(nil)

func (r *RebateGroupNameLengthRule) Check(item *RebateGroup) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateGroupMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RebateGroupRule = (*RebateGroupMarginRangeRule)(nil)

func (r *RebateGroupMarginRangeRule) Check(item *RebateGroup) []string {
	value := item.Margin
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, r.Max))
	}
	return problems
}

type RebateGroupRequiredNameRule struct {
	Message string
}

var _ RebateGroupRule = (*RebateGroupRequiredNameRule)(nil)

func (r *RebateGroupRequiredNameRule) Check(item *RebateGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RebateGroupValidator runs every rule of a rebate group.
type RebateGroupValidator struct {
	Rules []RebateGroupRule
}

func (r *RebateGroupValidator) Validate(item *RebateGroup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateGroupValidator) RequireValid(item *RebateGroup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateGroupValidator) ValidateAll(items []*RebateGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateGroupValidator() *RebateGroupValidator {
	return &RebateGroupValidator{
		Rules: []RebateGroupRule{
			&RebateGroupNameLengthRule{MaxLength: 3600},
			&RebateGroupMarginRangeRule{Min: 2.2, Max: 866.9},
			&RebateGroupRequiredNameRule{Message: "rebate group needs an entry"},
		},
	}
}

// RebateGroupStore keeps rebate groups by code.
type RebateGroupStore interface {
	Find(code string) (*RebateGroup, bool)
	Save(item *RebateGroup)
	Remove(code string) bool
	List() []*RebateGroup
}

// MemoryRebateGroupStore keeps records in memory, in the order they were first saved.
type MemoryRebateGroupStore struct {
	Items map[string]*RebateGroup
	Order []string
}

var _ RebateGroupStore = (*MemoryRebateGroupStore)(nil)

func (m *MemoryRebateGroupStore) Find(code string) (*RebateGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateGroupStore) Save(item *RebateGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateGroupStore) Remove(code string) bool {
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

func (m *MemoryRebateGroupStore) List() []*RebateGroup {
	out := []*RebateGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateGroupStore() RebateGroupStore {
	return &MemoryRebateGroupStore{Items: map[string]*RebateGroup{}, Order: []string{}}
}

// CachedRebateGroupStore serves reads from a short-lived cache in front of another store.
type CachedRebateGroupStore struct {
	Inner  RebateGroupStore
	Cache  *cache.TTLCache[*RebateGroup]
	Hits   int
	Misses int
}

var _ RebateGroupStore = (*CachedRebateGroupStore)(nil)

func (c *CachedRebateGroupStore) Find(code string) (*RebateGroup, bool) {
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

func (c *CachedRebateGroupStore) Save(item *RebateGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateGroupStore) List() []*RebateGroup {
	return c.Inner.List()
}

func NewCachedRebateGroupStore(inner RebateGroupStore, ttl int, clockValue clock.Clock) RebateGroupStore {
	return &CachedRebateGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateGroupQuery selects rebate groups. Empty fields match all.
type RebateGroupQuery struct {
	Name        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (r *RebateGroupQuery) Matches(item *RebateGroup) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Discount < r.MinDiscount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateGroupQuery) Apply(items []*RebateGroup) []*RebateGroup {
	matched := collections.Filter(items, func(candidate *RebateGroup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateGroups(store RebateGroupStore, query *RebateGroupQuery) []*RebateGroup {
	return query.Apply(store.List())
}

// RebateGroupAdjuster is one step of the rebate group calculation.
type RebateGroupAdjuster interface {
	Describe() string
	Adjust(item *RebateGroup, value float64) float64
}

type CapRebateGroupAdjuster struct {
	Cap float64
}

var _ RebateGroupAdjuster = (*CapRebateGroupAdjuster)(nil)

func (c *CapRebateGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateGroupAdjuster) Adjust(item *RebateGroup, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRebateGroupAdjuster struct {
	Percent float64
}

var _ RebateGroupAdjuster = (*PercentRebateGroupAdjuster)(nil)

func (p *PercentRebateGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateGroupAdjuster) Adjust(item *RebateGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameRebateGroupAdjuster struct {
	Factors map[string]float64
}

var _ RebateGroupAdjuster = (*NameRebateGroupAdjuster)(nil)

func (n *NameRebateGroupAdjuster) Describe() string {
	return "by name"
}

func (n *NameRebateGroupAdjuster) Adjust(item *RebateGroup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRebateGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateGroupAdjuster = (*FlaggedRebateGroupAdjuster)(nil)

func (f *FlaggedRebateGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateGroupAdjuster) Adjust(item *RebateGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RebateGroupEngine runs the rebate group steps in order and keeps a trace of each.
type RebateGroupEngine struct {
	Steps   []RebateGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateGroupEngine) Run(item *RebateGroup) float64 {
	current := item.EffectiveExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateGroupEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateGroupEngine) EvaluateAll(items []*RebateGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateGroupEngine(flagsValue *flags.Registry) *RebateGroupEngine {
	return &RebateGroupEngine{
		Steps: []RebateGroupAdjuster{
			&CapRebateGroupAdjuster{Cap: 14735.0},
			&PercentRebateGroupAdjuster{Percent: 18.8},
			&NameRebateGroupAdjuster{Factors: map[string]float64{"east": 0.86, "west": 1.32}},
			&FlaggedRebateGroupAdjuster{Flags: flagsValue, Flag: "rebate-group-global", Percent: -3.8},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 66100.7,
	}
}

// RebateGroupReport totals of rebate groups by name.
type RebateGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateGroupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRebateGroupReport(title string, items []*RebateGroup, clockValue clock.Clock) *RebateGroupReport {
	groups := collections.GroupBy(items, func(entry *RebateGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateGroup) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateGroupDesk moves rebate groups through their life cycle and keeps a journal of what it did.
type RebateGroupDesk struct {
	Store     RebateGroupStore
	Validator *RebateGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateGroupEngine
}

func (r *RebateGroupDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateGroupDesk) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate group %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateGroupStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RebateGroupDesk) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate group %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateGroupStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RebateGroupDesk) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate group %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateGroupDesk) ReviewStale(cutoff int) int {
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

func NewRebateGroupDesk(store RebateGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateGroupDesk {
	return &RebateGroupDesk{
		Store:     store,
		Validator: DefaultRebateGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateGroupEngine(flagsValue),
	}
}

// ClassifyRebateGroup names the band a rebate group score falls in.
func ClassifyRebateGroup(score float64) string {
	if score < 9.3 {
		return "ok"
	}
	if score < 38.9 {
		return "minimal"
	}
	return "watch"
}

func MergeRebateGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RebateGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RebateGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
