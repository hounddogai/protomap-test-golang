package exception

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachMilestoneStatus where a outreach milestone is in its life cycle.
type OutreachMilestoneStatus string

const (
	OutreachMilestoneStatusNew     OutreachMilestoneStatus = "new"
	OutreachMilestoneStatusQueued  OutreachMilestoneStatus = "queued"
	OutreachMilestoneStatusRunning OutreachMilestoneStatus = "running"
	OutreachMilestoneStatusDone    OutreachMilestoneStatus = "done"
	OutreachMilestoneStatusFailed  OutreachMilestoneStatus = "failed"
)

// OutreachMilestone is the record of a outreach milestone and its current status.
type OutreachMilestone struct {
	Code      string
	Label     string
	Score     float64
	Version   int
	BatchSize int
	UpdatedAt int
	Segment   string
	StoreID   string
	Region    string
	Status    OutreachMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachMilestone) IsTerminal() bool {
	switch o.Status {
	case OutreachMilestoneStatusFailed:
		return true
	}
	return false
}

func (o *OutreachMilestone) CanMoveTo(next OutreachMilestoneStatus) bool {
	switch o.Status {
	case OutreachMilestoneStatusNew:
		return next == OutreachMilestoneStatusRunning || next == OutreachMilestoneStatusFailed
	case OutreachMilestoneStatusQueued:
		return next == OutreachMilestoneStatusRunning
	case OutreachMilestoneStatusRunning:
		return next == OutreachMilestoneStatusDone || next == OutreachMilestoneStatusFailed
	case OutreachMilestoneStatusDone:
		switch next {
		case OutreachMilestoneStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachMilestone) MoveTo(next OutreachMilestoneStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach milestone %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	o.Version += 1
	return nil
}

func (o *OutreachMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "outreach milestone", o.Code)
}

func (o *OutreachMilestone) EffectiveValue() float64 {
	return math.Round((o.Score+float64(o.UpdatedAt))*100) / 100
}

func (o *OutreachMilestone) Copy() *OutreachMilestone {
	return &OutreachMilestone{
		Code:      o.Code,
		Label:     o.Label,
		Score:     o.Score,
		Version:   o.Version,
		BatchSize: o.BatchSize,
		UpdatedAt: o.UpdatedAt,
		Segment:   o.Segment,
		StoreID:   o.StoreID,
		Region:    o.Region,
		Status:    o.Status,
	}
}

func (o *OutreachMilestone) GroupKey() string {
	return text.Normalize(o.Segment)
}

// NewOutreachMilestone starts a outreach milestone in status new.
func NewOutreachMilestone(code string, label string) *OutreachMilestone {
	return &OutreachMilestone{
		Code:      code,
		Label:     label,
		Score:     0.0,
		Version:   0,
		BatchSize: 0,
		UpdatedAt: 0,
		Segment:   "",
		StoreID:   "",
		Region:    "",
		Status:    OutreachMilestoneStatusNew,
	}
}

// OutreachMilestoneStore keeps outreach milestones by code.
type OutreachMilestoneStore interface {
	Find(code string) (*OutreachMilestone, bool)
	Save(item *OutreachMilestone)
	Remove(code string) bool
	List() []*OutreachMilestone
}

// MemoryOutreachMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryOutreachMilestoneStore struct {
	Items map[string]*OutreachMilestone
	Order []string
}

var _ OutreachMilestoneStore = (*MemoryOutreachMilestoneStore)(nil)

func (m *MemoryOutreachMilestoneStore) Find(code string) (*OutreachMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachMilestoneStore) Save(item *OutreachMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachMilestoneStore) Remove(code string) bool {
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

func (m *MemoryOutreachMilestoneStore) List() []*OutreachMilestone {
	out := []*OutreachMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachMilestoneStore() OutreachMilestoneStore {
	return &MemoryOutreachMilestoneStore{Items: map[string]*OutreachMilestone{}, Order: []string{}}
}

// CachedOutreachMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedOutreachMilestoneStore struct {
	Inner  OutreachMilestoneStore
	Cache  *cache.TTLCache[*OutreachMilestone]
	Hits   int
	Misses int
}

var _ OutreachMilestoneStore = (*CachedOutreachMilestoneStore)(nil)

func (c *CachedOutreachMilestoneStore) Find(code string) (*OutreachMilestone, bool) {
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

func (c *CachedOutreachMilestoneStore) Save(item *OutreachMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachMilestoneStore) List() []*OutreachMilestone {
	return c.Inner.List()
}

func NewCachedOutreachMilestoneStore(inner OutreachMilestoneStore, ttl int, clockValue clock.Clock) OutreachMilestoneStore {
	return &CachedOutreachMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachMilestoneQuery selects outreach milestones. Empty fields match all.
type OutreachMilestoneQuery struct {
	Segment  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (o *OutreachMilestoneQuery) Matches(item *OutreachMilestone) bool {
	if o.Segment != "" && text.Normalize(item.Segment) != text.Normalize(o.Segment) {
		return false
	}
	if item.Score < o.MinScore {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachMilestoneQuery) Apply(items []*OutreachMilestone) []*OutreachMilestone {
	matched := collections.Filter(items, func(candidate *OutreachMilestone) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachMilestones(store OutreachMilestoneStore, query *OutreachMilestoneQuery) []*OutreachMilestone {
	return query.Apply(store.List())
}

// OutreachMilestoneReport totals of outreach milestones by segment.
type OutreachMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachMilestoneReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachMilestoneReport(title string, items []*OutreachMilestone, clockValue clock.Clock) *OutreachMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &OutreachMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeOutreachMilestone runs the default retry policy against a probe that succeeds late.
func ProbeOutreachMilestone() int {
	policy := retry.DefaultPolicy("outreach-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func OutreachMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
