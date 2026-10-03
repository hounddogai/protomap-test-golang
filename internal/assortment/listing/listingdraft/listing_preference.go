package listingdraft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingPreferenceStatus where a listing preference is in its life cycle.
type ListingPreferenceStatus string

const (
	ListingPreferenceStatusOpen     ListingPreferenceStatus = "open"
	ListingPreferenceStatusInReview ListingPreferenceStatus = "in_review"
	ListingPreferenceStatusResolved ListingPreferenceStatus = "resolved"
	ListingPreferenceStatusReopened ListingPreferenceStatus = "reopened"
	ListingPreferenceStatusArchived ListingPreferenceStatus = "archived"
)

// ListingPreference is a listing preference. Its code is unique within a tenant.
type ListingPreference struct {
	Code            string
	Label           string
	Discount        float64
	Reviewer        string
	DurationMinutes int
	Region          string
	PromoCode       string
	Tags            []string
	Ceiling         float64
	LeadTimeDays    int
	Status          ListingPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingPreference) IsTerminal() bool {
	switch l.Status {
	case ListingPreferenceStatusArchived:
		return true
	}
	return false
}

func (l *ListingPreference) CanMoveTo(next ListingPreferenceStatus) bool {
	switch l.Status {
	case ListingPreferenceStatusOpen:
		switch next {
		case ListingPreferenceStatusReopened:
			return true
		}
		return false
	case ListingPreferenceStatusInReview:
		return next == ListingPreferenceStatusResolved || next == ListingPreferenceStatusArchived
	case ListingPreferenceStatusResolved:
		switch next {
		case ListingPreferenceStatusArchived:
			return true
		}
		return false
	case ListingPreferenceStatusReopened:
		switch next {
		case ListingPreferenceStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *ListingPreference) MoveTo(next ListingPreferenceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing preference %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingPreference) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *ListingPreference) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *ListingPreference) WeightedExposure() float64 {
	return math.Round(l.Ceiling*float64(l.LeadTimeDays)*100) / 100
}

func (l *ListingPreference) Copy() *ListingPreference {
	return &ListingPreference{
		Code:            l.Code,
		Label:           l.Label,
		Discount:        l.Discount,
		Reviewer:        l.Reviewer,
		DurationMinutes: l.DurationMinutes,
		Region:          l.Region,
		PromoCode:       l.PromoCode,
		Tags:            l.Tags,
		Ceiling:         l.Ceiling,
		LeadTimeDays:    l.LeadTimeDays,
		Status:          l.Status,
	}
}

func (l *ListingPreference) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingPreference starts a listing preference in status open.
func NewListingPreference(code string, label string) *ListingPreference {
	return &ListingPreference{
		Code:            code,
		Label:           label,
		Discount:        0.0,
		Reviewer:        "",
		DurationMinutes: 0,
		Region:          "",
		PromoCode:       "",
		Tags:            []string{},
		Ceiling:         0.0,
		LeadTimeDays:    0,
		Status:          ListingPreferenceStatusOpen,
	}
}

// ListingPreferenceRule is a rule a listing preference must pass. Check returns its problems, or none.
type ListingPreferenceRule interface {
	Check(item *ListingPreference) []string
}

type ListingPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ ListingPreferenceRule = (*ListingPreferenceCodeLengthRule)(nil)

func (l *ListingPreferenceCodeLengthRule) Check(item *ListingPreference) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingPreferenceRequiredLabelRule struct {
	Message string
}

var _ ListingPreferenceRule = (*ListingPreferenceRequiredLabelRule)(nil)

func (l *ListingPreferenceRequiredLabelRule) Check(item *ListingPreference) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingPreferenceTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ListingPreferenceRule = (*ListingPreferenceTagsLimitRule)(nil)

