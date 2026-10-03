// Package journalgroup holds the pending journal group records of ledgerops's journal work, and the rules,
// stores, and calculations around them.
package journalgroup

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

// PendingJournalGroupStatus where a pending journal group is in its life cycle.
type PendingJournalGroupStatus string

const (
	PendingJournalGroupStatusCreated   PendingJournalGroupStatus = "created"
	PendingJournalGroupStatusValidated PendingJournalGroupStatus = "validated"
	PendingJournalGroupStatusPublished PendingJournalGroupStatus = "published"
	PendingJournalGroupStatusRetired   PendingJournalGroupStatus = "retired"
)

// PendingJournalGroup is a pending journal group as the journal team keeps it.
type PendingJournalGroup struct {
	Code       string
	Name       string
	Reviewer   string
	Title      string
	Attempts   int
	BatchSize  int
	FloorValue float64
	Timezone   string
	Status     PendingJournalGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingJournalGroup) IsTerminal() bool {
	switch p.Status {
	case PendingJournalGroupStatusRetired:
		return true
	}
	return false
}

func (p *PendingJournalGroup) CanMoveTo(next PendingJournalGroupStatus) bool {
	switch p.Status {
	case PendingJournalGroupStatusCreated:
		switch next {
		case PendingJournalGroupStatusValidated, PendingJournalGroupStatusPublished:
			return true
		}
		return false
	case PendingJournalGroupStatusValidated:
		return next == PendingJournalGroupStatusRetired
	case PendingJournalGroupStatusPublished:
		switch next {
		case PendingJournalGroupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingJournalGroup) MoveTo(next PendingJournalGroupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending journal group %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingJournalGroup) Label() string {
	return fmt.Sprintf("%v %v", "pending journal group", p.Code)
}

func (p *PendingJournalGroup) WeightedLoad() float64 {
	return math.Round((float64(p.BatchSize)+p.FloorValue)*100) / 100
}

func (p *PendingJournalGroup) Copy() *PendingJournalGroup {
	return &PendingJournalGroup{
		Code:       p.Code,
		Name:       p.Name,
		Reviewer:   p.Reviewer,
		Title:      p.Title,
		Attempts:   p.Attempts,
		BatchSize:  p.BatchSize,
		FloorValue: p.FloorValue,
		Timezone:   p.Timezone,
		Status:     p.Status,
	}
}

func (p *PendingJournalGroup) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingJournalGroup starts a pending journal group in status created.
func NewPendingJournalGroup(code string, name string) *PendingJournalGroup {
	return &PendingJournalGroup{
		Code:       code,
		Name:       name,
		Reviewer:   "",
		Title:      "",
		Attempts:   0,
		BatchSize:  0,
		FloorValue: 0.0,
		Timezone:   "",
		Status:     PendingJournalGroupStatusCreated,
	}
}

// PendingJournalGroupRule is a rule a pending journal group must pass. Check returns its problems, or none.
type PendingJournalGroupRule interface {
	Check(item *PendingJournalGroup) []string
}

type PendingJournalGroupTitleLengthRule struct {
	MaxLength int
}

var _ PendingJournalGroupRule = (*PendingJournalGroupTitleLengthRule)(nil)

func (p *PendingJournalGroupTitleLengthRule) Check(item *PendingJournalGroup) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingJournalGroupAllowedCodeRule struct {
	Allowed []string
}

var _ PendingJournalGroupRule = (*PendingJournalGroupAllowedCodeRule)(nil)

func (p *PendingJournalGroupAllowedCodeRule) Check(item *PendingJournalGroup) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type PendingJournalGroupNameLengthRule struct {
	MaxLength int
}

var _ PendingJournalGroupRule = (*PendingJournalGroupNameLengthRule)(nil)

func (p *PendingJournalGroupNameLengthRule) Check(item *PendingJournalGroup) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingJournalGroupValidator runs every rule of a pending journal group.
type PendingJournalGroupValidator struct {
	Rules []PendingJournalGroupRule
}

func (p *PendingJournalGroupValidator) Validate(item *PendingJournalGroup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingJournalGroupValidator) RequireValid(item *PendingJournalGroup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingJournalGroupValidator) ValidateAll(items []*PendingJournalGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingJournalGroupValidator() *PendingJournalGroupValidator {
	return &PendingJournalGroupValidator{
		Rules: []PendingJournalGroupRule{
			&PendingJournalGroupTitleLengthRule{MaxLength: 86400},
			&PendingJournalGroupAllowedCodeRule{Allowed: []string{"rolling", "regional", "capped"}},
			&PendingJournalGroupNameLengthRule{MaxLength: 32},
		},
	}
}

// PendingJournalGroupStore keeps pending journal groups by code.
type PendingJournalGroupStore interface {
	Find(code string) (*PendingJournalGroup, bool)
	Save(item *PendingJournalGroup)
	Remove(code string) bool
	List() []*PendingJournalGroup
}

// MemoryPendingJournalGroupStore keeps records in memory, in the order they were first saved.
type MemoryPendingJournalGroupStore struct {
	Items map[string]*PendingJournalGroup
	Order []string
}

var _ PendingJournalGroupStore = (*MemoryPendingJournalGroupStore)(nil)

func (m *MemoryPendingJournalGroupStore) Find(code string) (*PendingJournalGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingJournalGroupStore) Save(item *PendingJournalGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingJournalGroupStore) Remove(code string) bool {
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

func (m *MemoryPendingJournalGroupStore) List() []*PendingJournalGroup {
	out := []*PendingJournalGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingJournalGroupStore() PendingJournalGroupStore {
	return &MemoryPendingJournalGroupStore{Items: map[string]*PendingJournalGroup{}, Order: []string{}}
}

// CachedPendingJournalGroupStore serves reads from a short-lived cache in front of another store.
type CachedPendingJournalGroupStore struct {
	Inner  PendingJournalGroupStore
	Cache  *cache.TTLCache[*PendingJournalGroup]
	Hits   int
	Misses int
}

var _ PendingJournalGroupStore = (*CachedPendingJournalGroupStore)(nil)

func (c *CachedPendingJournalGroupStore) Find(code string) (*PendingJournalGroup, bool) {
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

func (c *CachedPendingJournalGroupStore) Save(item *PendingJournalGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingJournalGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingJournalGroupStore) List() []*PendingJournalGroup {
	return c.Inner.List()
}

func NewCachedPendingJournalGroupStore(inner PendingJournalGroupStore, ttl int, clockValue clock.Clock) PendingJournalGroupStore {
	return &CachedPendingJournalGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingJournalGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingJournalGroupQuery selects pending journal groups. Empty fields match all.
type PendingJournalGroupQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (p *PendingJournalGroupQuery) Matches(item *PendingJournalGroup) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.FloorValue < p.MinFloorValue {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingJournalGroupQuery) Apply(items []*PendingJournalGroup) []*PendingJournalGroup {
	matched := collections.Filter(items, func(candidate *PendingJournalGroup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingJournalGroups(store PendingJournalGroupStore, query *PendingJournalGroupQuery) []*PendingJournalGroup {
	return query.Apply(store.List())
}

// PendingJournalGroupAdjuster is one step of the pending journal group calculation.
type PendingJournalGroupAdjuster interface {
	Describe() string
	Adjust(item *PendingJournalGroup, value float64) float64
}

type PendingJournalGroupAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ PendingJournalGroupAdjuster = (*PendingJournalGroupAttemptsOffsetAdjuster)(nil)

func (p *PendingJournalGroupAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", p.Weight)
}

func (p *PendingJournalGroupAttemptsOffsetAdjuster) Adjust(item *PendingJournalGroup, value float64) float64 {
	return value + float64(item.Attempts)*p.Weight
}

type FlaggedPendingJournalGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingJournalGroupAdjuster = (*FlaggedPendingJournalGroupAdjuster)(nil)

func (f *FlaggedPendingJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingJournalGroupAdjuster) Adjust(item *PendingJournalGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPendingJournalGroupAdjuster struct {
	Cap float64
}

var _ PendingJournalGroupAdjuster = (*CapPendingJournalGroupAdjuster)(nil)

func (c *CapPendingJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingJournalGroupAdjuster) Adjust(item *PendingJournalGroup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPendingJournalGroupAdjuster struct {
	Step float64
}

var _ PendingJournalGroupAdjuster = (*RoundingPendingJournalGroupAdjuster)(nil)

func (r *RoundingPendingJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingJournalGroupAdjuster) Adjust(item *PendingJournalGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PendingJournalGroupEngine runs the pending journal group steps in order and keeps a trace of each.
type PendingJournalGroupEngine struct {
	Steps   []PendingJournalGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingJournalGroupEngine) Run(item *PendingJournalGroup) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingJournalGroupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingJournalGroupEngine) EvaluateAll(items []*PendingJournalGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPendingJournalGroupEngine(flagsValue *flags.Registry) *PendingJournalGroupEngine {
	return &PendingJournalGroupEngine{
		Steps: []PendingJournalGroupAdjuster{
			&PendingJournalGroupAttemptsOffsetAdjuster{Weight: 0.3},
			&FlaggedPendingJournalGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-journal-group-regional",
				Percent: 4.5,
			},
			&CapPendingJournalGroupAdjuster{Cap: 25574.0},
			&RoundingPendingJournalGroupAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 69979.1,
	}
}

// PendingJournalGroupView how screens and exports show a pending journal group.
type PendingJournalGroupView struct {
	Code         string
	Name         string
	Reviewer     string
	Title        string
	Attempts     string
	BatchSize    string
	FloorValue   string
	TimezoneText string
	StatusLabel  string
}

func ToPendingJournalGroupView(item *PendingJournalGroup) *PendingJournalGroupView {
	return &PendingJournalGroupView{
		Code:         item.Code,
		Name:         item.Name,
		Reviewer:     text.Truncate(item.Reviewer, 64),
		Title:        text.Truncate(item.Title, 40),
		Attempts:     strconv.Itoa(item.Attempts),
		BatchSize:    strconv.Itoa(item.BatchSize),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		TimezoneText: text.Truncate(item.Timezone, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingJournalGroupViews(items []*PendingJournalGroup) []*PendingJournalGroupView {
	views := []*PendingJournalGroupView{}
	for _, item := range items {
		views = append(views, ToPendingJournalGroupView(item))
	}
	return views
}

func SumPendingJournalGroupView(view *PendingJournalGroupView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedBatchSize) + parsedFloorValue, nil
}

// PendingJournalGroupReport totals of pending journal groups by name.
type PendingJournalGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingJournalGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingJournalGroupReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPendingJournalGroupReport(title string, items []*PendingJournalGroup, clockValue clock.Clock) *PendingJournalGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PendingJournalGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingJournalGroupDesk moves pending journal groups through their life cycle and keeps a journal of what
// it did.
type PendingJournalGroupDesk struct {
	Store     PendingJournalGroupStore
	Validator *PendingJournalGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingJournalGroupEngine
}

func (p *PendingJournalGroupDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingJournalGroupDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending journal group %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingJournalGroupStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PendingJournalGroupDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending journal group %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingJournalGroupStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PendingJournalGroupDesk) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending journal group %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingJournalGroupDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingJournalGroupDesk(store PendingJournalGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingJournalGroupDesk {
	return &PendingJournalGroupDesk{
		Store:     store,
		Validator: DefaultPendingJournalGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingJournalGroupEngine(flagsValue),
	}
}

// PendingJournalGroupBudgetFit counts how many amounts fit in a budget of 86766.0, in order.
func PendingJournalGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86766.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePendingJournalGroup runs the default retry policy against a probe that succeeds late.
func ProbePendingJournalGroup() int {
	policy := retry.DefaultPolicy("pending-journal-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
