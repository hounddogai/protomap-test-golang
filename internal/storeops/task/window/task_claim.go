package window

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskClaimStatus where a task claim is in its life cycle.
type TaskClaimStatus string

const (
	TaskClaimStatusPlanned    TaskClaimStatus = "planned"
	TaskClaimStatusScheduled  TaskClaimStatus = "scheduled"
	TaskClaimStatusInProgress TaskClaimStatus = "in_progress"
	TaskClaimStatusCompleted  TaskClaimStatus = "completed"
	TaskClaimStatusCancelled  TaskClaimStatus = "cancelled"
)

// TaskClaim is the record of a task claim and its current status.
type TaskClaim struct {
	Code         string
	Title        string
	DiscountRate float64
	Reviewer     string
	Region       string
	Attempts     int
	Status       TaskClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tc *TaskClaim) IsTerminal() bool {
	switch tc.Status {
	case TaskClaimStatusCancelled:
		return true
	}
	return false
}

func (tc *TaskClaim) CanMoveTo(next TaskClaimStatus) bool {
	switch tc.Status {
	case TaskClaimStatusPlanned:
		switch next {
		case TaskClaimStatusCompleted, TaskClaimStatusCancelled:
			return true
		}
		return false
	case TaskClaimStatusScheduled:
		switch next {
		case TaskClaimStatusCancelled:
			return true
		}
		return false
	case TaskClaimStatusInProgress:
		switch next {
		case TaskClaimStatusCompleted, TaskClaimStatusCancelled:
			return true
		}
		return false
	case TaskClaimStatusCompleted:
		return next == TaskClaimStatusCancelled
	}
	return false
}

func (tc *TaskClaim) MoveTo(next TaskClaimStatus) error {
	if !tc.CanMoveTo(next) {
		return fmt.Errorf("task claim %v cannot move from %v to %v", tc.Code, tc.Status, next)
	}
	tc.Status = next
	return nil
}

func (tc *TaskClaim) Label() string {
	return fmt.Sprintf("%v: %v", tc.Code, tc.Title)
}

func (tc *TaskClaim) EffectiveValue() float64 {
	return math.Round((tc.DiscountRate+float64(tc.Attempts))*100) / 100
}

func (tc *TaskClaim) Copy() *TaskClaim {
	return &TaskClaim{
		Code:         tc.Code,
		Title:        tc.Title,
		DiscountRate: tc.DiscountRate,
		Reviewer:     tc.Reviewer,
		Region:       tc.Region,
		Attempts:     tc.Attempts,
		Status:       tc.Status,
	}
}

func (tc *TaskClaim) GroupKey() string {
	return text.Normalize(tc.Region)
}

// NewTaskClaim starts a task claim in status planned.
func NewTaskClaim(code string, title string) *TaskClaim {
	return &TaskClaim{
		Code:         code,
		Title:        title,
		DiscountRate: 0.0,
		Reviewer:     "",
		Region:       "",
		Attempts:     0,
		Status:       TaskClaimStatusPlanned,
	}
}

// TaskClaimRule is a rule a task claim must pass. Check returns its problems, or none.
type TaskClaimRule interface {
	Check(item *TaskClaim) []string
}

type TaskClaimReviewerLengthRule struct {
	MaxLength int
}

var _ TaskClaimRule = (*TaskClaimReviewerLengthRule)(nil)

func (tcrlr *TaskClaimReviewerLengthRule) Check(item *TaskClaim) []string {
	size := len(item.Reviewer)
	if size > tcrlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, tcrlr.MaxLength)}
	}
	return []string{}
}

type TaskClaimRequiredRegionRule struct {
	Message string
}

var _ TaskClaimRule = (*TaskClaimRequiredRegionRule)(nil)

func (tcrrr *TaskClaimRequiredRegionRule) Check(item *TaskClaim) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{tcrrr.Message}
	}
	return []string{}
}

type TaskClaimRequiredCodeRule struct {
	Message string
}

var _ TaskClaimRule = (*TaskClaimRequiredCodeRule)(nil)

func (tcrcr *TaskClaimRequiredCodeRule) Check(item *TaskClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tcrcr.Message}
	}
	return []string{}
}

type TaskClaimAttemptsRangeRule struct {
	Min int
	Max int
}

var _ TaskClaimRule = (*TaskClaimAttemptsRangeRule)(nil)

