package snapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingDigestStatus where a listing digest is in its life cycle.
type ListingDigestStatus string

const (
	ListingDigestStatusPlanned    ListingDigestStatus = "planned"
	ListingDigestStatusScheduled  ListingDigestStatus = "scheduled"
	ListingDigestStatusInProgress ListingDigestStatus = "in_progress"
	ListingDigestStatusCompleted  ListingDigestStatus = "completed"
	ListingDigestStatusCancelled  ListingDigestStatus = "cancelled"
)

// ListingDigest is a listing digest as the listing team keeps it.
type ListingDigest struct {
	Code       string
	Name       string
	ExpiresAt  int
	Summary    string
	WindowDays int
	EndsAt     int
	Status     ListingDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingDigest) IsTerminal() bool {
	switch l.Status {
	case ListingDigestStatusCancelled:
		return true
	}
	return false
}

func (l *ListingDigest) CanMoveTo(next ListingDigestStatus) bool {
	switch l.Status {
	case ListingDigestStatusPlanned:
		return next == ListingDigestStatusCompleted || next == ListingDigestStatusCancelled
	case ListingDigestStatusScheduled:
		return next == ListingDigestStatusInProgress || next == ListingDigestStatusCancelled
	case ListingDigestStatusInProgress:
		return next == ListingDigestStatusCancelled
	case ListingDigestStatusCompleted:
		return next == ListingDigestStatusCancelled
	}
	return false
}

func (l *ListingDigest) MoveTo(next ListingDigestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing digest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *ListingDigest) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *ListingDigest) NetVolume() float64 {
	return math.Round(float64(l.EndsAt)*float64(l.WindowDays)*100) / 100
}

func (l *ListingDigest) Copy() *ListingDigest {
	return &ListingDigest{
		Code:       l.Code,
		Name:       l.Name,
		ExpiresAt:  l.ExpiresAt,
		Summary:    l.Summary,
		WindowDays: l.WindowDays,
		EndsAt:     l.EndsAt,
		Status:     l.Status,
	}
}

func (l *ListingDigest) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingDigest starts a listing digest in status planned.
func NewListingDigest(code string, name string) *ListingDigest {
	return &ListingDigest{
		Code:       code,
		Name:       name,
		ExpiresAt:  0,
		Summary:    "",
		WindowDays: 0,
		EndsAt:     0,
		Status:     ListingDigestStatusPlanned,
	}
}

// ListingDigestRule is a rule a listing digest must pass. Check returns its problems, or none.
type ListingDigestRule interface {
	Check(item *ListingDigest) []string
}

type ListingDigestNameLengthRule struct {
	MaxLength int
}

var _ ListingDigestRule = (*ListingDigestNameLengthRule)(nil)

func (l *ListingDigestNameLengthRule) Check(item *ListingDigest) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingDigestCodePrefixRule struct {
	Prefix string
}

var _ ListingDigestRule = (*ListingDigestCodePrefixRule)(nil)

