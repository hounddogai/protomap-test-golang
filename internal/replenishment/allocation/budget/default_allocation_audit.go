package budget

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

// DefaultAllocationAuditStatus where a default allocation audit is in its life cycle.
type DefaultAllocationAuditStatus string

const (
	DefaultAllocationAuditStatusRequested DefaultAllocationAuditStatus = "requested"
	DefaultAllocationAuditStatusGranted   DefaultAllocationAuditStatus = "granted"
	DefaultAllocationAuditStatusRevoked   DefaultAllocationAuditStatus = "revoked"
	DefaultAllocationAuditStatusExpired   DefaultAllocationAuditStatus = "expired"
)

// DefaultAllocationAudit is one default allocation audit, with what the planners need to act on it.
type DefaultAllocationAudit struct {
	Code       string
	Title      string
	Retries    int
	Limit      int
	Category   string
	Attributes map[string]string
	StartsAt   int
	Active     bool
	Status     DefaultAllocationAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAllocationAudit) IsTerminal() bool {
	switch d.Status {
	case DefaultAllocationAuditStatusExpired:
		return true
	}
	return false
}

func (d *DefaultAllocationAudit) CanMoveTo(next DefaultAllocationAuditStatus) bool {
	switch d.Status {
	case DefaultAllocationAuditStatusRequested:
		switch next {
		case DefaultAllocationAuditStatusGranted:
			return true
		}
		return false
	case DefaultAllocationAuditStatusGranted:
		return next == DefaultAllocationAuditStatusExpired
	case DefaultAllocationAuditStatusRevoked:
		switch next {
		case DefaultAllocationAuditStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultAllocationAudit) MoveTo(next DefaultAllocationAuditStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default allocation audit %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultAllocationAudit) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DefaultAllocationAudit) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DefaultAllocationAudit) WeightedLoad() float64 {
	return math.Round((float64(d.Limit)-float64(d.StartsAt))*100) / 100
}

func (d *DefaultAllocationAudit) Copy() *DefaultAllocationAudit {
	return &DefaultAllocationAudit{
		Code:       d.Code,
		Title:      d.Title,
		Retries:    d.Retries,
		Limit:      d.Limit,
		Category:   d.Category,
		Attributes: d.Attributes,
		StartsAt:   d.StartsAt,
		Active:     d.Active,
		Status:     d.Status,
	}
}

func (d *DefaultAllocationAudit) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDefaultAllocationAudit starts a default allocation audit in status requested.
func NewDefaultAllocationAudit(code string, title string) *DefaultAllocationAudit {
	return &DefaultAllocationAudit{
		Code:       code,
		Title:      title,
		Retries:    0,
		Limit:      0,
		Category:   "",
		Attributes: map[string]string{},
		StartsAt:   0,
		Active:     false,
		Status:     DefaultAllocationAuditStatusRequested,
	}
}

// DefaultAllocationAuditStore keeps default allocation audits by code.
type DefaultAllocationAuditStore interface {
	Find(code string) (*DefaultAllocationAudit, bool)
	Save(item *DefaultAllocationAudit)
	Remove(code string) bool
	List() []*DefaultAllocationAudit
}

// MemoryDefaultAllocationAuditStore keeps records in memory, in the order they were first saved.
type MemoryDefaultAllocationAuditStore struct {
	Items map[string]*DefaultAllocationAudit
	Order []string
}

var _ DefaultAllocationAuditStore = (*MemoryDefaultAllocationAuditStore)(nil)

