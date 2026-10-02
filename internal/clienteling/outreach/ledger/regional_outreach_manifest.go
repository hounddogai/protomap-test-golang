package ledger

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalOutreachManifestStatus where a regional outreach manifest is in its life cycle.
type RegionalOutreachManifestStatus string

const (
	RegionalOutreachManifestStatusPlanned    RegionalOutreachManifestStatus = "planned"
	RegionalOutreachManifestStatusScheduled  RegionalOutreachManifestStatus = "scheduled"
	RegionalOutreachManifestStatusInProgress RegionalOutreachManifestStatus = "in_progress"
	RegionalOutreachManifestStatusCompleted  RegionalOutreachManifestStatus = "completed"
	RegionalOutreachManifestStatusCancelled  RegionalOutreachManifestStatus = "cancelled"
)

// RegionalOutreachManifest is a regional outreach manifest. Its code is unique within a tenant.
type RegionalOutreachManifest struct {
	Code       string
	Name       string
	Label      string
	WindowDays int
	Summary    string
	Limit      int
	GraceDays  int
	Channel    string
	Reviewer   string
	Visible    bool
	ExpiresAt  int
	Status     RegionalOutreachManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalOutreachManifest) IsTerminal() bool {
	switch r.Status {
	case RegionalOutreachManifestStatusCancelled:
		return true
	}
	return false
}

func (r *RegionalOutreachManifest) CanMoveTo(next RegionalOutreachManifestStatus) bool {
	switch r.Status {
	case RegionalOutreachManifestStatusPlanned:
		switch next {
		case RegionalOutreachManifestStatusInProgress, RegionalOutreachManifestStatusCancelled:
			return true
		}
		return false
	case RegionalOutreachManifestStatusScheduled:
		return next == RegionalOutreachManifestStatusCompleted
	case RegionalOutreachManifestStatusInProgress:
		switch next {
		case RegionalOutreachManifestStatusCancelled:
			return true
		}
		return false
	case RegionalOutreachManifestStatusCompleted:
		return next == RegionalOutreachManifestStatusCancelled
	}
	return false
}

func (r *RegionalOutreachManifest) MoveTo(next RegionalOutreachManifestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional outreach manifest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalOutreachManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional outreach manifest", r.Code)
}

func (r *RegionalOutreachManifest) AdjustedTotal() float64 {
	return math.Round((float64(r.GraceDays)+float64(r.ExpiresAt))*100) / 100
}

func (r *RegionalOutreachManifest) Copy() *RegionalOutreachManifest {
	return &RegionalOutreachManifest{
		Code:       r.Code,
		Name:       r.Name,
		Label:      r.Label,
		WindowDays: r.WindowDays,
		Summary:    r.Summary,
		Limit:      r.Limit,
		GraceDays:  r.GraceDays,
		Channel:    r.Channel,
		Reviewer:   r.Reviewer,
		Visible:    r.Visible,
		ExpiresAt:  r.ExpiresAt,
		Status:     r.Status,
	}
}

func (r *RegionalOutreachManifest) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRegionalOutreachManifest starts a regional outreach manifest in status planned.
func NewRegionalOutreachManifest(code string, name string) *RegionalOutreachManifest {
	return &RegionalOutreachManifest{
		Code:       code,
		Name:       name,
		Label:      "",
		WindowDays: 0,
		Summary:    "",
		Limit:      0,
		GraceDays:  0,
		Channel:    "",
		Reviewer:   "",
		Visible:    false,
		ExpiresAt:  0,
		Status:     RegionalOutreachManifestStatusPlanned,
	}
}

// RegionalOutreachManifestRule is a rule a regional outreach manifest must pass. Check returns its problems,
// or none.
type RegionalOutreachManifestRule interface {
	Check(item *RegionalOutreachManifest) []string
}

type RegionalOutreachManifestAllowedSummaryRule struct {
	Allowed []string
}

var _ RegionalOutreachManifestRule = (*RegionalOutreachManifestAllowedSummaryRule)(nil)