func (l *ListingDigestCodePrefixRule) Check(item *ListingDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingDigestRequiredNameRule struct {
	Message string
}

var _ ListingDigestRule = (*ListingDigestRequiredNameRule)(nil)

func (l *ListingDigestRequiredNameRule) Check(item *ListingDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingDigestSummaryLengthRule struct {
	MaxLength int
}

var _ ListingDigestRule = (*ListingDigestSummaryLengthRule)(nil)

func (l *ListingDigestSummaryLengthRule) Check(item *ListingDigest) []string {
	size := len(item.Summary)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingDigestRequiredSummaryRule struct {
	Message string
}

var _ ListingDigestRule = (*ListingDigestRequiredSummaryRule)(nil)

func (l *ListingDigestRequiredSummaryRule) Check(item *ListingDigest) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingDigestWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ListingDigestRule = (*ListingDigestWindowDaysRangeRule)(nil)

func (l *ListingDigestWindowDaysRangeRule) Check(item *ListingDigest) []string {
	value := item.WindowDays
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// ListingDigestValidator runs every rule of a listing digest.
type ListingDigestValidator struct {
	Rules []ListingDigestRule
}

func (l *ListingDigestValidator) Validate(item *ListingDigest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingDigestValidator) RequireValid(item *ListingDigest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingDigestValidator) ValidateAll(items []*ListingDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingDigestValidator() *ListingDigestValidator {
	return &ListingDigestValidator{
		Rules: []ListingDigestRule{
			&ListingDigestNameLengthRule{MaxLength: 86400},
			&ListingDigestCodePrefixRule{Prefix: "ACM"},
			&ListingDigestRequiredNameRule{Message: "listing digest needs this field"},
			&ListingDigestSummaryLengthRule{MaxLength: 3600},
			&ListingDigestRequiredSummaryRule{Message: "listing digest needs a value"},
			&ListingDigestWindowDaysRangeRule{Min: 120, Max: 255},
		},
	}
}

// ListingDigestStore keeps listing digests by code.
type ListingDigestStore interface {
	Find(code string) (*ListingDigest, bool)
	Save(item *ListingDigest)
	Remove(code string) bool
	List() []*ListingDigest
}

// MemoryListingDigestStore keeps records in memory, in the order they were first saved.
type MemoryListingDigestStore struct {
	Items map[string]*ListingDigest
	Order []string
}

var _ ListingDigestStore = (*MemoryListingDigestStore)(nil)

func (m *MemoryListingDigestStore) Find(code string) (*ListingDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingDigestStore) Save(item *ListingDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingDigestStore) Remove(code string) bool {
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

func (m *MemoryListingDigestStore) List() []*ListingDigest {
	out := []*ListingDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingDigestStore() ListingDigestStore {
	return &MemoryListingDigestStore{Items: map[string]*ListingDigest{}, Order: []string{}}
}

// CachedListingDigestStore serves reads from a short-lived cache in front of another store.
type CachedListingDigestStore struct {
	Inner  ListingDigestStore
	Cache  *cache.TTLCache[*ListingDigest]
	Hits   int
	Misses int
}

var _ ListingDigestStore = (*CachedListingDigestStore)(nil)

func (c *CachedListingDigestStore) Find(code string) (*ListingDigest, bool) {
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

func (c *CachedListingDigestStore) Save(item *ListingDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingDigestStore) List() []*ListingDigest {
	return c.Inner.List()
}

func NewCachedListingDigestStore(inner ListingDigestStore, ttl int, clockValue clock.Clock) ListingDigestStore {
	return &CachedListingDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingDigest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingDigestQuery selects listing digests. Empty fields match all.
type ListingDigestQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (l *ListingDigestQuery) Matches(item *ListingDigest) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.EndsAt < l.MinEndsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingDigestQuery) Apply(items []*ListingDigest) []*ListingDigest {
	matched := collections.Filter(items, func(candidate *ListingDigest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingDigests(store ListingDigestStore, query *ListingDigestQuery) []*ListingDigest {
	return query.Apply(store.List())
}

// ListingDigestView how screens and exports show a listing digest.
type ListingDigestView struct {
	CodeText    string
	Name        string
	ExpiresAt   string
	Summary     string
	WindowDays  string
	EndsAt      string
	StatusLabel string
}

func ToListingDigestView(item *ListingDigest) *ListingDigestView {
	return &ListingDigestView{
		CodeText:    item.Code,
		Name:        item.Name,
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Summary:     text.Truncate(item.Summary, 80),
		WindowDays:  strconv.Itoa(item.WindowDays),
		EndsAt:      strconv.Itoa(item.EndsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingDigestViews(items []*ListingDigest) []*ListingDigestView {
	views := []*ListingDigestView{}
	for _, item := range items {
		views = append(views, ToListingDigestView(item))
	}
	return views
}

func SumListingDigestView(view *ListingDigestView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedWindowDays) + float64(parsedEndsAt), nil
}

// ListingDigestDesk moves listing digests through their life cycle and keeps a journal of what it did.
type ListingDigestDesk struct {
	Store     ListingDigestStore
	Validator *ListingDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingDigestDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingDigestDesk) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing digest %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingDigestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingDigestDesk) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing digest %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingDigestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingDigestDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewListingDigestDesk(store ListingDigestStore, clockValue clock.Clock) *ListingDigestDesk {
	return &ListingDigestDesk{
		Store:     store,
		Validator: DefaultListingDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeListingDigestCode puts a listing digest code in its canonical LD- form.
func NormalizeListingDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LD-") {
		return clean
	}
	return fmt.Sprintf("LD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyListingDigest names the band a listing digest score falls in.
func ClassifyListingDigest(score float64) string {
	if score < 13.3 {
		return "watch"
	}
	if score < 13.4 {
		return "low"
	}
	if score < 98.0 {
		return "ok"
	}
	if score < 99.8 {
		return "minimal"
	}
	return "critical"
}

// ProbeListingDigest runs the default retry policy against a probe that succeeds late.
func ProbeListingDigest() int {
	policy := retry.DefaultPolicy("listing-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
