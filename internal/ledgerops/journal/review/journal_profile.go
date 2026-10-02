package review

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalProfileStatus where a journal profile is in its life cycle.
type JournalProfileStatus string

const (
	JournalProfileStatusOpen     JournalProfileStatus = "open"
	JournalProfileStatusInReview JournalProfileStatus = "in_review"
	JournalProfileStatusResolved JournalProfileStatus = "resolved"
	JournalProfileStatusReopened JournalProfileStatus = "reopened"
	JournalProfileStatusArchived JournalProfileStatus = "archived"
)

// JournalProfile is one journal profile, with what the planners need to act on it.
type JournalProfile struct {
	Code         string
	Name         string
	WindowDays   int
	Checksum     string
	Phone        string
	ReorderPoint int
	Status       JournalProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalProfile) IsTerminal() bool {
	switch j.Status {
	case JournalProfileStatusArchived:
		return true
	}
	return false
}

func (j *JournalProfile) CanMoveTo(next JournalProfileStatus) bool {
	switch j.Status {
	case JournalProfileStatusOpen:
		return next == JournalProfileStatusArchived
	case JournalProfileStatusInReview:
		switch next {
		case JournalProfileStatusResolved:
			return true
		}
		return false
	case JournalProfileStatusResolved:
		return next == JournalProfileStatusReopened
	case JournalProfileStatusReopened:
		return next == JournalProfileStatusArchived
	}
	return false
}

func (j *JournalProfile) MoveTo(next JournalProfileStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal profile %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalProfile) Label() string {
	return fmt.Sprintf("%v %v", "journal profile", j.Code)
}

func (j *JournalProfile) AdjustedVolume() float64 {
	return math.Round((float64(j.WindowDays)+float64(j.ReorderPoint))*100) / 100
}

func (j *JournalProfile) Copy() *JournalProfile {
	return &JournalProfile{
		Code:         j.Code,
		Name:         j.Name,
		WindowDays:   j.WindowDays,
		Checksum:     j.Checksum,
		Phone:        j.Phone,
		ReorderPoint: j.ReorderPoint,
		Status:       j.Status,
	}
}

func (j *JournalProfile) GroupKey() string {
	return text.Normalize(j.Name)
}

// NewJournalProfile starts a journal profile in status open.
func NewJournalProfile(code string, name string) *JournalProfile {
	return &JournalProfile{
		Code:         code,
		Name:         name,
		WindowDays:   0,
		Checksum:     "",
		Phone:        "",
		ReorderPoint: 0,
		Status:       JournalProfileStatusOpen,
	}
}

// JournalProfileStore keeps journal profiles by code.
type JournalProfileStore interface {
	Find(code string) (*JournalProfile, bool)
	Save(item *JournalProfile)
	Remove(code string) bool
	List() []*JournalProfile
}

// MemoryJournalProfileStore keeps records in memory, in the order they were first saved.
type MemoryJournalProfileStore struct {
	Items map[string]*JournalProfile
	Order []string
}

var _ JournalProfileStore = (*MemoryJournalProfileStore)(nil)

