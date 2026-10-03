package preference

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityDraftStatus where a listing quality draft is in its life cycle.
type ListingQualityDraftStatus string

const (
	ListingQualityDraftStatusOpen     ListingQualityDraftStatus = "open"
	ListingQualityDraftStatusInReview ListingQualityDraftStatus = "in_review"
	ListingQualityDraftStatusResolved ListingQualityDraftStatus = "resolved"
	ListingQualityDraftStatusReopened ListingQualityDraftStatus = "reopened"
	ListingQualityDraftStatusArchived ListingQualityDraftStatus = "archived"
)

// ListingQualityDraft is a listing quality draft. Its code is unique within a tenant.
type ListingQualityDraft struct {
	Code       string
	Title      string
	Rate       float64
	FloorValue float64
	Priority   int
	Version    int
	Status     ListingQualityDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityDraft) IsTerminal() bool {
	switch l.Status {
	case ListingQualityDraftStatusArchived:
		return true
	}
	return false
}

func (l *ListingQualityDraft) CanMoveTo(next ListingQualityDraftStatus) bool {
	switch l.Status {
	case ListingQualityDraftStatusOpen:
		switch next {
		case ListingQualityDraftStatusResolved:
			return true
		}
		return false
	case ListingQualityDraftStatusInReview:
		switch next {
		case ListingQualityDraftStatusResolved:
			return true
		}
		return false
	case ListingQualityDraftStatusResolved:
		switch next {
		case ListingQualityDraftStatusArchived:
			return true
		}
		return false
	case ListingQualityDraftStatusReopened:
		return next == ListingQualityDraftStatusArchived
	}
	return false
}

func (l *ListingQualityDraft) MoveTo(next ListingQualityDraftStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality draft %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *ListingQualityDraft) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *ListingQualityDraft) EffectiveVolume() float64 {
	return math.Round(l.Rate*float64(l.Version)*100) / 100
}

func (l *ListingQualityDraft) Copy() *ListingQualityDraft {
	return &ListingQualityDraft{
		Code:       l.Code,
		Title:      l.Title,
		Rate:       l.Rate,
		FloorValue: l.FloorValue,
		Priority:   l.Priority,
		Version:    l.Version,
		Status:     l.Status,
	}
}

func (l *ListingQualityDraft) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingQualityDraft starts a listing quality draft in status open.
func NewListingQualityDraft(code string, title string) *ListingQualityDraft {
	return &ListingQualityDraft{
		Code:       code,
		Title:      title,
		Rate:       0.0,
		FloorValue: 0.0,
		Priority:   0,
		Version:    0,
		Status:     ListingQualityDraftStatusOpen,
	}
}

// ListingQualityDraftRule is a rule a listing quality draft must pass. Check returns its problems, or none.
type ListingQualityDraftRule interface {
	Check(item *ListingQualityDraft) []string
}

type ListingQualityDraftAllowedCodeRule struct {
	Allowed []string
}

var _ ListingQualityDraftRule = (*ListingQualityDraftAllowedCodeRule)(nil)

func (l *ListingQualityDraftAllowedCodeRule) Check(item *ListingQualityDraft) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type ListingQualityDraftFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityDraftRule = (*ListingQualityDraftFloorValueRangeRule)(nil)

