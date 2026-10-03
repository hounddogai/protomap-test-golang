// Package exception holds the listing exception records of assortment's listing work, and the rules, stores,
// and calculations around them.
package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingExceptionStatus where a listing exception is in its life cycle.
type ListingExceptionStatus string

const (
	ListingExceptionStatusPlanned    ListingExceptionStatus = "planned"
	ListingExceptionStatusScheduled  ListingExceptionStatus = "scheduled"
	ListingExceptionStatusInProgress ListingExceptionStatus = "in_progress"
	ListingExceptionStatusCompleted  ListingExceptionStatus = "completed"
	ListingExceptionStatusCancelled  ListingExceptionStatus = "cancelled"
)

// ListingException is one listing exception, with what the planners need to act on it.
type ListingException struct {
	Code            string
	Name            string
	DurationMinutes int
	Margin          float64
	Priority        int
	Threshold       float64
	Phone           string
	Timezone        string
	OwnerID         string
	Capacity        int
	ShelfCode       string
	Status          ListingExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingException) IsTerminal() bool {
	switch l.Status {
	case ListingExceptionStatusCancelled:
		return true
	}
	return false
}

func (l *ListingException) CanMoveTo(next ListingExceptionStatus) bool {
	switch l.Status {
	case ListingExceptionStatusPlanned:
		switch next {
		case ListingExceptionStatusScheduled, ListingExceptionStatusInProgress:
			return true
		}
		return false
	case ListingExceptionStatusScheduled:
		switch next {
		case ListingExceptionStatusCompleted, ListingExceptionStatusCancelled:
			return true
		}
		return false
	case ListingExceptionStatusInProgress:
		switch next {
		case ListingExceptionStatusCompleted, ListingExceptionStatusCancelled:
			return true
		}
		return false
	case ListingExceptionStatusCompleted:
		switch next {
		case ListingExceptionStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingException) MoveTo(next ListingExceptionStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing exception %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingException) Label() string {
	return fmt.Sprintf("%v %v", "listing exception", l.Code)
}

func (l *ListingException) WeightedTotal() float64 {
	return math.Round((float64(l.DurationMinutes)+l.Margin)*100) / 100
}

func (l *ListingException) Copy() *ListingException {
	return &ListingException{
		Code:            l.Code,
		Name:            l.Name,
		DurationMinutes: l.DurationMinutes,
		Margin:          l.Margin,
		Priority:        l.Priority,
		Threshold:       l.Threshold,
		Phone:           l.Phone,
		Timezone:        l.Timezone,
		OwnerID:         l.OwnerID,
		Capacity:        l.Capacity,
		ShelfCode:       l.ShelfCode,
		Status:          l.Status,
	}
}

func (l *ListingException) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingException starts a listing exception in status planned.
func NewListingException(code string, name string) *ListingException {
	return &ListingException{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Margin:          0.0,
		Priority:        0,
		Threshold:       0.0,
		Phone:           "",
		Timezone:        "",
		OwnerID:         "",
		Capacity:        0,
		ShelfCode:       "",
		Status:          ListingExceptionStatusPlanned,
	}
}

// ListingExceptionStore keeps listing exceptions by code.
type ListingExceptionStore interface {
	Find(code string) (*ListingException, bool)
	Save(item *ListingException)
	Remove(code string) bool
	List() []*ListingException
}

// MemoryListingExceptionStore keeps records in memory, in the order they were first saved.
type MemoryListingExceptionStore struct {
	Items map[string]*ListingException
	Order []string
}

var _ ListingExceptionStore = (*MemoryListingExceptionStore)(nil)

func (m *MemoryListingExceptionStore) Find(code string) (*ListingException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingExceptionStore) Save(item *ListingException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingExceptionStore) Remove(code string) bool {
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

func (m *MemoryListingExceptionStore) List() []*ListingException {
	out := []*ListingException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingExceptionStore() ListingExceptionStore {
	return &MemoryListingExceptionStore{Items: map[string]*ListingException{}, Order: []string{}}
}

// CachedListingExceptionStore serves reads from a short-lived cache in front of another store.
type CachedListingExceptionStore struct {
	Inner  ListingExceptionStore
	Cache  *cache.TTLCache[*ListingException]
	Hits   int
	Misses int
}

var _ ListingExceptionStore = (*CachedListingExceptionStore)(nil)

func (c *CachedListingExceptionStore) Find(code string) (*ListingException, bool) {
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

func (c *CachedListingExceptionStore) Save(item *ListingException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingExceptionStore) List() []*ListingException {
	return c.Inner.List()
}

func NewCachedListingExceptionStore(inner ListingExceptionStore, ttl int, clockValue clock.Clock) ListingExceptionStore {
	return &CachedListingExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingExceptionQuery selects listing exceptions. Empty fields match all.
type ListingExceptionQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (l *ListingExceptionQuery) Matches(item *ListingException) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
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

func (l *ListingExceptionQuery) Apply(items []*ListingException) []*ListingException {
	matched := collections.Filter(items, func(candidate *ListingException) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingExceptions(store ListingExceptionStore, query *ListingExceptionQuery) []*ListingException {
	return query.Apply(store.List())
}

// ListingExceptionAdjuster is one step of the listing exception calculation.
type ListingExceptionAdjuster interface {
	Describe() string
	Adjust(item *ListingException, value float64) float64
}

type RoundingListingExceptionAdjuster struct {
	Step float64
}

var _ ListingExceptionAdjuster = (*RoundingListingExceptionAdjuster)(nil)

func (r *RoundingListingExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingExceptionAdjuster) Adjust(item *ListingException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ListingExceptionMarginOffsetAdjuster struct {
	Weight float64
}

var _ ListingExceptionAdjuster = (*ListingExceptionMarginOffsetAdjuster)(nil)

func (l *ListingExceptionMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", l.Weight)
}

func (l *ListingExceptionMarginOffsetAdjuster) Adjust(item *ListingException, value float64) float64 {
	return value + item.Margin*l.Weight
}

type PercentListingExceptionAdjuster struct {
	Percent float64
}

var _ ListingExceptionAdjuster = (*PercentListingExceptionAdjuster)(nil)

func (p *PercentListingExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingExceptionAdjuster) Adjust(item *ListingException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ListingExceptionEngine runs the listing exception steps in order and keeps a trace of each.
type ListingExceptionEngine struct {
	Steps   []ListingExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingExceptionEngine) Evaluate(item *ListingException) float64 {
	current := item.WeightedTotal()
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

func (l *ListingExceptionEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingExceptionEngine) EvaluateAll(items []*ListingException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingExceptionEngine() *ListingExceptionEngine {
	return &ListingExceptionEngine{
		Steps: []ListingExceptionAdjuster{
			&RoundingListingExceptionAdjuster{Step: 0.25},
			&ListingExceptionMarginOffsetAdjuster{Weight: 0.65},
			&PercentListingExceptionAdjuster{Percent: 22.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 5840.2,
	}
}

// ListingExceptionView how screens and exports show a listing exception.
type ListingExceptionView struct {
	Code            string
	NameText        string
	DurationMinutes string
	MarginText      string
	PriorityText    string
	ThresholdText   string
	PhoneText       string
	Timezone        string
	OwnerID         string
	CapacityText    string
	ShelfCodeText   string
	StatusLabel     string
}

func ToListingExceptionView(item *ListingException) *ListingExceptionView {
	return &ListingExceptionView{
		Code:            text.Truncate(item.Code, 40),
		NameText:        item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		MarginText:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		PriorityText:    strconv.Itoa(item.Priority),
		ThresholdText:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		PhoneText:       item.Phone,
		Timezone:        item.Timezone,
		OwnerID:         item.OwnerID,
		CapacityText:    strconv.Itoa(item.Capacity),
		ShelfCodeText:   text.Truncate(item.ShelfCode, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToListingExceptionViews(items []*ListingException) []*ListingExceptionView {
	views := []*ListingExceptionView{}
	for _, item := range items {
		views = append(views, ToListingExceptionView(item))
	}
	return views
}

func SumListingExceptionView(view *ListingExceptionView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedMargin + float64(parsedPriority), nil
}

// ProbeListingException runs the default retry policy against a probe that succeeds late.
func ProbeListingException() int {
	policy := retry.DefaultPolicy("listing-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ListingExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyListingException names the band a listing exception score falls in.
func ClassifyListingException(score float64) string {
	if score < 22.2 {
		return "watch"
	}
	if score < 65.4 {
		return "low"
	}
	if score < 66.4 {
		return "elevated"
	}
	if score < 75.5 {
		return "ok"
	}
	return "critical"
}

func ListingExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
