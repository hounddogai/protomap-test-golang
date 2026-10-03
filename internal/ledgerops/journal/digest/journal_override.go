package digest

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

// JournalOverrideStatus where a journal override is in its life cycle.
type JournalOverrideStatus string

const (
	JournalOverrideStatusProposed  JournalOverrideStatus = "proposed"
	JournalOverrideStatusApproved  JournalOverrideStatus = "approved"
	JournalOverrideStatusRejected  JournalOverrideStatus = "rejected"
	JournalOverrideStatusWithdrawn JournalOverrideStatus = "withdrawn"
)

// JournalOverride is the record of a journal override and its current status.
type JournalOverride struct {
	Code      string
	Label     string
	BatchSize int
	Priority  int
	Capacity  int
	Status    JournalOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalOverride) IsTerminal() bool {
	switch j.Status {
	case JournalOverrideStatusWithdrawn:
		return true
	}
	return false
}

func (j *JournalOverride) CanMoveTo(next JournalOverrideStatus) bool {
	switch j.Status {
	case JournalOverrideStatusProposed:
		switch next {
		case JournalOverrideStatusApproved:
			return true
		}
		return false
	case JournalOverrideStatusApproved:
		switch next {
		case JournalOverrideStatusRejected:
			return true
		}
		return false
	case JournalOverrideStatusRejected:
		return next == JournalOverrideStatusWithdrawn
	}
	return false
}

func (j *JournalOverride) MoveTo(next JournalOverrideStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal override %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalOverride) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", j.Code, j.Label)
}

func (j *JournalOverride) EffectiveLoad() float64 {
	return math.Round((float64(j.Capacity)-float64(j.BatchSize))*100) / 100
}

func (j *JournalOverride) Copy() *JournalOverride {
	return &JournalOverride{
		Code:      j.Code,
		Label:     j.Label,
		BatchSize: j.BatchSize,
		Priority:  j.Priority,
		Capacity:  j.Capacity,
		Status:    j.Status,
	}
}

func (j *JournalOverride) GroupKey() string {
	return text.Normalize(j.Label)
}

// NewJournalOverride starts a journal override in status proposed.
func NewJournalOverride(code string, label string) *JournalOverride {
	return &JournalOverride{
		Code:      code,
		Label:     label,
		BatchSize: 0,
		Priority:  0,
		Capacity:  0,
		Status:    JournalOverrideStatusProposed,
	}
}

// JournalOverrideRule is a rule a journal override must pass. Check returns its problems, or none.
type JournalOverrideRule interface {
	Check(item *JournalOverride) []string
}

type JournalOverrideCodePrefixRule struct {
	Prefix string
}

var _ JournalOverrideRule = (*JournalOverrideCodePrefixRule)(nil)

