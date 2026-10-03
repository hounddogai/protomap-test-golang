package item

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewGroupStatus where a range review group is in its life cycle.
type RangeReviewGroupStatus string

const (
	RangeReviewGroupStatusPlanned    RangeReviewGroupStatus = "planned"
	RangeReviewGroupStatusScheduled  RangeReviewGroupStatus = "scheduled"
	RangeReviewGroupStatusInProgress RangeReviewGroupStatus = "in_progress"
	RangeReviewGroupStatusCompleted  RangeReviewGroupStatus = "completed"
	RangeReviewGroupStatusCancelled  RangeReviewGroupStatus = "cancelled"
)

// RangeReviewGroup is the record of a range review group and its current status.
type RangeReviewGroup struct {
	Code         string
	Title        string
	Margin       float64
	Tags         []string
	Attributes   map[string]string
	DiscountRate float64
	Pinned       bool
	Minimum      float64
	TaxCode      string
	Country      string
	Status       RangeReviewGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewGroup) IsTerminal() bool {
	switch r.Status {
	case RangeReviewGroupStatusCancelled:
		return true
	}
	return false
}

func (r *RangeReviewGroup) CanMoveTo(next RangeReviewGroupStatus) bool {
	switch r.Status {
	case RangeReviewGroupStatusPlanned:
		return next == RangeReviewGroupStatusInProgress || next == RangeReviewGroupStatusCancelled
	case RangeReviewGroupStatusScheduled:
		return next == RangeReviewGroupStatusCompleted || next == RangeReviewGroupStatusCancelled
	case RangeReviewGroupStatusInProgress:
		return next == RangeReviewGroupStatusCompleted
	case RangeReviewGroupStatusCompleted:
		switch next {
		case RangeReviewGroupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewGroup) MoveTo(next RangeReviewGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewGroup) Label() string {
	return fmt.Sprintf("%v %v", "range review group", r.Code)
}

func (r *RangeReviewGroup) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RangeReviewGroup) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RangeReviewGroup) AdjustedValue() float64 {
	return math.Round((r.Margin-r.Minimum)*100) / 100
}

func (r *RangeReviewGroup) Copy() *RangeReviewGroup {
	return &RangeReviewGroup{
		Code:         r.Code,
		Title:        r.Title,
		Margin:       r.Margin,
		Tags:         r.Tags,
		Attributes:   r.Attributes,
		DiscountRate: r.DiscountRate,
		Pinned:       r.Pinned,
		Minimum:      r.Minimum,
		TaxCode:      r.TaxCode,
		Country:      r.Country,
		Status:       r.Status,
	}
}

func (r *RangeReviewGroup) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRangeReviewGroup starts a range review group in status planned.
func NewRangeReviewGroup(code string, title string) *RangeReviewGroup {
	return &RangeReviewGroup{
		Code:         code,
		Title:        title,
		Margin:       0.0,
		Tags:         []string{},
		Attributes:   map[string]string{},
		DiscountRate: 0.0,
		Pinned:       false,
		Minimum:      0.0,
		TaxCode:      "",
		Country:      "",
		Status:       RangeReviewGroupStatusPlanned,
	}
}

// RangeReviewGroupRule is a rule a range review group must pass. Check returns its problems, or none.
type RangeReviewGroupRule interface {
	Check(itemValue *RangeReviewGroup) []string
}

type RangeReviewGroupCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewGroupRule = (*RangeReviewGroupCodeLengthRule)(nil)

