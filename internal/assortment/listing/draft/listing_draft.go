// Package draft holds the listing draft records of assortment's listing work, and the rules, stores, and
// calculations around them.
package draft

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

// ListingDraftStatus where a listing draft is in its life cycle.
type ListingDraftStatus string

const (
	ListingDraftStatusIdle     ListingDraftStatus = "idle"
	ListingDraftStatusWarming  ListingDraftStatus = "warming"
	ListingDraftStatusReady    ListingDraftStatus = "ready"
	ListingDraftStatusDraining ListingDraftStatus = "draining"
	ListingDraftStatusStopped  ListingDraftStatus = "stopped"
)

// ListingDraft is one listing draft, with what the planners need to act on it.
type ListingDraft struct {
	Code         string
	Label        string
	Currency     string
	Discount     float64
	Description  string
	Timezone     string
	ContactEmail string
	Title        string
	Status       ListingDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingDraft) IsTerminal() bool {
	switch l.Status {
	case ListingDraftStatusStopped:
		return true
	}
	return false
}

func (l *ListingDraft) CanMoveTo(next ListingDraftStatus) bool {
	switch l.Status {
	case ListingDraftStatusIdle:
		switch next {
		case ListingDraftStatusReady, ListingDraftStatusDraining:
			return true
		}
		return false
	case ListingDraftStatusWarming:
		switch next {
		case ListingDraftStatusReady, ListingDraftStatusStopped:
			return true
		}
		return false
	case ListingDraftStatusReady:
		switch next {
		case ListingDraftStatusStopped:
			return true
		}
		return false
	case ListingDraftStatusDraining:
		switch next {
		case ListingDraftStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *ListingDraft) MoveTo(next ListingDraftStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing draft %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingDraft) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *ListingDraft) MeasuredValue() float64 {
	return l.Discount
}

func (l *ListingDraft) Copy() *ListingDraft {
	return &ListingDraft{
		Code:         l.Code,
		Label:        l.Label,
		Currency:     l.Currency,
		Discount:     l.Discount,
		Description:  l.Description,
		Timezone:     l.Timezone,
		ContactEmail: l.ContactEmail,
		Title:        l.Title,
		Status:       l.Status,
	}
}

func (l *ListingDraft) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingDraft starts a listing draft in status idle.
func NewListingDraft(code string, label string) *ListingDraft {
	return &ListingDraft{
		Code:         code,
		Label:        label,
		Currency:     "",
		Discount:     0.0,
		Description:  "",
		Timezone:     "",
		ContactEmail: "",
		Title:        "",
		Status:       ListingDraftStatusIdle,
	}
}

// ListingDraftRule is a rule a listing draft must pass. Check returns its problems, or none.
type ListingDraftRule interface {
	Check(item *ListingDraft) []string
}

type ListingDraftCodePrefixRule struct {
	Prefix string
}

var _ ListingDraftRule = (*ListingDraftCodePrefixRule)(nil)

func (l *ListingDraftCodePrefixRule) Check(item *ListingDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingDraftDescriptionLengthRule struct {
	MaxLength int
}

var _ ListingDraftRule = (*ListingDraftDescriptionLengthRule)(nil)

func (l *ListingDraftDescriptionLengthRule) Check(item *ListingDraft) []string {
	size := len(item.Description)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingDraftAllowedTimezoneRule struct {
	Allowed []string
}

var _ ListingDraftRule = (*ListingDraftAllowedTimezoneRule)(nil)

func (l *ListingDraftAllowedTimezoneRule) Check(item *ListingDraft) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is above maximum", item.Timezone)}
	}
	return []string{}
}

type ListingDraftRequiredCurrencyRule struct {
	Message string
}

var _ ListingDraftRule = (*ListingDraftRequiredCurrencyRule)(nil)

func (l *ListingDraftRequiredCurrencyRule) Check(item *ListingDraft) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingDraftLabelLengthRule struct {
	MaxLength int
}

var _ ListingDraftRule = (*ListingDraftLabelLengthRule)(nil)

func (l *ListingDraftLabelLengthRule) Check(item *ListingDraft) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingDraftRequiredCodeRule struct {
	Message string
}

var _ ListingDraftRule = (*ListingDraftRequiredCodeRule)(nil)

func (l *ListingDraftRequiredCodeRule) Check(item *ListingDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingDraftValidator runs every rule of a listing draft.
type ListingDraftValidator struct {
	Rules []ListingDraftRule
}

func (l *ListingDraftValidator) Validate(item *ListingDraft) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingDraftValidator) RequireValid(item *ListingDraft) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingDraftValidator) ValidateAll(items []*ListingDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingDraftValidator() *ListingDraftValidator {
	return &ListingDraftValidator{
		Rules: []ListingDraftRule{
			&ListingDraftCodePrefixRule{Prefix: "X"},
			&ListingDraftDescriptionLengthRule{MaxLength: 80},
			&ListingDraftAllowedTimezoneRule{Allowed: []string{"legacy", "weighted"}},
			&ListingDraftRequiredCurrencyRule{Message: "listing draft needs this field"},
			&ListingDraftLabelLengthRule{MaxLength: 1000},
			&ListingDraftRequiredCodeRule{Message: "listing draft needs an entry"},
		},
	}
}

// ListingDraftStore keeps listing drafts by code.
type ListingDraftStore interface {
	Find(code string) (*ListingDraft, bool)
	Save(item *ListingDraft)
	Remove(code string) bool
	List() []*ListingDraft
}

// MemoryListingDraftStore keeps records in memory, in the order they were first saved.
type MemoryListingDraftStore struct {
	Items map[string]*ListingDraft
	Order []string
}

var _ ListingDraftStore = (*MemoryListingDraftStore)(nil)

func (m *MemoryListingDraftStore) Find(code string) (*ListingDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingDraftStore) Save(item *ListingDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingDraftStore) Remove(code string) bool {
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

func (m *MemoryListingDraftStore) List() []*ListingDraft {
	out := []*ListingDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingDraftStore() ListingDraftStore {
	return &MemoryListingDraftStore{Items: map[string]*ListingDraft{}, Order: []string{}}
}

// CachedListingDraftStore serves reads from a short-lived cache in front of another store.
type CachedListingDraftStore struct {
	Inner  ListingDraftStore
	Cache  *cache.TTLCache[*ListingDraft]
	Hits   int
	Misses int
}

var _ ListingDraftStore = (*CachedListingDraftStore)(nil)

func (c *CachedListingDraftStore) Find(code string) (*ListingDraft, bool) {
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

func (c *CachedListingDraftStore) Save(item *ListingDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingDraftStore) List() []*ListingDraft {
	return c.Inner.List()
}

func NewCachedListingDraftStore(inner ListingDraftStore, ttl int, clockValue clock.Clock) ListingDraftStore {
	return &CachedListingDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingDraftQuery selects listing drafts. Empty fields match all.
type ListingDraftQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (l *ListingDraftQuery) Matches(item *ListingDraft) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Discount < l.MinDiscount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingDraftQuery) Apply(items []*ListingDraft) []*ListingDraft {
	matched := collections.Filter(items, func(candidate *ListingDraft) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingDrafts(store ListingDraftStore, query *ListingDraftQuery) []*ListingDraft {
	return query.Apply(store.List())
}

// ListingDraftModifier is one step of the listing draft calculation.
type ListingDraftModifier interface {
	Describe() string
	Adjust(item *ListingDraft, value float64) float64
}

type TieredListingDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingDraftModifier = (*TieredListingDraftAdjuster)(nil)

func (tlda *TieredListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlda.Bounds))
}

func (tlda *TieredListingDraftAdjuster) Adjust(item *ListingDraft, value float64) float64 {
	for index := range len(tlda.Bounds) {
		if value <= tlda.Bounds[index] && index < len(tlda.Rates) {
			return value * tlda.Rates[index]
		}
	}
	return value
}

type LabelListingDraftAdjuster struct {
	Factors map[string]float64
}

var _ ListingDraftModifier = (*LabelListingDraftAdjuster)(nil)

func (l *LabelListingDraftAdjuster) Describe() string {
	return "by label"
}

func (l *LabelListingDraftAdjuster) Adjust(item *ListingDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ListingDraftDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ListingDraftModifier = (*ListingDraftDiscountOffsetAdjuster)(nil)

func (l *ListingDraftDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", l.Weight)
}

func (l *ListingDraftDiscountOffsetAdjuster) Adjust(item *ListingDraft, value float64) float64 {
	return value + item.Discount*l.Weight
}

type FlaggedListingDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingDraftModifier = (*FlaggedListingDraftAdjuster)(nil)

func (f *FlaggedListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingDraftAdjuster) Adjust(item *ListingDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingListingDraftAdjuster struct {
	Step float64
}

var _ ListingDraftModifier = (*RoundingListingDraftAdjuster)(nil)

func (r *RoundingListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingDraftAdjuster) Adjust(item *ListingDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapListingDraftAdjuster struct {
	Cap float64
}

var _ ListingDraftModifier = (*CapListingDraftAdjuster)(nil)

func (c *CapListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingDraftAdjuster) Adjust(item *ListingDraft, value float64) float64 {
	return min(value, c.Cap)
}

// ListingDraftEngine runs the listing draft steps in order and keeps a trace of each.
type ListingDraftEngine struct {
	Steps   []ListingDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingDraftEngine) Run(item *ListingDraft) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingDraftEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingDraftEngine) EvaluateAll(items []*ListingDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingDraftEngine(flagsValue *flags.Registry) *ListingDraftEngine {
	return &ListingDraftEngine{
		Steps: []ListingDraftModifier{
			&TieredListingDraftAdjuster{Bounds: []float64{842.0, 3991.0}, Rates: []float64{1.15, 1.1}},
			&LabelListingDraftAdjuster{Factors: map[string]float64{"west": 0.98, "north": 0.71, "south": 1.4}},
			&ListingDraftDiscountOffsetAdjuster{Weight: 1.32},
			&FlaggedListingDraftAdjuster{Flags: flagsValue, Flag: "listing-draft-manual", Percent: 8.9},
			&RoundingListingDraftAdjuster{Step: 0.05},
			&CapListingDraftAdjuster{Cap: 45336.0},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 77338.9,
	}
}

// ListingDraftView how screens and exports show a listing draft.
type ListingDraftView struct {
	Code         string
	Label        string
	Currency     string
	Discount     string
	Description  string
	Timezone     string
	ContactEmail string
	Title        string
	StatusLabel  string
}

func ToListingDraftView(item *ListingDraft) *ListingDraftView {
	return &ListingDraftView{
		Code:         item.Code,
		Label:        item.Label,
		Currency:     item.Currency,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Description:  text.Truncate(item.Description, 120),
		Timezone:     item.Timezone,
		ContactEmail: item.ContactEmail,
		Title:        text.Truncate(item.Title, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingDraftViews(items []*ListingDraft) []*ListingDraftView {
	views := []*ListingDraftView{}
	for _, item := range items {
		views = append(views, ToListingDraftView(item))
	}
	return views
}

func SumListingDraftView(view *ListingDraftView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

func ListingDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ListingDraftBudgetFit counts how many amounts fit in a budget of 84724.0, in order.
func ListingDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84724.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ListingDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeListingDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