func (j *JournalOverrideCodePrefixRule) Check(item *JournalOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalOverrideBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ JournalOverrideRule = (*JournalOverrideBatchSizeRangeRule)(nil)

func (j *JournalOverrideBatchSizeRangeRule) Check(item *JournalOverride) []string {
	value := item.BatchSize
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalOverrideRequiredLabelRule struct {
	Message string
}

var _ JournalOverrideRule = (*JournalOverrideRequiredLabelRule)(nil)

func (j *JournalOverrideRequiredLabelRule) Check(item *JournalOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalOverrideRequiredCodeRule struct {
	Message string
}

var _ JournalOverrideRule = (*JournalOverrideRequiredCodeRule)(nil)

func (j *JournalOverrideRequiredCodeRule) Check(item *JournalOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalOverrideValidator runs every rule of a journal override.
type JournalOverrideValidator struct {
	Rules []JournalOverrideRule
}

func (j *JournalOverrideValidator) Validate(item *JournalOverride) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalOverrideValidator) RequireValid(item *JournalOverride) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalOverrideValidator) ValidateAll(items []*JournalOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalOverrideValidator() *JournalOverrideValidator {
	return &JournalOverrideValidator{
		Rules: []JournalOverrideRule{
			&JournalOverrideCodePrefixRule{Prefix: "ACM"},
			&JournalOverrideBatchSizeRangeRule{Min: 80, Max: 80},
			&JournalOverrideRequiredLabelRule{Message: "journal override needs an entry"},
			&JournalOverrideRequiredCodeRule{Message: "journal override needs a value"},
		},
	}
}

// JournalOverrideStore keeps journal overrides by code.
type JournalOverrideStore interface {
	Find(code string) (*JournalOverride, bool)
	Save(item *JournalOverride)
	Remove(code string) bool
	List() []*JournalOverride
}

// MemoryJournalOverrideStore keeps records in memory, in the order they were first saved.
type MemoryJournalOverrideStore struct {
	Items map[string]*JournalOverride
	Order []string
}

var _ JournalOverrideStore = (*MemoryJournalOverrideStore)(nil)

func (m *MemoryJournalOverrideStore) Find(code string) (*JournalOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalOverrideStore) Save(item *JournalOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalOverrideStore) Remove(code string) bool {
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

func (m *MemoryJournalOverrideStore) List() []*JournalOverride {
	out := []*JournalOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalOverrideStore() JournalOverrideStore {
	return &MemoryJournalOverrideStore{Items: map[string]*JournalOverride{}, Order: []string{}}
}

// CachedJournalOverrideStore serves reads from a short-lived cache in front of another store.
type CachedJournalOverrideStore struct {
	Inner  JournalOverrideStore
	Cache  *cache.TTLCache[*JournalOverride]
	Hits   int
	Misses int
}

var _ JournalOverrideStore = (*CachedJournalOverrideStore)(nil)

func (c *CachedJournalOverrideStore) Find(code string) (*JournalOverride, bool) {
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

func (c *CachedJournalOverrideStore) Save(item *JournalOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalOverrideStore) List() []*JournalOverride {
	return c.Inner.List()
}

func NewCachedJournalOverrideStore(inner JournalOverrideStore, ttl int, clockValue clock.Clock) JournalOverrideStore {
	return &CachedJournalOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalOverride](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalOverrideQuery selects journal overrides. Empty fields match all.
type JournalOverrideQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (j *JournalOverrideQuery) Matches(item *JournalOverride) bool {
	if j.Label != "" && text.Normalize(item.Label) != text.Normalize(j.Label) {
		return false
	}
	if item.Priority < j.MinPriority {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalOverrideQuery) Apply(items []*JournalOverride) []*JournalOverride {
	matched := collections.Filter(items, func(candidate *JournalOverride) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalOverrides(store JournalOverrideStore, query *JournalOverrideQuery) []*JournalOverride {
	return query.Apply(store.List())
}

// JournalOverrideAdjuster is one step of the journal override calculation.
type JournalOverrideAdjuster interface {
	Describe() string
	Adjust(item *JournalOverride, value float64) float64
}

type CapJournalOverrideAdjuster struct {
	Cap float64
}

var _ JournalOverrideAdjuster = (*CapJournalOverrideAdjuster)(nil)

func (c *CapJournalOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalOverrideAdjuster) Adjust(item *JournalOverride, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedJournalOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalOverrideAdjuster = (*FlaggedJournalOverrideAdjuster)(nil)

func (f *FlaggedJournalOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalOverrideAdjuster) Adjust(item *JournalOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingJournalOverrideAdjuster struct {
	Step float64
}

var _ JournalOverrideAdjuster = (*RoundingJournalOverrideAdjuster)(nil)

func (r *RoundingJournalOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalOverrideAdjuster) Adjust(item *JournalOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type JournalOverridePriorityOffsetAdjuster struct {
	Weight float64
}

var _ JournalOverrideAdjuster = (*JournalOverridePriorityOffsetAdjuster)(nil)

func (j *JournalOverridePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", j.Weight)
}

func (j *JournalOverridePriorityOffsetAdjuster) Adjust(item *JournalOverride, value float64) float64 {
	return value + float64(item.Priority)*j.Weight
}

// JournalOverrideEngine runs the journal override steps in order and keeps a trace of each.
type JournalOverrideEngine struct {
	Steps   []JournalOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalOverrideEngine) Compute(item *JournalOverride) float64 {
	current := item.EffectiveLoad()
	j.Trace = []string{}
	for index := range len(j.Steps) {
		step := j.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			j.Trace = append(j.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < j.Floor {
		return j.Floor
	}
	if current > j.Ceiling {
		return j.Ceiling
	}
	return current
}

func (j *JournalOverrideEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalOverrideEngine) EvaluateAll(items []*JournalOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalOverrideEngine(flagsValue *flags.Registry) *JournalOverrideEngine {
	return &JournalOverrideEngine{
		Steps: []JournalOverrideAdjuster{
			&CapJournalOverrideAdjuster{Cap: 4737.0},
			&FlaggedJournalOverrideAdjuster{Flags: flagsValue, Flag: "journal-override-batched", Percent: 6.3},
			&RoundingJournalOverrideAdjuster{Step: 0.5},
			&JournalOverridePriorityOffsetAdjuster{Weight: 1.95},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 89402.5,
	}
}

// JournalOverrideView how screens and exports show a journal override.
type JournalOverrideView struct {
	CodeText    string
	Label       string
	BatchSize   string
	Priority    string
	Capacity    string
	StatusLabel string
}

func ToJournalOverrideView(item *JournalOverride) *JournalOverrideView {
	return &JournalOverrideView{
		CodeText:    item.Code,
		Label:       item.Label,
		BatchSize:   strconv.Itoa(item.BatchSize),
		Priority:    strconv.Itoa(item.Priority),
		Capacity:    strconv.Itoa(item.Capacity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToJournalOverrideViews(items []*JournalOverride) []*JournalOverrideView {
	views := []*JournalOverrideView{}
	for _, item := range items {
		views = append(views, ToJournalOverrideView(item))
	}
	return views
}

func SumJournalOverrideView(view *JournalOverrideView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedPriority) + float64(parsedCapacity), nil
}

// JournalOverrideReport totals of journal overrides by label.
type JournalOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalOverrideReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalOverrideReport(title string, items []*JournalOverride, clockValue clock.Clock) *JournalOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &JournalOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func JournalOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ClassifyJournalOverride names the band a journal override score falls in.
func ClassifyJournalOverride(score float64) string {
	if score < 14.5 {
		return "watch"
	}
	if score < 22.8 {
		return "elevated"
	}
	return "ok"
}
