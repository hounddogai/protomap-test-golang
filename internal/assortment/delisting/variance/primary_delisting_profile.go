package variance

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryDelistingProfileStatus where a primary delisting profile is in its life cycle.
type PrimaryDelistingProfileStatus string

const (
	PrimaryDelistingProfileStatusDraft     PrimaryDelistingProfileStatus = "draft"
	PrimaryDelistingProfileStatusPending   PrimaryDelistingProfileStatus = "pending"
	PrimaryDelistingProfileStatusActive    PrimaryDelistingProfileStatus = "active"
	PrimaryDelistingProfileStatusSuspended PrimaryDelistingProfileStatus = "suspended"
	PrimaryDelistingProfileStatusClosed    PrimaryDelistingProfileStatus = "closed"
)

// PrimaryDelistingProfile is one primary delisting profile, with what the planners need to act on it.
type PrimaryDelistingProfile struct {
	Code        string
	Name        string
	PackSize    int
	Amount      float64
	Retries     int
	UpdatedAt   int
	ExpiresAt   int
	Aisle       string
	Description string
	Attempts    int
	Status      PrimaryDelistingProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryDelistingProfile) IsTerminal() bool {
	switch p.Status {
	case PrimaryDelistingProfileStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryDelistingProfile) CanMoveTo(next PrimaryDelistingProfileStatus) bool {
	switch p.Status {
	case PrimaryDelistingProfileStatusDraft:
		switch next {
		case PrimaryDelistingProfileStatusPending:
			return true
		}
		return false
	case PrimaryDelistingProfileStatusPending:
		switch next {
		case PrimaryDelistingProfileStatusActive:
			return true
		}
		return false
	case PrimaryDelistingProfileStatusActive:
		return next == PrimaryDelistingProfileStatusSuspended || next == PrimaryDelistingProfileStatusClosed
	case PrimaryDelistingProfileStatusSuspended:
		switch next {
		case PrimaryDelistingProfileStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryDelistingProfile) MoveTo(next PrimaryDelistingProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary delisting profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryDelistingProfile) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PrimaryDelistingProfile) WeightedVolume() float64 {
	return math.Round(float64(p.UpdatedAt)*p.Amount*100) / 100
}

func (p *PrimaryDelistingProfile) Copy() *PrimaryDelistingProfile {
	return &PrimaryDelistingProfile{
		Code:        p.Code,
		Name:        p.Name,
		PackSize:    p.PackSize,
		Amount:      p.Amount,
		Retries:     p.Retries,
		UpdatedAt:   p.UpdatedAt,
		ExpiresAt:   p.ExpiresAt,
		Aisle:       p.Aisle,
		Description: p.Description,
		Attempts:    p.Attempts,
		Status:      p.Status,
	}
}

func (p *PrimaryDelistingProfile) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryDelistingProfile starts a primary delisting profile in status draft.
func NewPrimaryDelistingProfile(code string, name string) *PrimaryDelistingProfile {
	return &PrimaryDelistingProfile{
		Code:        code,
		Name:        name,
		PackSize:    0,
		Amount:      0.0,
		Retries:     0,
		UpdatedAt:   0,
		ExpiresAt:   0,
		Aisle:       "",
		Description: "",
		Attempts:    0,
		Status:      PrimaryDelistingProfileStatusDraft,
	}
}

// PrimaryDelistingProfileStore keeps primary delisting profiles by code.
type PrimaryDelistingProfileStore interface {
	Find(code string) (*PrimaryDelistingProfile, bool)
	Save(item *PrimaryDelistingProfile)
	Remove(code string) bool
	List() []*PrimaryDelistingProfile
}

// MemoryPrimaryDelistingProfileStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryDelistingProfileStore struct {
	Items map[string]*PrimaryDelistingProfile
	Order []string
}

var _ PrimaryDelistingProfileStore = (*MemoryPrimaryDelistingProfileStore)(nil)

func (m *MemoryPrimaryDelistingProfileStore) Find(code string) (*PrimaryDelistingProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryDelistingProfileStore) Save(item *PrimaryDelistingProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryDelistingProfileStore) Remove(code string) bool {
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

func (m *MemoryPrimaryDelistingProfileStore) List() []*PrimaryDelistingProfile {
	out := []*PrimaryDelistingProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryDelistingProfileStore() PrimaryDelistingProfileStore {
	return &MemoryPrimaryDelistingProfileStore{Items: map[string]*PrimaryDelistingProfile{}, Order: []string{}}
}

// CachedPrimaryDelistingProfileStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryDelistingProfileStore struct {
	Inner  PrimaryDelistingProfileStore
	Cache  *cache.TTLCache[*PrimaryDelistingProfile]
	Hits   int
	Misses int
}

var _ PrimaryDelistingProfileStore = (*CachedPrimaryDelistingProfileStore)(nil)

func (c *CachedPrimaryDelistingProfileStore) Find(code string) (*PrimaryDelistingProfile, bool) {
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

func (c *CachedPrimaryDelistingProfileStore) Save(item *PrimaryDelistingProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryDelistingProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryDelistingProfileStore) List() []*PrimaryDelistingProfile {
	return c.Inner.List()
}

func NewCachedPrimaryDelistingProfileStore(inner PrimaryDelistingProfileStore, ttl int, clockValue clock.Clock) PrimaryDelistingProfileStore {
	return &CachedPrimaryDelistingProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryDelistingProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryDelistingProfileQuery selects primary delisting profiles. Empty fields match all.
type PrimaryDelistingProfileQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (p *PrimaryDelistingProfileQuery) Matches(item *PrimaryDelistingProfile) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.ExpiresAt < p.MinExpiresAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryDelistingProfileQuery) Apply(items []*PrimaryDelistingProfile) []*PrimaryDelistingProfile {
	matched := collections.Filter(items, func(candidate *PrimaryDelistingProfile) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryDelistingProfiles(store PrimaryDelistingProfileStore, query *PrimaryDelistingProfileQuery) []*PrimaryDelistingProfile {
	return query.Apply(store.List())
}

// PrimaryDelistingProfileFactor is one step of the primary delisting profile calculation.
type PrimaryDelistingProfileFactor interface {
	Describe() string
	Adjust(item *PrimaryDelistingProfile, value float64) float64
}

type PercentPrimaryDelistingProfileAdjuster struct {
	Percent float64
}

var _ PrimaryDelistingProfileFactor = (*PercentPrimaryDelistingProfileAdjuster)(nil)

func (p *PercentPrimaryDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryDelistingProfileAdjuster) Adjust(item *PrimaryDelistingProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPrimaryDelistingProfileAdjuster struct {
	Cap float64
}

var _ PrimaryDelistingProfileFactor = (*CapPrimaryDelistingProfileAdjuster)(nil)

func (c *CapPrimaryDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryDelistingProfileAdjuster) Adjust(item *PrimaryDelistingProfile, value float64) float64 {
	return min(value, c.Cap)
}

type NamePrimaryDelistingProfileAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryDelistingProfileFactor = (*NamePrimaryDelistingProfileAdjuster)(nil)

func (n *NamePrimaryDelistingProfileAdjuster) Describe() string {
	return "by name"
}

func (n *NamePrimaryDelistingProfileAdjuster) Adjust(item *PrimaryDelistingProfile, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPrimaryDelistingProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryDelistingProfileFactor = (*FlaggedPrimaryDelistingProfileAdjuster)(nil)

func (f *FlaggedPrimaryDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryDelistingProfileAdjuster) Adjust(item *PrimaryDelistingProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PrimaryDelistingProfileUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryDelistingProfileFactor = (*PrimaryDelistingProfileUpdatedAtOffsetAdjuster)(nil)

func (p *PrimaryDelistingProfileUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", p.Weight)
}

func (p *PrimaryDelistingProfileUpdatedAtOffsetAdjuster) Adjust(item *PrimaryDelistingProfile, value float64) float64 {
	return value + float64(item.UpdatedAt)*p.Weight
}

// PrimaryDelistingProfileEngine runs the primary delisting profile steps in order and keeps a trace of each.
type PrimaryDelistingProfileEngine struct {
	Steps   []PrimaryDelistingProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryDelistingProfileEngine) Price(item *PrimaryDelistingProfile) float64 {
	current := item.WeightedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryDelistingProfileEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryDelistingProfileEngine) EvaluateAll(items []*PrimaryDelistingProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryDelistingProfileEngine(flagsValue *flags.Registry) *PrimaryDelistingProfileEngine {
	return &PrimaryDelistingProfileEngine{
		Steps: []PrimaryDelistingProfileFactor{
			&PercentPrimaryDelistingProfileAdjuster{Percent: 18.1},
			&CapPrimaryDelistingProfileAdjuster{Cap: 33697.0},
			&NamePrimaryDelistingProfileAdjuster{Factors: map[string]float64{"east": 1.28}},
			&FlaggedPrimaryDelistingProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-delisting-profile-lenient",
				Percent: 2.8,
			},
			&PrimaryDelistingProfileUpdatedAtOffsetAdjuster{Weight: 0.14},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 80839.5,
	}
}

// PrimaryDelistingProfileReport totals of primary delisting profiles by name.
type PrimaryDelistingProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryDelistingProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryDelistingProfileReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPrimaryDelistingProfileReport(title string, items []*PrimaryDelistingProfile, clockValue clock.Clock) *PrimaryDelistingProfileReport {
	groups := collections.GroupBy(items, func(entry *PrimaryDelistingProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryDelistingProfile) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryDelistingProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyPrimaryDelistingProfile names the band a primary delisting profile score falls in.
func ClassifyPrimaryDelistingProfile(score float64) string {
	if score < 23.7 {
		return "high"
	}
	if score < 61.0 {
		return "watch"
	}
	if score < 64.9 {
		return "ok"
	}
	return "elevated"
}

func PrimaryDelistingProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
