package schedule

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementReviewStatus where a settlement review is in its life cycle.
type SettlementReviewStatus string

const (
	SettlementReviewStatusPlanned    SettlementReviewStatus = "planned"
	SettlementReviewStatusScheduled  SettlementReviewStatus = "scheduled"
	SettlementReviewStatusInProgress SettlementReviewStatus = "in_progress"
	SettlementReviewStatusCompleted  SettlementReviewStatus = "completed"
	SettlementReviewStatusCancelled  SettlementReviewStatus = "cancelled"
)

// SettlementReview is a settlement review. Its code is unique within a tenant.
type SettlementReview struct {
	Code         string
	Title        string
	StoreID      string
	Cost         float64
	Quantity     int
	DiscountRate float64
	Visible      bool
	Budget       float64
	Capacity     int
	Maximum      float64
	Status       SettlementReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementReview) IsTerminal() bool {
	switch s.Status {
	case SettlementReviewStatusCancelled:
		return true
	}
	return false
}

func (s *SettlementReview) CanMoveTo(next SettlementReviewStatus) bool {
	switch s.Status {
	case SettlementReviewStatusPlanned:
		switch next {
		case SettlementReviewStatusScheduled, SettlementReviewStatusInProgress:
			return true
		}
		return false
	case SettlementReviewStatusScheduled:
		switch next {
		case SettlementReviewStatusCompleted:
			return true
		}
		return false
	case SettlementReviewStatusInProgress:
		switch next {
		case SettlementReviewStatusCancelled:
			return true
		}
		return false
	case SettlementReviewStatusCompleted:
		return next == SettlementReviewStatusCancelled
	}
	return false
}

func (s *SettlementReview) MoveTo(next SettlementReviewStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement review %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementReview) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *SettlementReview) ProjectedLoad() float64 {
	return math.Round((float64(s.Quantity)+s.Cost)*100) / 100
}

func (s *SettlementReview) Copy() *SettlementReview {
	return &SettlementReview{
		Code:         s.Code,
		Title:        s.Title,
		StoreID:      s.StoreID,
		Cost:         s.Cost,
		Quantity:     s.Quantity,
		DiscountRate: s.DiscountRate,
		Visible:      s.Visible,
		Budget:       s.Budget,
		Capacity:     s.Capacity,
		Maximum:      s.Maximum,
		Status:       s.Status,
	}
}

func (s *SettlementReview) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSettlementReview starts a settlement review in status planned.
func NewSettlementReview(code string, title string) *SettlementReview {
	return &SettlementReview{
		Code:         code,
		Title:        title,
		StoreID:      "",
		Cost:         0.0,
		Quantity:     0,
		DiscountRate: 0.0,
		Visible:      false,
		Budget:       0.0,
		Capacity:     0,
		Maximum:      0.0,
		Status:       SettlementReviewStatusPlanned,
	}
}

// SettlementReviewRule is a rule a settlement review must pass. Check returns its problems, or none.
type SettlementReviewRule interface {
	Check(item *SettlementReview) []string
}

type SettlementReviewQuantityRangeRule struct {
	Min int
	Max int
}

var _ SettlementReviewRule = (*SettlementReviewQuantityRangeRule)(nil)