func (l *ListingPreferenceTagsLimitRule) Check(item *ListingPreference) []string {
	problems := []string{}
	if len(item.Tags) > l.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), l.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(l.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// ListingPreferenceValidator runs every rule of a listing preference.
type ListingPreferenceValidator struct {
	Rules []ListingPreferenceRule
}

func (l *ListingPreferenceValidator) Validate(item *ListingPreference) []string {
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

func (l *ListingPreferenceValidator) RequireValid(item *ListingPreference) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingPreferenceValidator) ValidateAll(items []*ListingPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingPreferenceValidator() *ListingPreferenceValidator {
	return &ListingPreferenceValidator{
		Rules: []ListingPreferenceRule{
			&ListingPreferenceCodeLengthRule{MaxLength: 86400},
			&ListingPreferenceRequiredLabelRule{Message: "listing preference needs a value"},
			&ListingPreferenceTagsLimitRule{MaxCount: 80, Banned: []string{"rolling", "capped", "tiered"}},
		},
	}
}

// ListingPreferenceStore keeps listing preferences by code.
type ListingPreferenceStore interface {
	Find(code string) (*ListingPreference, bool)
	Save(item *ListingPreference)
	Remove(code string) bool
	List() []*ListingPreference
}

// MemoryListingPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryListingPreferenceStore struct {
	Items map[string]*ListingPreference
	Order []string
}

var _ ListingPreferenceStore = (*MemoryListingPreferenceStore)(nil)

func (m *MemoryListingPreferenceStore) Find(code string) (*ListingPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingPreferenceStore) Save(item *ListingPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingPreferenceStore) Remove(code string) bool {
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

func (m *MemoryListingPreferenceStore) List() []*ListingPreference {
	out := []*ListingPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingPreferenceStore() ListingPreferenceStore {
	return &MemoryListingPreferenceStore{Items: map[string]*ListingPreference{}, Order: []string{}}
}

// CachedListingPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedListingPreferenceStore struct {
	Inner  ListingPreferenceStore
	Cache  *cache.TTLCache[*ListingPreference]
	Hits   int
	Misses int
}

var _ ListingPreferenceStore = (*CachedListingPreferenceStore)(nil)

func (c *CachedListingPreferenceStore) Find(code string) (*ListingPreference, bool) {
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

func (c *CachedListingPreferenceStore) Save(item *ListingPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingPreferenceStore) List() []*ListingPreference {
	return c.Inner.List()
}

func NewCachedListingPreferenceStore(inner ListingPreferenceStore, ttl int, clockValue clock.Clock) ListingPreferenceStore {
	return &CachedListingPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingPreferenceQuery selects listing preferences. Empty fields match all.
type ListingPreferenceQuery struct {
	Region             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (l *ListingPreferenceQuery) Matches(item *ListingPreference) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.DurationMinutes < l.MinDurationMinutes {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingPreferenceQuery) Apply(items []*ListingPreference) []*ListingPreference {
	matched := collections.Filter(items, func(candidate *ListingPreference) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingPreferences(store ListingPreferenceStore, query *ListingPreferenceQuery) []*ListingPreference {
	return query.Apply(store.List())
}

// ListingPreferenceFactor is one step of the listing preference calculation.
type ListingPreferenceFactor interface {
	Describe() string
	Adjust(item *ListingPreference, value float64) float64
}

type FlaggedListingPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingPreferenceFactor = (*FlaggedListingPreferenceAdjuster)(nil)

func (f *FlaggedListingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingPreferenceAdjuster) Adjust(item *ListingPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumListingPreferenceAdjuster struct {
	Minimum float64
}

var _ ListingPreferenceFactor = (*MinimumListingPreferenceAdjuster)(nil)

func (m *MinimumListingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingPreferenceAdjuster) Adjust(item *ListingPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingListingPreferenceAdjuster struct {
	Step float64
}

var _ ListingPreferenceFactor = (*RoundingListingPreferenceAdjuster)(nil)

func (r *RoundingListingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingPreferenceAdjuster) Adjust(item *ListingPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredListingPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingPreferenceFactor = (*TieredListingPreferenceAdjuster)(nil)

func (tlpa *TieredListingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlpa.Bounds))
}

func (tlpa *TieredListingPreferenceAdjuster) Adjust(item *ListingPreference, value float64) float64 {
	for index := range len(tlpa.Bounds) {
		if value <= tlpa.Bounds[index] && index < len(tlpa.Rates) {
			return value * tlpa.Rates[index]
		}
	}
	return value
}

// ListingPreferenceEngine runs the listing preference steps in order and keeps a trace of each.
type ListingPreferenceEngine struct {
	Steps   []ListingPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingPreferenceEngine) Price(item *ListingPreference) float64 {
	current := item.WeightedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingPreferenceEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingPreferenceEngine) EvaluateAll(items []*ListingPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingPreferenceEngine(flagsValue *flags.Registry) *ListingPreferenceEngine {
	return &ListingPreferenceEngine{
		Steps: []ListingPreferenceFactor{
			&FlaggedListingPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-preference-tiered",
				Percent: -9.4,
			},
			&MinimumListingPreferenceAdjuster{Minimum: 17.2},
			&RoundingListingPreferenceAdjuster{Step: 1.0},
			&TieredListingPreferenceAdjuster{Bounds: []float64{263.0, 9915.0}, Rates: []float64{0.91, 1.0}},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 55356.0,
	}
}

// ListingPreferenceView how screens and exports show a listing preference.
type ListingPreferenceView struct {
	Code                string
	Label               string
	Discount            string
	Reviewer            string
	DurationMinutesText string
	RegionText          string
	PromoCode           string
	Ceiling             string
	LeadTimeDaysText    string
	StatusLabel         string
}

func ToListingPreferenceView(item *ListingPreference) *ListingPreferenceView {
	return &ListingPreferenceView{
		Code:                item.Code,
		Label:               item.Label,
		Discount:            strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Reviewer:            text.Truncate(item.Reviewer, 120),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		RegionText:          item.Region,
		PromoCode:           item.PromoCode,
		Ceiling:             strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		LeadTimeDaysText:    strconv.Itoa(item.LeadTimeDays),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToListingPreferenceViews(items []*ListingPreference) []*ListingPreferenceView {
	views := []*ListingPreferenceView{}
	for _, item := range items {
		views = append(views, ToListingPreferenceView(item))
	}
	return views
}

func SumListingPreferenceView(view *ListingPreferenceView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedDiscount + float64(parsedDurationMinutes) + parsedCeiling, nil
}

// ListingPreferenceWorkflow moves listing preferences through their life cycle and keeps a journal of what it
// did.
type ListingPreferenceWorkflow struct {
	Store     ListingPreferenceStore
	Validator *ListingPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingPreferenceEngine
}

func (l *ListingPreferenceWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingPreferenceWorkflow) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing preference %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingPreferenceStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *ListingPreferenceWorkflow) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing preference %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingPreferenceStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *ListingPreferenceWorkflow) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing preference %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingPreferenceWorkflow) Sweep(cutoff int) int {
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

func NewListingPreferenceWorkflow(store ListingPreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingPreferenceWorkflow {
	return &ListingPreferenceWorkflow{
		Store:     store,
		Validator: DefaultListingPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingPreferenceEngine(flagsValue),
	}
}

// ListingPreferenceBudgetFit counts how many amounts fit in a budget of 89513.0, in order.
func ListingPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89513.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeListingPreferenceCode puts a listing preference code in its canonical LP- form.
func NormalizeListingPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LP-") {
		return clean
	}
	return fmt.Sprintf("LP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