func (tcarr *TaskClaimAttemptsRangeRule) Check(item *TaskClaim) []string {
	value := item.Attempts
	if value < tcarr.Min || value > tcarr.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, tcarr.Min, tcarr.Max)}
	}
	return []string{}
}

type TaskClaimDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ TaskClaimRule = (*TaskClaimDiscountRateRangeRule)(nil)

func (tcdrrr *TaskClaimDiscountRateRangeRule) Check(item *TaskClaim) []string {
	value := item.DiscountRate
	if value < tcdrrr.Min || value > tcdrrr.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, tcdrrr.Min, tcdrrr.Max)}
	}
	return []string{}
}

type TaskClaimRegionLengthRule struct {
	MaxLength int
}

var _ TaskClaimRule = (*TaskClaimRegionLengthRule)(nil)

func (tcrlr *TaskClaimRegionLengthRule) Check(item *TaskClaim) []string {
	size := len(item.Region)
	if size > tcrlr.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, tcrlr.MaxLength)}
	}
	return []string{}
}

// TaskClaimValidator runs every rule of a task claim.
type TaskClaimValidator struct {
	Rules []TaskClaimRule
}

func (tcv *TaskClaimValidator) Validate(item *TaskClaim) []string {
	problems := []string{}
	for _, rule := range tcv.Rules {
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

func (tcv *TaskClaimValidator) RequireValid(item *TaskClaim) error {
	problems := tcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcv *TaskClaimValidator) ValidateAll(items []*TaskClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskClaimValidator() *TaskClaimValidator {
	return &TaskClaimValidator{
		Rules: []TaskClaimRule{
			&TaskClaimReviewerLengthRule{MaxLength: 80},
			&TaskClaimRequiredRegionRule{Message: "task claim needs an entry"},
			&TaskClaimRequiredCodeRule{Message: "task claim needs this field"},
			&TaskClaimAttemptsRangeRule{Min: 32, Max: 80},
			&TaskClaimDiscountRateRangeRule{Min: 6.8, Max: 601.5},
			&TaskClaimRegionLengthRule{MaxLength: 80},
		},
	}
}

// TaskClaimStore keeps task claims by code.
type TaskClaimStore interface {
	Find(code string) (*TaskClaim, bool)
	Save(item *TaskClaim)
	Remove(code string) bool
	List() []*TaskClaim
}

// MemoryTaskClaimStore keeps records in memory, in the order they were first saved.
type MemoryTaskClaimStore struct {
	Items map[string]*TaskClaim
	Order []string
}

var _ TaskClaimStore = (*MemoryTaskClaimStore)(nil)

func (m *MemoryTaskClaimStore) Find(code string) (*TaskClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskClaimStore) Save(item *TaskClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskClaimStore) Remove(code string) bool {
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

func (m *MemoryTaskClaimStore) List() []*TaskClaim {
	out := []*TaskClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskClaimStore() TaskClaimStore {
	return &MemoryTaskClaimStore{Items: map[string]*TaskClaim{}, Order: []string{}}
}

// CachedTaskClaimStore serves reads from a short-lived cache in front of another store.
type CachedTaskClaimStore struct {
	Inner  TaskClaimStore
	Cache  *cache.TTLCache[*TaskClaim]
	Hits   int
	Misses int
}

var _ TaskClaimStore = (*CachedTaskClaimStore)(nil)

func (c *CachedTaskClaimStore) Find(code string) (*TaskClaim, bool) {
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

func (c *CachedTaskClaimStore) Save(item *TaskClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskClaimStore) List() []*TaskClaim {
	return c.Inner.List()
}

func NewCachedTaskClaimStore(inner TaskClaimStore, ttl int, clockValue clock.Clock) TaskClaimStore {
	return &CachedTaskClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskClaimQuery selects task claims. Empty fields match all.
type TaskClaimQuery struct {
	Region          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (tcq *TaskClaimQuery) Matches(item *TaskClaim) bool {
	if tcq.Region != "" && text.Normalize(item.Region) != text.Normalize(tcq.Region) {
		return false
	}
	if item.DiscountRate < tcq.MinDiscountRate {
		return false
	}
	if len(tcq.Statuses) > 0 && !slices.Contains(tcq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tcq *TaskClaimQuery) Apply(items []*TaskClaim) []*TaskClaim {
	matched := collections.Filter(items, func(candidate *TaskClaim) bool { return tcq.Matches(candidate) })
	if tcq.Limit > 0 && len(matched) > tcq.Limit {
		return collections.Take(matched, tcq.Limit)
	}
	return matched
}

func FindTaskClaims(store TaskClaimStore, query *TaskClaimQuery) []*TaskClaim {
	return query.Apply(store.List())
}

// TaskClaimModifier is one step of the task claim calculation.
type TaskClaimModifier interface {
	Describe() string
	Adjust(item *TaskClaim, value float64) float64
}

type RoundingTaskClaimAdjuster struct {
	Step float64
}

var _ TaskClaimModifier = (*RoundingTaskClaimAdjuster)(nil)

func (r *RoundingTaskClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskClaimAdjuster) Adjust(item *TaskClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapTaskClaimAdjuster struct {
	Cap float64
}

var _ TaskClaimModifier = (*CapTaskClaimAdjuster)(nil)

func (c *CapTaskClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskClaimAdjuster) Adjust(item *TaskClaim, value float64) float64 {
	return min(value, c.Cap)
}

type PercentTaskClaimAdjuster struct {
	Percent float64
}

var _ TaskClaimModifier = (*PercentTaskClaimAdjuster)(nil)

func (p *PercentTaskClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskClaimAdjuster) Adjust(item *TaskClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TaskClaimEngine runs the task claim steps in order and keeps a trace of each.
type TaskClaimEngine struct {
	Steps   []TaskClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tce *TaskClaimEngine) Run(item *TaskClaim) float64 {
	current := item.EffectiveValue()
	tce.Trace = []string{}
	for index := range len(tce.Steps) {
		step := tce.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tce.Trace = append(tce.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tce.Floor {
		return tce.Floor
	}
	if current > tce.Ceiling {
		return tce.Ceiling
	}
	return current
}

func (tce *TaskClaimEngine) Explain() string {
	return strings.Join(tce.Trace, "\n")
}

func (tce *TaskClaimEngine) EvaluateAll(items []*TaskClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tce.Run(item)
	}
	return results
}

func DefaultTaskClaimEngine() *TaskClaimEngine {
	return &TaskClaimEngine{
		Steps: []TaskClaimModifier{
			&RoundingTaskClaimAdjuster{Step: 1.0},
			&CapTaskClaimAdjuster{Cap: 21635.0},
			&PercentTaskClaimAdjuster{Percent: -19.4},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 32838.3,
	}
}

// TaskClaimService moves task claims through their life cycle and keeps a journal of what it did.
type TaskClaimService struct {
	Store     TaskClaimStore
	Validator *TaskClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskClaimEngine
}

func (tcs *TaskClaimService) note(message string) {
	tcs.Journal = append(tcs.Journal, fmt.Sprintf("%v %v", tcs.Clock.Now(), message))
}

func (tcs *TaskClaimService) Advance(code string) error {
	item, ok := tcs.Store.Find(code)
	if !ok {
		return fmt.Errorf("task claim %v not found", code)
	}
	if err := tcs.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskClaimStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tcs.Store.Save(item)
	tcs.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (tcs *TaskClaimService) Close(code string, reason string) error {
	item, ok := tcs.Store.Find(code)
	if !ok {
		return fmt.Errorf("task claim %v not found", code)
	}
	if item.IsTerminal() {
		tcs.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskClaimStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tcs.Store.Save(item)
	tcs.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (tcs *TaskClaimService) Estimate(code string) (float64, error) {
	item, ok := tcs.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task claim %v not found", code)
	}
	result := tcs.Engine.Run(item)
	tcs.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tcs *TaskClaimService) Audit(cutoff int) int {
	changed := 0
	for _, item := range tcs.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tcs.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tcs.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskClaimService(store TaskClaimStore, clockValue clock.Clock) *TaskClaimService {
	return &TaskClaimService{
		Store:     store,
		Validator: DefaultTaskClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskClaimEngine(),
	}
}

// NormalizeTaskClaimCode puts a task claim code in its canonical TC- form.
func NormalizeTaskClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TC-") {
		return clean
	}
	return fmt.Sprintf("TC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// TaskClaimBudgetFit counts how many amounts fit in a budget of 23916.0, in order.
func TaskClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23916.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyTaskClaim names the band a task claim score falls in.
func ClassifyTaskClaim(score float64) string {
	if score < 18.9 {
		return "watch"
	}
	if score < 52.7 {
		return "low"
	}
	if score < 59.5 {
		return "medium"
	}
	if score < 66.8 {
		return "ok"
	}
	return "critical"
}
