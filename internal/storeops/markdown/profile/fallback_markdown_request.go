package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackMarkdownRequestStatus where a fallback markdown request is in its life cycle.
type FallbackMarkdownRequestStatus string

const (
	FallbackMarkdownRequestStatusNew     FallbackMarkdownRequestStatus = "new"
	FallbackMarkdownRequestStatusQueued  FallbackMarkdownRequestStatus = "queued"
	FallbackMarkdownRequestStatusRunning FallbackMarkdownRequestStatus = "running"
	FallbackMarkdownRequestStatusDone    FallbackMarkdownRequestStatus = "done"
	FallbackMarkdownRequestStatusFailed  FallbackMarkdownRequestStatus = "failed"
)

// FallbackMarkdownRequest is a fallback markdown request. Its code is unique within a tenant.
type FallbackMarkdownRequest struct {
	Code     string
	Name     string
	Priority int
	VendorID string
	Retries  int
	Phone    string
	Channel  string
	Title    string
	Category string
	Tags     []string
	Approved bool
	Status   FallbackMarkdownRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackMarkdownRequest) IsTerminal() bool {
	switch f.Status {
	case FallbackMarkdownRequestStatusFailed:
		return true
	}
	return false
}

func (f *FallbackMarkdownRequest) CanMoveTo(next FallbackMarkdownRequestStatus) bool {
	switch f.Status {
	case FallbackMarkdownRequestStatusNew:
		switch next {
		case FallbackMarkdownRequestStatusFailed:
			return true
		}
		return false
	case FallbackMarkdownRequestStatusQueued:
		switch next {
		case FallbackMarkdownRequestStatusRunning, FallbackMarkdownRequestStatusDone:
			return true
		}
		return false
	case FallbackMarkdownRequestStatusRunning:
		return next == FallbackMarkdownRequestStatusFailed
	case FallbackMarkdownRequestStatusDone:
		switch next {
		case FallbackMarkdownRequestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackMarkdownRequest) MoveTo(next FallbackMarkdownRequestStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback markdown request %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackMarkdownRequest) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FallbackMarkdownRequest) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FallbackMarkdownRequest) EffectiveTotal() float64 {
	return math.Round(float64(f.Priority)*float64(f.Retries)*100) / 100
}

func (f *FallbackMarkdownRequest) Copy() *FallbackMarkdownRequest {
	return &FallbackMarkdownRequest{
		Code:     f.Code,
		Name:     f.Name,
		Priority: f.Priority,
		VendorID: f.VendorID,
		Retries:  f.Retries,
		Phone:    f.Phone,
		Channel:  f.Channel,
		Title:    f.Title,
		Category: f.Category,
		Tags:     f.Tags,
		Approved: f.Approved,
		Status:   f.Status,
	}
}

func (f *FallbackMarkdownRequest) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFallbackMarkdownRequest starts a fallback markdown request in status new.
func NewFallbackMarkdownRequest(code string, name string) *FallbackMarkdownRequest {
	return &FallbackMarkdownRequest{
		Code:     code,
		Name:     name,
		Priority: 0,
		VendorID: "",
		Retries:  0,
		Phone:    "",
		Channel:  "",
		Title:    "",
		Category: "",
		Tags:     []string{},
		Approved: false,
		Status:   FallbackMarkdownRequestStatusNew,
	}
}

// FallbackMarkdownRequestStore keeps fallback markdown requests by code.
type FallbackMarkdownRequestStore interface {
	Find(code string) (*FallbackMarkdownRequest, bool)
	Save(item *FallbackMarkdownRequest)
	Remove(code string) bool
	List() []*FallbackMarkdownRequest
}

// MemoryFallbackMarkdownRequestStore keeps records in memory, in the order they were first saved.
type MemoryFallbackMarkdownRequestStore struct {
	Items map[string]*FallbackMarkdownRequest
	Order []string
}

var _ FallbackMarkdownRequestStore = (*MemoryFallbackMarkdownRequestStore)(nil)

