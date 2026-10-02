package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftReviewStatus where a shift review is in its life cycle.
type ShiftReviewStatus string

const (
	ShiftReviewStatusPlanned    ShiftReviewStatus = "planned"
	ShiftReviewStatusScheduled  ShiftReviewStatus = "scheduled"
	ShiftReviewStatusInProgress ShiftReviewStatus = "in_progress"
	ShiftReviewStatusCompleted  ShiftReviewStatus = "completed"
	ShiftReviewStatusCancelled  ShiftReviewStatus = "cancelled"
)

// ShiftReview is one shift review, with what the planners need to act on it.
type ShiftReview struct {
	Code            string
	Name            string
	Pinned          bool
	Reviewer        string
	DurationMinutes int
	Status          ShiftReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftReview) IsTerminal() bool {
	switch s.Status {
	case ShiftReviewStatusCancelled:
		return true
	}
	return false
}

func (s *ShiftReview) CanMoveTo(next ShiftReviewStatus) bool {
	switch s.Status {
	case ShiftReviewStatusPlanned:
		return next == ShiftReviewStatusCompleted || next == ShiftReviewStatusCancelled
	case ShiftReviewStatusScheduled:
		switch next {
		case ShiftReviewStatusCompleted:
			return true
		}
		return false
	case ShiftReviewStatusInProgress:
		return next == ShiftReviewStatusCompleted || next == ShiftReviewStatusCancelled
	case ShiftReviewStatusCompleted:
		switch next {
		case ShiftReviewStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftReview) MoveTo(next ShiftReviewStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift review %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftReview) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ShiftReview) MeasuredValue() float64 {
	return float64(s.DurationMinutes)
}

func (s *ShiftReview) Copy() *ShiftReview {
	return &ShiftReview{
		Code:            s.Code,
		Name:            s.Name,
		Pinned:          s.Pinned,
		Reviewer:        s.Reviewer,
		DurationMinutes: s.DurationMinutes,
		Status:          s.Status,
	}
}

func (s *ShiftReview) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftReview starts a shift review in status planned.
func NewShiftReview(code string, name string) *ShiftReview {
	return &ShiftReview{
		Code:            code,
		Name:            name,
		Pinned:          false,
		Reviewer:        "",
		DurationMinutes: 0,
		Status:          ShiftReviewStatusPlanned,
	}
}

// ShiftReviewRule is a rule a shift review must pass. Check returns its problems, or none.
type ShiftReviewRule interface {
	Check(item *ShiftReview) []string
}

type ShiftReviewRequiredNameRule struct {
	Message string
}

var _ ShiftReviewRule = (*ShiftReviewRequiredNameRule)(nil)

func (s *ShiftReviewRequiredNameRule) Check(item *ShiftReview) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftReviewCodeLengthRule struct {
	MaxLength int
}

var _ ShiftReviewRule = (*ShiftReviewCodeLengthRule)(nil)

func (s *ShiftReviewCodeLengthRule) Check(item *ShiftReview) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftReviewReviewerLengthRule struct {
	MaxLength int
}

var _ ShiftReviewRule = (*ShiftReviewReviewerLengthRule)(nil)

func (s *ShiftReviewReviewerLengthRule) Check(item *ShiftReview) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftReviewPinnedGuardRule struct {
	Limit int
}

var _ ShiftReviewRule = (*ShiftReviewPinnedGuardRule)(nil)

func (s *ShiftReviewPinnedGuardRule) Check(item *ShiftReview) []string {
	if item.Pinned && item.DurationMinutes > s.Limit {
		return []string{fmt.Sprintf("duration minutes %v exceeds %v while pinned", item.DurationMinutes, s.Limit)}
	}
	return []string{}
}

type ShiftReviewCodePrefixRule struct {
	Prefix string
}

var _ ShiftReviewRule = (*ShiftReviewCodePrefixRule)(nil)

func (s *ShiftReviewCodePrefixRule) Check(item *ShiftReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftReviewRequiredReviewerRule struct {
	Message string
}

var _ ShiftReviewRule = (*ShiftReviewRequiredReviewerRule)(nil)

func (s *ShiftReviewRequiredReviewerRule) Check(item *ShiftReview) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftReviewValidator runs every rule of a shift review.
type ShiftReviewValidator struct {
	Rules []ShiftReviewRule
}

func (s *ShiftReviewValidator) Validate(item *ShiftReview) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShiftReviewValidator) RequireValid(item *ShiftReview) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftReviewValidator) ValidateAll(items []*ShiftReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftReviewValidator() *ShiftReviewValidator {
	return &ShiftReviewValidator{
		Rules: []ShiftReviewRule{
			&ShiftReviewRequiredNameRule{Message: "shift review needs this field"},
			&ShiftReviewCodeLengthRule{MaxLength: 120},
			&ShiftReviewReviewerLengthRule{MaxLength: 255},
			&ShiftReviewPinnedGuardRule{Limit: 1000},
			&ShiftReviewCodePrefixRule{Prefix: "Q"},
			&ShiftReviewRequiredReviewerRule{Message: "shift review needs an entry"},
		},
	}
}

// ShiftReviewStore keeps shift reviews by code.
type ShiftReviewStore interface {
	Find(code string) (*ShiftReview, bool)
	Save(item *ShiftReview)
	Remove(code string) bool
	List() []*ShiftReview
}

// MemoryShiftReviewStore keeps records in memory, in the order they were first saved.
type MemoryShiftReviewStore struct {
	Items map[string]*ShiftReview
	Order []string
}

var _ ShiftReviewStore = (*MemoryShiftReviewStore)(nil)

func (m *MemoryShiftReviewStore) Find(code string) (*ShiftReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftReviewStore) Save(item *ShiftReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftReviewStore) Remove(code string) bool {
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

func (m *MemoryShiftReviewStore) List() []*ShiftReview {
	out := []*ShiftReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftReviewStore() ShiftReviewStore {
	return &MemoryShiftReviewStore{Items: map[string]*ShiftReview{}, Order: []string{}}
}

// CachedShiftReviewStore serves reads from a short-lived cache in front of another store.
type CachedShiftReviewStore struct {
	Inner  ShiftReviewStore
	Cache  *cache.TTLCache[*ShiftReview]
	Hits   int
	Misses int
}

var _ ShiftReviewStore = (*CachedShiftReviewStore)(nil)

func (c *CachedShiftReviewStore) Find(code string) (*ShiftReview, bool) {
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

func (c *CachedShiftReviewStore) Save(item *ShiftReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftReviewStore) List() []*ShiftReview {
	return c.Inner.List()
}

func NewCachedShiftReviewStore(inner ShiftReviewStore, ttl int, clockValue clock.Clock) ShiftReviewStore {
	return &CachedShiftReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftReview](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftReviewQuery selects shift reviews. Empty fields match all.
type ShiftReviewQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *ShiftReviewQuery) Matches(item *ShiftReview) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftReviewQuery) Apply(items []*ShiftReview) []*ShiftReview {
	matched := collections.Filter(items, func(candidate *ShiftReview) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftReviews(store ShiftReviewStore, query *ShiftReviewQuery) []*ShiftReview {
	return query.Apply(store.List())
}

// ShiftReviewView how screens and exports show a shift review.
type ShiftReviewView struct {
	Code            string
	Name            string
	Pinned          string
	Reviewer        string
	DurationMinutes string
	StatusLabel     string
}

func ToShiftReviewView(item *ShiftReview) *ShiftReviewView {
	return &ShiftReviewView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 40),
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		Reviewer:        item.Reviewer,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToShiftReviewViews(items []*ShiftReview) []*ShiftReviewView {
	views := []*ShiftReviewView{}
	for _, item := range items {
		views = append(views, ToShiftReviewView(item))
	}
	return views
}

func SumShiftReviewView(view *ShiftReviewView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedDurationMinutes), nil
}

// ShiftReviewReport totals of shift reviews by name.
type ShiftReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftReviewReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShiftReviewReport(title string, items []*ShiftReview, clockValue clock.Clock) *ShiftReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ShiftReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ShiftReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ShiftReviewBudgetFit counts how many amounts fit in a budget of 62044.0, in order.
func ShiftReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62044.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
