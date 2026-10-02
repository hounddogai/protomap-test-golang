package adjustment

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

// BatchedPlanogramWindowStatus where a batched planogram window is in its life cycle.
type BatchedPlanogramWindowStatus string

const (
	BatchedPlanogramWindowStatusCreated   BatchedPlanogramWindowStatus = "created"
	BatchedPlanogramWindowStatusValidated BatchedPlanogramWindowStatus = "validated"
	BatchedPlanogramWindowStatusPublished BatchedPlanogramWindowStatus = "published"
	BatchedPlanogramWindowStatusRetired   BatchedPlanogramWindowStatus = "retired"
)

// BatchedPlanogramWindow is a batched planogram window as the planogram team keeps it.
type BatchedPlanogramWindow struct {
	Code     string
	Name     string
	StartsAt int
	EndsAt   int
	Region   string
	Status   BatchedPlanogramWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedPlanogramWindow) IsTerminal() bool {
	switch b.Status {
	case BatchedPlanogramWindowStatusRetired:
		return true
	}
	return false
}

func (b *BatchedPlanogramWindow) CanMoveTo(next BatchedPlanogramWindowStatus) bool {
	switch b.Status {
	case BatchedPlanogramWindowStatusCreated:
		switch next {
		case BatchedPlanogramWindowStatusRetired:
			return true
		}
		return false
	case BatchedPlanogramWindowStatusValidated:
		return next == BatchedPlanogramWindowStatusPublished || next == BatchedPlanogramWindowStatusRetired
	case BatchedPlanogramWindowStatusPublished:
		return next == BatchedPlanogramWindowStatusRetired
	}
	return false
}

func (b *BatchedPlanogramWindow) MoveTo(next BatchedPlanogramWindowStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched planogram window %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedPlanogramWindow) Label() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Name)
}

func (b *BatchedPlanogramWindow) EffectiveVolume() float64 {
	return math.Round((float64(b.EndsAt)+float64(b.StartsAt))*100) / 100
}

func (b *BatchedPlanogramWindow) Copy() *BatchedPlanogramWindow {
	return &BatchedPlanogramWindow{
		Code:     b.Code,
		Name:     b.Name,
		StartsAt: b.StartsAt,
		EndsAt:   b.EndsAt,
		Region:   b.Region,
		Status:   b.Status,
	}
}

func (b *BatchedPlanogramWindow) GroupKey() string {
	return text.Normalize(b.Region)
}

// NewBatchedPlanogramWindow starts a batched planogram window in status created.
func NewBatchedPlanogramWindow(code string, name string) *BatchedPlanogramWindow {
	return &BatchedPlanogramWindow{
		Code:     code,
		Name:     name,
		StartsAt: 0,
		EndsAt:   0,
		Region:   "",
		Status:   BatchedPlanogramWindowStatusCreated,
	}
}

// BatchedPlanogramWindowRule is a rule a batched planogram window must pass. Check returns its problems, or
// none.
type BatchedPlanogramWindowRule interface {
	Check(item *BatchedPlanogramWindow) []string
}

type BatchedPlanogramWindowRequiredNameRule struct {
	Message string
}

var _ BatchedPlanogramWindowRule = (*BatchedPlanogramWindowRequiredNameRule)(nil)

func (b *BatchedPlanogramWindowRequiredNameRule) Check(item *BatchedPlanogramWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedPlanogramWindowRegionLengthRule struct {
	MaxLength int
}

var _ BatchedPlanogramWindowRule = (*BatchedPlanogramWindowRegionLengthRule)(nil)

func (b *BatchedPlanogramWindowRegionLengthRule) Check(item *BatchedPlanogramWindow) []string {
	size := len(item.Region)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedPlanogramWindowRequiredRegionRule struct {
	Message string
}

var _ BatchedPlanogramWindowRule = (*BatchedPlanogramWindowRequiredRegionRule)(nil)

func (b *BatchedPlanogramWindowRequiredRegionRule) Check(item *BatchedPlanogramWindow) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedPlanogramWindowAllowedRegionRule struct {
	Allowed []string
}

var _ BatchedPlanogramWindowRule = (*BatchedPlanogramWindowAllowedRegionRule)(nil)

func (b *BatchedPlanogramWindowAllowedRegionRule) Check(item *BatchedPlanogramWindow) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is missing", item.Region)}
	}
	return []string{}
}

type BatchedPlanogramWindowCodePrefixRule struct {
	Prefix string
}

var _ BatchedPlanogramWindowRule = (*BatchedPlanogramWindowCodePrefixRule)(nil)

