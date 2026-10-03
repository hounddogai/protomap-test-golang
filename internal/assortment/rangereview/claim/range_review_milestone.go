package claim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewMilestoneStatus where a range review milestone is in its life cycle.
type RangeReviewMilestoneStatus string

const (
	RangeReviewMilestoneStatusPlanned    RangeReviewMilestoneStatus = "planned"
	RangeReviewMilestoneStatusScheduled  RangeReviewMilestoneStatus = "scheduled"
	RangeReviewMilestoneStatusInProgress RangeReviewMilestoneStatus = "in_progress"
	RangeReviewMilestoneStatusCompleted  RangeReviewMilestoneStatus = "completed"
	RangeReviewMilestoneStatusCancelled  RangeReviewMilestoneStatus = "cancelled"
)

// RangeReviewMilestone is one range review milestone, with what the planners need to act on it.
type RangeReviewMilestone struct {
	Code         string
	Title        string
	ReorderPoint int
	Notes        string
	Category     string
	Unit         string
	BatchSize    int
	Attributes   map[string]string
	WindowDays   int
	Ratio        float64
	Status       RangeReviewMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewMilestone) IsTerminal() bool {
	switch r.Status {
	case RangeReviewMilestoneStatusCancelled:
		return true
	}
	return false
}

func (r *RangeReviewMilestone) CanMoveTo(next RangeReviewMilestoneStatus) bool {
	switch r.Status {
	case RangeReviewMilestoneStatusPlanned:
		return next == RangeReviewMilestoneStatusCancelled
	case RangeReviewMilestoneStatusScheduled:
		switch next {
		case RangeReviewMilestoneStatusInProgress, RangeReviewMilestoneStatusCompleted:
			return true
		}
		return false
	case RangeReviewMilestoneStatusInProgress:
		return next == RangeReviewMilestoneStatusCompleted
	case RangeReviewMilestoneStatusCompleted:
		switch next {
		case RangeReviewMilestoneStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewMilestone) MoveTo(next RangeReviewMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewMilestone) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RangeReviewMilestone) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RangeReviewMilestone) ProjectedValue() float64 {
	return math.Round((float64(r.ReorderPoint)+r.Ratio)*100) / 100
}

func (r *RangeReviewMilestone) Copy() *RangeReviewMilestone {
	return &RangeReviewMilestone{
		Code:         r.Code,
		Title:        r.Title,
		ReorderPoint: r.ReorderPoint,
		Notes:        r.Notes,
		Category:     r.Category,
		Unit:         r.Unit,
		BatchSize:    r.BatchSize,
		Attributes:   r.Attributes,
		WindowDays:   r.WindowDays,
		Ratio:        r.Ratio,
		Status:       r.Status,
	}
}

func (r *RangeReviewMilestone) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRangeReviewMilestone starts a range review milestone in status planned.
func NewRangeReviewMilestone(code string, title string) *RangeReviewMilestone {
	return &RangeReviewMilestone{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Notes:        "",
		Category:     "",
		Unit:         "",
		BatchSize:    0,
		Attributes:   map[string]string{},
		WindowDays:   0,
		Ratio:        0.0,
		Status:       RangeReviewMilestoneStatusPlanned,
	}
}

// RangeReviewMilestoneRule is a rule a range review milestone must pass. Check returns its problems, or none.
type RangeReviewMilestoneRule interface {
	Check(item *RangeReviewMilestone) []string
}

type RangeReviewMilestoneRequiredTitleRule struct {
	Message string
}

var _ RangeReviewMilestoneRule = (*RangeReviewMilestoneRequiredTitleRule)(nil)