func (m *MemoryDefaultAllocationAuditStore) Find(code string) (*DefaultAllocationAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultAllocationAuditStore) Save(item *DefaultAllocationAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultAllocationAuditStore) Remove(code string) bool {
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

func (m *MemoryDefaultAllocationAuditStore) List() []*DefaultAllocationAudit {
	out := []*DefaultAllocationAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultAllocationAuditStore() DefaultAllocationAuditStore {
	return &MemoryDefaultAllocationAuditStore{Items: map[string]*DefaultAllocationAudit{}, Order: []string{}}
}

// CachedDefaultAllocationAuditStore serves reads from a short-lived cache in front of another store.
type CachedDefaultAllocationAuditStore struct {
	Inner  DefaultAllocationAuditStore
	Cache  *cache.TTLCache[*DefaultAllocationAudit]
	Hits   int
	Misses int
}

var _ DefaultAllocationAuditStore = (*CachedDefaultAllocationAuditStore)(nil)

func (c *CachedDefaultAllocationAuditStore) Find(code string) (*DefaultAllocationAudit, bool) {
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

func (c *CachedDefaultAllocationAuditStore) Save(item *DefaultAllocationAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultAllocationAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultAllocationAuditStore) List() []*DefaultAllocationAudit {
	return c.Inner.List()
}

func NewCachedDefaultAllocationAuditStore(inner DefaultAllocationAuditStore, ttl int, clockValue clock.Clock) DefaultAllocationAuditStore {
	return &CachedDefaultAllocationAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultAllocationAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultAllocationAuditQuery selects default allocation audits. Empty fields match all.
type DefaultAllocationAuditQuery struct {
	Category   string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (d *DefaultAllocationAuditQuery) Matches(item *DefaultAllocationAudit) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.Retries < d.MinRetries {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultAllocationAuditQuery) Apply(items []*DefaultAllocationAudit) []*DefaultAllocationAudit {
	matched := collections.Filter(items, func(candidate *DefaultAllocationAudit) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultAllocationAudits(store DefaultAllocationAuditStore, query *DefaultAllocationAuditQuery) []*DefaultAllocationAudit {
	return query.Apply(store.List())
}

// DefaultAllocationAuditFactor is one step of the default allocation audit calculation.
type DefaultAllocationAuditFactor interface {
	Describe() string
	Adjust(item *DefaultAllocationAudit, value float64) float64
}

type MinimumDefaultAllocationAuditAdjuster struct {
	Minimum float64
}

var _ DefaultAllocationAuditFactor = (*MinimumDefaultAllocationAuditAdjuster)(nil)

func (m *MinimumDefaultAllocationAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultAllocationAuditAdjuster) Adjust(item *DefaultAllocationAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryDefaultAllocationAuditAdjuster struct {
	Factors map[string]float64
}

var _ DefaultAllocationAuditFactor = (*CategoryDefaultAllocationAuditAdjuster)(nil)

func (c *CategoryDefaultAllocationAuditAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryDefaultAllocationAuditAdjuster) Adjust(item *DefaultAllocationAudit, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDefaultAllocationAuditAdjuster struct {
	Step float64
}

var _ DefaultAllocationAuditFactor = (*RoundingDefaultAllocationAuditAdjuster)(nil)

func (r *RoundingDefaultAllocationAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultAllocationAuditAdjuster) Adjust(item *DefaultAllocationAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DefaultAllocationAuditLimitOffsetAdjuster struct {
	Weight float64
}

var _ DefaultAllocationAuditFactor = (*DefaultAllocationAuditLimitOffsetAdjuster)(nil)

func (d *DefaultAllocationAuditLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", d.Weight)
}

func (d *DefaultAllocationAuditLimitOffsetAdjuster) Adjust(item *DefaultAllocationAudit, value float64) float64 {
	return value + float64(item.Limit)*d.Weight
}

type CapDefaultAllocationAuditAdjuster struct {
	Cap float64
}

var _ DefaultAllocationAuditFactor = (*CapDefaultAllocationAuditAdjuster)(nil)

func (c *CapDefaultAllocationAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultAllocationAuditAdjuster) Adjust(item *DefaultAllocationAudit, value float64) float64 {
	return min(value, c.Cap)
}

// DefaultAllocationAuditEngine runs the default allocation audit steps in order and keeps a trace of each.
type DefaultAllocationAuditEngine struct {
	Steps   []DefaultAllocationAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultAllocationAuditEngine) Price(item *DefaultAllocationAudit) float64 {
	current := item.WeightedLoad()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultAllocationAuditEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultAllocationAuditEngine) EvaluateAll(items []*DefaultAllocationAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultAllocationAuditEngine() *DefaultAllocationAuditEngine {
	return &DefaultAllocationAuditEngine{
		Steps: []DefaultAllocationAuditFactor{
			&MinimumDefaultAllocationAuditAdjuster{Minimum: 0.9},
			&CategoryDefaultAllocationAuditAdjuster{Factors: map[string]float64{"online": 0.71, "south": 0.8}},
			&RoundingDefaultAllocationAuditAdjuster{Step: 0.05},
			&DefaultAllocationAuditLimitOffsetAdjuster{Weight: 0.61},
			&CapDefaultAllocationAuditAdjuster{Cap: 40495.0},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 59666.8,
	}
}

// DefaultAllocationAuditReport totals of default allocation audits by category.
type DefaultAllocationAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultAllocationAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultAllocationAuditReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultAllocationAuditReport(title string, items []*DefaultAllocationAudit, clockValue clock.Clock) *DefaultAllocationAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &DefaultAllocationAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultAllocationAudit names the band a default allocation audit score falls in.
func ClassifyDefaultAllocationAudit(score float64) string {
	if score < 5.0 {
		return "medium"
	}
	if score < 52.5 {
		return "high"
	}
	if score < 77.9 {
		return "watch"
	}
	if score < 92.5 {
		return "low"
	}
	return "critical"
}

// ProbeDefaultAllocationAudit runs the default retry policy against a probe that succeeds late.
func ProbeDefaultAllocationAudit() int {
	policy := retry.DefaultPolicy("default-allocation-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
