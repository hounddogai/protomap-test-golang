// Package request holds the seasonal handoff request records of omnichannel's handoff work, and the rules,
// stores, and calculations around them.
package request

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

// SeasonalHandoffRequestStatus where a seasonal handoff request is in its life cycle.
type SeasonalHandoffRequestStatus string

const (
	SeasonalHandoffRequestStatusPlanned    SeasonalHandoffRequestStatus = "planned"
	SeasonalHandoffRequestStatusScheduled  SeasonalHandoffRequestStatus = "scheduled"
	SeasonalHandoffRequestStatusInProgress SeasonalHandoffRequestStatus = "in_progress"
	SeasonalHandoffRequestStatusCompleted  SeasonalHandoffRequestStatus = "completed"
	SeasonalHandoffRequestStatusCancelled  SeasonalHandoffRequestStatus = "cancelled"
)

// SeasonalHandoffRequest is a seasonal handoff request. Its code is unique within a tenant.
type SeasonalHandoffRequest struct {
	Code      string
	Name      string
	UpdatedAt int
	Channel   string
	Category  string
	PromoCode string
	Status    SeasonalHandoffRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalHandoffRequest) IsTerminal() bool {
	switch s.Status {
	case SeasonalHandoffRequestStatusCancelled:
		return true
	}
	return false
}

func (s *SeasonalHandoffRequest) CanMoveTo(next SeasonalHandoffRequestStatus) bool {
	switch s.Status {
	case SeasonalHandoffRequestStatusPlanned:
		switch next {
		case SeasonalHandoffRequestStatusScheduled:
			return true
		}
		return false
	case SeasonalHandoffRequestStatusScheduled:
		return next == SeasonalHandoffRequestStatusCancelled
	case SeasonalHandoffRequestStatusInProgress:
		return next == SeasonalHandoffRequestStatusCompleted || next == SeasonalHandoffRequestStatusCancelled
	case SeasonalHandoffRequestStatusCompleted:
		return next == SeasonalHandoffRequestStatusCancelled
	}
	return false
}

func (s *SeasonalHandoffRequest) MoveTo(next SeasonalHandoffRequestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal handoff request %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SeasonalHandoffRequest) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SeasonalHandoffRequest) MeasuredValue() float64 {
	return float64(s.UpdatedAt)
}

func (s *SeasonalHandoffRequest) Copy() *SeasonalHandoffRequest {
	return &SeasonalHandoffRequest{
		Code:      s.Code,
		Name:      s.Name,
		UpdatedAt: s.UpdatedAt,
		Channel:   s.Channel,
		Category:  s.Category,
		PromoCode: s.PromoCode,
		Status:    s.Status,
	}
}

func (s *SeasonalHandoffRequest) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewSeasonalHandoffRequest starts a seasonal handoff request in status planned.
func NewSeasonalHandoffRequest(code string, name string) *SeasonalHandoffRequest {
	return &SeasonalHandoffRequest{
		Code:      code,
		Name:      name,
		UpdatedAt: 0,
		Channel:   "",
		Category:  "",
		PromoCode: "",
		Status:    SeasonalHandoffRequestStatusPlanned,
	}
}

// SeasonalHandoffRequestRule is a rule a seasonal handoff request must pass. Check returns its problems, or
// none.
type SeasonalHandoffRequestRule interface {
	Check(item *SeasonalHandoffRequest) []string
}

type SeasonalHandoffRequestCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalHandoffRequestRule = (*SeasonalHandoffRequestCodeLengthRule)(nil)

func (s *SeasonalHandoffRequestCodeLengthRule) Check(item *SeasonalHandoffRequest) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalHandoffRequestRequiredCodeRule struct {
	Message string
}

var _ SeasonalHandoffRequestRule = (*SeasonalHandoffRequestRequiredCodeRule)(nil)

