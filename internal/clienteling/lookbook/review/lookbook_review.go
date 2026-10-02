// Package review holds the lookbook review records of clienteling's lookbook work, and the rules, stores, and
// calculations around them.
package review

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookReviewStatus where a lookbook review is in its life cycle.
type LookbookReviewStatus string

const (
	LookbookReviewStatusCreated   LookbookReviewStatus = "created"
	LookbookReviewStatusValidated LookbookReviewStatus = "validated"
	LookbookReviewStatusPublished LookbookReviewStatus = "published"
	LookbookReviewStatusRetired   LookbookReviewStatus = "retired"
)

// LookbookReview is one lookbook review, with what the planners need to act on it.
type LookbookReview struct {
	Code       string
	Name       string
	WindowDays int
	ListPrice  float64
	Country    string
	CreatedAt  int
	Minimum    float64
	Archived   bool
	Notes      string
	FloorValue float64
	Status     LookbookReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookReview) IsTerminal() bool {
	switch l.Status {
	case LookbookReviewStatusRetired:
		return true
	}
	return false
}

func (l *LookbookReview) CanMoveTo(next LookbookReviewStatus) bool {
	switch l.Status {
	case LookbookReviewStatusCreated:
		return next == LookbookReviewStatusValidated || next == LookbookReviewStatusRetired
	case LookbookReviewStatusValidated:
		return next == LookbookReviewStatusPublished || next == LookbookReviewStatusRetired
	case LookbookReviewStatusPublished:
		switch next {
		case LookbookReviewStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookReview) MoveTo(next LookbookReviewStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook review %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookReview) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LookbookReview) EffectiveValue() float64 {
	return math.Round((l.ListPrice-l.FloorValue)*100) / 100
}

func (l *LookbookReview) Copy() *LookbookReview {
	return &LookbookReview{
		Code:       l.Code,
		Name:       l.Name,
		WindowDays: l.WindowDays,
		ListPrice:  l.ListPrice,
		Country:    l.Country,
		CreatedAt:  l.CreatedAt,
		Minimum:    l.Minimum,
		Archived:   l.Archived,
		Notes:      l.Notes,
		FloorValue: l.FloorValue,
		Status:     l.Status,
	}
}

func (l *LookbookReview) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLookbookReview starts a lookbook review in status created.
func NewLookbookReview(code string, name string) *LookbookReview {
	return &LookbookReview{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		ListPrice:  0.0,
		Country:    "",
		CreatedAt:  0,
		Minimum:    0.0,
		Archived:   false,
		Notes:      "",
		FloorValue: 0.0,
		Status:     LookbookReviewStatusCreated,
	}
}

// LookbookReviewRule is a rule a lookbook review must pass. Check returns its problems, or none.
type LookbookReviewRule interface {
	Check(item *LookbookReview) []string
}

type LookbookReviewCountryLengthRule struct {
	MaxLength int
}

var _ LookbookReviewRule = (*LookbookReviewCountryLengthRule)(nil)

func (l *LookbookReviewCountryLengthRule) Check(item *LookbookReview) []string {
	size := len(item.Country)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookReviewListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookReviewRule = (*LookbookReviewListPriceRangeRule)(nil)

func (l *LookbookReviewListPriceRangeRule) Check(item *LookbookReview) []string {
	value := item.ListPrice
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookReviewRequiredCodeRule struct {
	Message string
}

var _ LookbookReviewRule = (*LookbookReviewRequiredCodeRule)(nil)

func (l *LookbookReviewRequiredCodeRule) Check(item *LookbookReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookReviewCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ LookbookReviewRule = (*LookbookReviewCreatedAtRangeRule)(nil)

func (l *LookbookReviewCreatedAtRangeRule) Check(item *LookbookReview) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, l.Max))
	}
	return problems
}

// LookbookReviewValidator runs every rule of a lookbook review.
type LookbookReviewValidator struct {
	Rules []LookbookReviewRule
}

