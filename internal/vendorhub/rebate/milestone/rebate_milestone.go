// Package milestone holds the rebate milestone records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package milestone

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

// RebateMilestoneStatus where a rebate milestone is in its life cycle.
type RebateMilestoneStatus string

const (
	RebateMilestoneStatusCreated   RebateMilestoneStatus = "created"
	RebateMilestoneStatusValidated RebateMilestoneStatus = "validated"
	RebateMilestoneStatusPublished RebateMilestoneStatus = "published"
	RebateMilestoneStatusRetired   RebateMilestoneStatus = "retired"
)

// RebateMilestone is the record of a rebate milestone and its current status.
type RebateMilestone struct {
	Code      string
	Name      string
	Brand     string
	Score     float64
	Sequence  int
	GraceDays int
	Status    RebateMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateMilestone) IsTerminal() bool {
	switch r.Status {
	case RebateMilestoneStatusRetired:
		return true
	}
	return false
}

func (r *RebateMilestone) CanMoveTo(next RebateMilestoneStatus) bool {
	switch r.Status {
	case RebateMilestoneStatusCreated:
		switch next {
		case RebateMilestoneStatusValidated, RebateMilestoneStatusRetired:
			return true
		}
		return false
	case RebateMilestoneStatusValidated:
		return next == RebateMilestoneStatusPublished || next == RebateMilestoneStatusRetired
	case RebateMilestoneStatusPublished:
		switch next {
		case RebateMilestoneStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RebateMilestone) MoveTo(next RebateMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateMilestone) Label() string {
	return fmt.Sprintf("%v %v", "rebate milestone", r.Code)
}

func (r *RebateMilestone) ProjectedVolume() float64 {
	return math.Round((float64(r.Sequence)+r.Score)*100) / 100
}

func (r *RebateMilestone) Copy() *RebateMilestone {
	return &RebateMilestone{
		Code:      r.Code,
		Name:      r.Name,
		Brand:     r.Brand,
		Score:     r.Score,
		Sequence:  r.Sequence,
		GraceDays: r.GraceDays,
		Status:    r.Status,
	}
}

func (r *RebateMilestone) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebateMilestone starts a rebate milestone in status created.
func NewRebateMilestone(code string, name string) *RebateMilestone {
	return &RebateMilestone{
		Code:      code,
		Name:      name,
		Brand:     "",
		Score:     0.0,
		Sequence:  0,
		GraceDays: 0,
		Status:    RebateMilestoneStatusCreated,
	}
}

// RebateMilestoneRule is a rule a rebate milestone must pass. Check returns its problems, or none.
type RebateMilestoneRule interface {
	Check(item *RebateMilestone) []string
}

type RebateMilestoneRequiredBrandRule struct {
	Message string
}

var _ RebateMilestoneRule = (*RebateMilestoneRequiredBrandRule)(nil)

func (r *RebateMilestoneRequiredBrandRule) Check(item *RebateMilestone) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateMilestoneScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RebateMilestoneRule = (*RebateMilestoneScoreRangeRule)(nil)

func (r *RebateMilestoneScoreRangeRule) Check(item *RebateMilestone) []string {
	value := item.Score
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RebateMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ RebateMilestoneRule = (*RebateMilestoneCodeLengthRule)(nil)

func (r *RebateMilestoneCodeLengthRule) Check(item *RebateMilestone) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateMilestoneValidator runs every rule of a rebate milestone.
type RebateMilestoneValidator struct {
	Rules []RebateMilestoneRule
}

func (r *RebateMilestoneValidator) Validate(item *RebateMilestone) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateMilestoneValidator) RequireValid(item *RebateMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateMilestoneValidator) ValidateAll(items []*RebateMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateMilestoneValidator() *RebateMilestoneValidator {
	return &RebateMilestoneValidator{
		Rules: []RebateMilestoneRule{
			&RebateMilestoneRequiredBrandRule{Message: "rebate milestone needs an entry"},
			&RebateMilestoneScoreRangeRule{Min: 1.3, Max: 2714.2},
			&RebateMilestoneCodeLengthRule{MaxLength: 32},
		},
	}
}

// RebateMilestoneStore keeps rebate milestones by code.
type RebateMilestoneStore interface {
	Find(code string) (*RebateMilestone, bool)
	Save(item *RebateMilestone)
	Remove(code string) bool
	List() []*RebateMilestone
}

// MemoryRebateMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryRebateMilestoneStore struct {
	Items map[string]*RebateMilestone
	Order []string
}

var _ RebateMilestoneStore = (*MemoryRebateMilestoneStore)(nil)

func (m *MemoryRebateMilestoneStore) Find(code string) (*RebateMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateMilestoneStore) Save(item *RebateMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateMilestoneStore) Remove(code string) bool {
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

func (m *MemoryRebateMilestoneStore) List() []*RebateMilestone {
	out := []*RebateMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateMilestoneStore() RebateMilestoneStore {
	return &MemoryRebateMilestoneStore{Items: map[string]*RebateMilestone{}, Order: []string{}}
}

// CachedRebateMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedRebateMilestoneStore struct {
	Inner  RebateMilestoneStore
	Cache  *cache.TTLCache[*RebateMilestone]
	Hits   int
	Misses int
}

var _ RebateMilestoneStore = (*CachedRebateMilestoneStore)(nil)

func (c *CachedRebateMilestoneStore) Find(code string) (*RebateMilestone, bool) {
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

func (c *CachedRebateMilestoneStore) Save(item *RebateMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateMilestoneStore) List() []*RebateMilestone {
	return c.Inner.List()
}

func NewCachedRebateMilestoneStore(inner RebateMilestoneStore, ttl int, clockValue clock.Clock) RebateMilestoneStore {
	return &CachedRebateMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateMilestoneQuery selects rebate milestones. Empty fields match all.
type RebateMilestoneQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (r *RebateMilestoneQuery) Matches(item *RebateMilestone) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.GraceDays < r.MinGraceDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateMilestoneQuery) Apply(items []*RebateMilestone) []*RebateMilestone {
	matched := collections.Filter(items, func(candidate *RebateMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateMilestones(store RebateMilestoneStore, query *RebateMilestoneQuery) []*RebateMilestone {
	return query.Apply(store.List())
}

// RebateMilestoneModifier is one step of the rebate milestone calculation.
type RebateMilestoneModifier interface {
	Describe() string
	Adjust(item *RebateMilestone, value float64) float64
}

type RoundingRebateMilestoneAdjuster struct {
	Step float64
}

var _ RebateMilestoneModifier = (*RoundingRebateMilestoneAdjuster)(nil)

func (r *RoundingRebateMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateMilestoneAdjuster) Adjust(item *RebateMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRebateMilestoneAdjuster struct {
	Cap float64
}

var _ RebateMilestoneModifier = (*CapRebateMilestoneAdjuster)(nil)

func (c *CapRebateMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateMilestoneAdjuster) Adjust(item *RebateMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRebateMilestoneAdjuster struct {
	Minimum float64
}

var _ RebateMilestoneModifier = (*MinimumRebateMilestoneAdjuster)(nil)

func (m *MinimumRebateMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateMilestoneAdjuster) Adjust(item *RebateMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedRebateMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateMilestoneModifier = (*FlaggedRebateMilestoneAdjuster)(nil)

func (f *FlaggedRebateMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateMilestoneAdjuster) Adjust(item *RebateMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RebateMilestoneSequenceOffsetAdjuster struct {
	Weight float64
}

var _ RebateMilestoneModifier = (*RebateMilestoneSequenceOffsetAdjuster)(nil)

func (r *RebateMilestoneSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", r.Weight)
}

func (r *RebateMilestoneSequenceOffsetAdjuster) Adjust(item *RebateMilestone, value float64) float64 {
	return value + float64(item.Sequence)*r.Weight
}

// RebateMilestoneEngine runs the rebate milestone steps in order and keeps a trace of each.
type RebateMilestoneEngine struct {
	Steps   []RebateMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateMilestoneEngine) Compute(item *RebateMilestone) float64 {
	current := item.ProjectedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateMilestoneEngine) EvaluateAll(items []*RebateMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRebateMilestoneEngine(flagsValue *flags.Registry) *RebateMilestoneEngine {
	return &RebateMilestoneEngine{
		Steps: []RebateMilestoneModifier{
			&RoundingRebateMilestoneAdjuster{Step: 5.0},
			&CapRebateMilestoneAdjuster{Cap: 2096.0},
			&MinimumRebateMilestoneAdjuster{Minimum: 13.3},
			&FlaggedRebateMilestoneAdjuster{Flags: flagsValue, Flag: "rebate-milestone-seasonal", Percent: -8.6},
			&RebateMilestoneSequenceOffsetAdjuster{Weight: 1.22},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 79278.1,
	}
}

// RebateMilestoneView how screens and exports show a rebate milestone.
type RebateMilestoneView struct {
	Code          string
	Name          string
	Brand         string
	ScoreText     string
	SequenceText  string
	GraceDaysText string
	StatusLabel   string
}

func ToRebateMilestoneView(item *RebateMilestone) *RebateMilestoneView {
	return &RebateMilestoneView{
		Code:          text.Truncate(item.Code, 40),
		Name:          item.Name,
		Brand:         item.Brand,
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		SequenceText:  strconv.Itoa(item.Sequence),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRebateMilestoneViews(items []*RebateMilestone) []*RebateMilestoneView {
	views := []*RebateMilestoneView{}
	for _, item := range items {
		views = append(views, ToRebateMilestoneView(item))
	}
	return views
}

func SumRebateMilestoneView(view *RebateMilestoneView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedScore + float64(parsedSequence) + float64(parsedGraceDays), nil
}

// RebateMilestoneReport totals of rebate milestones by name.
type RebateMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateMilestoneReport) Render() string {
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

func BuildRebateMilestoneReport(title string, items []*RebateMilestone, clockValue clock.Clock) *RebateMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &RebateMilestoneReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateMilestoneCoordinator moves rebate milestones through their life cycle and keeps a journal of what it
// did.
type RebateMilestoneCoordinator struct {
	Store     RebateMilestoneStore
	Validator *RebateMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateMilestoneEngine
}

func (r *RebateMilestoneCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateMilestoneCoordinator) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate milestone %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateMilestoneStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RebateMilestoneCoordinator) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate milestone %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateMilestoneStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RebateMilestoneCoordinator) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate milestone %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateMilestoneCoordinator) Scan(cutoff int) int {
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

func NewRebateMilestoneCoordinator(store RebateMilestoneStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateMilestoneCoordinator {
	return &RebateMilestoneCoordinator{
		Store:     store,
		Validator: DefaultRebateMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateMilestoneEngine(flagsValue),
	}
}

// NormalizeRebateMilestoneCode puts a rebate milestone code in its canonical RM- form.
func NormalizeRebateMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RM-") {
		return clean
	}
	return fmt.Sprintf("RM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ClassifyRebateMilestone names the band a rebate milestone score falls in.
func ClassifyRebateMilestone(score float64) string {
	if score < 5.6 {
		return "critical"
	}
	if score < 62.9 {
		return "watch"
	}
	return "minimal"
}
