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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityReviewStatus where a listing quality review is in its life cycle.
type ListingQualityReviewStatus string

const (
	ListingQualityReviewStatusProposed  ListingQualityReviewStatus = "proposed"
	ListingQualityReviewStatusApproved  ListingQualityReviewStatus = "approved"
	ListingQualityReviewStatusRejected  ListingQualityReviewStatus = "rejected"
	ListingQualityReviewStatusWithdrawn ListingQualityReviewStatus = "withdrawn"
)

// ListingQualityReview is a listing quality review as the listing quality team keeps it.
type ListingQualityReview struct {
	Code     string
	Title    string
	Maximum  float64
	Rate     float64
	Active   bool
	Category string
	Status   ListingQualityReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityReview) IsTerminal() bool {
	switch l.Status {
	case ListingQualityReviewStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingQualityReview) CanMoveTo(next ListingQualityReviewStatus) bool {
	switch l.Status {
	case ListingQualityReviewStatusProposed:
		switch next {
		case ListingQualityReviewStatusRejected:
			return true
		}
		return false
	case ListingQualityReviewStatusApproved:
		switch next {
		case ListingQualityReviewStatusWithdrawn:
			return true
		}
		return false
	case ListingQualityReviewStatusRejected:
		switch next {
		case ListingQualityReviewStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityReview) MoveTo(next ListingQualityReviewStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality review %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityReview) Label() string {
	return fmt.Sprintf("%v %v", "listing quality review", l.Code)
}

func (l *ListingQualityReview) NetValue() float64 {
	return math.Round((l.Rate+l.Maximum)*100) / 100
}

func (l *ListingQualityReview) Copy() *ListingQualityReview {
	return &ListingQualityReview{
		Code:     l.Code,
		Title:    l.Title,
		Maximum:  l.Maximum,
		Rate:     l.Rate,
		Active:   l.Active,
		Category: l.Category,
		Status:   l.Status,
	}
}

func (l *ListingQualityReview) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewListingQualityReview starts a listing quality review in status proposed.
func NewListingQualityReview(code string, title string) *ListingQualityReview {
	return &ListingQualityReview{
		Code:     code,
		Title:    title,
		Maximum:  0.0,
		Rate:     0.0,
		Active:   false,
		Category: "",
		Status:   ListingQualityReviewStatusProposed,
	}
}

// ListingQualityReviewRule is a rule a listing quality review must pass. Check returns its problems, or none.
type ListingQualityReviewRule interface {
	Check(item *ListingQualityReview) []string
}

type ListingQualityReviewRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityReviewRule = (*ListingQualityReviewRateRangeRule)(nil)

func (l *ListingQualityReviewRateRangeRule) Check(item *ListingQualityReview) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityReviewCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityReviewRule = (*ListingQualityReviewCodeLengthRule)(nil)

func (l *ListingQualityReviewCodeLengthRule) Check(item *ListingQualityReview) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityReviewRequiredCategoryRule struct {
	Message string
}

var _ ListingQualityReviewRule = (*ListingQualityReviewRequiredCategoryRule)(nil)

func (l *ListingQualityReviewRequiredCategoryRule) Check(item *ListingQualityReview) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityReviewAllowedTitleRule struct {
	Allowed []string
}

var _ ListingQualityReviewRule = (*ListingQualityReviewAllowedTitleRule)(nil)

func (l *ListingQualityReviewAllowedTitleRule) Check(item *ListingQualityReview) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

type ListingQualityReviewTitleLengthRule struct {
	MaxLength int
}

var _ ListingQualityReviewRule = (*ListingQualityReviewTitleLengthRule)(nil)

func (l *ListingQualityReviewTitleLengthRule) Check(item *ListingQualityReview) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityReviewValidator runs every rule of a listing quality review.
type ListingQualityReviewValidator struct {
	Rules []ListingQualityReviewRule
}

func (l *ListingQualityReviewValidator) Validate(item *ListingQualityReview) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityReviewValidator) RequireValid(item *ListingQualityReview) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityReviewValidator) ValidateAll(items []*ListingQualityReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityReviewValidator() *ListingQualityReviewValidator {
	return &ListingQualityReviewValidator{
		Rules: []ListingQualityReviewRule{
			&ListingQualityReviewRateRangeRule{Min: 8.9, Max: 3419.7},
			&ListingQualityReviewCodeLengthRule{MaxLength: 255},
			&ListingQualityReviewRequiredCategoryRule{Message: "listing quality review needs this field"},
			&ListingQualityReviewAllowedTitleRule{Allowed: []string{"default"}},
			&ListingQualityReviewTitleLengthRule{MaxLength: 1000},
		},
	}
}

// ListingQualityReviewStore keeps listing quality reviews by code.
type ListingQualityReviewStore interface {
	Find(code string) (*ListingQualityReview, bool)
	Save(item *ListingQualityReview)
	Remove(code string) bool
	List() []*ListingQualityReview
}

// MemoryListingQualityReviewStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityReviewStore struct {
	Items map[string]*ListingQualityReview
	Order []string
}

var _ ListingQualityReviewStore = (*MemoryListingQualityReviewStore)(nil)

func (m *MemoryListingQualityReviewStore) Find(code string) (*ListingQualityReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityReviewStore) Save(item *ListingQualityReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityReviewStore) Remove(code string) bool {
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

func (m *MemoryListingQualityReviewStore) List() []*ListingQualityReview {
	out := []*ListingQualityReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityReviewStore() ListingQualityReviewStore {
	return &MemoryListingQualityReviewStore{Items: map[string]*ListingQualityReview{}, Order: []string{}}
}

// CachedListingQualityReviewStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityReviewStore struct {
	Inner  ListingQualityReviewStore
	Cache  *cache.TTLCache[*ListingQualityReview]
	Hits   int
	Misses int
}

var _ ListingQualityReviewStore = (*CachedListingQualityReviewStore)(nil)

func (c *CachedListingQualityReviewStore) Find(code string) (*ListingQualityReview, bool) {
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

func (c *CachedListingQualityReviewStore) Save(item *ListingQualityReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityReviewStore) List() []*ListingQualityReview {
	return c.Inner.List()
}

func NewCachedListingQualityReviewStore(inner ListingQualityReviewStore, ttl int, clockValue clock.Clock) ListingQualityReviewStore {
	return &CachedListingQualityReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityReview](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityReviewQuery selects listing quality reviews. Empty fields match all.
type ListingQualityReviewQuery struct {
	Category   string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (l *ListingQualityReviewQuery) Matches(item *ListingQualityReview) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Maximum < l.MinMaximum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityReviewQuery) Apply(items []*ListingQualityReview) []*ListingQualityReview {
	matched := collections.Filter(items, func(candidate *ListingQualityReview) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityReviews(store ListingQualityReviewStore, query *ListingQualityReviewQuery) []*ListingQualityReview {
	return query.Apply(store.List())
}

// ListingQualityReviewView how screens and exports show a listing quality review.
type ListingQualityReviewView struct {
	Code         string
	Title        string
	Maximum      string
	Rate         string
	Active       string
	CategoryText string
	StatusLabel  string
}

func ToListingQualityReviewView(item *ListingQualityReview) *ListingQualityReviewView {
	return &ListingQualityReviewView{
		Code:         text.Truncate(item.Code, 64),
		Title:        text.Truncate(item.Title, 40),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		CategoryText: text.Truncate(item.Category, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityReviewViews(items []*ListingQualityReview) []*ListingQualityReviewView {
	views := []*ListingQualityReviewView{}
	for _, item := range items {
		views = append(views, ToListingQualityReviewView(item))
	}
	return views
}

func SumListingQualityReviewView(view *ListingQualityReviewView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedMaximum + parsedRate, nil
}

// ListingQualityReviewDesk moves listing quality reviews through their life cycle and keeps a journal of what
// it did.
type ListingQualityReviewDesk struct {
	Store     ListingQualityReviewStore
	Validator *ListingQualityReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingQualityReviewDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityReviewDesk) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality review %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityReviewStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *ListingQualityReviewDesk) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality review %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityReviewStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *ListingQualityReviewDesk) Sweep(cutoff int) int {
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

func NewListingQualityReviewDesk(store ListingQualityReviewStore, clockValue clock.Clock) *ListingQualityReviewDesk {
	return &ListingQualityReviewDesk{
		Store:     store,
		Validator: DefaultListingQualityReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeListingQualityReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyListingQualityReview names the band a listing quality review score falls in.
func ClassifyListingQualityReview(score float64) string {
	if score < 14.7 {
		return "watch"
	}
	if score < 53.0 {
		return "critical"
	}
	if score < 72.3 {
		return "elevated"
	}
	return "minimal"
}