func (r *RegionalOutreachManifestAllowedSummaryRule) Check(item *RegionalOutreachManifest) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is not allowed", item.Summary)}
	}
	return []string{}
}

type RegionalOutreachManifestSummaryLengthRule struct {
	MaxLength int
}

var _ RegionalOutreachManifestRule = (*RegionalOutreachManifestSummaryLengthRule)(nil)

func (r *RegionalOutreachManifestSummaryLengthRule) Check(item *RegionalOutreachManifest) []string {
	size := len(item.Summary)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalOutreachManifestRequiredSummaryRule struct {
	Message string
}

var _ RegionalOutreachManifestRule = (*RegionalOutreachManifestRequiredSummaryRule)(nil)

func (r *RegionalOutreachManifestRequiredSummaryRule) Check(item *RegionalOutreachManifest) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalOutreachManifestValidator runs every rule of a regional outreach manifest.
type RegionalOutreachManifestValidator struct {
	Rules []RegionalOutreachManifestRule
}

func (r *RegionalOutreachManifestValidator) Validate(item *RegionalOutreachManifest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalOutreachManifestValidator) RequireValid(item *RegionalOutreachManifest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalOutreachManifestValidator) ValidateAll(items []*RegionalOutreachManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalOutreachManifestValidator() *RegionalOutreachManifestValidator {
	return &RegionalOutreachManifestValidator{
		Rules: []RegionalOutreachManifestRule{
			&RegionalOutreachManifestAllowedSummaryRule{Allowed: []string{}},
			&RegionalOutreachManifestSummaryLengthRule{MaxLength: 3600},
			&RegionalOutreachManifestRequiredSummaryRule{Message: "regional outreach manifest needs an entry"},
		},
	}
}

// RegionalOutreachManifestStore keeps regional outreach manifests by code.
type RegionalOutreachManifestStore interface {
	Find(code string) (*RegionalOutreachManifest, bool)
	Save(item *RegionalOutreachManifest)
	Remove(code string) bool
	List() []*RegionalOutreachManifest
}

// MemoryRegionalOutreachManifestStore keeps records in memory, in the order they were first saved.
type MemoryRegionalOutreachManifestStore struct {
	Items map[string]*RegionalOutreachManifest
	Order []string
}

var _ RegionalOutreachManifestStore = (*MemoryRegionalOutreachManifestStore)(nil)

func (m *MemoryRegionalOutreachManifestStore) Find(code string) (*RegionalOutreachManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalOutreachManifestStore) Save(item *RegionalOutreachManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalOutreachManifestStore) Remove(code string) bool {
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

func (m *MemoryRegionalOutreachManifestStore) List() []*RegionalOutreachManifest {
	out := []*RegionalOutreachManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalOutreachManifestStore() RegionalOutreachManifestStore {
	return &MemoryRegionalOutreachManifestStore{
		Items: map[string]*RegionalOutreachManifest{},
		Order: []string{},
	}
}

// CachedRegionalOutreachManifestStore serves reads from a short-lived cache in front of another store.
type CachedRegionalOutreachManifestStore struct {
	Inner  RegionalOutreachManifestStore
	Cache  *cache.TTLCache[*RegionalOutreachManifest]
	Hits   int
	Misses int
}

var _ RegionalOutreachManifestStore = (*CachedRegionalOutreachManifestStore)(nil)

func (c *CachedRegionalOutreachManifestStore) Find(code string) (*RegionalOutreachManifest, bool) {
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

func (c *CachedRegionalOutreachManifestStore) Save(item *RegionalOutreachManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalOutreachManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalOutreachManifestStore) List() []*RegionalOutreachManifest {
	return c.Inner.List()
}

func NewCachedRegionalOutreachManifestStore(inner RegionalOutreachManifestStore, ttl int, clockValue clock.Clock) RegionalOutreachManifestStore {
	return &CachedRegionalOutreachManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalOutreachManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalOutreachManifestQuery selects regional outreach manifests. Empty fields match all.
type RegionalOutreachManifestQuery struct {
	Channel      string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (r *RegionalOutreachManifestQuery) Matches(item *RegionalOutreachManifest) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.ExpiresAt < r.MinExpiresAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalOutreachManifestQuery) Apply(items []*RegionalOutreachManifest) []*RegionalOutreachManifest {
	matched := collections.Filter(items, func(candidate *RegionalOutreachManifest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalOutreachManifests(store RegionalOutreachManifestStore, query *RegionalOutreachManifestQuery) []*RegionalOutreachManifest {
	return query.Apply(store.List())
}

// RegionalOutreachManifestStep is one step of the regional outreach manifest calculation.
type RegionalOutreachManifestStep interface {
	Describe() string
	Adjust(item *RegionalOutreachManifest, value float64) float64
}

type MinimumRegionalOutreachManifestAdjuster struct {
	Minimum float64
}

var _ RegionalOutreachManifestStep = (*MinimumRegionalOutreachManifestAdjuster)(nil)

func (m *MinimumRegionalOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalOutreachManifestAdjuster) Adjust(item *RegionalOutreachManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionalOutreachManifestWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ RegionalOutreachManifestStep = (*RegionalOutreachManifestWindowDaysOffsetAdjuster)(nil)

func (r *RegionalOutreachManifestWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", r.Weight)
}

func (r *RegionalOutreachManifestWindowDaysOffsetAdjuster) Adjust(item *RegionalOutreachManifest, value float64) float64 {
	return value + float64(item.WindowDays)*r.Weight
}

type RoundingRegionalOutreachManifestAdjuster struct {
	Step float64
}

var _ RegionalOutreachManifestStep = (*RoundingRegionalOutreachManifestAdjuster)(nil)

func (r *RoundingRegionalOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalOutreachManifestAdjuster) Adjust(item *RegionalOutreachManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedRegionalOutreachManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalOutreachManifestStep = (*FlaggedRegionalOutreachManifestAdjuster)(nil)

func (f *FlaggedRegionalOutreachManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalOutreachManifestAdjuster) Adjust(item *RegionalOutreachManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalOutreachManifestEngine runs the regional outreach manifest steps in order and keeps a trace of
// each.
type RegionalOutreachManifestEngine struct {
	Steps   []RegionalOutreachManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalOutreachManifestEngine) Compute(item *RegionalOutreachManifest) float64 {
	current := item.AdjustedTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalOutreachManifestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalOutreachManifestEngine) EvaluateAll(items []*RegionalOutreachManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalOutreachManifestEngine(flagsValue *flags.Registry) *RegionalOutreachManifestEngine {
	return &RegionalOutreachManifestEngine{
		Steps: []RegionalOutreachManifestStep{
			&MinimumRegionalOutreachManifestAdjuster{Minimum: 34.7},
			&RegionalOutreachManifestWindowDaysOffsetAdjuster{Weight: 1.33},
			&RoundingRegionalOutreachManifestAdjuster{Step: 0.5},
			&FlaggedRegionalOutreachManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-outreach-manifest-rolling",
				Percent: 6.1,
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 55347.0,
	}
}

// RegionalOutreachManifestDesk moves regional outreach manifests through their life cycle and keeps a journal
// of what it did.
type RegionalOutreachManifestDesk struct {
	Store     RegionalOutreachManifestStore
	Validator *RegionalOutreachManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalOutreachManifestEngine
}

func (r *RegionalOutreachManifestDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalOutreachManifestDesk) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional outreach manifest %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalOutreachManifestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RegionalOutreachManifestDesk) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional outreach manifest %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalOutreachManifestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RegionalOutreachManifestDesk) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional outreach manifest %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalOutreachManifestDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewRegionalOutreachManifestDesk(store RegionalOutreachManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *RegionalOutreachManifestDesk {
	return &RegionalOutreachManifestDesk{
		Store:     store,
		Validator: DefaultRegionalOutreachManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalOutreachManifestEngine(flagsValue),
	}
}

// RegionalOutreachManifestBudgetFit counts how many amounts fit in a budget of 65495.0, in order.
func RegionalOutreachManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65495.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalOutreachManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func RegionalOutreachManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func RegionalOutreachManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
