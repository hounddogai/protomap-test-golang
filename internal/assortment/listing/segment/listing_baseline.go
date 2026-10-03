package segment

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

// ListingBaselineStatus where a listing baseline is in its life cycle.
type ListingBaselineStatus string

const (
	ListingBaselineStatusPlanned    ListingBaselineStatus = "planned"
	ListingBaselineStatusScheduled  ListingBaselineStatus = "scheduled"
	ListingBaselineStatusInProgress ListingBaselineStatus = "in_progress"
	ListingBaselineStatusCompleted  ListingBaselineStatus = "completed"
	ListingBaselineStatusCancelled  ListingBaselineStatus = "cancelled"
)

// ListingBaseline is the record of a listing baseline and its current status.
type ListingBaseline struct {
	Code         string
	Label        string
	Description  string
	ContactEmail string
	Attempts     int
	Quantity     int
	Attributes   map[string]string
	Status       ListingBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingBaseline) IsTerminal() bool {
	switch l.Status {
	case ListingBaselineStatusCancelled:
		return true
	}
	return false
}

func (l *ListingBaseline) CanMoveTo(next ListingBaselineStatus) bool {
	switch l.Status {
	case ListingBaselineStatusPlanned:
		return next == ListingBaselineStatusCancelled
	case ListingBaselineStatusScheduled:
		return next == ListingBaselineStatusCancelled
	case ListingBaselineStatusInProgress:
		return next == ListingBaselineStatusCompleted || next == ListingBaselineStatusCancelled
	case ListingBaselineStatusCompleted:
		switch next {
		case ListingBaselineStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingBaseline) MoveTo(next ListingBaselineStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing baseline %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing baseline", l.Code)
}

func (l *ListingBaseline) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *ListingBaseline) ProjectedExposure() float64 {
	return math.Round((float64(l.Attempts)+float64(l.Quantity))*100) / 100
}

func (l *ListingBaseline) Copy() *ListingBaseline {
	return &ListingBaseline{
		Code:         l.Code,
		Label:        l.Label,
		Description:  l.Description,
		ContactEmail: l.ContactEmail,
		Attempts:     l.Attempts,
		Quantity:     l.Quantity,
		Attributes:   l.Attributes,
		Status:       l.Status,
	}
}

func (l *ListingBaseline) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingBaseline starts a listing baseline in status planned.
func NewListingBaseline(code string, label string) *ListingBaseline {
	return &ListingBaseline{
		Code:         code,
		Label:        label,
		Description:  "",
		ContactEmail: "",
		Attempts:     0,
		Quantity:     0,
		Attributes:   map[string]string{},
		Status:       ListingBaselineStatusPlanned,
	}
}

// ListingBaselineRule is a rule a listing baseline must pass. Check returns its problems, or none.
type ListingBaselineRule interface {
	Check(item *ListingBaseline) []string
}

type ListingBaselineRequiredDescriptionRule struct {
	Message string
}

var _ ListingBaselineRule = (*ListingBaselineRequiredDescriptionRule)(nil)

func (l *ListingBaselineRequiredDescriptionRule) Check(item *ListingBaseline) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingBaselineLabelLengthRule struct {
	MaxLength int
}

var _ ListingBaselineRule = (*ListingBaselineLabelLengthRule)(nil)

func (l *ListingBaselineLabelLengthRule) Check(item *ListingBaseline) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingBaselineRequiredCodeRule struct {
	Message string
}

var _ ListingBaselineRule = (*ListingBaselineRequiredCodeRule)(nil)

func (l *ListingBaselineRequiredCodeRule) Check(item *ListingBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingBaselineValidator runs every rule of a listing baseline.
type ListingBaselineValidator struct {
	Rules []ListingBaselineRule
}

func (l *ListingBaselineValidator) Validate(item *ListingBaseline) []string {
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

func (l *ListingBaselineValidator) RequireValid(item *ListingBaseline) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingBaselineValidator) ValidateAll(items []*ListingBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingBaselineValidator() *ListingBaselineValidator {
	return &ListingBaselineValidator{
		Rules: []ListingBaselineRule{
			&ListingBaselineRequiredDescriptionRule{Message: "listing baseline needs an entry"},
			&ListingBaselineLabelLengthRule{MaxLength: 255},
			&ListingBaselineRequiredCodeRule{Message: "listing baseline needs a value"},
		},
	}
}

// ListingBaselineStore keeps listing baselines by code.
type ListingBaselineStore interface {
	Find(code string) (*ListingBaseline, bool)
	Save(item *ListingBaseline)
	Remove(code string) bool
	List() []*ListingBaseline
}

// MemoryListingBaselineStore keeps records in memory, in the order they were first saved.
type MemoryListingBaselineStore struct {
	Items map[string]*ListingBaseline
	Order []string
}

var _ ListingBaselineStore = (*MemoryListingBaselineStore)(nil)

func (m *MemoryListingBaselineStore) Find(code string) (*ListingBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingBaselineStore) Save(item *ListingBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingBaselineStore) Remove(code string) bool {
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

func (m *MemoryListingBaselineStore) List() []*ListingBaseline {
	out := []*ListingBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingBaselineStore() ListingBaselineStore {
	return &MemoryListingBaselineStore{Items: map[string]*ListingBaseline{}, Order: []string{}}
}

// CachedListingBaselineStore serves reads from a short-lived cache in front of another store.
type CachedListingBaselineStore struct {
	Inner  ListingBaselineStore
	Cache  *cache.TTLCache[*ListingBaseline]
	Hits   int
	Misses int
}

var _ ListingBaselineStore = (*CachedListingBaselineStore)(nil)

func (c *CachedListingBaselineStore) Find(code string) (*ListingBaseline, bool) {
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

func (c *CachedListingBaselineStore) Save(item *ListingBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingBaselineStore) List() []*ListingBaseline {
	return c.Inner.List()
}

func NewCachedListingBaselineStore(inner ListingBaselineStore, ttl int, clockValue clock.Clock) ListingBaselineStore {
	return &CachedListingBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingBaselineQuery selects listing baselines. Empty fields match all.
type ListingBaselineQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (l *ListingBaselineQuery) Matches(item *ListingBaseline) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Quantity < l.MinQuantity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingBaselineQuery) Apply(items []*ListingBaseline) []*ListingBaseline {
	matched := collections.Filter(items, func(candidate *ListingBaseline) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingBaselines(store ListingBaselineStore, query *ListingBaselineQuery) []*ListingBaseline {
	return query.Apply(store.List())
}

// ListingBaselineView how screens and exports show a listing baseline.
type ListingBaselineView struct {
	CodeText     string
	Label        string
	Description  string
	ContactEmail string
	AttemptsText string
	Quantity     string
	StatusLabel  string
}

func ToListingBaselineView(item *ListingBaseline) *ListingBaselineView {
	return &ListingBaselineView{
		CodeText:     item.Code,
		Label:        item.Label,
		Description:  item.Description,
		ContactEmail: item.ContactEmail,
		AttemptsText: strconv.Itoa(item.Attempts),
		Quantity:     strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingBaselineViews(items []*ListingBaseline) []*ListingBaselineView {
	views := []*ListingBaselineView{}
	for _, item := range items {
		views = append(views, ToListingBaselineView(item))
	}
	return views
}

func SumListingBaselineView(view *ListingBaselineView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedQuantity), nil
}

// ClassifyListingBaseline names the band a listing baseline score falls in.
func ClassifyListingBaseline(score float64) string {
	if score < 72.8 {
		return "critical"
	}
	if score < 88.7 {
		return "watch"
	}
	return "low"
}

func ListingBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
