package agreement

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

// FunnelSnapshotStatus where a funnel snapshot is in its life cycle.
type FunnelSnapshotStatus string

const (
	FunnelSnapshotStatusRequested FunnelSnapshotStatus = "requested"
	FunnelSnapshotStatusGranted   FunnelSnapshotStatus = "granted"
	FunnelSnapshotStatusRevoked   FunnelSnapshotStatus = "revoked"
	FunnelSnapshotStatusExpired   FunnelSnapshotStatus = "expired"
)

// FunnelSnapshot is a funnel snapshot as the funnel team keeps it.
type FunnelSnapshot struct {
	Code         string
	Name         string
	Capacity     int
	Pinned       bool
	Channel      string
	Region       string
	DiscountRate float64
	Segment      string
	Cost         float64
	Minimum      float64
	VendorID     string
	Status       FunnelSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelSnapshot) IsTerminal() bool {
	switch f.Status {
	case FunnelSnapshotStatusExpired:
		return true
	}
	return false
}

func (f *FunnelSnapshot) CanMoveTo(next FunnelSnapshotStatus) bool {
	switch f.Status {
	case FunnelSnapshotStatusRequested:
		switch next {
		case FunnelSnapshotStatusRevoked, FunnelSnapshotStatusExpired:
			return true
		}
		return false
	case FunnelSnapshotStatusGranted:
		switch next {
		case FunnelSnapshotStatusExpired:
			return true
		}
		return false
	case FunnelSnapshotStatusRevoked:
		return next == FunnelSnapshotStatusExpired
	}
	return false
}

func (f *FunnelSnapshot) MoveTo(next FunnelSnapshotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel snapshot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelSnapshot) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FunnelSnapshot) EffectiveLoad() float64 {
	return math.Round((f.DiscountRate+f.Minimum)*100) / 100
}

func (f *FunnelSnapshot) Copy() *FunnelSnapshot {
	return &FunnelSnapshot{
		Code:         f.Code,
		Name:         f.Name,
		Capacity:     f.Capacity,
		Pinned:       f.Pinned,
		Channel:      f.Channel,
		Region:       f.Region,
		DiscountRate: f.DiscountRate,
		Segment:      f.Segment,
		Cost:         f.Cost,
		Minimum:      f.Minimum,
		VendorID:     f.VendorID,
		Status:       f.Status,
	}
}

func (f *FunnelSnapshot) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFunnelSnapshot starts a funnel snapshot in status requested.
func NewFunnelSnapshot(code string, name string) *FunnelSnapshot {
	return &FunnelSnapshot{
		Code:         code,
		Name:         name,
		Capacity:     0,
		Pinned:       false,
		Channel:      "",
		Region:       "",
		DiscountRate: 0.0,
		Segment:      "",
		Cost:         0.0,
		Minimum:      0.0,
		VendorID:     "",
		Status:       FunnelSnapshotStatusRequested,
	}
}

// FunnelSnapshotRule is a rule a funnel snapshot must pass. Check returns its problems, or none.
type FunnelSnapshotRule interface {
	Check(item *FunnelSnapshot) []string
}

type FunnelSnapshotCodePrefixRule struct {
	Prefix string
}

var _ FunnelSnapshotRule = (*FunnelSnapshotCodePrefixRule)(nil)