func (l *LookbookReviewValidator) Validate(item *LookbookReview) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookReviewValidator) RequireValid(item *LookbookReview) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookReviewValidator) ValidateAll(items []*LookbookReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookReviewValidator() *LookbookReviewValidator {
	return &LookbookReviewValidator{
		Rules: []LookbookReviewRule{
			&LookbookReviewCountryLengthRule{MaxLength: 86400},
			&LookbookReviewListPriceRangeRule{Min: 9.6, Max: 450.5},
			&LookbookReviewRequiredCodeRule{Message: "lookbook review needs an entry"},
			&LookbookReviewCreatedAtRangeRule{Min: 64, Max: 80},
		},
	}
}

// LookbookReviewStore keeps lookbook reviews by code.
type LookbookReviewStore interface {
	Find(code string) (*LookbookReview, bool)
	Save(item *LookbookReview)
	Remove(code string) bool
	List() []*LookbookReview
}

// MemoryLookbookReviewStore keeps records in memory, in the order they were first saved.
type MemoryLookbookReviewStore struct {
	Items map[string]*LookbookReview
	Order []string
}

var _ LookbookReviewStore = (*MemoryLookbookReviewStore)(nil)

func (m *MemoryLookbookReviewStore) Find(code string) (*LookbookReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookReviewStore) Save(item *LookbookReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookReviewStore) Remove(code string) bool {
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

func (m *MemoryLookbookReviewStore) List() []*LookbookReview {
	out := []*LookbookReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookReviewStore() LookbookReviewStore {
	return &MemoryLookbookReviewStore{Items: map[string]*LookbookReview{}, Order: []string{}}
}

// CachedLookbookReviewStore serves reads from a short-lived cache in front of another store.
type CachedLookbookReviewStore struct {
	Inner  LookbookReviewStore
	Cache  *cache.TTLCache[*LookbookReview]
	Hits   int
	Misses int
}

var _ LookbookReviewStore = (*CachedLookbookReviewStore)(nil)

func (c *CachedLookbookReviewStore) Find(code string) (*LookbookReview, bool) {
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

func (c *CachedLookbookReviewStore) Save(item *LookbookReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookReviewStore) List() []*LookbookReview {
	return c.Inner.List()
}

func NewCachedLookbookReviewStore(inner LookbookReviewStore, ttl int, clockValue clock.Clock) LookbookReviewStore {
	return &CachedLookbookReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookReview](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookReviewQuery selects lookbook reviews. Empty fields match all.
type LookbookReviewQuery struct {
	Country       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (l *LookbookReviewQuery) Matches(item *LookbookReview) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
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

func (l *LookbookReviewQuery) Apply(items []*LookbookReview) []*LookbookReview {
	matched := collections.Filter(items, func(candidate *LookbookReview) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookReviews(store LookbookReviewStore, query *LookbookReviewQuery) []*LookbookReview {
	return query.Apply(store.List())
}

// LookbookReviewView how screens and exports show a lookbook review.
type LookbookReviewView struct {
	CodeText       string
	Name           string
	WindowDays     string
	ListPrice      string
	Country        string
	CreatedAt      string
	Minimum        string
	Archived       string
	NotesText      string
	FloorValueText string
	StatusLabel    string
}

func ToLookbookReviewView(item *LookbookReview) *LookbookReviewView {
	return &LookbookReviewView{
		CodeText:       item.Code,
		Name:           item.Name,
		WindowDays:     strconv.Itoa(item.WindowDays),
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Country:        item.Country,
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		Minimum:        strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Archived:       fmt.Sprintf("%v", item.Archived),
		NotesText:      item.Notes,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookReviewViews(items []*LookbookReview) []*LookbookReviewView {
	views := []*LookbookReviewView{}
	for _, item := range items {
		views = append(views, ToLookbookReviewView(item))
	}
	return views
}

func SumLookbookReviewView(view *LookbookReviewView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedWindowDays) + parsedListPrice + float64(parsedCreatedAt), nil
}

// LookbookReviewReport totals of lookbook reviews by country.
type LookbookReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookReviewReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookReviewReport(title string, items []*LookbookReview, clockValue clock.Clock) *LookbookReviewReport {
	groups := collections.GroupBy(items, func(entry *LookbookReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LookbookReview) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LookbookReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func LookbookReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// NormalizeLookbookReviewCode puts a lookbook review code in its canonical LR- form.
func NormalizeLookbookReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LR-") {
		return clean
	}
	return fmt.Sprintf("LR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeLookbookReview runs the default retry policy against a probe that succeeds late.
func ProbeLookbookReview() int {
	policy := retry.DefaultPolicy("lookbook-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyLookbookReview names the band a lookbook review score falls in.
func ClassifyLookbookReview(score float64) string {
	if score < 20.3 {
		return "medium"
	}
	if score < 26.7 {
		return "critical"
	}
	return "watch"
}