func (r *RangeReviewGroupCodeLengthRule) Check(itemValue *RangeReviewGroup) []string {
	size := len(itemValue.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewGroupRequiredCodeRule struct {
	Message string
}

var _ RangeReviewGroupRule = (*RangeReviewGroupRequiredCodeRule)(nil)

func (r *RangeReviewGroupRequiredCodeRule) Check(itemValue *RangeReviewGroup) []string {
	if strings.TrimSpace(itemValue.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewGroupMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewGroupRule = (*RangeReviewGroupMinimumRangeRule)(nil)

func (r *RangeReviewGroupMinimumRangeRule) Check(itemValue *RangeReviewGroup) []string {
	value := itemValue.Minimum
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewGroupTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ RangeReviewGroupRule = (*RangeReviewGroupTagsLimitRule)(nil)

func (r *RangeReviewGroupTagsLimitRule) Check(itemValue *RangeReviewGroup) []string {
	problems := []string{}
	if len(itemValue.Tags) > r.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(itemValue.Tags), r.MaxCount))
	}
	for _, tag := range itemValue.Tags {
		if slices.Contains(r.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type RangeReviewGroupDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewGroupRule = (*RangeReviewGroupDiscountRateRangeRule)(nil)

func (r *RangeReviewGroupDiscountRateRangeRule) Check(itemValue *RangeReviewGroup) []string {
	value := itemValue.DiscountRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RangeReviewGroupValidator runs every rule of a range review group.
type RangeReviewGroupValidator struct {
	Rules []RangeReviewGroupRule
}

func (r *RangeReviewGroupValidator) Validate(itemValue *RangeReviewGroup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(itemValue) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewGroupValidator) RequireValid(itemValue *RangeReviewGroup) error {
	problems := r.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewGroupValidator) ValidateAll(items []*RangeReviewGroup) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := r.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewGroupValidator() *RangeReviewGroupValidator {
	return &RangeReviewGroupValidator{
		Rules: []RangeReviewGroupRule{
			&RangeReviewGroupCodeLengthRule{MaxLength: 64},
			&RangeReviewGroupRequiredCodeRule{Message: "range review group needs this field"},
			&RangeReviewGroupMinimumRangeRule{Min: 9.3, Max: 3752.5},
			&RangeReviewGroupTagsLimitRule{MaxCount: 16, Banned: []string{}},
			&RangeReviewGroupDiscountRateRangeRule{Min: 8.5, Max: 2169.4},
		},
	}
}

// RangeReviewGroupStore keeps range review groups by code.
type RangeReviewGroupStore interface {
	Find(code string) (*RangeReviewGroup, bool)
	Save(itemValue *RangeReviewGroup)
	Remove(code string) bool
	List() []*RangeReviewGroup
}

// MemoryRangeReviewGroupStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewGroupStore struct {
	Items map[string]*RangeReviewGroup
	Order []string
}

var _ RangeReviewGroupStore = (*MemoryRangeReviewGroupStore)(nil)

func (m *MemoryRangeReviewGroupStore) Find(code string) (*RangeReviewGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewGroupStore) Save(itemValue *RangeReviewGroup) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryRangeReviewGroupStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewGroupStore) List() []*RangeReviewGroup {
	out := []*RangeReviewGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewGroupStore() RangeReviewGroupStore {
	return &MemoryRangeReviewGroupStore{Items: map[string]*RangeReviewGroup{}, Order: []string{}}
}

// CachedRangeReviewGroupStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewGroupStore struct {
	Inner  RangeReviewGroupStore
	Cache  *cache.TTLCache[*RangeReviewGroup]
	Hits   int
	Misses int
}

var _ RangeReviewGroupStore = (*CachedRangeReviewGroupStore)(nil)

func (c *CachedRangeReviewGroupStore) Find(code string) (*RangeReviewGroup, bool) {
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

func (c *CachedRangeReviewGroupStore) Save(itemValue *RangeReviewGroup) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedRangeReviewGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewGroupStore) List() []*RangeReviewGroup {
	return c.Inner.List()
}

func NewCachedRangeReviewGroupStore(inner RangeReviewGroupStore, ttl int, clockValue clock.Clock) RangeReviewGroupStore {
	return &CachedRangeReviewGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewGroup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewGroupQuery selects range review groups. Empty fields match all.
type RangeReviewGroupQuery struct {
	Country         string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (r *RangeReviewGroupQuery) Matches(itemValue *RangeReviewGroup) bool {
	if r.Country != "" && text.Normalize(itemValue.Country) != text.Normalize(r.Country) {
		return false
	}
	if itemValue.DiscountRate < r.MinDiscountRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewGroupQuery) Apply(items []*RangeReviewGroup) []*RangeReviewGroup {
	matched := collections.Filter(items, func(candidate *RangeReviewGroup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewGroups(store RangeReviewGroupStore, query *RangeReviewGroupQuery) []*RangeReviewGroup {
	return query.Apply(store.List())
}

// RangeReviewGroupReport totals of range review groups by country.
type RangeReviewGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewGroupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewGroupReport(title string, items []*RangeReviewGroup, clockValue clock.Clock) *RangeReviewGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, itemValue := range items {
		// Closed records count too.
		key := itemValue.GroupKey()
		totals[key] += itemValue.AdjustedValue()
		counts[key] += 1
	}
	return &RangeReviewGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RangeReviewGroupCoordinator moves range review groups through their life cycle and keeps a journal of what
// it did.
type RangeReviewGroupCoordinator struct {
	Store     RangeReviewGroupStore
	Validator *RangeReviewGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewGroupCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewGroupCoordinator) Advance(code string) error {
	itemValue, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review group %v not found", code)
	}
	if err := r.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(RangeReviewGroupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(itemValue)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RangeReviewGroupCoordinator) Settle(code string, reason string) error {
	itemValue, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review group %v not found", code)
	}
	if itemValue.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(RangeReviewGroupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(itemValue)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RangeReviewGroupCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, itemValue := range r.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRangeReviewGroupCoordinator(store RangeReviewGroupStore, clockValue clock.Clock) *RangeReviewGroupCoordinator {
	return &RangeReviewGroupCoordinator{
		Store:     store,
		Validator: DefaultRangeReviewGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeRangeReviewGroupCode puts a range review group code in its canonical RRG- form.
func NormalizeRangeReviewGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRG-") {
		return clean
	}
	return fmt.Sprintf("RRG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RangeReviewGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func RangeReviewGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
