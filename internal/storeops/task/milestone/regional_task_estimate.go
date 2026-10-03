package milestone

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

// RegionalTaskEstimateStatus where a regional task estimate is in its life cycle.
type RegionalTaskEstimateStatus string

const (
	RegionalTaskEstimateStatusDraft     RegionalTaskEstimateStatus = "draft"
	RegionalTaskEstimateStatusPending   RegionalTaskEstimateStatus = "pending"
	RegionalTaskEstimateStatusActive    RegionalTaskEstimateStatus = "active"
	RegionalTaskEstimateStatusSuspended RegionalTaskEstimateStatus = "suspended"
	RegionalTaskEstimateStatusClosed    RegionalTaskEstimateStatus = "closed"
)

// RegionalTaskEstimate is a regional task estimate as the task team keeps it.
type RegionalTaskEstimate struct {
	Code     string
	Name     string
	Segment  string
	Locale   string
	StartsAt int
	Attempts int
	SKU      string
	Category string
	Status   RegionalTaskEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalTaskEstimate) IsTerminal() bool {
	switch r.Status {
	case RegionalTaskEstimateStatusClosed:
		return true
	}
	return false
}

func (r *RegionalTaskEstimate) CanMoveTo(next RegionalTaskEstimateStatus) bool {
	switch r.Status {
	case RegionalTaskEstimateStatusDraft:
		return next == RegionalTaskEstimateStatusClosed
	case RegionalTaskEstimateStatusPending:
		switch next {
		case RegionalTaskEstimateStatusSuspended, RegionalTaskEstimateStatusClosed:
			return true
		}
		return false
	case RegionalTaskEstimateStatusActive:
		switch next {
		case RegionalTaskEstimateStatusSuspended, RegionalTaskEstimateStatusClosed:
			return true
		}
		return false
	case RegionalTaskEstimateStatusSuspended:
		return next == RegionalTaskEstimateStatusClosed
	}
	return false
}

func (r *RegionalTaskEstimate) MoveTo(next RegionalTaskEstimateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional task estimate %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalTaskEstimate) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RegionalTaskEstimate) NetExposure() float64 {
	return math.Round((float64(r.StartsAt)-float64(r.Attempts))*100) / 100
}

func (r *RegionalTaskEstimate) Copy() *RegionalTaskEstimate {
	return &RegionalTaskEstimate{
		Code:     r.Code,
		Name:     r.Name,
		Segment:  r.Segment,
		Locale:   r.Locale,
		StartsAt: r.StartsAt,
		Attempts: r.Attempts,
		SKU:      r.SKU,
		Category: r.Category,
		Status:   r.Status,
	}
}

func (r *RegionalTaskEstimate) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRegionalTaskEstimate starts a regional task estimate in status draft.
func NewRegionalTaskEstimate(code string, name string) *RegionalTaskEstimate {
	return &RegionalTaskEstimate{
		Code:     code,
		Name:     name,
		Segment:  "",
		Locale:   "",
		StartsAt: 0,
		Attempts: 0,
		SKU:      "",
		Category: "",
		Status:   RegionalTaskEstimateStatusDraft,
	}
}

// RegionalTaskEstimateRule is a rule a regional task estimate must pass. Check returns its problems, or none.
type RegionalTaskEstimateRule interface {
	Check(item *RegionalTaskEstimate) []string
}

type RegionalTaskEstimateRequiredLocaleRule struct {
	Message string
}

var _ RegionalTaskEstimateRule = (*RegionalTaskEstimateRequiredLocaleRule)(nil)

func (r *RegionalTaskEstimateRequiredLocaleRule) Check(item *RegionalTaskEstimate) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalTaskEstimateStartsAtRangeRule struct {
	Min int
	Max int
}

var _ RegionalTaskEstimateRule = (*RegionalTaskEstimateStartsAtRangeRule)(nil)

