package adaptivechurndraft

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackChurnSnapshotStatus where a fallback churn snapshot is in its life cycle.
type FallbackChurnSnapshotStatus string

const (
	FallbackChurnSnapshotStatusRequested FallbackChurnSnapshotStatus = "requested"
	FallbackChurnSnapshotStatusGranted   FallbackChurnSnapshotStatus = "granted"
	FallbackChurnSnapshotStatusRevoked   FallbackChurnSnapshotStatus = "revoked"
	FallbackChurnSnapshotStatusExpired   FallbackChurnSnapshotStatus = "expired"
)

// FallbackChurnSnapshot is a fallback churn snapshot. Its code is unique within a tenant.
type FallbackChurnSnapshot struct {
	Code         string
	Name         string
	WindowDays   int
	Maximum      float64
	Revision     int
	LeadTimeDays int
	Status       FallbackChurnSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackChurnSnapshot) IsTerminal() bool {
	switch f.Status {
	case FallbackChurnSnapshotStatusExpired:
		return true
	}
	return false
}

func (f *FallbackChurnSnapshot) CanMoveTo(next FallbackChurnSnapshotStatus) bool {
	switch f.Status {
	case FallbackChurnSnapshotStatusRequested:
		switch next {
		case FallbackChurnSnapshotStatusRevoked:
			return true
		}
		return false
	case FallbackChurnSnapshotStatusGranted:
		switch next {
		case FallbackChurnSnapshotStatusRevoked, FallbackChurnSnapshotStatusExpired:
			return true
		}
		return false
	case FallbackChurnSnapshotStatusRevoked:
		switch next {
		case FallbackChurnSnapshotStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackChurnSnapshot) MoveTo(next FallbackChurnSnapshotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback churn snapshot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FallbackChurnSnapshot) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Name)
}

func (f *FallbackChurnSnapshot) WeightedVolume() float64 {
	return math.Round((float64(f.LeadTimeDays)-f.Maximum)*100) / 100
}

func (f *FallbackChurnSnapshot) Copy() *FallbackChurnSnapshot {
	return &FallbackChurnSnapshot{
		Code:         f.Code,
		Name:         f.Name,
		WindowDays:   f.WindowDays,
		Maximum:      f.Maximum,
		Revision:     f.Revision,
		LeadTimeDays: f.LeadTimeDays,
		Status:       f.Status,
	}
}

func (f *FallbackChurnSnapshot) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackChurnSnapshot starts a fallback churn snapshot in status requested.
func NewFallbackChurnSnapshot(code string, name string) *FallbackChurnSnapshot {
	return &FallbackChurnSnapshot{
		Code:         code,
		Name:         name,
		WindowDays:   0,
		Maximum:      0.0,
		Revision:     0,
		LeadTimeDays: 0,
		Status:       FallbackChurnSnapshotStatusRequested,
	}
}

// FallbackChurnSnapshotRule is a rule a fallback churn snapshot must pass. Check returns its problems, or
// none.
type FallbackChurnSnapshotRule interface {
	Check(item *FallbackChurnSnapshot) []string
}

type FallbackChurnSnapshotRequiredNameRule struct {
	Message string
}

var _ FallbackChurnSnapshotRule = (*FallbackChurnSnapshotRequiredNameRule)(nil)

func (f *FallbackChurnSnapshotRequiredNameRule) Check(item *FallbackChurnSnapshot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackChurnSnapshotAllowedNameRule struct {
	Allowed []string
}

var _ FallbackChurnSnapshotRule = (*FallbackChurnSnapshotAllowedNameRule)(nil)

func (f *FallbackChurnSnapshotAllowedNameRule) Check(item *FallbackChurnSnapshot) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is below minimum", item.Name)}
	}
	return []string{}
}

type FallbackChurnSnapshotCodePrefixRule struct {
	Prefix string
}

var _ FallbackChurnSnapshotRule = (*FallbackChurnSnapshotCodePrefixRule)(nil)

