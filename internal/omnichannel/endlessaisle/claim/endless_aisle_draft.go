package claim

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleDraftStatus where a endless aisle draft is in its life cycle.
type EndlessAisleDraftStatus string

const (
	EndlessAisleDraftStatusPlanned    EndlessAisleDraftStatus = "planned"
	EndlessAisleDraftStatusScheduled  EndlessAisleDraftStatus = "scheduled"
	EndlessAisleDraftStatusInProgress EndlessAisleDraftStatus = "in_progress"
	EndlessAisleDraftStatusCompleted  EndlessAisleDraftStatus = "completed"
	EndlessAisleDraftStatusCancelled  EndlessAisleDraftStatus = "cancelled"
)

// EndlessAisleDraft is a endless aisle draft as the endless aisle team keeps it.
type EndlessAisleDraft struct {
	Code      string
	Name      string
	Aisle     string
	Phone     string
	Active    bool
	Reviewer  string
	Cost      float64
	CreatedAt int
	Revision  int
	Status    EndlessAisleDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleDraft) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleDraftStatusCancelled:
		return true
	}
	return false
}

func (e *EndlessAisleDraft) CanMoveTo(next EndlessAisleDraftStatus) bool {
	switch e.Status {
	case EndlessAisleDraftStatusPlanned:
		switch next {
		case EndlessAisleDraftStatusInProgress, EndlessAisleDraftStatusCancelled:
			return true
		}
		return false
	case EndlessAisleDraftStatusScheduled:
		switch next {
		case EndlessAisleDraftStatusCompleted, EndlessAisleDraftStatusCancelled:
			return true
		}
		return false
	case EndlessAisleDraftStatusInProgress:
		switch next {
		case EndlessAisleDraftStatusCompleted:
			return true
		}
		return false
	case EndlessAisleDraftStatusCompleted:
		return next == EndlessAisleDraftStatusCancelled
	}
	return false
}

func (e *EndlessAisleDraft) MoveTo(next EndlessAisleDraftStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle draft %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.CreatedAt = int(time.Now().Unix())
	e.Revision += 1
	return nil
}

func (e *EndlessAisleDraft) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *EndlessAisleDraft) AdjustedValue() float64 {
	return math.Round((e.Cost-float64(e.Revision))*100) / 100
}

func (e *EndlessAisleDraft) Copy() *EndlessAisleDraft {
	return &EndlessAisleDraft{
		Code:      e.Code,
		Name:      e.Name,
		Aisle:     e.Aisle,
		Phone:     e.Phone,
		Active:    e.Active,
		Reviewer:  e.Reviewer,
		Cost:      e.Cost,
		CreatedAt: e.CreatedAt,
		Revision:  e.Revision,
		Status:    e.Status,
	}
}

func (e *EndlessAisleDraft) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleDraft starts a endless aisle draft in status planned.
func NewEndlessAisleDraft(code string, name string) *EndlessAisleDraft {
	return &EndlessAisleDraft{
		Code:      code,
		Name:      name,
		Aisle:     "",
		Phone:     "",
		Active:    false,
		Reviewer:  "",
		Cost:      0.0,
		CreatedAt: 0,
		Revision:  0,
		Status:    EndlessAisleDraftStatusPlanned,
	}
}

// EndlessAisleDraftRule is a rule a endless aisle draft must pass. Check returns its problems, or none.
type EndlessAisleDraftRule interface {
	Check(item *EndlessAisleDraft) []string
}

type EndlessAisleDraftCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleDraftRule = (*EndlessAisleDraftCreatedAtRangeRule)(nil)

