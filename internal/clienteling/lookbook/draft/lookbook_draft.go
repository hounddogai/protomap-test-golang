// Package draft holds the lookbook draft records of clienteling's lookbook work, and the rules, stores, and
// calculations around them.
package draft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookDraftStatus where a lookbook draft is in its life cycle.
type LookbookDraftStatus string

const (
	LookbookDraftStatusIdle     LookbookDraftStatus = "idle"
	LookbookDraftStatusWarming  LookbookDraftStatus = "warming"
	LookbookDraftStatusReady    LookbookDraftStatus = "ready"
	LookbookDraftStatusDraining LookbookDraftStatus = "draining"
	LookbookDraftStatusStopped  LookbookDraftStatus = "stopped"
)

// LookbookDraft is a lookbook draft. Its code is unique within a tenant.
type LookbookDraft struct {
	Code         string
	Name         string
	Quantity     int
	Priority     int
	Reviewer     string
	UpdatedAt    int
	Tags         []string
	Sequence     int
	Budget       float64
	LeadTimeDays int
	Status       LookbookDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookDraft) IsTerminal() bool {
	switch l.Status {
	case LookbookDraftStatusStopped:
		return true
	}
	return false
}

func (l *LookbookDraft) CanMoveTo(next LookbookDraftStatus) bool {
	switch l.Status {
	case LookbookDraftStatusIdle:
		switch next {
		case LookbookDraftStatusDraining:
			return true
		}
		return false
	case LookbookDraftStatusWarming:
		return next == LookbookDraftStatusDraining || next == LookbookDraftStatusStopped
	case LookbookDraftStatusReady:
		return next == LookbookDraftStatusDraining
	case LookbookDraftStatusDraining:
		switch next {
		case LookbookDraftStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookDraft) MoveTo(next LookbookDraftStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook draft %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookDraft) Label() string {
	return fmt.Sprintf("%v %v", "lookbook draft", l.Code)
}

func (l *LookbookDraft) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LookbookDraft) AdjustedTotal() float64 {
	return math.Round((float64(l.Priority)-float64(l.Quantity))*100) / 100
}

func (l *LookbookDraft) Copy() *LookbookDraft {
	return &LookbookDraft{
		Code:         l.Code,
		Name:         l.Name,
		Quantity:     l.Quantity,
		Priority:     l.Priority,
		Reviewer:     l.Reviewer,
		UpdatedAt:    l.UpdatedAt,
		Tags:         l.Tags,
		Sequence:     l.Sequence,
		Budget:       l.Budget,
		LeadTimeDays: l.LeadTimeDays,
		Status:       l.Status,
	}
}

func (l *LookbookDraft) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLookbookDraft starts a lookbook draft in status idle.
func NewLookbookDraft(code string, name string) *LookbookDraft {
	return &LookbookDraft{
		Code:         code,
		Name:         name,
		Quantity:     0,
		Priority:     0,
		Reviewer:     "",
		UpdatedAt:    0,
		Tags:         []string{},
		Sequence:     0,
		Budget:       0.0,
		LeadTimeDays: 0,
		Status:       LookbookDraftStatusIdle,
	}
}

// LookbookDraftRule is a rule a lookbook draft must pass. Check returns its problems, or none.
type LookbookDraftRule interface {
	Check(item *LookbookDraft) []string
}

type LookbookDraftCodeLengthRule struct {
	MaxLength int
}

var _ LookbookDraftRule = (*LookbookDraftCodeLengthRule)(nil)

func (l *LookbookDraftCodeLengthRule) Check(item *LookbookDraft) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookDraftCodePrefixRule struct {
	Prefix string
}

var _ LookbookDraftRule = (*LookbookDraftCodePrefixRule)(nil)

func (l *LookbookDraftCodePrefixRule) Check(item *LookbookDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LookbookDraftPriorityRangeRule struct {
	Min int
	Max int
}

var _ LookbookDraftRule = (*LookbookDraftPriorityRangeRule)(nil)

func (l *LookbookDraftPriorityRangeRule) Check(item *LookbookDraft) []string {
	value := item.Priority
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, l.Max))
	}
	return problems
}

// LookbookDraftValidator runs every rule of a lookbook draft.
type LookbookDraftValidator struct {
	Rules []LookbookDraftRule
}

