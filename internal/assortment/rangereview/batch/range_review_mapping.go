package batch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewMappingStatus where a range review mapping is in its life cycle.
type RangeReviewMappingStatus string

const (
	RangeReviewMappingStatusCreated   RangeReviewMappingStatus = "created"
	RangeReviewMappingStatusValidated RangeReviewMappingStatus = "validated"
	RangeReviewMappingStatusPublished RangeReviewMappingStatus = "published"
	RangeReviewMappingStatusRetired   RangeReviewMappingStatus = "retired"
)

// RangeReviewMapping is a range review mapping as the range review team keeps it.
type RangeReviewMapping struct {
	Code         string
	Name         string
	Maximum      float64
	StartsAt     int
	ContactEmail string
	Score        float64
	Status       RangeReviewMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewMapping) IsTerminal() bool {
	switch r.Status {
	case RangeReviewMappingStatusRetired:
		return true
	}
	return false
}

func (r *RangeReviewMapping) CanMoveTo(next RangeReviewMappingStatus) bool {
	switch r.Status {
	case RangeReviewMappingStatusCreated:
		return next == RangeReviewMappingStatusValidated || next == RangeReviewMappingStatusPublished
	case RangeReviewMappingStatusValidated:
		return next == RangeReviewMappingStatusRetired
	case RangeReviewMappingStatusPublished:
		switch next {
		case RangeReviewMappingStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewMapping) MoveTo(next RangeReviewMappingStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review mapping %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewMapping) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RangeReviewMapping) WeightedLoad() float64 {
	return math.Round((r.Maximum+r.Score)*100) / 100
}

func (r *RangeReviewMapping) Copy() *RangeReviewMapping {
	return &RangeReviewMapping{
		Code:         r.Code,
		Name:         r.Name,
		Maximum:      r.Maximum,
		StartsAt:     r.StartsAt,
		ContactEmail: r.ContactEmail,
		Score:        r.Score,
		Status:       r.Status,
	}
}

func (r *RangeReviewMapping) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRangeReviewMapping starts a range review mapping in status created.
func NewRangeReviewMapping(code string, name string) *RangeReviewMapping {
	return &RangeReviewMapping{
		Code:         code,
		Name:         name,
		Maximum:      0.0,
		StartsAt:     0,
		ContactEmail: "",
		Score:        0.0,
		Status:       RangeReviewMappingStatusCreated,
	}
}

// RangeReviewMappingRule is a rule a range review mapping must pass. Check returns its problems, or none.
type RangeReviewMappingRule interface {
	Check(item *RangeReviewMapping) []string
}

type RangeReviewMappingContactEmailLengthRule struct {
	MaxLength int
}

var _ RangeReviewMappingRule = (*RangeReviewMappingContactEmailLengthRule)(nil)

func (r *RangeReviewMappingContactEmailLengthRule) Check(item *RangeReviewMapping) []string {
	size := len(item.ContactEmail)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewMappingScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewMappingRule = (*RangeReviewMappingScoreRangeRule)(nil)

func (r *RangeReviewMappingScoreRangeRule) Check(item *RangeReviewMapping) []string {
	value := item.Score
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewMappingStartsAtRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewMappingRule = (*RangeReviewMappingStartsAtRangeRule)(nil)

func (r *RangeReviewMappingStartsAtRangeRule) Check(item *RangeReviewMapping) []string {
	value := item.StartsAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewMappingCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewMappingRule = (*RangeReviewMappingCodePrefixRule)(nil)

func (r *RangeReviewMappingCodePrefixRule) Check(item *RangeReviewMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewMappingAllowedCodeRule struct {
	Allowed []string
}

var _ RangeReviewMappingRule = (*RangeReviewMappingAllowedCodeRule)(nil)

func (r *RangeReviewMappingAllowedCodeRule) Check(item *RangeReviewMapping) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type RangeReviewMappingRequiredCodeRule struct {
	Message string
}

var _ RangeReviewMappingRule = (*RangeReviewMappingRequiredCodeRule)(nil)

func (r *RangeReviewMappingRequiredCodeRule) Check(item *RangeReviewMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewMappingValidator runs every rule of a range review mapping.
type RangeReviewMappingValidator struct {
	Rules []RangeReviewMappingRule
}

func (r *RangeReviewMappingValidator) Validate(item *RangeReviewMapping) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RangeReviewMappingValidator) RequireValid(item *RangeReviewMapping) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewMappingValidator) ValidateAll(items []*RangeReviewMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewMappingValidator() *RangeReviewMappingValidator {
	return &RangeReviewMappingValidator{
		Rules: []RangeReviewMappingRule{
			&RangeReviewMappingContactEmailLengthRule{MaxLength: 32},
			&RangeReviewMappingScoreRangeRule{Min: 0.9, Max: 3070.1},
			&RangeReviewMappingStartsAtRangeRule{Min: 64, Max: 255},
			&RangeReviewMappingCodePrefixRule{Prefix: "REF"},
			&RangeReviewMappingAllowedCodeRule{Allowed: []string{}},
			&RangeReviewMappingRequiredCodeRule{Message: "range review mapping needs an entry"},
		},
	}
}

// RangeReviewMappingStore keeps range review mappings by code.
type RangeReviewMappingStore interface {
	Find(code string) (*RangeReviewMapping, bool)
	Save(item *RangeReviewMapping)
	Remove(code string) bool
	List() []*RangeReviewMapping
}

// MemoryRangeReviewMappingStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewMappingStore struct {
	Items map[string]*RangeReviewMapping
	Order []string
}

var _ RangeReviewMappingStore = (*MemoryRangeReviewMappingStore)(nil)

func (m *MemoryRangeReviewMappingStore) Find(code string) (*RangeReviewMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewMappingStore) Save(item *RangeReviewMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewMappingStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewMappingStore) List() []*RangeReviewMapping {
	out := []*RangeReviewMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewMappingStore() RangeReviewMappingStore {
	return &MemoryRangeReviewMappingStore{Items: map[string]*RangeReviewMapping{}, Order: []string{}}
}

// CachedRangeReviewMappingStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewMappingStore struct {
	Inner  RangeReviewMappingStore
	Cache  *cache.TTLCache[*RangeReviewMapping]
	Hits   int
	Misses int
}

var _ RangeReviewMappingStore = (*CachedRangeReviewMappingStore)(nil)

func (c *CachedRangeReviewMappingStore) Find(code string) (*RangeReviewMapping, bool) {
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

func (c *CachedRangeReviewMappingStore) Save(item *RangeReviewMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewMappingStore) List() []*RangeReviewMapping {
	return c.Inner.List()
}

func NewCachedRangeReviewMappingStore(inner RangeReviewMappingStore, ttl int, clockValue clock.Clock) RangeReviewMappingStore {
	return &CachedRangeReviewMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewMappingQuery selects range review mappings. Empty fields match all.
type RangeReviewMappingQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (r *RangeReviewMappingQuery) Matches(item *RangeReviewMapping) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Maximum < r.MinMaximum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewMappingQuery) Apply(items []*RangeReviewMapping) []*RangeReviewMapping {
	matched := collections.Filter(items, func(candidate *RangeReviewMapping) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewMappings(store RangeReviewMappingStore, query *RangeReviewMappingQuery) []*RangeReviewMapping {
	return query.Apply(store.List())
}

// RangeReviewMappingReport totals of range review mappings by name.
type RangeReviewMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewMappingReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRangeReviewMappingReport(title string, items []*RangeReviewMapping, clockValue clock.Clock) *RangeReviewMappingReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewMapping) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewMappingCoordinator moves range review mappings through their life cycle and keeps a journal of
// what it did.
type RangeReviewMappingCoordinator struct {
	Store     RangeReviewMappingStore
	Validator *RangeReviewMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewMappingCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewMappingCoordinator) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review mapping %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewMappingStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RangeReviewMappingCoordinator) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review mapping %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewMappingStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RangeReviewMappingCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRangeReviewMappingCoordinator(store RangeReviewMappingStore, clockValue clock.Clock) *RangeReviewMappingCoordinator {
	return &RangeReviewMappingCoordinator{
		Store:     store,
		Validator: DefaultRangeReviewMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRangeReviewMapping names the band a range review mapping score falls in.
func ClassifyRangeReviewMapping(score float64) string {
	if score < 25.1 {
		return "ok"
	}
	if score < 39.5 {
		return "elevated"
	}
	if score < 98.8 {
		return "low"
	}
	return "critical"
}

// RangeReviewMappingBudgetFit counts how many amounts fit in a budget of 69562.0, in order.
func RangeReviewMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69562.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeRangeReviewMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RangeReviewMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