func (s *SeasonalHandoffRequestRequiredCodeRule) Check(item *SeasonalHandoffRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalHandoffRequestCategoryLengthRule struct {
	MaxLength int
}

var _ SeasonalHandoffRequestRule = (*SeasonalHandoffRequestCategoryLengthRule)(nil)

func (s *SeasonalHandoffRequestCategoryLengthRule) Check(item *SeasonalHandoffRequest) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalHandoffRequestUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ SeasonalHandoffRequestRule = (*SeasonalHandoffRequestUpdatedAtRangeRule)(nil)

func (s *SeasonalHandoffRequestUpdatedAtRangeRule) Check(item *SeasonalHandoffRequest) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalHandoffRequestRequiredCategoryRule struct {
	Message string
}

var _ SeasonalHandoffRequestRule = (*SeasonalHandoffRequestRequiredCategoryRule)(nil)

func (s *SeasonalHandoffRequestRequiredCategoryRule) Check(item *SeasonalHandoffRequest) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalHandoffRequestValidator runs every rule of a seasonal handoff request.
type SeasonalHandoffRequestValidator struct {
	Rules []SeasonalHandoffRequestRule
}

func (s *SeasonalHandoffRequestValidator) Validate(item *SeasonalHandoffRequest) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalHandoffRequestValidator) RequireValid(item *SeasonalHandoffRequest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalHandoffRequestValidator) ValidateAll(items []*SeasonalHandoffRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalHandoffRequestValidator() *SeasonalHandoffRequestValidator {
	return &SeasonalHandoffRequestValidator{
		Rules: []SeasonalHandoffRequestRule{
			&SeasonalHandoffRequestCodeLengthRule{MaxLength: 3600},
			&SeasonalHandoffRequestRequiredCodeRule{Message: "seasonal handoff request needs an entry"},
			&SeasonalHandoffRequestCategoryLengthRule{MaxLength: 16},
			&SeasonalHandoffRequestUpdatedAtRangeRule{Min: 86400, Max: 86400},
			&SeasonalHandoffRequestRequiredCategoryRule{Message: "seasonal handoff request needs an entry"},
		},
	}
}

// SeasonalHandoffRequestStore keeps seasonal handoff requests by code.
type SeasonalHandoffRequestStore interface {
	Find(code string) (*SeasonalHandoffRequest, bool)
	Save(item *SeasonalHandoffRequest)
	Remove(code string) bool
	List() []*SeasonalHandoffRequest
}

// MemorySeasonalHandoffRequestStore keeps records in memory, in the order they were first saved.
type MemorySeasonalHandoffRequestStore struct {
	Items map[string]*SeasonalHandoffRequest
	Order []string
}

var _ SeasonalHandoffRequestStore = (*MemorySeasonalHandoffRequestStore)(nil)

func (m *MemorySeasonalHandoffRequestStore) Find(code string) (*SeasonalHandoffRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalHandoffRequestStore) Save(item *SeasonalHandoffRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalHandoffRequestStore) Remove(code string) bool {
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

func (m *MemorySeasonalHandoffRequestStore) List() []*SeasonalHandoffRequest {
	out := []*SeasonalHandoffRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalHandoffRequestStore() SeasonalHandoffRequestStore {
	return &MemorySeasonalHandoffRequestStore{Items: map[string]*SeasonalHandoffRequest{}, Order: []string{}}
}

// CachedSeasonalHandoffRequestStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalHandoffRequestStore struct {
	Inner  SeasonalHandoffRequestStore
	Cache  *cache.TTLCache[*SeasonalHandoffRequest]
	Hits   int
	Misses int
}

var _ SeasonalHandoffRequestStore = (*CachedSeasonalHandoffRequestStore)(nil)

func (c *CachedSeasonalHandoffRequestStore) Find(code string) (*SeasonalHandoffRequest, bool) {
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

func (c *CachedSeasonalHandoffRequestStore) Save(item *SeasonalHandoffRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalHandoffRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalHandoffRequestStore) List() []*SeasonalHandoffRequest {
	return c.Inner.List()
}

func NewCachedSeasonalHandoffRequestStore(inner SeasonalHandoffRequestStore, ttl int, clockValue clock.Clock) SeasonalHandoffRequestStore {
	return &CachedSeasonalHandoffRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalHandoffRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalHandoffRequestQuery selects seasonal handoff requests. Empty fields match all.
type SeasonalHandoffRequestQuery struct {
	Channel      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *SeasonalHandoffRequestQuery) Matches(item *SeasonalHandoffRequest) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalHandoffRequestQuery) Apply(items []*SeasonalHandoffRequest) []*SeasonalHandoffRequest {
	matched := collections.Filter(items, func(candidate *SeasonalHandoffRequest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalHandoffRequests(store SeasonalHandoffRequestStore, query *SeasonalHandoffRequestQuery) []*SeasonalHandoffRequest {
	return query.Apply(store.List())
}

// SeasonalHandoffRequestAdjuster is one step of the seasonal handoff request calculation.
type SeasonalHandoffRequestAdjuster interface {
	Describe() string
	Adjust(item *SeasonalHandoffRequest, value float64) float64
}

type RoundingSeasonalHandoffRequestAdjuster struct {
	Step float64
}

var _ SeasonalHandoffRequestAdjuster = (*RoundingSeasonalHandoffRequestAdjuster)(nil)

func (r *RoundingSeasonalHandoffRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalHandoffRequestAdjuster) Adjust(item *SeasonalHandoffRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredSeasonalHandoffRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalHandoffRequestAdjuster = (*TieredSeasonalHandoffRequestAdjuster)(nil)

func (tshra *TieredSeasonalHandoffRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tshra.Bounds))
}

func (tshra *TieredSeasonalHandoffRequestAdjuster) Adjust(item *SeasonalHandoffRequest, value float64) float64 {
	for index := range len(tshra.Bounds) {
		if value <= tshra.Bounds[index] && index < len(tshra.Rates) {
			return value * tshra.Rates[index]
		}
	}
	return value
}

type CapSeasonalHandoffRequestAdjuster struct {
	Cap float64
}

var _ SeasonalHandoffRequestAdjuster = (*CapSeasonalHandoffRequestAdjuster)(nil)

func (c *CapSeasonalHandoffRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalHandoffRequestAdjuster) Adjust(item *SeasonalHandoffRequest, value float64) float64 {
	return min(value, c.Cap)
}

// SeasonalHandoffRequestEngine runs the seasonal handoff request steps in order and keeps a trace of each.
type SeasonalHandoffRequestEngine struct {
	Steps   []SeasonalHandoffRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalHandoffRequestEngine) Evaluate(item *SeasonalHandoffRequest) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SeasonalHandoffRequestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalHandoffRequestEngine) EvaluateAll(items []*SeasonalHandoffRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSeasonalHandoffRequestEngine() *SeasonalHandoffRequestEngine {
	return &SeasonalHandoffRequestEngine{
		Steps: []SeasonalHandoffRequestAdjuster{
			&RoundingSeasonalHandoffRequestAdjuster{Step: 0.25},
			&TieredSeasonalHandoffRequestAdjuster{
				Bounds: []float64{2056.0, 7210.0, 8213.0},
				Rates:  []float64{1.03, 0.94, 1.11},
			},
			&CapSeasonalHandoffRequestAdjuster{Cap: 7314.0},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 71999.6,
	}
}

// SeasonalHandoffRequestView how screens and exports show a seasonal handoff request.
type SeasonalHandoffRequestView struct {
	Code         string
	Name         string
	UpdatedAt    string
	Channel      string
	CategoryText string
	PromoCode    string
	StatusLabel  string
}

func ToSeasonalHandoffRequestView(item *SeasonalHandoffRequest) *SeasonalHandoffRequestView {
	return &SeasonalHandoffRequestView{
		Code:         text.Truncate(item.Code, 40),
		Name:         text.Truncate(item.Name, 120),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Channel:      item.Channel,
		CategoryText: item.Category,
		PromoCode:    item.PromoCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalHandoffRequestViews(items []*SeasonalHandoffRequest) []*SeasonalHandoffRequestView {
	views := []*SeasonalHandoffRequestView{}
	for _, item := range items {
		views = append(views, ToSeasonalHandoffRequestView(item))
	}
	return views
}

func SumSeasonalHandoffRequestView(view *SeasonalHandoffRequestView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedUpdatedAt), nil
}

// SeasonalHandoffRequestReport totals of seasonal handoff requests by channel.
type SeasonalHandoffRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalHandoffRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalHandoffRequestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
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

func BuildSeasonalHandoffRequestReport(title string, items []*SeasonalHandoffRequest, clockValue clock.Clock) *SeasonalHandoffRequestReport {
	groups := collections.GroupBy(items, func(entry *SeasonalHandoffRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalHandoffRequest) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalHandoffRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSeasonalHandoffRequest runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalHandoffRequest() int {
	policy := retry.DefaultPolicy("seasonal-handoff-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySeasonalHandoffRequest names the band a seasonal handoff request score falls in.
func ClassifySeasonalHandoffRequest(score float64) string {
	if score < 11.3 {
		return "low"
	}
	if score < 83.6 {
		return "watch"
	}
	return "elevated"
}

func SeasonalHandoffRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// SeasonalHandoffRequestBudgetFit counts how many amounts fit in a budget of 6001.0, in order.
func SeasonalHandoffRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 6001.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
