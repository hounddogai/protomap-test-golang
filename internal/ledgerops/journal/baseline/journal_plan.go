package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalPlanStatus where a journal plan is in its life cycle.
type JournalPlanStatus string

const (
	JournalPlanStatusIdle     JournalPlanStatus = "idle"
	JournalPlanStatusWarming  JournalPlanStatus = "warming"
	JournalPlanStatusReady    JournalPlanStatus = "ready"
	JournalPlanStatusDraining JournalPlanStatus = "draining"
	JournalPlanStatusStopped  JournalPlanStatus = "stopped"
)

// JournalPlan is one journal plan, with what the planners need to act on it.
type JournalPlan struct {
	Code         string
	Title        string
	FloorValue   float64
	LeadTimeDays int
	ListPrice    float64
	Weight       float64
	Status       JournalPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalPlan) IsTerminal() bool {
	switch j.Status {
	case JournalPlanStatusStopped:
		return true
	}
	return false
}

func (j *JournalPlan) CanMoveTo(next JournalPlanStatus) bool {
	switch j.Status {
	case JournalPlanStatusIdle:
		return next == JournalPlanStatusWarming || next == JournalPlanStatusDraining
	case JournalPlanStatusWarming:
		switch next {
		case JournalPlanStatusReady, JournalPlanStatusStopped:
			return true
		}
		return false
	case JournalPlanStatusReady:
		return next == JournalPlanStatusDraining || next == JournalPlanStatusStopped
	case JournalPlanStatusDraining:
		switch next {
		case JournalPlanStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (j *JournalPlan) MoveTo(next JournalPlanStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal plan %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalPlan) Label() string {
	return fmt.Sprintf("%v [%v]", j.Code, j.Title)
}

func (j *JournalPlan) WeightedLoad() float64 {
	return math.Round(j.FloorValue*j.ListPrice*100) / 100
}

func (j *JournalPlan) Copy() *JournalPlan {
	return &JournalPlan{
		Code:         j.Code,
		Title:        j.Title,
		FloorValue:   j.FloorValue,
		LeadTimeDays: j.LeadTimeDays,
		ListPrice:    j.ListPrice,
		Weight:       j.Weight,
		Status:       j.Status,
	}
}

func (j *JournalPlan) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalPlan starts a journal plan in status idle.
func NewJournalPlan(code string, title string) *JournalPlan {
	return &JournalPlan{
		Code:         code,
		Title:        title,
		FloorValue:   0.0,
		LeadTimeDays: 0,
		ListPrice:    0.0,
		Weight:       0.0,
		Status:       JournalPlanStatusIdle,
	}
}

// JournalPlanRule is a rule a journal plan must pass. Check returns its problems, or none.
type JournalPlanRule interface {
	Check(item *JournalPlan) []string
}

type JournalPlanLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ JournalPlanRule = (*JournalPlanLeadTimeDaysRangeRule)(nil)

func (j *JournalPlanLeadTimeDaysRangeRule) Check(item *JournalPlan) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, j.Max))
	}
	return problems
}

type JournalPlanCodeLengthRule struct {
	MaxLength int
}

var _ JournalPlanRule = (*JournalPlanCodeLengthRule)(nil)

func (j *JournalPlanCodeLengthRule) Check(item *JournalPlan) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalPlanAllowedCodeRule struct {
	Allowed []string
}

var _ JournalPlanRule = (*JournalPlanAllowedCodeRule)(nil)

func (j *JournalPlanAllowedCodeRule) Check(item *JournalPlan) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type JournalPlanTitleLengthRule struct {
	MaxLength int
}

var _ JournalPlanRule = (*JournalPlanTitleLengthRule)(nil)

func (j *JournalPlanTitleLengthRule) Check(item *JournalPlan) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalPlanRequiredTitleRule struct {
	Message string
}

var _ JournalPlanRule = (*JournalPlanRequiredTitleRule)(nil)

func (j *JournalPlanRequiredTitleRule) Check(item *JournalPlan) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalPlanRequiredCodeRule struct {
	Message string
}

var _ JournalPlanRule = (*JournalPlanRequiredCodeRule)(nil)