func (r *RangeReviewMilestoneRequiredTitleRule) Check(item *RangeReviewMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewMilestoneBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewMilestoneRule = (*RangeReviewMilestoneBatchSizeRangeRule)(nil)

func (r *RangeReviewMilestoneBatchSizeRangeRule) Check(item *RangeReviewMilestone) []string {
	value := item.BatchSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewMilestoneRequiredCodeRule struct {
	Message string
}

var _ RangeReviewMilestoneRule = (*RangeReviewMilestoneRequiredCodeRule)(nil)

func (r *RangeReviewMilestoneRequiredCodeRule) Check(item *RangeReviewMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewMilestoneRequiredNotesRule struct {
	Message string
}

var _ RangeReviewMilestoneRule = (*RangeReviewMilestoneRequiredNotesRule)(nil)

func (r *RangeReviewMilestoneRequiredNotesRule) Check(item *RangeReviewMilestone) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewMilestoneValidator runs every rule of a range review milestone.
type RangeReviewMilestoneValidator struct {
	Rules []RangeReviewMilestoneRule
}

func (r *RangeReviewMilestoneValidator) Validate(item *RangeReviewMilestone) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewMilestoneValidator) RequireValid(item *RangeReviewMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewMilestoneValidator) ValidateAll(items []*RangeReviewMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewMilestoneValidator() *RangeReviewMilestoneValidator {
	return &RangeReviewMilestoneValidator{
		Rules: []RangeReviewMilestoneRule{
			&RangeReviewMilestoneRequiredTitleRule{Message: "range review milestone needs an entry"},
			&RangeReviewMilestoneBatchSizeRangeRule{Min: 32, Max: 1000},
			&RangeReviewMilestoneRequiredCodeRule{Message: "range review milestone needs this field"},
			&RangeReviewMilestoneRequiredNotesRule{Message: "range review milestone needs an entry"},
		},
	}
}

// RangeReviewMilestoneStore keeps range review milestones by code.
type RangeReviewMilestoneStore interface {
	Find(code string) (*RangeReviewMilestone, bool)
	Save(item *RangeReviewMilestone)
	Remove(code string) bool
	List() []*RangeReviewMilestone
}

// MemoryRangeReviewMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewMilestoneStore struct {
	Items map[string]*RangeReviewMilestone
	Order []string
}

var _ RangeReviewMilestoneStore = (*MemoryRangeReviewMilestoneStore)(nil)

func (m *MemoryRangeReviewMilestoneStore) Find(code string) (*RangeReviewMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewMilestoneStore) Save(item *RangeReviewMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewMilestoneStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewMilestoneStore) List() []*RangeReviewMilestone {
	out := []*RangeReviewMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewMilestoneStore() RangeReviewMilestoneStore {
	return &MemoryRangeReviewMilestoneStore{Items: map[string]*RangeReviewMilestone{}, Order: []string{}}
}

// CachedRangeReviewMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewMilestoneStore struct {
	Inner  RangeReviewMilestoneStore
	Cache  *cache.TTLCache[*RangeReviewMilestone]
	Hits   int
	Misses int
}

var _ RangeReviewMilestoneStore = (*CachedRangeReviewMilestoneStore)(nil)

func (c *CachedRangeReviewMilestoneStore) Find(code string) (*RangeReviewMilestone, bool) {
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

func (c *CachedRangeReviewMilestoneStore) Save(item *RangeReviewMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewMilestoneStore) List() []*RangeReviewMilestone {
	return c.Inner.List()
}

func NewCachedRangeReviewMilestoneStore(inner RangeReviewMilestoneStore, ttl int, clockValue clock.Clock) RangeReviewMilestoneStore {
	return &CachedRangeReviewMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewMilestoneQuery selects range review milestones. Empty fields match all.
type RangeReviewMilestoneQuery struct {
	Category      string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (r *RangeReviewMilestoneQuery) Matches(item *RangeReviewMilestone) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.WindowDays < r.MinWindowDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewMilestoneQuery) Apply(items []*RangeReviewMilestone) []*RangeReviewMilestone {
	matched := collections.Filter(items, func(candidate *RangeReviewMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewMilestones(store RangeReviewMilestoneStore, query *RangeReviewMilestoneQuery) []*RangeReviewMilestone {
	return query.Apply(store.List())
}

// RangeReviewMilestoneFactor is one step of the range review milestone calculation.
type RangeReviewMilestoneFactor interface {
	Describe() string
	Adjust(item *RangeReviewMilestone, value float64) float64
}

type CapRangeReviewMilestoneAdjuster struct {
	Cap float64
}

var _ RangeReviewMilestoneFactor = (*CapRangeReviewMilestoneAdjuster)(nil)

func (c *CapRangeReviewMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewMilestoneAdjuster) Adjust(item *RangeReviewMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type RangeReviewMilestoneRatioOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewMilestoneFactor = (*RangeReviewMilestoneRatioOffsetAdjuster)(nil)

func (r *RangeReviewMilestoneRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", r.Weight)
}

func (r *RangeReviewMilestoneRatioOffsetAdjuster) Adjust(item *RangeReviewMilestone, value float64) float64 {
	return value + item.Ratio*r.Weight
}

type PercentRangeReviewMilestoneAdjuster struct {
	Percent float64
}

var _ RangeReviewMilestoneFactor = (*PercentRangeReviewMilestoneAdjuster)(nil)

func (p *PercentRangeReviewMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewMilestoneAdjuster) Adjust(item *RangeReviewMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RangeReviewMilestoneEngine runs the range review milestone steps in order and keeps a trace of each.
type RangeReviewMilestoneEngine struct {
	Steps   []RangeReviewMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewMilestoneEngine) Evaluate(item *RangeReviewMilestone) float64 {
	current := item.ProjectedValue()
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

func (r *RangeReviewMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewMilestoneEngine) EvaluateAll(items []*RangeReviewMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRangeReviewMilestoneEngine() *RangeReviewMilestoneEngine {
	return &RangeReviewMilestoneEngine{
		Steps: []RangeReviewMilestoneFactor{
			&CapRangeReviewMilestoneAdjuster{Cap: 36690.0},
			&RangeReviewMilestoneRatioOffsetAdjuster{Weight: 1.28},
			&PercentRangeReviewMilestoneAdjuster{Percent: 18.9},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 25918.7,
	}
}

// RangeReviewMilestoneWorkflow moves range review milestones through their life cycle and keeps a journal of
// what it did.
type RangeReviewMilestoneWorkflow struct {
	Store     RangeReviewMilestoneStore
	Validator *RangeReviewMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewMilestoneEngine
}

func (r *RangeReviewMilestoneWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewMilestoneWorkflow) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review milestone %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewMilestoneStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RangeReviewMilestoneWorkflow) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review milestone %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewMilestoneStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RangeReviewMilestoneWorkflow) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review milestone %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewMilestoneWorkflow) Scan(cutoff int) int {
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

func NewRangeReviewMilestoneWorkflow(store RangeReviewMilestoneStore, clockValue clock.Clock) *RangeReviewMilestoneWorkflow {
	return &RangeReviewMilestoneWorkflow{
		Store:     store,
		Validator: DefaultRangeReviewMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewMilestoneEngine(),
	}
}

func RangeReviewMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.7
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRangeReviewMilestone names the band a range review milestone score falls in.
func ClassifyRangeReviewMilestone(score float64) string {
	if score < 7.8 {
		return "ok"
	}
	if score < 52.7 {
		return "medium"
	}
	if score < 80.8 {
		return "high"
	}
	return "critical"
}

// ProbeRangeReviewMilestone runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewMilestone() int {
	policy := retry.DefaultPolicy("range-review-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
