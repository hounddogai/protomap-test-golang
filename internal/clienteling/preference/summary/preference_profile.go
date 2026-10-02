package summary

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceProfileStatus where a preference profile is in its life cycle.
type PreferenceProfileStatus string

const (
	PreferenceProfileStatusProposed  PreferenceProfileStatus = "proposed"
	PreferenceProfileStatusApproved  PreferenceProfileStatus = "approved"
	PreferenceProfileStatusRejected  PreferenceProfileStatus = "rejected"
	PreferenceProfileStatusWithdrawn PreferenceProfileStatus = "withdrawn"
)

// PreferenceProfile is a preference profile. Its code is unique within a tenant.
type PreferenceProfile struct {
	Code      string
	Label     string
	VendorID  string
	Attempts  int
	ShelfCode string
	Segment   string
	Phone     string
	Minimum   float64
	UnitPrice float64
	Archived  bool
	GraceDays int
	Status    PreferenceProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceProfile) IsTerminal() bool {
	switch p.Status {
	case PreferenceProfileStatusWithdrawn:
		return true
	}
	return false
}

func (p *PreferenceProfile) CanMoveTo(next PreferenceProfileStatus) bool {
	switch p.Status {
	case PreferenceProfileStatusProposed:
		return next == PreferenceProfileStatusApproved || next == PreferenceProfileStatusWithdrawn
	case PreferenceProfileStatusApproved:
		switch next {
		case PreferenceProfileStatusWithdrawn:
			return true
		}
		return false
	case PreferenceProfileStatusRejected:
		return next == PreferenceProfileStatusWithdrawn
	}
	return false
}

func (p *PreferenceProfile) MoveTo(next PreferenceProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceProfile) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PreferenceProfile) WeightedTotal() float64 {
	return math.Round((float64(p.Attempts)-p.UnitPrice)*100) / 100
}

func (p *PreferenceProfile) Copy() *PreferenceProfile {
	return &PreferenceProfile{
		Code:      p.Code,
		Label:     p.Label,
		VendorID:  p.VendorID,
		Attempts:  p.Attempts,
		ShelfCode: p.ShelfCode,
		Segment:   p.Segment,
		Phone:     p.Phone,
		Minimum:   p.Minimum,
		UnitPrice: p.UnitPrice,
		Archived:  p.Archived,
		GraceDays: p.GraceDays,
		Status:    p.Status,
	}
}

func (p *PreferenceProfile) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPreferenceProfile starts a preference profile in status proposed.
func NewPreferenceProfile(code string, label string) *PreferenceProfile {
	return &PreferenceProfile{
		Code:      code,
		Label:     label,
		VendorID:  "",
		Attempts:  0,
		ShelfCode: "",
		Segment:   "",
		Phone:     "",
		Minimum:   0.0,
		UnitPrice: 0.0,
		Archived:  false,
		GraceDays: 0,
		Status:    PreferenceProfileStatusProposed,
	}
}

// PreferenceProfileStore keeps preference profiles by code.
type PreferenceProfileStore interface {
	Find(code string) (*PreferenceProfile, bool)
	Save(item *PreferenceProfile)
	Remove(code string) bool
	List() []*PreferenceProfile
}

// MemoryPreferenceProfileStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceProfileStore struct {
	Items map[string]*PreferenceProfile
	Order []string
}

var _ PreferenceProfileStore = (*MemoryPreferenceProfileStore)(nil)

func (m *MemoryPreferenceProfileStore) Find(code string) (*PreferenceProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceProfileStore) Save(item *PreferenceProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceProfileStore) Remove(code string) bool {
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

func (m *MemoryPreferenceProfileStore) List() []*PreferenceProfile {
	out := []*PreferenceProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceProfileStore() PreferenceProfileStore {
	return &MemoryPreferenceProfileStore{Items: map[string]*PreferenceProfile{}, Order: []string{}}
}

// CachedPreferenceProfileStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceProfileStore struct {
	Inner  PreferenceProfileStore
	Cache  *cache.TTLCache[*PreferenceProfile]
	Hits   int
	Misses int
}

var _ PreferenceProfileStore = (*CachedPreferenceProfileStore)(nil)

func (c *CachedPreferenceProfileStore) Find(code string) (*PreferenceProfile, bool) {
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

func (c *CachedPreferenceProfileStore) Save(item *PreferenceProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceProfileStore) List() []*PreferenceProfile {
	return c.Inner.List()
}

func NewCachedPreferenceProfileStore(inner PreferenceProfileStore, ttl int, clockValue clock.Clock) PreferenceProfileStore {
	return &CachedPreferenceProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceProfile](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceProfileQuery selects preference profiles. Empty fields match all.
type PreferenceProfileQuery struct {
	Segment      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PreferenceProfileQuery) Matches(item *PreferenceProfile) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceProfileQuery) Apply(items []*PreferenceProfile) []*PreferenceProfile {
	matched := collections.Filter(items, func(candidate *PreferenceProfile) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceProfiles(store PreferenceProfileStore, query *PreferenceProfileQuery) []*PreferenceProfile {
	return query.Apply(store.List())
}

// PreferenceProfileReport totals of preference profiles by segment.
type PreferenceProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceProfileReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPreferenceProfileReport(title string, items []*PreferenceProfile, clockValue clock.Clock) *PreferenceProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &PreferenceProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePreferenceProfile runs the default retry policy against a probe that succeeds late.
func ProbePreferenceProfile() int {
	policy := retry.DefaultPolicy("preference-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPreferenceProfile names the band a preference profile score falls in.
func ClassifyPreferenceProfile(score float64) string {
	if score < 1.1 {
		return "critical"
	}
	if score < 45.7 {
		return "minimal"
	}
	return "ok"
}

func PreferenceProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