func (l *LookbookDraftValidator) Validate(item *LookbookDraft) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookDraftValidator) RequireValid(item *LookbookDraft) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookDraftValidator) ValidateAll(items []*LookbookDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookDraftValidator() *LookbookDraftValidator {
	return &LookbookDraftValidator{
		Rules: []LookbookDraftRule{
			&LookbookDraftCodeLengthRule{MaxLength: 3600},
			&LookbookDraftCodePrefixRule{Prefix: "ACM"},
			&LookbookDraftPriorityRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// LookbookDraftStore keeps lookbook drafts by code.
type LookbookDraftStore interface {
	Find(code string) (*LookbookDraft, bool)
	Save(item *LookbookDraft)
	Remove(code string) bool
	List() []*LookbookDraft
}

// MemoryLookbookDraftStore keeps records in memory, in the order they were first saved.
type MemoryLookbookDraftStore struct {
	Items map[string]*LookbookDraft
	Order []string
}

var _ LookbookDraftStore = (*MemoryLookbookDraftStore)(nil)

func (m *MemoryLookbookDraftStore) Find(code string) (*LookbookDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookDraftStore) Save(item *LookbookDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookDraftStore) Remove(code string) bool {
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

func (m *MemoryLookbookDraftStore) List() []*LookbookDraft {
	out := []*LookbookDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookDraftStore() LookbookDraftStore {
	return &MemoryLookbookDraftStore{Items: map[string]*LookbookDraft{}, Order: []string{}}
}

// CachedLookbookDraftStore serves reads from a short-lived cache in front of another store.
type CachedLookbookDraftStore struct {
	Inner  LookbookDraftStore
	Cache  *cache.TTLCache[*LookbookDraft]
	Hits   int
	Misses int
}

var _ LookbookDraftStore = (*CachedLookbookDraftStore)(nil)

func (c *CachedLookbookDraftStore) Find(code string) (*LookbookDraft, bool) {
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

func (c *CachedLookbookDraftStore) Save(item *LookbookDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookDraftStore) List() []*LookbookDraft {
	return c.Inner.List()
}

func NewCachedLookbookDraftStore(inner LookbookDraftStore, ttl int, clockValue clock.Clock) LookbookDraftStore {
	return &CachedLookbookDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookDraftQuery selects lookbook drafts. Empty fields match all.
type LookbookDraftQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (l *LookbookDraftQuery) Matches(item *LookbookDraft) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Budget < l.MinBudget {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookDraftQuery) Apply(items []*LookbookDraft) []*LookbookDraft {
	matched := collections.Filter(items, func(candidate *LookbookDraft) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookDrafts(store LookbookDraftStore, query *LookbookDraftQuery) []*LookbookDraft {
	return query.Apply(store.List())
}

// LookbookDraftFactor is one step of the lookbook draft calculation.
type LookbookDraftFactor interface {
	Describe() string
	Adjust(item *LookbookDraft, value float64) float64
}

type MinimumLookbookDraftAdjuster struct {
	Minimum float64
}

var _ LookbookDraftFactor = (*MinimumLookbookDraftAdjuster)(nil)

func (m *MinimumLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookDraftAdjuster) Adjust(item *LookbookDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLookbookDraftAdjuster struct {
	Percent float64
}

var _ LookbookDraftFactor = (*PercentLookbookDraftAdjuster)(nil)

func (p *PercentLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookDraftAdjuster) Adjust(item *LookbookDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameLookbookDraftAdjuster struct {
	Factors map[string]float64
}

var _ LookbookDraftFactor = (*NameLookbookDraftAdjuster)(nil)

func (n *NameLookbookDraftAdjuster) Describe() string {
	return "by name"
}

func (n *NameLookbookDraftAdjuster) Adjust(item *LookbookDraft, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLookbookDraftAdjuster struct {
	Cap float64
}

var _ LookbookDraftFactor = (*CapLookbookDraftAdjuster)(nil)

func (c *CapLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookDraftAdjuster) Adjust(item *LookbookDraft, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingLookbookDraftAdjuster struct {
	Step float64
}

var _ LookbookDraftFactor = (*RoundingLookbookDraftAdjuster)(nil)

func (r *RoundingLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookDraftAdjuster) Adjust(item *LookbookDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LookbookDraftEngine runs the lookbook draft steps in order and keeps a trace of each.
type LookbookDraftEngine struct {
	Steps   []LookbookDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookDraftEngine) Compute(item *LookbookDraft) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookDraftEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookDraftEngine) EvaluateAll(items []*LookbookDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLookbookDraftEngine() *LookbookDraftEngine {
	return &LookbookDraftEngine{
		Steps: []LookbookDraftFactor{
			&MinimumLookbookDraftAdjuster{Minimum: 4.6},
			&PercentLookbookDraftAdjuster{Percent: -23.6},
			&NameLookbookDraftAdjuster{Factors: map[string]float64{"west": 0.78, "east": 1.18, "online": 1.15}},
			&CapLookbookDraftAdjuster{Cap: 32092.0},
			&RoundingLookbookDraftAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 17833.4,
	}
}

// LookbookDraftView how screens and exports show a lookbook draft.
type LookbookDraftView struct {
	Code         string
	Name         string
	QuantityText string
	Priority     string
	Reviewer     string
	UpdatedAt    string
	Sequence     string
	Budget       string
	LeadTimeDays string
	StatusLabel  string
}

func ToLookbookDraftView(item *LookbookDraft) *LookbookDraftView {
	return &LookbookDraftView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		Priority:     strconv.Itoa(item.Priority),
		Reviewer:     text.Truncate(item.Reviewer, 40),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Sequence:     strconv.Itoa(item.Sequence),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookDraftViews(items []*LookbookDraft) []*LookbookDraftView {
	views := []*LookbookDraftView{}
	for _, item := range items {
		views = append(views, ToLookbookDraftView(item))
	}
	return views
}

func SumLookbookDraftView(view *LookbookDraftView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedPriority) + float64(parsedUpdatedAt), nil
}

// LookbookDraftDesk moves lookbook drafts through their life cycle and keeps a journal of what it did.
type LookbookDraftDesk struct {
	Store     LookbookDraftStore
	Validator *LookbookDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookDraftEngine
}

func (l *LookbookDraftDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookDraftDesk) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook draft %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookDraftStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LookbookDraftDesk) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook draft %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookDraftStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LookbookDraftDesk) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook draft %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookDraftDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLookbookDraftDesk(store LookbookDraftStore, clockValue clock.Clock) *LookbookDraftDesk {
	return &LookbookDraftDesk{
		Store:     store,
		Validator: DefaultLookbookDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookDraftEngine(),
	}
}

// ProbeLookbookDraft runs the default retry policy against a probe that succeeds late.
func ProbeLookbookDraft() int {
	policy := retry.DefaultPolicy("lookbook-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LookbookDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func MergeLookbookDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LookbookDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