func (f *FunnelSnapshotCodePrefixRule) Check(item *FunnelSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelSnapshotRequiredNameRule struct {
	Message string
}

var _ FunnelSnapshotRule = (*FunnelSnapshotRequiredNameRule)(nil)

func (f *FunnelSnapshotRequiredNameRule) Check(item *FunnelSnapshot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelSnapshotPinnedGuardRule struct {
	Limit int
}

var _ FunnelSnapshotRule = (*FunnelSnapshotPinnedGuardRule)(nil)

func (f *FunnelSnapshotPinnedGuardRule) Check(item *FunnelSnapshot) []string {
	if item.Pinned && item.Capacity > f.Limit {
		return []string{fmt.Sprintf("capacity %v exceeds %v while pinned", item.Capacity, f.Limit)}
	}
	return []string{}
}

type FunnelSnapshotRequiredChannelRule struct {
	Message string
}

var _ FunnelSnapshotRule = (*FunnelSnapshotRequiredChannelRule)(nil)

func (f *FunnelSnapshotRequiredChannelRule) Check(item *FunnelSnapshot) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelSnapshotRegionLengthRule struct {
	MaxLength int
}

var _ FunnelSnapshotRule = (*FunnelSnapshotRegionLengthRule)(nil)

func (f *FunnelSnapshotRegionLengthRule) Check(item *FunnelSnapshot) []string {
	size := len(item.Region)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FunnelSnapshotValidator runs every rule of a funnel snapshot.
type FunnelSnapshotValidator struct {
	Rules []FunnelSnapshotRule
}

func (f *FunnelSnapshotValidator) Validate(item *FunnelSnapshot) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelSnapshotValidator) RequireValid(item *FunnelSnapshot) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelSnapshotValidator) ValidateAll(items []*FunnelSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelSnapshotValidator() *FunnelSnapshotValidator {
	return &FunnelSnapshotValidator{
		Rules: []FunnelSnapshotRule{
			&FunnelSnapshotCodePrefixRule{Prefix: "OPS"},
			&FunnelSnapshotRequiredNameRule{Message: "funnel snapshot needs this field"},
			&FunnelSnapshotPinnedGuardRule{Limit: 32},
			&FunnelSnapshotRequiredChannelRule{Message: "funnel snapshot needs this field"},
			&FunnelSnapshotRegionLengthRule{MaxLength: 86400},
		},
	}
}

// FunnelSnapshotStore keeps funnel snapshots by code.
type FunnelSnapshotStore interface {
	Find(code string) (*FunnelSnapshot, bool)
	Save(item *FunnelSnapshot)
	Remove(code string) bool
	List() []*FunnelSnapshot
}

// MemoryFunnelSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryFunnelSnapshotStore struct {
	Items map[string]*FunnelSnapshot
	Order []string
}

var _ FunnelSnapshotStore = (*MemoryFunnelSnapshotStore)(nil)

func (m *MemoryFunnelSnapshotStore) Find(code string) (*FunnelSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelSnapshotStore) Save(item *FunnelSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelSnapshotStore) Remove(code string) bool {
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

func (m *MemoryFunnelSnapshotStore) List() []*FunnelSnapshot {
	out := []*FunnelSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelSnapshotStore() FunnelSnapshotStore {
	return &MemoryFunnelSnapshotStore{Items: map[string]*FunnelSnapshot{}, Order: []string{}}
}

// CachedFunnelSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedFunnelSnapshotStore struct {
	Inner  FunnelSnapshotStore
	Cache  *cache.TTLCache[*FunnelSnapshot]
	Hits   int
	Misses int
}

var _ FunnelSnapshotStore = (*CachedFunnelSnapshotStore)(nil)

func (c *CachedFunnelSnapshotStore) Find(code string) (*FunnelSnapshot, bool) {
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

func (c *CachedFunnelSnapshotStore) Save(item *FunnelSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelSnapshotStore) List() []*FunnelSnapshot {
	return c.Inner.List()
}

func NewCachedFunnelSnapshotStore(inner FunnelSnapshotStore, ttl int, clockValue clock.Clock) FunnelSnapshotStore {
	return &CachedFunnelSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelSnapshot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelSnapshotQuery selects funnel snapshots. Empty fields match all.
type FunnelSnapshotQuery struct {
	Channel         string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *FunnelSnapshotQuery) Matches(item *FunnelSnapshot) bool {
	if f.Channel != "" && text.Normalize(item.Channel) != text.Normalize(f.Channel) {
		return false
	}
	if item.DiscountRate < f.MinDiscountRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelSnapshotQuery) Apply(items []*FunnelSnapshot) []*FunnelSnapshot {
	matched := collections.Filter(items, func(candidate *FunnelSnapshot) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelSnapshots(store FunnelSnapshotStore, query *FunnelSnapshotQuery) []*FunnelSnapshot {
	return query.Apply(store.List())
}

// FunnelSnapshotReport totals of funnel snapshots by channel.
type FunnelSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelSnapshotReport) Render() string {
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

func BuildFunnelSnapshotReport(title string, items []*FunnelSnapshot, clockValue clock.Clock) *FunnelSnapshotReport {
	groups := collections.GroupBy(items, func(entry *FunnelSnapshot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FunnelSnapshot) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FunnelSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeFunnelSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFunnelSnapshotCode puts a funnel snapshot code in its canonical FS- form.
func NormalizeFunnelSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}
