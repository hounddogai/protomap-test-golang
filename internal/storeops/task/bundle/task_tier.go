package bundle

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

// TaskTierStatus where a task tier is in its life cycle.
type TaskTierStatus string

const (
	TaskTierStatusProposed  TaskTierStatus = "proposed"
	TaskTierStatusApproved  TaskTierStatus = "approved"
	TaskTierStatusRejected  TaskTierStatus = "rejected"
	TaskTierStatusWithdrawn TaskTierStatus = "withdrawn"
)

// TaskTier is a task tier as the task team keeps it.
type TaskTier struct {
	Code      string
	Title     string
	UpdatedAt int
	Attempts  int
	Ceiling   float64
	Active    bool
	Version   int
	Status    TaskTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tt *TaskTier) IsTerminal() bool {
	switch tt.Status {
	case TaskTierStatusWithdrawn:
		return true
	}
	return false
}

func (tt *TaskTier) CanMoveTo(next TaskTierStatus) bool {
	switch tt.Status {
	case TaskTierStatusProposed:
		return next == TaskTierStatusWithdrawn
	case TaskTierStatusApproved:
		return next == TaskTierStatusRejected || next == TaskTierStatusWithdrawn
	case TaskTierStatusRejected:
		return next == TaskTierStatusWithdrawn
	}
	return false
}

func (tt *TaskTier) MoveTo(next TaskTierStatus) error {
	if !tt.CanMoveTo(next) {
		return fmt.Errorf("task tier %v cannot move from %v to %v", tt.Code, tt.Status, next)
	}
	tt.Status = next
	tt.UpdatedAt = int(time.Now().Unix())
	tt.Version += 1
	return nil
}

func (tt *TaskTier) Label() string {
	return fmt.Sprintf("%v [%v]", tt.Code, tt.Title)
}

func (tt *TaskTier) AdjustedVolume() float64 {
	return math.Round(tt.Ceiling*float64(tt.UpdatedAt)*100) / 100
}

func (tt *TaskTier) Copy() *TaskTier {
	return &TaskTier{
		Code:      tt.Code,
		Title:     tt.Title,
		UpdatedAt: tt.UpdatedAt,
		Attempts:  tt.Attempts,
		Ceiling:   tt.Ceiling,
		Active:    tt.Active,
		Version:   tt.Version,
		Status:    tt.Status,
	}
}

func (tt *TaskTier) GroupKey() string {
	return text.Normalize(tt.Title)
}

// NewTaskTier starts a task tier in status proposed.
func NewTaskTier(code string, title string) *TaskTier {
	return &TaskTier{
		Code:      code,
		Title:     title,
		UpdatedAt: 0,
		Attempts:  0,
		Ceiling:   0.0,
		Active:    false,
		Version:   0,
		Status:    TaskTierStatusProposed,
	}
}

// TaskTierStore keeps task tiers by code.
type TaskTierStore interface {
	Find(code string) (*TaskTier, bool)
	Save(item *TaskTier)
	Remove(code string) bool
	List() []*TaskTier
}

// MemoryTaskTierStore keeps records in memory, in the order they were first saved.
type MemoryTaskTierStore struct {
	Items map[string]*TaskTier
	Order []string
}

var _ TaskTierStore = (*MemoryTaskTierStore)(nil)