func (b *BatchedPlanogramWindowCodePrefixRule) Check(item *BatchedPlanogramWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BatchedPlanogramWindowValidator runs every rule of a batched planogram window.
type BatchedPlanogramWindowValidator struct {
	Rules []BatchedPlanogramWindowRule
}

func (b *BatchedPlanogramWindowValidator) Validate(item *BatchedPlanogramWindow) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BatchedPlanogramWindowValidator) RequireValid(item *BatchedPlanogramWindow) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedPlanogramWindowValidator) ValidateAll(items []*BatchedPlanogramWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedPlanogramWindowValidator() *BatchedPlanogramWindowValidator {
	return &BatchedPlanogramWindowValidator{
		Rules: []BatchedPlanogramWindowRule{
			&BatchedPlanogramWindowRequiredNameRule{Message: "batched planogram window needs a value"},
			&BatchedPlanogramWindowRegionLengthRule{MaxLength: 3600},
			&BatchedPlanogramWindowRequiredRegionRule{Message: "batched planogram window needs an entry"},
			&BatchedPlanogramWindowAllowedRegionRule{Allowed: []string{}},
			&BatchedPlanogramWindowCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// BatchedPlanogramWindowStore keeps batched planogram windows by code.
type BatchedPlanogramWindowStore interface {
	Find(code string) (*BatchedPlanogramWindow, bool)
	Save(item *BatchedPlanogramWindow)
	Remove(code string) bool
	List() []*BatchedPlanogramWindow
}

// MemoryBatchedPlanogramWindowStore keeps records in memory, in the order they were first saved.
type MemoryBatchedPlanogramWindowStore struct {
	Items map[string]*BatchedPlanogramWindow
	Order []string
}

var _ BatchedPlanogramWindowStore = (*MemoryBatchedPlanogramWindowStore)(nil)

func (m *MemoryBatchedPlanogramWindowStore) Find(code string) (*BatchedPlanogramWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedPlanogramWindowStore) Save(item *BatchedPlanogramWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedPlanogramWindowStore) Remove(code string) bool {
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

func (m *MemoryBatchedPlanogramWindowStore) List() []*BatchedPlanogramWindow {
	out := []*BatchedPlanogramWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedPlanogramWindowStore() BatchedPlanogramWindowStore {
	return &MemoryBatchedPlanogramWindowStore{Items: map[string]*BatchedPlanogramWindow{}, Order: []string{}}
}

// CachedBatchedPlanogramWindowStore serves reads from a short-lived cache in front of another store.
type CachedBatchedPlanogramWindowStore struct {
	Inner  BatchedPlanogramWindowStore
	Cache  *cache.TTLCache[*BatchedPlanogramWindow]
	Hits   int
	Misses int
}

var _ BatchedPlanogramWindowStore = (*CachedBatchedPlanogramWindowStore)(nil)

func (c *CachedBatchedPlanogramWindowStore) Find(code string) (*BatchedPlanogramWindow, bool) {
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

func (c *CachedBatchedPlanogramWindowStore) Save(item *BatchedPlanogramWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedPlanogramWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedPlanogramWindowStore) List() []*BatchedPlanogramWindow {
	return c.Inner.List()
}

func NewCachedBatchedPlanogramWindowStore(inner BatchedPlanogramWindowStore, ttl int, clockValue clock.Clock) BatchedPlanogramWindowStore {
	return &CachedBatchedPlanogramWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedPlanogramWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedPlanogramWindowQuery selects batched planogram windows. Empty fields match all.
type BatchedPlanogramWindowQuery struct {
	Region    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (b *BatchedPlanogramWindowQuery) Matches(item *BatchedPlanogramWindow) bool {
	if b.Region != "" && text.Normalize(item.Region) != text.Normalize(b.Region) {
		return false
	}
	if item.EndsAt < b.MinEndsAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedPlanogramWindowQuery) Apply(items []*BatchedPlanogramWindow) []*BatchedPlanogramWindow {
	matched := collections.Filter(items, func(candidate *BatchedPlanogramWindow) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedPlanogramWindows(store BatchedPlanogramWindowStore, query *BatchedPlanogramWindowQuery) []*BatchedPlanogramWindow {
	return query.Apply(store.List())
}

// BatchedPlanogramWindowReport totals of batched planogram windows by region.
type BatchedPlanogramWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedPlanogramWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedPlanogramWindowReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedPlanogramWindowReport(title string, items []*BatchedPlanogramWindow, clockValue clock.Clock) *BatchedPlanogramWindowReport {
	groups := collections.GroupBy(items, func(entry *BatchedPlanogramWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedPlanogramWindow) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedPlanogramWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func BatchedPlanogramWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyBatchedPlanogramWindow names the band a batched planogram window score falls in.
func ClassifyBatchedPlanogramWindow(score float64) string {
	if score < 16.6 {
		return "elevated"
	}
	if score < 20.6 {
		return "low"
	}
	return "watch"
}

func BatchedPlanogramWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func BatchedPlanogramWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.02
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