func (m *MemoryJournalProfileStore) Find(code string) (*JournalProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalProfileStore) Save(item *JournalProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalProfileStore) Remove(code string) bool {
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

func (m *MemoryJournalProfileStore) List() []*JournalProfile {
	out := []*JournalProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalProfileStore() JournalProfileStore {
	return &MemoryJournalProfileStore{Items: map[string]*JournalProfile{}, Order: []string{}}
}

// CachedJournalProfileStore serves reads from a short-lived cache in front of another store.
type CachedJournalProfileStore struct {
	Inner  JournalProfileStore
	Cache  *cache.TTLCache[*JournalProfile]
	Hits   int
	Misses int
}

var _ JournalProfileStore = (*CachedJournalProfileStore)(nil)

func (c *CachedJournalProfileStore) Find(code string) (*JournalProfile, bool) {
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

func (c *CachedJournalProfileStore) Save(item *JournalProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalProfileStore) List() []*JournalProfile {
	return c.Inner.List()
}

func NewCachedJournalProfileStore(inner JournalProfileStore, ttl int, clockValue clock.Clock) JournalProfileStore {
	return &CachedJournalProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalProfile](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalProfileQuery selects journal profiles. Empty fields match all.
type JournalProfileQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (j *JournalProfileQuery) Matches(item *JournalProfile) bool {
	if j.Name != "" && text.Normalize(item.Name) != text.Normalize(j.Name) {
		return false
	}
	if item.WindowDays < j.MinWindowDays {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalProfileQuery) Apply(items []*JournalProfile) []*JournalProfile {
	matched := collections.Filter(items, func(candidate *JournalProfile) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalProfiles(store JournalProfileStore, query *JournalProfileQuery) []*JournalProfile {
	return query.Apply(store.List())
}

// JournalProfileStep is one step of the journal profile calculation.
type JournalProfileStep interface {
	Describe() string
	Adjust(item *JournalProfile, value float64) float64
}

type CapJournalProfileAdjuster struct {
	Cap float64
}

var _ JournalProfileStep = (*CapJournalProfileAdjuster)(nil)

func (c *CapJournalProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalProfileAdjuster) Adjust(item *JournalProfile, value float64) float64 {
	return min(value, c.Cap)
}

type TieredJournalProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalProfileStep = (*TieredJournalProfileAdjuster)(nil)

func (tjpa *TieredJournalProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjpa.Bounds))
}

func (tjpa *TieredJournalProfileAdjuster) Adjust(item *JournalProfile, value float64) float64 {
	for index := range len(tjpa.Bounds) {
		if value <= tjpa.Bounds[index] && index < len(tjpa.Rates) {
			return value * tjpa.Rates[index]
		}
	}
	return value
}

type NameJournalProfileAdjuster struct {
	Factors map[string]float64
}

var _ JournalProfileStep = (*NameJournalProfileAdjuster)(nil)

func (n *NameJournalProfileAdjuster) Describe() string {
	return "by name"
}

func (n *NameJournalProfileAdjuster) Adjust(item *JournalProfile, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentJournalProfileAdjuster struct {
	Percent float64
}

var _ JournalProfileStep = (*PercentJournalProfileAdjuster)(nil)

func (p *PercentJournalProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalProfileAdjuster) Adjust(item *JournalProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// JournalProfileEngine runs the journal profile steps in order and keeps a trace of each.
type JournalProfileEngine struct {
	Steps   []JournalProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalProfileEngine) Evaluate(item *JournalProfile) float64 {
	current := item.AdjustedVolume()
	j.Trace = []string{}
	for index := range len(j.Steps) {
		step := j.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			j.Trace = append(j.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < j.Floor {
		return j.Floor
	}
	if current > j.Ceiling {
		return j.Ceiling
	}
	return current
}

func (j *JournalProfileEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalProfileEngine) EvaluateAll(items []*JournalProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Evaluate(item)
	}
	return results
}

func DefaultJournalProfileEngine() *JournalProfileEngine {
	return &JournalProfileEngine{
		Steps: []JournalProfileStep{
			&CapJournalProfileAdjuster{Cap: 38191.0},
			&TieredJournalProfileAdjuster{
				Bounds: []float64{124.0, 3675.0, 7127.0},
				Rates:  []float64{1.14, 0.91, 1.12},
			},
			&NameJournalProfileAdjuster{Factors: map[string]float64{"north": 0.78, "online": 1.27}},
			&PercentJournalProfileAdjuster{Percent: 11.3},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 31338.7,
	}
}

// JournalProfileBudgetFit counts how many amounts fit in a budget of 31385.0, in order.
func JournalProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31385.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeJournalProfileCode puts a journal profile code in its canonical JP- form.
func NormalizeJournalProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JP-") {
		return clean
	}
	return fmt.Sprintf("JP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeJournalProfile runs the default retry policy against a probe that succeeds late.
func ProbeJournalProfile() int {
	policy := retry.DefaultPolicy("journal-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func JournalProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