func (m *MemoryFallbackMarkdownRequestStore) Find(code string) (*FallbackMarkdownRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackMarkdownRequestStore) Save(item *FallbackMarkdownRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackMarkdownRequestStore) Remove(code string) bool {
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

func (m *MemoryFallbackMarkdownRequestStore) List() []*FallbackMarkdownRequest {
	out := []*FallbackMarkdownRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackMarkdownRequestStore() FallbackMarkdownRequestStore {
	return &MemoryFallbackMarkdownRequestStore{Items: map[string]*FallbackMarkdownRequest{}, Order: []string{}}
}

// CachedFallbackMarkdownRequestStore serves reads from a short-lived cache in front of another store.
type CachedFallbackMarkdownRequestStore struct {
	Inner  FallbackMarkdownRequestStore
	Cache  *cache.TTLCache[*FallbackMarkdownRequest]
	Hits   int
	Misses int
}

var _ FallbackMarkdownRequestStore = (*CachedFallbackMarkdownRequestStore)(nil)

func (c *CachedFallbackMarkdownRequestStore) Find(code string) (*FallbackMarkdownRequest, bool) {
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

func (c *CachedFallbackMarkdownRequestStore) Save(item *FallbackMarkdownRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackMarkdownRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackMarkdownRequestStore) List() []*FallbackMarkdownRequest {
	return c.Inner.List()
}

func NewCachedFallbackMarkdownRequestStore(inner FallbackMarkdownRequestStore, ttl int, clockValue clock.Clock) FallbackMarkdownRequestStore {
	return &CachedFallbackMarkdownRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackMarkdownRequest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackMarkdownRequestQuery selects fallback markdown requests. Empty fields match all.
type FallbackMarkdownRequestQuery struct {
	Channel    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (f *FallbackMarkdownRequestQuery) Matches(item *FallbackMarkdownRequest) bool {
	if f.Channel != "" && text.Normalize(item.Channel) != text.Normalize(f.Channel) {
		return false
	}
	if item.Retries < f.MinRetries {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackMarkdownRequestQuery) Apply(items []*FallbackMarkdownRequest) []*FallbackMarkdownRequest {
	matched := collections.Filter(items, func(candidate *FallbackMarkdownRequest) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackMarkdownRequests(store FallbackMarkdownRequestStore, query *FallbackMarkdownRequestQuery) []*FallbackMarkdownRequest {
	return query.Apply(store.List())
}

// FallbackMarkdownRequestStep is one step of the fallback markdown request calculation.
type FallbackMarkdownRequestStep interface {
	Describe() string
	Adjust(item *FallbackMarkdownRequest, value float64) float64
}

type FlaggedFallbackMarkdownRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackMarkdownRequestStep = (*FlaggedFallbackMarkdownRequestAdjuster)(nil)

func (f *FlaggedFallbackMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackMarkdownRequestAdjuster) Adjust(item *FallbackMarkdownRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredFallbackMarkdownRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackMarkdownRequestStep = (*TieredFallbackMarkdownRequestAdjuster)(nil)

func (tfmra *TieredFallbackMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfmra.Bounds))
}

func (tfmra *TieredFallbackMarkdownRequestAdjuster) Adjust(item *FallbackMarkdownRequest, value float64) float64 {
	for index := range len(tfmra.Bounds) {
		if value <= tfmra.Bounds[index] && index < len(tfmra.Rates) {
			return value * tfmra.Rates[index]
		}
	}
	return value
}

type PercentFallbackMarkdownRequestAdjuster struct {
	Percent float64
}

var _ FallbackMarkdownRequestStep = (*PercentFallbackMarkdownRequestAdjuster)(nil)

func (p *PercentFallbackMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackMarkdownRequestAdjuster) Adjust(item *FallbackMarkdownRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingFallbackMarkdownRequestAdjuster struct {
	Step float64
}

var _ FallbackMarkdownRequestStep = (*RoundingFallbackMarkdownRequestAdjuster)(nil)

func (r *RoundingFallbackMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackMarkdownRequestAdjuster) Adjust(item *FallbackMarkdownRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FallbackMarkdownRequestPriorityOffsetAdjuster struct {
	Weight float64
}

var _ FallbackMarkdownRequestStep = (*FallbackMarkdownRequestPriorityOffsetAdjuster)(nil)

func (f *FallbackMarkdownRequestPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", f.Weight)
}

func (f *FallbackMarkdownRequestPriorityOffsetAdjuster) Adjust(item *FallbackMarkdownRequest, value float64) float64 {
	return value + float64(item.Priority)*f.Weight
}

// FallbackMarkdownRequestEngine runs the fallback markdown request steps in order and keeps a trace of each.
type FallbackMarkdownRequestEngine struct {
	Steps   []FallbackMarkdownRequestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackMarkdownRequestEngine) Compute(item *FallbackMarkdownRequest) float64 {
	current := item.EffectiveTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackMarkdownRequestEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackMarkdownRequestEngine) EvaluateAll(items []*FallbackMarkdownRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackMarkdownRequestEngine(flagsValue *flags.Registry) *FallbackMarkdownRequestEngine {
	return &FallbackMarkdownRequestEngine{
		Steps: []FallbackMarkdownRequestStep{
			&FlaggedFallbackMarkdownRequestAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-markdown-request-pending",
				Percent: -5.4,
			},
			&TieredFallbackMarkdownRequestAdjuster{
				Bounds: []float64{33.0, 4767.0, 8147.0, 8501.0},
				Rates:  []float64{1.1, 1.05, 1.09, 1.15},
			},
			&PercentFallbackMarkdownRequestAdjuster{Percent: 6.8},
			&RoundingFallbackMarkdownRequestAdjuster{Step: 5.0},
			&FallbackMarkdownRequestPriorityOffsetAdjuster{Weight: 0.39},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 11005.0,
	}
}

// FallbackMarkdownRequestReport totals of fallback markdown requests by channel.
type FallbackMarkdownRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackMarkdownRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackMarkdownRequestReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackMarkdownRequestReport(title string, items []*FallbackMarkdownRequest, clockValue clock.Clock) *FallbackMarkdownRequestReport {
	groups := collections.GroupBy(items, func(entry *FallbackMarkdownRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackMarkdownRequest) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackMarkdownRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeFallbackMarkdownRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FallbackMarkdownRequestBudgetFit counts how many amounts fit in a budget of 79573.0, in order.
func FallbackMarkdownRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 79573.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FallbackMarkdownRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeFallbackMarkdownRequest runs the default retry policy against a probe that succeeds late.
func ProbeFallbackMarkdownRequest() int {
	policy := retry.DefaultPolicy("fallback-markdown-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