func (r *RegionalTaskEstimateStartsAtRangeRule) Check(item *RegionalTaskEstimate) []string {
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

type RegionalTaskEstimateRequiredCodeRule struct {
	Message string
}

var _ RegionalTaskEstimateRule = (*RegionalTaskEstimateRequiredCodeRule)(nil)

func (r *RegionalTaskEstimateRequiredCodeRule) Check(item *RegionalTaskEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalTaskEstimateValidator runs every rule of a regional task estimate.
type RegionalTaskEstimateValidator struct {
	Rules []RegionalTaskEstimateRule
}

func (r *RegionalTaskEstimateValidator) Validate(item *RegionalTaskEstimate) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalTaskEstimateValidator) RequireValid(item *RegionalTaskEstimate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalTaskEstimateValidator) ValidateAll(items []*RegionalTaskEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalTaskEstimateValidator() *RegionalTaskEstimateValidator {
	return &RegionalTaskEstimateValidator{
		Rules: []RegionalTaskEstimateRule{
			&RegionalTaskEstimateRequiredLocaleRule{Message: "regional task estimate needs an entry"},
			&RegionalTaskEstimateStartsAtRangeRule{Min: 32, Max: 3600},
			&RegionalTaskEstimateRequiredCodeRule{Message: "regional task estimate needs an entry"},
		},
	}
}

// RegionalTaskEstimateStore keeps regional task estimates by code.
type RegionalTaskEstimateStore interface {
	Find(code string) (*RegionalTaskEstimate, bool)
	Save(item *RegionalTaskEstimate)
	Remove(code string) bool
	List() []*RegionalTaskEstimate
}

// MemoryRegionalTaskEstimateStore keeps records in memory, in the order they were first saved.
type MemoryRegionalTaskEstimateStore struct {
	Items map[string]*RegionalTaskEstimate
	Order []string
}

var _ RegionalTaskEstimateStore = (*MemoryRegionalTaskEstimateStore)(nil)

func (m *MemoryRegionalTaskEstimateStore) Find(code string) (*RegionalTaskEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalTaskEstimateStore) Save(item *RegionalTaskEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalTaskEstimateStore) Remove(code string) bool {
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

func (m *MemoryRegionalTaskEstimateStore) List() []*RegionalTaskEstimate {
	out := []*RegionalTaskEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalTaskEstimateStore() RegionalTaskEstimateStore {
	return &MemoryRegionalTaskEstimateStore{Items: map[string]*RegionalTaskEstimate{}, Order: []string{}}
}

// CachedRegionalTaskEstimateStore serves reads from a short-lived cache in front of another store.
type CachedRegionalTaskEstimateStore struct {
	Inner  RegionalTaskEstimateStore
	Cache  *cache.TTLCache[*RegionalTaskEstimate]
	Hits   int
	Misses int
}

var _ RegionalTaskEstimateStore = (*CachedRegionalTaskEstimateStore)(nil)

func (c *CachedRegionalTaskEstimateStore) Find(code string) (*RegionalTaskEstimate, bool) {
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

func (c *CachedRegionalTaskEstimateStore) Save(item *RegionalTaskEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalTaskEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalTaskEstimateStore) List() []*RegionalTaskEstimate {
	return c.Inner.List()
}

func NewCachedRegionalTaskEstimateStore(inner RegionalTaskEstimateStore, ttl int, clockValue clock.Clock) RegionalTaskEstimateStore {
	return &CachedRegionalTaskEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalTaskEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalTaskEstimateQuery selects regional task estimates. Empty fields match all.
type RegionalTaskEstimateQuery struct {
	Segment     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (r *RegionalTaskEstimateQuery) Matches(item *RegionalTaskEstimate) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.StartsAt < r.MinStartsAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalTaskEstimateQuery) Apply(items []*RegionalTaskEstimate) []*RegionalTaskEstimate {
	matched := collections.Filter(items, func(candidate *RegionalTaskEstimate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalTaskEstimates(store RegionalTaskEstimateStore, query *RegionalTaskEstimateQuery) []*RegionalTaskEstimate {
	return query.Apply(store.List())
}

// RegionalTaskEstimateReport totals of regional task estimates by segment.
type RegionalTaskEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalTaskEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalTaskEstimateReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"segment", "count", "total", "share"})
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

func BuildRegionalTaskEstimateReport(title string, items []*RegionalTaskEstimate, clockValue clock.Clock) *RegionalTaskEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &RegionalTaskEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RegionalTaskEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func RegionalTaskEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeRegionalTaskEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRegionalTaskEstimate runs the default retry policy against a probe that succeeds late.
func ProbeRegionalTaskEstimate() int {
	policy := retry.DefaultPolicy("regional-task-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