func (f *FallbackChurnSnapshotCodePrefixRule) Check(item *FallbackChurnSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackChurnSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ FallbackChurnSnapshotRule = (*FallbackChurnSnapshotCodeLengthRule)(nil)

func (f *FallbackChurnSnapshotCodeLengthRule) Check(item *FallbackChurnSnapshot) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackChurnSnapshotValidator runs every rule of a fallback churn snapshot.
type FallbackChurnSnapshotValidator struct {
	Rules []FallbackChurnSnapshotRule
}

func (f *FallbackChurnSnapshotValidator) Validate(item *FallbackChurnSnapshot) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackChurnSnapshotValidator) RequireValid(item *FallbackChurnSnapshot) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackChurnSnapshotValidator) ValidateAll(items []*FallbackChurnSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackChurnSnapshotValidator() *FallbackChurnSnapshotValidator {
	return &FallbackChurnSnapshotValidator{
		Rules: []FallbackChurnSnapshotRule{
			&FallbackChurnSnapshotRequiredNameRule{Message: "fallback churn snapshot needs an entry"},
			&FallbackChurnSnapshotAllowedNameRule{Allowed: []string{}},
			&FallbackChurnSnapshotCodePrefixRule{Prefix: "Q"},
			&FallbackChurnSnapshotCodeLengthRule{MaxLength: 255},
		},
	}
}

// FallbackChurnSnapshotStore keeps fallback churn snapshots by code.
type FallbackChurnSnapshotStore interface {
	Find(code string) (*FallbackChurnSnapshot, bool)
	Save(item *FallbackChurnSnapshot)
	Remove(code string) bool
	List() []*FallbackChurnSnapshot
}

// MemoryFallbackChurnSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryFallbackChurnSnapshotStore struct {
	Items map[string]*FallbackChurnSnapshot
	Order []string
}

var _ FallbackChurnSnapshotStore = (*MemoryFallbackChurnSnapshotStore)(nil)

