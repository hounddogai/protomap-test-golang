package reservation

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalScheduleStatus where a journal schedule is in its life cycle.
type JournalScheduleStatus string

const (
	JournalScheduleStatusOpen     JournalScheduleStatus = "open"
	JournalScheduleStatusInReview JournalScheduleStatus = "in_review"
	JournalScheduleStatusResolved JournalScheduleStatus = "resolved"
	JournalScheduleStatusReopened JournalScheduleStatus = "reopened"
	JournalScheduleStatusArchived JournalScheduleStatus = "archived"
)

// JournalSchedule is the record of a journal schedule and its current status.
type JournalSchedule struct {
	Code      string
	Name      string
	Reviewer  string
	Country   string
	Active    bool
	CreatedAt int
	StartsAt  int
	Status    JournalScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalSchedule) IsTerminal() bool {
	switch j.Status {
	case JournalScheduleStatusArchived:
		return true
	}
	return false
}

func (j *JournalSchedule) CanMoveTo(next JournalScheduleStatus) bool {
	switch j.Status {
	case JournalScheduleStatusOpen:
		return next == JournalScheduleStatusInReview || next == JournalScheduleStatusResolved
	case JournalScheduleStatusInReview:
		switch next {
		case JournalScheduleStatusReopened, JournalScheduleStatusArchived:
			return true
		}
		return false
	case JournalScheduleStatusResolved:
		return next == JournalScheduleStatusReopened || next == JournalScheduleStatusArchived
	case JournalScheduleStatusReopened:
		switch next {
		case JournalScheduleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (j *JournalSchedule) MoveTo(next JournalScheduleStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal schedule %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.CreatedAt = int(time.Now().Unix())
	return nil
}

func (j *JournalSchedule) Label() string {
	return fmt.Sprintf("%v / %v", j.Code, j.Name)
}

func (j *JournalSchedule) ProjectedValue() float64 {
	return math.Round((float64(j.CreatedAt)+float64(j.StartsAt))*100) / 100
}

func (j *JournalSchedule) Copy() *JournalSchedule {
	return &JournalSchedule{
		Code:      j.Code,
		Name:      j.Name,
		Reviewer:  j.Reviewer,
		Country:   j.Country,
		Active:    j.Active,
		CreatedAt: j.CreatedAt,
		StartsAt:  j.StartsAt,
		Status:    j.Status,
	}
}

func (j *JournalSchedule) GroupKey() string {
	return text.Normalize(j.Country)
}

// NewJournalSchedule starts a journal schedule in status open.
func NewJournalSchedule(code string, name string) *JournalSchedule {
	return &JournalSchedule{
		Code:      code,
		Name:      name,
		Reviewer:  "",
		Country:   "",
		Active:    false,
		CreatedAt: 0,
		StartsAt:  0,
		Status:    JournalScheduleStatusOpen,
	}
}

// JournalScheduleRule is a rule a journal schedule must pass. Check returns its problems, or none.
type JournalScheduleRule interface {
	Check(item *JournalSchedule) []string
}

type JournalScheduleNameLengthRule struct {
	MaxLength int
}

var _ JournalScheduleRule = (*JournalScheduleNameLengthRule)(nil)

func (j *JournalScheduleNameLengthRule) Check(item *JournalSchedule) []string {
	size := len(item.Name)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalScheduleCodePrefixRule struct {
	Prefix string
}

var _ JournalScheduleRule = (*JournalScheduleCodePrefixRule)(nil)

func (j *JournalScheduleCodePrefixRule) Check(item *JournalSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalScheduleCodeLengthRule struct {
	MaxLength int
}

var _ JournalScheduleRule = (*JournalScheduleCodeLengthRule)(nil)

func (j *JournalScheduleCodeLengthRule) Check(item *JournalSchedule) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalScheduleStartsAtRangeRule struct {
	Min int
	Max int
}

var _ JournalScheduleRule = (*JournalScheduleStartsAtRangeRule)(nil)

func (j *JournalScheduleStartsAtRangeRule) Check(item *JournalSchedule) []string {
	value := item.StartsAt
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, j.Max))
	}
	return problems
}

type JournalScheduleRequiredNameRule struct {
	Message string
}

var _ JournalScheduleRule = (*JournalScheduleRequiredNameRule)(nil)

func (j *JournalScheduleRequiredNameRule) Check(item *JournalSchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalScheduleValidator runs every rule of a journal schedule.
type JournalScheduleValidator struct {
	Rules []JournalScheduleRule
}

func (j *JournalScheduleValidator) Validate(item *JournalSchedule) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalScheduleValidator) RequireValid(item *JournalSchedule) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalScheduleValidator) ValidateAll(items []*JournalSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalScheduleValidator() *JournalScheduleValidator {
	return &JournalScheduleValidator{
		Rules: []JournalScheduleRule{
			&JournalScheduleNameLengthRule{MaxLength: 64},
			&JournalScheduleCodePrefixRule{Prefix: "X"},
			&JournalScheduleCodeLengthRule{MaxLength: 255},
			&JournalScheduleStartsAtRangeRule{Min: 16, Max: 120},
			&JournalScheduleRequiredNameRule{Message: "journal schedule needs an entry"},
		},
	}
}

// JournalScheduleStore keeps journal schedules by code.
type JournalScheduleStore interface {
	Find(code string) (*JournalSchedule, bool)
	Save(item *JournalSchedule)
	Remove(code string) bool
	List() []*JournalSchedule
}

// MemoryJournalScheduleStore keeps records in memory, in the order they were first saved.
type MemoryJournalScheduleStore struct {
	Items map[string]*JournalSchedule
	Order []string
}

var _ JournalScheduleStore = (*MemoryJournalScheduleStore)(nil)

func (m *MemoryJournalScheduleStore) Find(code string) (*JournalSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalScheduleStore) Save(item *JournalSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalScheduleStore) Remove(code string) bool {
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

func (m *MemoryJournalScheduleStore) List() []*JournalSchedule {
	out := []*JournalSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalScheduleStore() JournalScheduleStore {
	return &MemoryJournalScheduleStore{Items: map[string]*JournalSchedule{}, Order: []string{}}
}

// CachedJournalScheduleStore serves reads from a short-lived cache in front of another store.
type CachedJournalScheduleStore struct {
	Inner  JournalScheduleStore
	Cache  *cache.TTLCache[*JournalSchedule]
	Hits   int
	Misses int
}

var _ JournalScheduleStore = (*CachedJournalScheduleStore)(nil)

func (c *CachedJournalScheduleStore) Find(code string) (*JournalSchedule, bool) {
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

func (c *CachedJournalScheduleStore) Save(item *JournalSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalScheduleStore) List() []*JournalSchedule {
	return c.Inner.List()
}

func NewCachedJournalScheduleStore(inner JournalScheduleStore, ttl int, clockValue clock.Clock) JournalScheduleStore {
	return &CachedJournalScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalSchedule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalScheduleQuery selects journal schedules. Empty fields match all.
type JournalScheduleQuery struct {
	Country      string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (j *JournalScheduleQuery) Matches(item *JournalSchedule) bool {
	if j.Country != "" && text.Normalize(item.Country) != text.Normalize(j.Country) {
		return false
	}
	if item.CreatedAt < j.MinCreatedAt {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalScheduleQuery) Apply(items []*JournalSchedule) []*JournalSchedule {
	matched := collections.Filter(items, func(candidate *JournalSchedule) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalSchedules(store JournalScheduleStore, query *JournalScheduleQuery) []*JournalSchedule {
	return query.Apply(store.List())
}

// JournalScheduleAdjuster is one step of the journal schedule calculation.
type JournalScheduleAdjuster interface {
	Describe() string
	Adjust(item *JournalSchedule, value float64) float64
}

type PercentJournalScheduleAdjuster struct {
	Percent float64
}

var _ JournalScheduleAdjuster = (*PercentJournalScheduleAdjuster)(nil)

func (p *PercentJournalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalScheduleAdjuster) Adjust(item *JournalSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CountryJournalScheduleAdjuster struct {
	Factors map[string]float64
}

var _ JournalScheduleAdjuster = (*CountryJournalScheduleAdjuster)(nil)

func (c *CountryJournalScheduleAdjuster) Describe() string {
	return "by country"
}

func (c *CountryJournalScheduleAdjuster) Adjust(item *JournalSchedule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingJournalScheduleAdjuster struct {
	Step float64
}

var _ JournalScheduleAdjuster = (*RoundingJournalScheduleAdjuster)(nil)

func (r *RoundingJournalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalScheduleAdjuster) Adjust(item *JournalSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapJournalScheduleAdjuster struct {
	Cap float64
}

var _ JournalScheduleAdjuster = (*CapJournalScheduleAdjuster)(nil)

func (c *CapJournalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalScheduleAdjuster) Adjust(item *JournalSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredJournalScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalScheduleAdjuster = (*TieredJournalScheduleAdjuster)(nil)

func (tjsa *TieredJournalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjsa.Bounds))
}

func (tjsa *TieredJournalScheduleAdjuster) Adjust(item *JournalSchedule, value float64) float64 {
	for index := range len(tjsa.Bounds) {
		if value <= tjsa.Bounds[index] && index < len(tjsa.Rates) {
			return value * tjsa.Rates[index]
		}
	}
	return value
}

// JournalScheduleEngine runs the journal schedule steps in order and keeps a trace of each.
type JournalScheduleEngine struct {
	Steps   []JournalScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalScheduleEngine) Compute(item *JournalSchedule) float64 {
	current := item.ProjectedValue()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalScheduleEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalScheduleEngine) EvaluateAll(items []*JournalSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalScheduleEngine() *JournalScheduleEngine {
	return &JournalScheduleEngine{
		Steps: []JournalScheduleAdjuster{
			&PercentJournalScheduleAdjuster{Percent: 17.3},
			&CountryJournalScheduleAdjuster{Factors: map[string]float64{"online": 0.95, "west": 0.95}},
			&RoundingJournalScheduleAdjuster{Step: 1.0},
			&CapJournalScheduleAdjuster{Cap: 31993.0},
			&TieredJournalScheduleAdjuster{
				Bounds: []float64{183.0, 5304.0, 5356.0, 9981.0},
				Rates:  []float64{1.0, 1.09, 1.2, 0.83},
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 80548.6,
	}
}

// JournalScheduleService moves journal schedules through their life cycle and keeps a journal of what it did.
type JournalScheduleService struct {
	Store     JournalScheduleStore
	Validator *JournalScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalScheduleEngine
}

func (j *JournalScheduleService) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalScheduleService) Open(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal schedule %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalScheduleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (j *JournalScheduleService) Retire(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal schedule %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalScheduleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (j *JournalScheduleService) Evaluate(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal schedule %v not found", code)
	}
	result := j.Engine.Compute(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalScheduleService) Audit(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalScheduleService(store JournalScheduleStore, clockValue clock.Clock) *JournalScheduleService {
	return &JournalScheduleService{
		Store:     store,
		Validator: DefaultJournalScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalScheduleEngine(),
	}
}

func MergeJournalScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// JournalScheduleBudgetFit counts how many amounts fit in a budget of 29911.0, in order.
func JournalScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29911.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func JournalScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeJournalSchedule runs the default retry policy against a probe that succeeds late.
func ProbeJournalSchedule() int {
	policy := retry.DefaultPolicy("journal-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