func (l *ListingQualityDraftFloorValueRangeRule) Check(item *ListingQualityDraft) []string {
	value := item.FloorValue
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityDraftVersionRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityDraftRule = (*ListingQualityDraftVersionRangeRule)(nil)

func (l *ListingQualityDraftVersionRangeRule) Check(item *ListingQualityDraft) []string {
	value := item.Version
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityDraftCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityDraftRule = (*ListingQualityDraftCodePrefixRule)(nil)

func (l *ListingQualityDraftCodePrefixRule) Check(item *ListingQualityDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// ListingQualityDraftValidator runs every rule of a listing quality draft.
type ListingQualityDraftValidator struct {
	Rules []ListingQualityDraftRule
}

func (l *ListingQualityDraftValidator) Validate(item *ListingQualityDraft) []string {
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

func (l *ListingQualityDraftValidator) RequireValid(item *ListingQualityDraft) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityDraftValidator) ValidateAll(items []*ListingQualityDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityDraftValidator() *ListingQualityDraftValidator {
	return &ListingQualityDraftValidator{
		Rules: []ListingQualityDraftRule{
			&ListingQualityDraftAllowedCodeRule{Allowed: []string{"regional", "global", "tiered"}},
			&ListingQualityDraftFloorValueRangeRule{Min: 5.1, Max: 3378.3},
			&ListingQualityDraftVersionRangeRule{Min: 64, Max: 64},
			&ListingQualityDraftCodePrefixRule{Prefix: "X"},
		},
	}
}

// ListingQualityDraftStore keeps listing quality drafts by code.
type ListingQualityDraftStore interface {
	Find(code string) (*ListingQualityDraft, bool)
	Save(item *ListingQualityDraft)
	Remove(code string) bool
	List() []*ListingQualityDraft
}

// MemoryListingQualityDraftStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityDraftStore struct {
	Items map[string]*ListingQualityDraft
	Order []string
}

var _ ListingQualityDraftStore = (*MemoryListingQualityDraftStore)(nil)

func (m *MemoryListingQualityDraftStore) Find(code string) (*ListingQualityDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityDraftStore) Save(item *ListingQualityDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityDraftStore) Remove(code string) bool {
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

func (m *MemoryListingQualityDraftStore) List() []*ListingQualityDraft {
	out := []*ListingQualityDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityDraftStore() ListingQualityDraftStore {
	return &MemoryListingQualityDraftStore{Items: map[string]*ListingQualityDraft{}, Order: []string{}}
}

// CachedListingQualityDraftStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityDraftStore struct {
	Inner  ListingQualityDraftStore
	Cache  *cache.TTLCache[*ListingQualityDraft]
	Hits   int
	Misses int
}

var _ ListingQualityDraftStore = (*CachedListingQualityDraftStore)(nil)

func (c *CachedListingQualityDraftStore) Find(code string) (*ListingQualityDraft, bool) {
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

func (c *CachedListingQualityDraftStore) Save(item *ListingQualityDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityDraftStore) List() []*ListingQualityDraft {
	return c.Inner.List()
}

func NewCachedListingQualityDraftStore(inner ListingQualityDraftStore, ttl int, clockValue clock.Clock) ListingQualityDraftStore {
	return &CachedListingQualityDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityDraftQuery selects listing quality drafts. Empty fields match all.
type ListingQualityDraftQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (l *ListingQualityDraftQuery) Matches(item *ListingQualityDraft) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.FloorValue < l.MinFloorValue {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityDraftQuery) Apply(items []*ListingQualityDraft) []*ListingQualityDraft {
	matched := collections.Filter(items, func(candidate *ListingQualityDraft) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityDrafts(store ListingQualityDraftStore, query *ListingQualityDraftQuery) []*ListingQualityDraft {
	return query.Apply(store.List())
}

// ListingQualityDraftView how screens and exports show a listing quality draft.
type ListingQualityDraftView struct {
	Code         string
	Title        string
	Rate         string
	FloorValue   string
	PriorityText string
	Version      string
	StatusLabel  string
}

func ToListingQualityDraftView(item *ListingQualityDraft) *ListingQualityDraftView {
	return &ListingQualityDraftView{
		Code:         item.Code,
		Title:        item.Title,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		PriorityText: strconv.Itoa(item.Priority),
		Version:      strconv.Itoa(item.Version),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityDraftViews(items []*ListingQualityDraft) []*ListingQualityDraftView {
	views := []*ListingQualityDraftView{}
	for _, item := range items {
		views = append(views, ToListingQualityDraftView(item))
	}
	return views
}

func SumListingQualityDraftView(view *ListingQualityDraftView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedRate + parsedFloorValue + float64(parsedPriority), nil
}

// ListingQualityDraftBudgetFit counts how many amounts fit in a budget of 99086.0, in order.
func ListingQualityDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99086.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ListingQualityDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