func (s *SettlementReviewQuantityRangeRule) Check(item *SettlementReview) []string {
	value := item.Quantity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementReviewCodePrefixRule struct {
	Prefix string
}

var _ SettlementReviewRule = (*SettlementReviewCodePrefixRule)(nil)

func (s *SettlementReviewCodePrefixRule) Check(item *SettlementReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SettlementReviewAllowedTitleRule struct {
	Allowed []string
}

var _ SettlementReviewRule = (*SettlementReviewAllowedTitleRule)(nil)

func (s *SettlementReviewAllowedTitleRule) Check(item *SettlementReview) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type SettlementReviewVisibleGuardRule struct {
	Limit float64
}

var _ SettlementReviewRule = (*SettlementReviewVisibleGuardRule)(nil)

func (s *SettlementReviewVisibleGuardRule) Check(item *SettlementReview) []string {
	if item.Visible && item.Cost > s.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while visible", item.Cost, s.Limit)}
	}
	return []string{}
}

type SettlementReviewTitleLengthRule struct {
	MaxLength int
}

var _ SettlementReviewRule = (*SettlementReviewTitleLengthRule)(nil)

func (s *SettlementReviewTitleLengthRule) Check(item *SettlementReview) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementReviewRequiredTitleRule struct {
	Message string
}

var _ SettlementReviewRule = (*SettlementReviewRequiredTitleRule)(nil)

func (s *SettlementReviewRequiredTitleRule) Check(item *SettlementReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementReviewValidator runs every rule of a settlement review.
type SettlementReviewValidator struct {
	Rules []SettlementReviewRule
}

func (s *SettlementReviewValidator) Validate(item *SettlementReview) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementReviewValidator) RequireValid(item *SettlementReview) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementReviewValidator) ValidateAll(items []*SettlementReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementReviewValidator() *SettlementReviewValidator {
	return &SettlementReviewValidator{
		Rules: []SettlementReviewRule{
			&SettlementReviewQuantityRangeRule{Min: 255, Max: 86400},
			&SettlementReviewCodePrefixRule{Prefix: "OPS"},
			&SettlementReviewAllowedTitleRule{Allowed: []string{"strict", "regional", "weighted"}},
			&SettlementReviewVisibleGuardRule{Limit: 6.0},
			&SettlementReviewTitleLengthRule{MaxLength: 80},
			&SettlementReviewRequiredTitleRule{Message: "settlement review needs this field"},
		},
	}
}

// SettlementReviewStore keeps settlement reviews by code.
type SettlementReviewStore interface {
	Find(code string) (*SettlementReview, bool)
	Save(item *SettlementReview)
	Remove(code string) bool
	List() []*SettlementReview
}

// MemorySettlementReviewStore keeps records in memory, in the order they were first saved.
type MemorySettlementReviewStore struct {
	Items map[string]*SettlementReview
	Order []string
}

var _ SettlementReviewStore = (*MemorySettlementReviewStore)(nil)

func (m *MemorySettlementReviewStore) Find(code string) (*SettlementReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementReviewStore) Save(item *SettlementReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementReviewStore) Remove(code string) bool {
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

func (m *MemorySettlementReviewStore) List() []*SettlementReview {
	out := []*SettlementReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementReviewStore() SettlementReviewStore {
	return &MemorySettlementReviewStore{Items: map[string]*SettlementReview{}, Order: []string{}}
}

// CachedSettlementReviewStore serves reads from a short-lived cache in front of another store.
type CachedSettlementReviewStore struct {
	Inner  SettlementReviewStore
	Cache  *cache.TTLCache[*SettlementReview]
	Hits   int
	Misses int
}

var _ SettlementReviewStore = (*CachedSettlementReviewStore)(nil)

func (c *CachedSettlementReviewStore) Find(code string) (*SettlementReview, bool) {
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

func (c *CachedSettlementReviewStore) Save(item *SettlementReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementReviewStore) List() []*SettlementReview {
	return c.Inner.List()
}

func NewCachedSettlementReviewStore(inner SettlementReviewStore, ttl int, clockValue clock.Clock) SettlementReviewStore {
	return &CachedSettlementReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementReview](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementReviewQuery selects settlement reviews. Empty fields match all.
type SettlementReviewQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (s *SettlementReviewQuery) Matches(item *SettlementReview) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.DiscountRate < s.MinDiscountRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementReviewQuery) Apply(items []*SettlementReview) []*SettlementReview {
	matched := collections.Filter(items, func(candidate *SettlementReview) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementReviews(store SettlementReviewStore, query *SettlementReviewQuery) []*SettlementReview {
	return query.Apply(store.List())
}

// SettlementReviewView how screens and exports show a settlement review.
type SettlementReviewView struct {
	Code         string
	Title        string
	StoreID      string
	CostText     string
	Quantity     string
	DiscountRate string
	Visible      string
	Budget       string
	CapacityText string
	Maximum      string
	StatusLabel  string
}

func ToSettlementReviewView(item *SettlementReview) *SettlementReviewView {
	return &SettlementReviewView{
		Code:         item.Code,
		Title:        item.Title,
		StoreID:      item.StoreID,
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Quantity:     strconv.Itoa(item.Quantity),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Visible:      fmt.Sprintf("%v", item.Visible),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		CapacityText: strconv.Itoa(item.Capacity),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementReviewViews(items []*SettlementReview) []*SettlementReviewView {
	views := []*SettlementReviewView{}
	for _, item := range items {
		views = append(views, ToSettlementReviewView(item))
	}
	return views
}

func SumSettlementReviewView(view *SettlementReviewView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedCost + float64(parsedQuantity) + parsedDiscountRate, nil
}

// SettlementReviewReport totals of settlement reviews by title.
type SettlementReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementReviewReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildSettlementReviewReport(title string, items []*SettlementReview, clockValue clock.Clock) *SettlementReviewReport {
	groups := collections.GroupBy(items, func(entry *SettlementReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SettlementReview) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &SettlementReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeSettlementReview runs the default retry policy against a probe that succeeds late.
func ProbeSettlementReview() int {
	policy := retry.DefaultPolicy("settlement-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SettlementReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifySettlementReview names the band a settlement review score falls in.
func ClassifySettlementReview(score float64) string {
	if score < 17.4 {
		return "medium"
	}
	if score < 30.1 {
		return "high"
	}
	if score < 62.7 {
		return "critical"
	}
	if score < 69.1 {
		return "watch"
	}
	return "ok"
}

// NormalizeSettlementReviewCode puts a settlement review code in its canonical SR- form.
func NormalizeSettlementReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}
