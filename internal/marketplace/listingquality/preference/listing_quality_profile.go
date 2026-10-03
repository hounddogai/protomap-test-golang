package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityProfileStatus where a listing quality profile is in its life cycle.
type ListingQualityProfileStatus string

const (
	ListingQualityProfileStatusPlanned    ListingQualityProfileStatus = "planned"
	ListingQualityProfileStatusScheduled  ListingQualityProfileStatus = "scheduled"
	ListingQualityProfileStatusInProgress ListingQualityProfileStatus = "in_progress"
	ListingQualityProfileStatusCompleted  ListingQualityProfileStatus = "completed"
	ListingQualityProfileStatusCancelled  ListingQualityProfileStatus = "cancelled"
)

// ListingQualityProfile is one listing quality profile, with what the planners need to act on it.
type ListingQualityProfile struct {
	Code      string
	Title     string
	Archived  bool
	Label     string
	Region    string
	Reviewer  string
	Capacity  int
	GraceDays int
	Name      string
	Status    ListingQualityProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityProfile) IsTerminal() bool {
	switch l.Status {
	case ListingQualityProfileStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityProfile) CanMoveTo(next ListingQualityProfileStatus) bool {
	switch l.Status {
	case ListingQualityProfileStatusPlanned:
		switch next {
		case ListingQualityProfileStatusInProgress, ListingQualityProfileStatusCompleted:
			return true
		}
		return false
	case ListingQualityProfileStatusScheduled:
		switch next {
		case ListingQualityProfileStatusInProgress, ListingQualityProfileStatusCancelled:
			return true
		}
		return false
	case ListingQualityProfileStatusInProgress:
		return next == ListingQualityProfileStatusCompleted
	case ListingQualityProfileStatusCompleted:
		switch next {
		case ListingQualityProfileStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityProfile) MoveTo(next ListingQualityProfileStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality profile %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityProfile) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality profile", l.Code)
}

func (l *ListingQualityProfile) EffectiveValue() float64 {
	return math.Round(float64(l.Capacity)*float64(l.GraceDays)*100) / 100
}

func (l *ListingQualityProfile) Copy() *ListingQualityProfile {
	return &ListingQualityProfile{
		Code:      l.Code,
		Title:     l.Title,
		Archived:  l.Archived,
		Label:     l.Label,
		Region:    l.Region,
		Reviewer:  l.Reviewer,
		Capacity:  l.Capacity,
		GraceDays: l.GraceDays,
		Name:      l.Name,
		Status:    l.Status,
	}
}

func (l *ListingQualityProfile) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingQualityProfile starts a listing quality profile in status planned.
func NewListingQualityProfile(code string, title string) *ListingQualityProfile {
	return &ListingQualityProfile{
		Code:      code,
		Title:     title,
		Archived:  false,
		Label:     "",
		Region:    "",
		Reviewer:  "",
		Capacity:  0,
		GraceDays: 0,
		Name:      "",
		Status:    ListingQualityProfileStatusPlanned,
	}
}

// ListingQualityProfileRule is a rule a listing quality profile must pass. Check returns its problems, or
// none.
type ListingQualityProfileRule interface {
	Check(item *ListingQualityProfile) []string
}

type ListingQualityProfileTitleLengthRule struct {
	MaxLength int
}

var _ ListingQualityProfileRule = (*ListingQualityProfileTitleLengthRule)(nil)

func (l *ListingQualityProfileTitleLengthRule) Check(item *ListingQualityProfile) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityProfileCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityProfileRule = (*ListingQualityProfileCodeLengthRule)(nil)

func (l *ListingQualityProfileCodeLengthRule) Check(item *ListingQualityProfile) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityProfileCapacityRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityProfileRule = (*ListingQualityProfileCapacityRangeRule)(nil)

func (l *ListingQualityProfileCapacityRangeRule) Check(item *ListingQualityProfile) []string {
	value := item.Capacity
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityProfileGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityProfileRule = (*ListingQualityProfileGraceDaysRangeRule)(nil)

func (l *ListingQualityProfileGraceDaysRangeRule) Check(item *ListingQualityProfile) []string {
	value := item.GraceDays
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// ListingQualityProfileValidator runs every rule of a listing quality profile.
type ListingQualityProfileValidator struct {
	Rules []ListingQualityProfileRule
}

func (l *ListingQualityProfileValidator) Validate(item *ListingQualityProfile) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityProfileValidator) RequireValid(item *ListingQualityProfile) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityProfileValidator) ValidateAll(items []*ListingQualityProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityProfileValidator() *ListingQualityProfileValidator {
	return &ListingQualityProfileValidator{
		Rules: []ListingQualityProfileRule{
			&ListingQualityProfileTitleLengthRule{MaxLength: 32},
			&ListingQualityProfileCodeLengthRule{MaxLength: 16},
			&ListingQualityProfileCapacityRangeRule{Min: 120, Max: 1000},
			&ListingQualityProfileGraceDaysRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// ListingQualityProfileStore keeps listing quality profiles by code.
type ListingQualityProfileStore interface {
	Find(code string) (*ListingQualityProfile, bool)
	Save(item *ListingQualityProfile)
	Remove(code string) bool
	List() []*ListingQualityProfile
}

// MemoryListingQualityProfileStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityProfileStore struct {
	Items map[string]*ListingQualityProfile
	Order []string
}

var _ ListingQualityProfileStore = (*MemoryListingQualityProfileStore)(nil)

func (m *MemoryListingQualityProfileStore) Find(code string) (*ListingQualityProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityProfileStore) Save(item *ListingQualityProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityProfileStore) Remove(code string) bool {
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

func (m *MemoryListingQualityProfileStore) List() []*ListingQualityProfile {
	out := []*ListingQualityProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityProfileStore() ListingQualityProfileStore {
	return &MemoryListingQualityProfileStore{Items: map[string]*ListingQualityProfile{}, Order: []string{}}
}

// CachedListingQualityProfileStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityProfileStore struct {
	Inner  ListingQualityProfileStore
	Cache  *cache.TTLCache[*ListingQualityProfile]
	Hits   int
	Misses int
}

var _ ListingQualityProfileStore = (*CachedListingQualityProfileStore)(nil)

func (c *CachedListingQualityProfileStore) Find(code string) (*ListingQualityProfile, bool) {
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

func (c *CachedListingQualityProfileStore) Save(item *ListingQualityProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityProfileStore) List() []*ListingQualityProfile {
	return c.Inner.List()
}

func NewCachedListingQualityProfileStore(inner ListingQualityProfileStore, ttl int, clockValue clock.Clock) ListingQualityProfileStore {
	return &CachedListingQualityProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityProfileQuery selects listing quality profiles. Empty fields match all.
type ListingQualityProfileQuery struct {
	Region      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (l *ListingQualityProfileQuery) Matches(item *ListingQualityProfile) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Capacity < l.MinCapacity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityProfileQuery) Apply(items []*ListingQualityProfile) []*ListingQualityProfile {
	matched := collections.Filter(items, func(candidate *ListingQualityProfile) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityProfiles(store ListingQualityProfileStore, query *ListingQualityProfileQuery) []*ListingQualityProfile {
	return query.Apply(store.List())
}

// ListingQualityProfileFactor is one step of the listing quality profile calculation.
type ListingQualityProfileFactor interface {
	Describe() string
	Adjust(item *ListingQualityProfile, value float64) float64
}

type RegionListingQualityProfileAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityProfileFactor = (*RegionListingQualityProfileAdjuster)(nil)

func (r *RegionListingQualityProfileAdjuster) Describe() string {
	return "by region"
}

func (r *RegionListingQualityProfileAdjuster) Adjust(item *ListingQualityProfile, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredListingQualityProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityProfileFactor = (*TieredListingQualityProfileAdjuster)(nil)

func (tlqpa *TieredListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqpa.Bounds))
}

func (tlqpa *TieredListingQualityProfileAdjuster) Adjust(item *ListingQualityProfile, value float64) float64 {
	for index := range len(tlqpa.Bounds) {
		if value <= tlqpa.Bounds[index] && index < len(tlqpa.Rates) {
			return value * tlqpa.Rates[index]
		}
	}
	return value
}

type FlaggedListingQualityProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityProfileFactor = (*FlaggedListingQualityProfileAdjuster)(nil)

func (f *FlaggedListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityProfileAdjuster) Adjust(item *ListingQualityProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingListingQualityProfileAdjuster struct {
	Step float64
}

var _ ListingQualityProfileFactor = (*RoundingListingQualityProfileAdjuster)(nil)

func (r *RoundingListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityProfileAdjuster) Adjust(item *ListingQualityProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumListingQualityProfileAdjuster struct {
	Minimum float64
}

var _ ListingQualityProfileFactor = (*MinimumListingQualityProfileAdjuster)(nil)

func (m *MinimumListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityProfileAdjuster) Adjust(item *ListingQualityProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ListingQualityProfileEngine runs the listing quality profile steps in order and keeps a trace of each.
type ListingQualityProfileEngine struct {
	Steps   []ListingQualityProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityProfileEngine) Run(item *ListingQualityProfile) float64 {
	current := item.EffectiveValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityProfileEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityProfileEngine) EvaluateAll(items []*ListingQualityProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingQualityProfileEngine(flagsValue *flags.Registry) *ListingQualityProfileEngine {
	return &ListingQualityProfileEngine{
		Steps: []ListingQualityProfileFactor{
			&RegionListingQualityProfileAdjuster{Factors: map[string]float64{"east": 0.76, "online": 0.86}},
			&TieredListingQualityProfileAdjuster{
				Bounds: []float64{4371.0, 5909.0, 8262.0},
				Rates:  []float64{1.1, 0.82, 1.02},
			},
			&FlaggedListingQualityProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-profile-primary",
				Percent: 2.7,
			},
			&RoundingListingQualityProfileAdjuster{Step: 0.5},
			&MinimumListingQualityProfileAdjuster{Minimum: 41.5},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 91589.7,
	}
}

// ListingQualityProfileDesk moves listing quality profiles through their life cycle and keeps a journal of
// what it did.
type ListingQualityProfileDesk struct {
	Store     ListingQualityProfileStore
	Validator *ListingQualityProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityProfileEngine
}

func (l *ListingQualityProfileDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityProfileDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality profile %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityProfileStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingQualityProfileDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality profile %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityProfileStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingQualityProfileDesk) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality profile %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityProfileDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewListingQualityProfileDesk(store ListingQualityProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingQualityProfileDesk {
	return &ListingQualityProfileDesk{
		Store:     store,
		Validator: DefaultListingQualityProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityProfileEngine(flagsValue),
	}
}

// ClassifyListingQualityProfile names the band a listing quality profile score falls in.
func ClassifyListingQualityProfile(score float64) string {
	if score < 17.2 {
		return "minimal"
	}
	if score < 38.9 {
		return "ok"
	}
	if score < 97.7 {
		return "high"
	}
	return "critical"
}

// NormalizeListingQualityProfileCode puts a listing quality profile code in its canonical LQP- form.
func NormalizeListingQualityProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQP-") {
		return clean
	}
	return fmt.Sprintf("LQP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingQualityProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeListingQualityProfile runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityProfile() int {
	policy := retry.DefaultPolicy("listing-quality-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