func (j *JournalPlanRequiredCodeRule) Check(item *JournalPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalPlanValidator runs every rule of a journal plan.
type JournalPlanValidator struct {
	Rules []JournalPlanRule
}

func (j *JournalPlanValidator) Validate(item *JournalPlan) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalPlanValidator) RequireValid(item *JournalPlan) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalPlanValidator) ValidateAll(items []*JournalPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalPlanValidator() *JournalPlanValidator {
	return &JournalPlanValidator{
		Rules: []JournalPlanRule{
			&JournalPlanLeadTimeDaysRangeRule{Min: 3600, Max: 3600},
			&JournalPlanCodeLengthRule{MaxLength: 16},
			&JournalPlanAllowedCodeRule{Allowed: []string{"capped"}},
			&JournalPlanTitleLengthRule{MaxLength: 3600},
			&JournalPlanRequiredTitleRule{Message: "journal plan needs an entry"},
			&JournalPlanRequiredCodeRule{Message: "journal plan needs this field"},
		},
	}
}

// JournalPlanStore keeps journal plans by code.
type JournalPlanStore interface {
	Find(code string) (*JournalPlan, bool)
	Save(item *JournalPlan)
	Remove(code string) bool
	List() []*JournalPlan
}

// MemoryJournalPlanStore keeps records in memory, in the order they were first saved.
type MemoryJournalPlanStore struct {
	Items map[string]*JournalPlan
	Order []string
}

var _ JournalPlanStore = (*MemoryJournalPlanStore)(nil)

func (m *MemoryJournalPlanStore) Find(code string) (*JournalPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalPlanStore) Save(item *JournalPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalPlanStore) Remove(code string) bool {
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

func (m *MemoryJournalPlanStore) List() []*JournalPlan {
	out := []*JournalPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalPlanStore() JournalPlanStore {
	return &MemoryJournalPlanStore{Items: map[string]*JournalPlan{}, Order: []string{}}
}

// CachedJournalPlanStore serves reads from a short-lived cache in front of another store.
type CachedJournalPlanStore struct {
	Inner  JournalPlanStore
	Cache  *cache.TTLCache[*JournalPlan]
	Hits   int
	Misses int
}

var _ JournalPlanStore = (*CachedJournalPlanStore)(nil)

func (c *CachedJournalPlanStore) Find(code string) (*JournalPlan, bool) {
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

func (c *CachedJournalPlanStore) Save(item *JournalPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalPlanStore) List() []*JournalPlan {
	return c.Inner.List()
}

func NewCachedJournalPlanStore(inner JournalPlanStore, ttl int, clockValue clock.Clock) JournalPlanStore {
	return &CachedJournalPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalPlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalPlanQuery selects journal plans. Empty fields match all.
type JournalPlanQuery struct {
	Title     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (j *JournalPlanQuery) Matches(item *JournalPlan) bool {
	if j.Title != "" && text.Normalize(item.Title) != text.Normalize(j.Title) {
		return false
	}
	if item.Weight < j.MinWeight {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalPlanQuery) Apply(items []*JournalPlan) []*JournalPlan {
	matched := collections.Filter(items, func(candidate *JournalPlan) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalPlans(store JournalPlanStore, query *JournalPlanQuery) []*JournalPlan {
	return query.Apply(store.List())
}

// JournalPlanModifier is one step of the journal plan calculation.
type JournalPlanModifier interface {
	Describe() string
	Adjust(item *JournalPlan, value float64) float64
}

type CapJournalPlanAdjuster struct {
	Cap float64
}

var _ JournalPlanModifier = (*CapJournalPlanAdjuster)(nil)

func (c *CapJournalPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalPlanAdjuster) Adjust(item *JournalPlan, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingJournalPlanAdjuster struct {
	Step float64
}

var _ JournalPlanModifier = (*RoundingJournalPlanAdjuster)(nil)

func (r *RoundingJournalPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalPlanAdjuster) Adjust(item *JournalPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type JournalPlanLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ JournalPlanModifier = (*JournalPlanLeadTimeDaysOffsetAdjuster)(nil)

func (j *JournalPlanLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", j.Weight)
}

func (j *JournalPlanLeadTimeDaysOffsetAdjuster) Adjust(item *JournalPlan, value float64) float64 {
	return value + float64(item.LeadTimeDays)*j.Weight
}

// JournalPlanEngine runs the journal plan steps in order and keeps a trace of each.
type JournalPlanEngine struct {
	Steps   []JournalPlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalPlanEngine) Price(item *JournalPlan) float64 {
	current := item.WeightedLoad()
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

func (j *JournalPlanEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalPlanEngine) EvaluateAll(items []*JournalPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Price(item)
	}
	return results
}

func DefaultJournalPlanEngine() *JournalPlanEngine {
	return &JournalPlanEngine{
		Steps: []JournalPlanModifier{
			&CapJournalPlanAdjuster{Cap: 22344.0},
			&RoundingJournalPlanAdjuster{Step: 0.25},
			&JournalPlanLeadTimeDaysOffsetAdjuster{Weight: 1.31},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 74368.8,
	}
}

// JournalPlanReport totals of journal plans by title.
type JournalPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalPlanReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"title", "count", "total", "share"})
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

func BuildJournalPlanReport(title string, items []*JournalPlan, clockValue clock.Clock) *JournalPlanReport {
	groups := collections.GroupBy(items, func(entry *JournalPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalPlan) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// JournalPlanDesk moves journal plans through their life cycle and keeps a journal of what it did.
type JournalPlanDesk struct {
	Store     JournalPlanStore
	Validator *JournalPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalPlanEngine
}

func (j *JournalPlanDesk) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalPlanDesk) Advance(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal plan %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalPlanStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (j *JournalPlanDesk) Finish(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal plan %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalPlanStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (j *JournalPlanDesk) Score(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal plan %v not found", code)
	}
	result := j.Engine.Price(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalPlanDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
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

func NewJournalPlanDesk(store JournalPlanStore, clockValue clock.Clock) *JournalPlanDesk {
	return &JournalPlanDesk{
		Store:     store,
		Validator: DefaultJournalPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalPlanEngine(),
	}
}

// NormalizeJournalPlanCode puts a journal plan code in its canonical JP- form.
func NormalizeJournalPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JP-") {
		return clean
	}
	return fmt.Sprintf("JP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func JournalPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// JournalPlanBudgetFit counts how many amounts fit in a budget of 98914.0, in order.
func JournalPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98914.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