func (e *EndlessAisleDraftCreatedAtRangeRule) Check(item *EndlessAisleDraft) []string {
	value := item.CreatedAt
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleDraftAllowedCodeRule struct {
	Allowed []string
}

var _ EndlessAisleDraftRule = (*EndlessAisleDraftAllowedCodeRule)(nil)

func (e *EndlessAisleDraftAllowedCodeRule) Check(item *EndlessAisleDraft) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type EndlessAisleDraftPhoneLengthRule struct {
	MaxLength int
}

var _ EndlessAisleDraftRule = (*EndlessAisleDraftPhoneLengthRule)(nil)

func (e *EndlessAisleDraftPhoneLengthRule) Check(item *EndlessAisleDraft) []string {
	size := len(item.Phone)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleDraftRequiredPhoneRule struct {
	Message string
}

var _ EndlessAisleDraftRule = (*EndlessAisleDraftRequiredPhoneRule)(nil)

func (e *EndlessAisleDraftRequiredPhoneRule) Check(item *EndlessAisleDraft) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleDraftCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleDraftRule = (*EndlessAisleDraftCodePrefixRule)(nil)

func (e *EndlessAisleDraftCodePrefixRule) Check(item *EndlessAisleDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

// EndlessAisleDraftValidator runs every rule of a endless aisle draft.
type EndlessAisleDraftValidator struct {
	Rules []EndlessAisleDraftRule
}

func (e *EndlessAisleDraftValidator) Validate(item *EndlessAisleDraft) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleDraftValidator) RequireValid(item *EndlessAisleDraft) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleDraftValidator) ValidateAll(items []*EndlessAisleDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleDraftValidator() *EndlessAisleDraftValidator {
	return &EndlessAisleDraftValidator{
		Rules: []EndlessAisleDraftRule{
			&EndlessAisleDraftCreatedAtRangeRule{Min: 86400, Max: 86400},
			&EndlessAisleDraftAllowedCodeRule{Allowed: []string{"batched"}},
			&EndlessAisleDraftPhoneLengthRule{MaxLength: 3600},
			&EndlessAisleDraftRequiredPhoneRule{Message: "endless aisle draft needs an entry"},
			&EndlessAisleDraftCodePrefixRule{Prefix: "X"},
		},
	}
}

// EndlessAisleDraftStore keeps endless aisle drafts by code.
type EndlessAisleDraftStore interface {
	Find(code string) (*EndlessAisleDraft, bool)
	Save(item *EndlessAisleDraft)
	Remove(code string) bool
	List() []*EndlessAisleDraft
}

// MemoryEndlessAisleDraftStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleDraftStore struct {
	Items map[string]*EndlessAisleDraft
	Order []string
}

var _ EndlessAisleDraftStore = (*MemoryEndlessAisleDraftStore)(nil)

func (m *MemoryEndlessAisleDraftStore) Find(code string) (*EndlessAisleDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleDraftStore) Save(item *EndlessAisleDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleDraftStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleDraftStore) List() []*EndlessAisleDraft {
	out := []*EndlessAisleDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleDraftStore() EndlessAisleDraftStore {
	return &MemoryEndlessAisleDraftStore{Items: map[string]*EndlessAisleDraft{}, Order: []string{}}
}

// CachedEndlessAisleDraftStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleDraftStore struct {
	Inner  EndlessAisleDraftStore
	Cache  *cache.TTLCache[*EndlessAisleDraft]
	Hits   int
	Misses int
}

var _ EndlessAisleDraftStore = (*CachedEndlessAisleDraftStore)(nil)

func (c *CachedEndlessAisleDraftStore) Find(code string) (*EndlessAisleDraft, bool) {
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

func (c *CachedEndlessAisleDraftStore) Save(item *EndlessAisleDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleDraftStore) List() []*EndlessAisleDraft {
	return c.Inner.List()
}

func NewCachedEndlessAisleDraftStore(inner EndlessAisleDraftStore, ttl int, clockValue clock.Clock) EndlessAisleDraftStore {
	return &CachedEndlessAisleDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleDraftQuery selects endless aisle drafts. Empty fields match all.
type EndlessAisleDraftQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (e *EndlessAisleDraftQuery) Matches(item *EndlessAisleDraft) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.Cost < e.MinCost {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleDraftQuery) Apply(items []*EndlessAisleDraft) []*EndlessAisleDraft {
	matched := collections.Filter(items, func(candidate *EndlessAisleDraft) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleDrafts(store EndlessAisleDraftStore, query *EndlessAisleDraftQuery) []*EndlessAisleDraft {
	return query.Apply(store.List())
}

// EndlessAisleDraftFactor is one step of the endless aisle draft calculation.
type EndlessAisleDraftFactor interface {
	Describe() string
	Adjust(item *EndlessAisleDraft, value float64) float64
}

type TieredEndlessAisleDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleDraftFactor = (*TieredEndlessAisleDraftAdjuster)(nil)

func (teada *TieredEndlessAisleDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teada.Bounds))
}

func (teada *TieredEndlessAisleDraftAdjuster) Adjust(item *EndlessAisleDraft, value float64) float64 {
	for index := range len(teada.Bounds) {
		if value <= teada.Bounds[index] && index < len(teada.Rates) {
			return value * teada.Rates[index]
		}
	}
	return value
}

type FlaggedEndlessAisleDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleDraftFactor = (*FlaggedEndlessAisleDraftAdjuster)(nil)

func (f *FlaggedEndlessAisleDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleDraftAdjuster) Adjust(item *EndlessAisleDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingEndlessAisleDraftAdjuster struct {
	Step float64
}

var _ EndlessAisleDraftFactor = (*RoundingEndlessAisleDraftAdjuster)(nil)

func (r *RoundingEndlessAisleDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleDraftAdjuster) Adjust(item *EndlessAisleDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameEndlessAisleDraftAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleDraftFactor = (*NameEndlessAisleDraftAdjuster)(nil)

func (n *NameEndlessAisleDraftAdjuster) Describe() string {
	return "by name"
}

func (n *NameEndlessAisleDraftAdjuster) Adjust(item *EndlessAisleDraft, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapEndlessAisleDraftAdjuster struct {
	Cap float64
}

var _ EndlessAisleDraftFactor = (*CapEndlessAisleDraftAdjuster)(nil)

func (c *CapEndlessAisleDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleDraftAdjuster) Adjust(item *EndlessAisleDraft, value float64) float64 {
	return min(value, c.Cap)
}

type PercentEndlessAisleDraftAdjuster struct {
	Percent float64
}

var _ EndlessAisleDraftFactor = (*PercentEndlessAisleDraftAdjuster)(nil)

func (p *PercentEndlessAisleDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleDraftAdjuster) Adjust(item *EndlessAisleDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// EndlessAisleDraftEngine runs the endless aisle draft steps in order and keeps a trace of each.
type EndlessAisleDraftEngine struct {
	Steps   []EndlessAisleDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleDraftEngine) Evaluate(item *EndlessAisleDraft) float64 {
	current := item.AdjustedValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleDraftEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleDraftEngine) EvaluateAll(items []*EndlessAisleDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultEndlessAisleDraftEngine(flagsValue *flags.Registry) *EndlessAisleDraftEngine {
	return &EndlessAisleDraftEngine{
		Steps: []EndlessAisleDraftFactor{
			&TieredEndlessAisleDraftAdjuster{
				Bounds: []float64{167.0, 2884.0, 7471.0},
				Rates:  []float64{0.86, 1.13, 1.04},
			},
			&FlaggedEndlessAisleDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-draft-lenient",
				Percent: -5.2,
			},
			&RoundingEndlessAisleDraftAdjuster{Step: 0.25},
			&NameEndlessAisleDraftAdjuster{Factors: map[string]float64{"west": 1.01, "east": 0.92}},
			&CapEndlessAisleDraftAdjuster{Cap: 26210.0},
			&PercentEndlessAisleDraftAdjuster{Percent: -6.3},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 85748.0,
	}
}

// EndlessAisleDraftView how screens and exports show a endless aisle draft.
type EndlessAisleDraftView struct {
	CodeText    string
	Name        string
	AisleText   string
	PhoneText   string
	Active      string
	Reviewer    string
	Cost        string
	CreatedAt   string
	Revision    string
	StatusLabel string
}

func ToEndlessAisleDraftView(item *EndlessAisleDraft) *EndlessAisleDraftView {
	return &EndlessAisleDraftView{
		CodeText:    item.Code,
		Name:        item.Name,
		AisleText:   text.Truncate(item.Aisle, 120),
		PhoneText:   item.Phone,
		Active:      fmt.Sprintf("%v", item.Active),
		Reviewer:    item.Reviewer,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleDraftViews(items []*EndlessAisleDraft) []*EndlessAisleDraftView {
	views := []*EndlessAisleDraftView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleDraftView(item))
	}
	return views
}

func SumEndlessAisleDraftView(view *EndlessAisleDraftView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedCost + float64(parsedCreatedAt) + float64(parsedRevision), nil
}

// EndlessAisleDraftDesk moves endless aisle drafts through their life cycle and keeps a journal of what it
// did.
type EndlessAisleDraftDesk struct {
	Store     EndlessAisleDraftStore
	Validator *EndlessAisleDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleDraftEngine
}

func (e *EndlessAisleDraftDesk) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleDraftDesk) Open(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle draft %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleDraftStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (e *EndlessAisleDraftDesk) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle draft %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleDraftStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (e *EndlessAisleDraftDesk) Quote(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle draft %v not found", code)
	}
	result := e.Engine.Evaluate(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleDraftDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleDraftDesk(store EndlessAisleDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *EndlessAisleDraftDesk {
	return &EndlessAisleDraftDesk{
		Store:     store,
		Validator: DefaultEndlessAisleDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleDraftEngine(flagsValue),
	}
}

// ProbeEndlessAisleDraft runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleDraft() int {
	policy := retry.DefaultPolicy("endless-aisle-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func EndlessAisleDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
