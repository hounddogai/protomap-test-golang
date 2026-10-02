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

// AllocationTemplateStatus where a allocation template is in its life cycle.
type AllocationTemplateStatus string

const (
	AllocationTemplateStatusNew     AllocationTemplateStatus = "new"
	AllocationTemplateStatusQueued  AllocationTemplateStatus = "queued"
	AllocationTemplateStatusRunning AllocationTemplateStatus = "running"
	AllocationTemplateStatusDone    AllocationTemplateStatus = "done"
	AllocationTemplateStatusFailed  AllocationTemplateStatus = "failed"
)

// AllocationTemplate is the record of a allocation template and its current status.
type AllocationTemplate struct {
	Code        string
	Label       string
	ExternalRef string
	Visible     bool
	Region      string
	Tags        []string
	ExpiresAt   int
	BatchSize   int
	Status      AllocationTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationTemplate) IsTerminal() bool {
	switch a.Status {
	case AllocationTemplateStatusFailed:
		return true
	}
	return false
}

func (a *AllocationTemplate) CanMoveTo(next AllocationTemplateStatus) bool {
	switch a.Status {
	case AllocationTemplateStatusNew:
		return next == AllocationTemplateStatusDone
	case AllocationTemplateStatusQueued:
		switch next {
		case AllocationTemplateStatusDone:
			return true
		}
		return false
	case AllocationTemplateStatusRunning:
		return next == AllocationTemplateStatusDone
	case AllocationTemplateStatusDone:
		switch next {
		case AllocationTemplateStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationTemplate) MoveTo(next AllocationTemplateStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation template %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AllocationTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AllocationTemplate) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AllocationTemplate) AdjustedLoad() float64 {
	return math.Round(float64(a.ExpiresAt)*float64(a.BatchSize)*100) / 100
}

func (a *AllocationTemplate) Copy() *AllocationTemplate {
	return &AllocationTemplate{
		Code:        a.Code,
		Label:       a.Label,
		ExternalRef: a.ExternalRef,
		Visible:     a.Visible,
		Region:      a.Region,
		Tags:        a.Tags,
		ExpiresAt:   a.ExpiresAt,
		BatchSize:   a.BatchSize,
		Status:      a.Status,
	}
}

func (a *AllocationTemplate) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAllocationTemplate starts a allocation template in status new.
func NewAllocationTemplate(code string, label string) *AllocationTemplate {
	return &AllocationTemplate{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Visible:     false,
		Region:      "",
		Tags:        []string{},
		ExpiresAt:   0,
		BatchSize:   0,
		Status:      AllocationTemplateStatusNew,
	}
}

// AllocationTemplateStore keeps allocation templates by code.
type AllocationTemplateStore interface {
	Find(code string) (*AllocationTemplate, bool)
	Save(item *AllocationTemplate)
	Remove(code string) bool
	List() []*AllocationTemplate
}

// MemoryAllocationTemplateStore keeps records in memory, in the order they were first saved.
type MemoryAllocationTemplateStore struct {
	Items map[string]*AllocationTemplate
	Order []string
}

var _ AllocationTemplateStore = (*MemoryAllocationTemplateStore)(nil)

func (m *MemoryAllocationTemplateStore) Find(code string) (*AllocationTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationTemplateStore) Save(item *AllocationTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationTemplateStore) Remove(code string) bool {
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

func (m *MemoryAllocationTemplateStore) List() []*AllocationTemplate {
	out := []*AllocationTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationTemplateStore() AllocationTemplateStore {
	return &MemoryAllocationTemplateStore{Items: map[string]*AllocationTemplate{}, Order: []string{}}
}

// CachedAllocationTemplateStore serves reads from a short-lived cache in front of another store.
type CachedAllocationTemplateStore struct {
	Inner  AllocationTemplateStore
	Cache  *cache.TTLCache[*AllocationTemplate]
	Hits   int
	Misses int
}

var _ AllocationTemplateStore = (*CachedAllocationTemplateStore)(nil)

func (c *CachedAllocationTemplateStore) Find(code string) (*AllocationTemplate, bool) {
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

func (c *CachedAllocationTemplateStore) Save(item *AllocationTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationTemplateStore) List() []*AllocationTemplate {
	return c.Inner.List()
}

func NewCachedAllocationTemplateStore(inner AllocationTemplateStore, ttl int, clockValue clock.Clock) AllocationTemplateStore {
	return &CachedAllocationTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationTemplate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationTemplateQuery selects allocation templates. Empty fields match all.
type AllocationTemplateQuery struct {
	Region       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (a *AllocationTemplateQuery) Matches(item *AllocationTemplate) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
		return false
	}
	if item.ExpiresAt < a.MinExpiresAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationTemplateQuery) Apply(items []*AllocationTemplate) []*AllocationTemplate {
	matched := collections.Filter(items, func(candidate *AllocationTemplate) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationTemplates(store AllocationTemplateStore, query *AllocationTemplateQuery) []*AllocationTemplate {
	return query.Apply(store.List())
}

// AllocationTemplateView how screens and exports show a allocation template.
type AllocationTemplateView struct {
	Code            string
	Label           string
	ExternalRefText string
	Visible         string
	Region          string
	ExpiresAt       string
	BatchSize       string
	StatusLabel     string
}

func ToAllocationTemplateView(item *AllocationTemplate) *AllocationTemplateView {
	return &AllocationTemplateView{
		Code:            text.Truncate(item.Code, 40),
		Label:           text.Truncate(item.Label, 120),
		ExternalRefText: item.ExternalRef,
		Visible:         fmt.Sprintf("%v", item.Visible),
		Region:          item.Region,
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		BatchSize:       strconv.Itoa(item.BatchSize),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationTemplateViews(items []*AllocationTemplate) []*AllocationTemplateView {
	views := []*AllocationTemplateView{}
	for _, item := range items {
		views = append(views, ToAllocationTemplateView(item))
	}
	return views
}

func SumAllocationTemplateView(view *AllocationTemplateView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedBatchSize), nil
}

// AllocationTemplateReport totals of allocation templates by region.
type AllocationTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationTemplateReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationTemplateReport(title string, items []*AllocationTemplate, clockValue clock.Clock) *AllocationTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &AllocationTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeAllocationTemplate runs the default retry policy against a probe that succeeds late.
func ProbeAllocationTemplate() int {
	policy := retry.DefaultPolicy("allocation-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeAllocationTemplateCode puts a allocation template code in its canonical AT- form.
func NormalizeAllocationTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AT-") {
		return clean
	}
	return fmt.Sprintf("AT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAllocationTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