func (m *MemoryFallbackChurnSnapshotStore) Find(code string) (*FallbackChurnSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackChurnSnapshotStore) Save(item *FallbackChurnSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackChurnSnapshotStore) Remove(code string) bool {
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

func (m *MemoryFallbackChurnSnapshotStore) List() []*FallbackChurnSnapshot {
	out := []*FallbackChurnSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackChurnSnapshotStore() FallbackChurnSnapshotStore {
	return &MemoryFallbackChurnSnapshotStore{Items: map[string]*FallbackChurnSnapshot{}, Order: []string{}}
}

// CachedFallbackChurnSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedFallbackChurnSnapshotStore struct {
	Inner  FallbackChurnSnapshotStore
	Cache  *cache.TTLCache[*FallbackChurnSnapshot]
	Hits   int
	Misses int
}

var _ FallbackChurnSnapshotStore = (*CachedFallbackChurnSnapshotStore)(nil)

func (c *CachedFallbackChurnSnapshotStore) Find(code string) (*FallbackChurnSnapshot, bool) {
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

func (c *CachedFallbackChurnSnapshotStore) Save(item *FallbackChurnSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackChurnSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackChurnSnapshotStore) List() []*FallbackChurnSnapshot {
	return c.Inner.List()
}

func NewCachedFallbackChurnSnapshotStore(inner FallbackChurnSnapshotStore, ttl int, clockValue clock.Clock) FallbackChurnSnapshotStore {
	return &CachedFallbackChurnSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackChurnSnapshot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackChurnSnapshotQuery selects fallback churn snapshots. Empty fields match all.
type FallbackChurnSnapshotQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (f *FallbackChurnSnapshotQuery) Matches(item *FallbackChurnSnapshot) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.LeadTimeDays < f.MinLeadTimeDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackChurnSnapshotQuery) Apply(items []*FallbackChurnSnapshot) []*FallbackChurnSnapshot {
	matched := collections.Filter(items, func(candidate *FallbackChurnSnapshot) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackChurnSnapshots(store FallbackChurnSnapshotStore, query *FallbackChurnSnapshotQuery) []*FallbackChurnSnapshot {
	return query.Apply(store.List())
}

// FallbackChurnSnapshotModifier is one step of the fallback churn snapshot calculation.
type FallbackChurnSnapshotModifier interface {
	Describe() string
	Adjust(item *FallbackChurnSnapshot, value float64) float64
}

type CapFallbackChurnSnapshotAdjuster struct {
	Cap float64
}

var _ FallbackChurnSnapshotModifier = (*CapFallbackChurnSnapshotAdjuster)(nil)

func (c *CapFallbackChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackChurnSnapshotAdjuster) Adjust(item *FallbackChurnSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingFallbackChurnSnapshotAdjuster struct {
	Step float64
}

var _ FallbackChurnSnapshotModifier = (*RoundingFallbackChurnSnapshotAdjuster)(nil)

func (r *RoundingFallbackChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackChurnSnapshotAdjuster) Adjust(item *FallbackChurnSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameFallbackChurnSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ FallbackChurnSnapshotModifier = (*NameFallbackChurnSnapshotAdjuster)(nil)

func (n *NameFallbackChurnSnapshotAdjuster) Describe() string {
	return "by name"
}

func (n *NameFallbackChurnSnapshotAdjuster) Adjust(item *FallbackChurnSnapshot, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFallbackChurnSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackChurnSnapshotModifier = (*FlaggedFallbackChurnSnapshotAdjuster)(nil)

func (f *FlaggedFallbackChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackChurnSnapshotAdjuster) Adjust(item *FallbackChurnSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FallbackChurnSnapshotEngine runs the fallback churn snapshot steps in order and keeps a trace of each.
type FallbackChurnSnapshotEngine struct {
	Steps   []FallbackChurnSnapshotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackChurnSnapshotEngine) Compute(item *FallbackChurnSnapshot) float64 {
	current := item.WeightedVolume()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackChurnSnapshotEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackChurnSnapshotEngine) EvaluateAll(items []*FallbackChurnSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackChurnSnapshotEngine(flagsValue *flags.Registry) *FallbackChurnSnapshotEngine {
	return &FallbackChurnSnapshotEngine{
		Steps: []FallbackChurnSnapshotModifier{
			&CapFallbackChurnSnapshotAdjuster{Cap: 7445.0},
			&RoundingFallbackChurnSnapshotAdjuster{Step: 5.0},
			&NameFallbackChurnSnapshotAdjuster{Factors: map[string]float64{"east": 1.37}},
			&FlaggedFallbackChurnSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-churn-snapshot-manual",
				Percent: 1.0,
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 75406.7,
	}
}

// FallbackChurnSnapshotWorkflow moves fallback churn snapshots through their life cycle and keeps a journal
// of what it did.
type FallbackChurnSnapshotWorkflow struct {
	Store     FallbackChurnSnapshotStore
	Validator *FallbackChurnSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackChurnSnapshotEngine
}

func (f *FallbackChurnSnapshotWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackChurnSnapshotWorkflow) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback churn snapshot %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackChurnSnapshotStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FallbackChurnSnapshotWorkflow) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback churn snapshot %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackChurnSnapshotStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FallbackChurnSnapshotWorkflow) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback churn snapshot %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackChurnSnapshotWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackChurnSnapshotWorkflow(store FallbackChurnSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackChurnSnapshotWorkflow {
	return &FallbackChurnSnapshotWorkflow{
		Store:     store,
		Validator: DefaultFallbackChurnSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackChurnSnapshotEngine(flagsValue),
	}
}

// FallbackChurnSnapshotBudgetFit counts how many amounts fit in a budget of 22947.0, in order.
func FallbackChurnSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22947.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FallbackChurnSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