func (m *MemoryTaskTierStore) Find(code string) (*TaskTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskTierStore) Save(item *TaskTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskTierStore) Remove(code string) bool {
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

func (m *MemoryTaskTierStore) List() []*TaskTier {
	out := []*TaskTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskTierStore() TaskTierStore {
	return &MemoryTaskTierStore{Items: map[string]*TaskTier{}, Order: []string{}}
}

// CachedTaskTierStore serves reads from a short-lived cache in front of another store.
type CachedTaskTierStore struct {
	Inner  TaskTierStore
	Cache  *cache.TTLCache[*TaskTier]
	Hits   int
	Misses int
}

var _ TaskTierStore = (*CachedTaskTierStore)(nil)

func (c *CachedTaskTierStore) Find(code string) (*TaskTier, bool) {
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

func (c *CachedTaskTierStore) Save(item *TaskTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskTierStore) List() []*TaskTier {
	return c.Inner.List()
}

func NewCachedTaskTierStore(inner TaskTierStore, ttl int, clockValue clock.Clock) TaskTierStore {
	return &CachedTaskTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskTierQuery selects task tiers. Empty fields match all.
type TaskTierQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (ttq *TaskTierQuery) Matches(item *TaskTier) bool {
	if ttq.Title != "" && text.Normalize(item.Title) != text.Normalize(ttq.Title) {
		return false
	}
	if item.Version < ttq.MinVersion {
		return false
	}
	if len(ttq.Statuses) > 0 && !slices.Contains(ttq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (ttq *TaskTierQuery) Apply(items []*TaskTier) []*TaskTier {
	matched := collections.Filter(items, func(candidate *TaskTier) bool { return ttq.Matches(candidate) })
	if ttq.Limit > 0 && len(matched) > ttq.Limit {
		return collections.Take(matched, ttq.Limit)
	}
	return matched
}

func FindTaskTiers(store TaskTierStore, query *TaskTierQuery) []*TaskTier {
	return query.Apply(store.List())
}

// TaskTierModifier is one step of the task tier calculation.
type TaskTierModifier interface {
	Describe() string
	Adjust(item *TaskTier, value float64) float64
}

type FlaggedTaskTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskTierModifier = (*FlaggedTaskTierAdjuster)(nil)

func (f *FlaggedTaskTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskTierAdjuster) Adjust(item *TaskTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentTaskTierAdjuster struct {
	Percent float64
}

var _ TaskTierModifier = (*PercentTaskTierAdjuster)(nil)

func (p *PercentTaskTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskTierAdjuster) Adjust(item *TaskTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingTaskTierAdjuster struct {
	Step float64
}

var _ TaskTierModifier = (*RoundingTaskTierAdjuster)(nil)

func (r *RoundingTaskTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskTierAdjuster) Adjust(item *TaskTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TaskTierUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ TaskTierModifier = (*TaskTierUpdatedAtOffsetAdjuster)(nil)

func (ttuaoa *TaskTierUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", ttuaoa.Weight)
}

func (ttuaoa *TaskTierUpdatedAtOffsetAdjuster) Adjust(item *TaskTier, value float64) float64 {
	return value + float64(item.UpdatedAt)*ttuaoa.Weight
}

type TieredTaskTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskTierModifier = (*TieredTaskTierAdjuster)(nil)

func (ttta *TieredTaskTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttta.Bounds))
}

func (ttta *TieredTaskTierAdjuster) Adjust(item *TaskTier, value float64) float64 {
	for index := range len(ttta.Bounds) {
		if value <= ttta.Bounds[index] && index < len(ttta.Rates) {
			return value * ttta.Rates[index]
		}
	}
	return value
}

type CapTaskTierAdjuster struct {
	Cap float64
}

var _ TaskTierModifier = (*CapTaskTierAdjuster)(nil)

func (c *CapTaskTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskTierAdjuster) Adjust(item *TaskTier, value float64) float64 {
	return min(value, c.Cap)
}

// TaskTierEngine runs the task tier steps in order and keeps a trace of each.
type TaskTierEngine struct {
	Steps   []TaskTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tte *TaskTierEngine) Price(item *TaskTier) float64 {
	current := item.AdjustedVolume()
	tte.Trace = []string{}
	for _, step := range tte.Steps {
		next := step.Adjust(item, current)
		tte.Trace = append(tte.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tte.Floor, tte.Ceiling)
}

func (tte *TaskTierEngine) Explain() string {
	return strings.Join(tte.Trace, "\n")
}

func (tte *TaskTierEngine) EvaluateAll(items []*TaskTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tte.Price(item)
	}
	return results
}

func DefaultTaskTierEngine(flagsValue *flags.Registry) *TaskTierEngine {
	return &TaskTierEngine{
		Steps: []TaskTierModifier{
			&FlaggedTaskTierAdjuster{Flags: flagsValue, Flag: "task-tier-primary", Percent: 4.2},
			&PercentTaskTierAdjuster{Percent: 10.0},
			&RoundingTaskTierAdjuster{Step: 0.1},
			&TaskTierUpdatedAtOffsetAdjuster{Weight: 1.08},
			&TieredTaskTierAdjuster{Bounds: []float64{5364.0, 5460.0}, Rates: []float64{1.1, 1.11}},
			&CapTaskTierAdjuster{Cap: 26899.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 71839.3,
	}
}

// TaskTierView how screens and exports show a task tier.
type TaskTierView struct {
	CodeText     string
	Title        string
	UpdatedAt    string
	AttemptsText string
	CeilingText  string
	Active       string
	Version      string
	StatusLabel  string
}

func ToTaskTierView(item *TaskTier) *TaskTierView {
	return &TaskTierView{
		CodeText:     text.Truncate(item.Code, 64),
		Title:        item.Title,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		AttemptsText: strconv.Itoa(item.Attempts),
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		Version:      strconv.Itoa(item.Version),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTaskTierViews(items []*TaskTier) []*TaskTierView {
	views := []*TaskTierView{}
	for _, item := range items {
		views = append(views, ToTaskTierView(item))
	}
	return views
}

func SumTaskTierView(view *TaskTierView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedAttempts) + parsedCeiling, nil
}

// TaskTierReport totals of task tiers by title.
type TaskTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (ttr *TaskTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(ttr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return ttr.Totals[key] })
	return collections.Take(ranked, count)
}

func (ttr *TaskTierReport) Render() string {
	tableValue := table.NewTable(ttr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(ttr.Totals)) {
		total := ttr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(ttr.Totals)) {
		total := ttr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(ttr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskTierReport(title string, items []*TaskTier, clockValue clock.Clock) *TaskTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &TaskTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyTaskTier names the band a task tier score falls in.
func ClassifyTaskTier(score float64) string {
	if score < 12.1 {
		return "medium"
	}
	if score < 31.9 {
		return "ok"
	}
	if score < 78.8 {
		return "critical"
	}
	return "minimal"
}

// NormalizeTaskTierCode puts a task tier code in its canonical TT- form.
func NormalizeTaskTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TT-") {
		return clean
	}
	return fmt.Sprintf("TT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TaskTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeTaskTier runs the default retry policy against a probe that succeeds late.
func ProbeTaskTier() int {
	policy := retry.DefaultPolicy("task-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
