package schedule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityProfileStatus where a elasticity profile is in its life cycle.
type ElasticityProfileStatus string

const (
	ElasticityProfileStatusRequested ElasticityProfileStatus = "requested"
	ElasticityProfileStatusGranted   ElasticityProfileStatus = "granted"
	ElasticityProfileStatusRevoked   ElasticityProfileStatus = "revoked"
	ElasticityProfileStatusExpired   ElasticityProfileStatus = "expired"
)

// ElasticityProfile is a elasticity profile. Its code is unique within a tenant.
type ElasticityProfile struct {
	Code       string
	Label      string
	WindowDays int
	Currency   string
	GraceDays  int
	Reviewer   string
	Summary    string
	Pinned     bool
	PackSize   int
	Phone      string
	Status     ElasticityProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityProfile) IsTerminal() bool {
	switch e.Status {
	case ElasticityProfileStatusExpired:
		return true
	}
	return false
}

func (e *ElasticityProfile) CanMoveTo(next ElasticityProfileStatus) bool {
	switch e.Status {
	case ElasticityProfileStatusRequested:
		switch next {
		case ElasticityProfileStatusGranted, ElasticityProfileStatusRevoked:
			return true
		}
		return false
	case ElasticityProfileStatusGranted:
		switch next {
		case ElasticityProfileStatusRevoked, ElasticityProfileStatusExpired:
			return true
		}
		return false
	case ElasticityProfileStatusRevoked:
		return next == ElasticityProfileStatusExpired
	}
	return false
}

func (e *ElasticityProfile) MoveTo(next ElasticityProfileStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity profile %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityProfile) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Label)
}

func (e *ElasticityProfile) NetExposure() float64 {
	return math.Round((float64(e.PackSize)-float64(e.WindowDays))*100) / 100
}

func (e *ElasticityProfile) Copy() *ElasticityProfile {
	return &ElasticityProfile{
		Code:       e.Code,
		Label:      e.Label,
		WindowDays: e.WindowDays,
		Currency:   e.Currency,
		GraceDays:  e.GraceDays,
		Reviewer:   e.Reviewer,
		Summary:    e.Summary,
		Pinned:     e.Pinned,
		PackSize:   e.PackSize,
		Phone:      e.Phone,
		Status:     e.Status,
	}
}

func (e *ElasticityProfile) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewElasticityProfile starts a elasticity profile in status requested.
func NewElasticityProfile(code string, label string) *ElasticityProfile {
	return &ElasticityProfile{
		Code:       code,
		Label:      label,
		WindowDays: 0,
		Currency:   "",
		GraceDays:  0,
		Reviewer:   "",
		Summary:    "",
		Pinned:     false,
		PackSize:   0,
		Phone:      "",
		Status:     ElasticityProfileStatusRequested,
	}
}

// ElasticityProfileStore keeps elasticity profiles by code.
type ElasticityProfileStore interface {
	Find(code string) (*ElasticityProfile, bool)
	Save(item *ElasticityProfile)
	Remove(code string) bool
	List() []*ElasticityProfile
}

// MemoryElasticityProfileStore keeps records in memory, in the order they were first saved.
type MemoryElasticityProfileStore struct {
	Items map[string]*ElasticityProfile
	Order []string
}

var _ ElasticityProfileStore = (*MemoryElasticityProfileStore)(nil)

func (m *MemoryElasticityProfileStore) Find(code string) (*ElasticityProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityProfileStore) Save(item *ElasticityProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityProfileStore) Remove(code string) bool {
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

func (m *MemoryElasticityProfileStore) List() []*ElasticityProfile {
	out := []*ElasticityProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityProfileStore() ElasticityProfileStore {
	return &MemoryElasticityProfileStore{Items: map[string]*ElasticityProfile{}, Order: []string{}}
}

// CachedElasticityProfileStore serves reads from a short-lived cache in front of another store.
type CachedElasticityProfileStore struct {
	Inner  ElasticityProfileStore
	Cache  *cache.TTLCache[*ElasticityProfile]
	Hits   int
	Misses int
}

var _ ElasticityProfileStore = (*CachedElasticityProfileStore)(nil)

func (c *CachedElasticityProfileStore) Find(code string) (*ElasticityProfile, bool) {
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

func (c *CachedElasticityProfileStore) Save(item *ElasticityProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityProfileStore) List() []*ElasticityProfile {
	return c.Inner.List()
}

func NewCachedElasticityProfileStore(inner ElasticityProfileStore, ttl int, clockValue clock.Clock) ElasticityProfileStore {
	return &CachedElasticityProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityProfileQuery selects elasticity profiles. Empty fields match all.
type ElasticityProfileQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (e *ElasticityProfileQuery) Matches(item *ElasticityProfile) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.GraceDays < e.MinGraceDays {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityProfileQuery) Apply(items []*ElasticityProfile) []*ElasticityProfile {
	matched := collections.Filter(items, func(candidate *ElasticityProfile) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityProfiles(store ElasticityProfileStore, query *ElasticityProfileQuery) []*ElasticityProfile {
	return query.Apply(store.List())
}

// ElasticityProfileStep is one step of the elasticity profile calculation.
type ElasticityProfileStep interface {
	Describe() string
	Adjust(item *ElasticityProfile, value float64) float64
}

type CapElasticityProfileAdjuster struct {
	Cap float64
}

var _ ElasticityProfileStep = (*CapElasticityProfileAdjuster)(nil)

func (c *CapElasticityProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityProfileAdjuster) Adjust(item *ElasticityProfile, value float64) float64 {
	return min(value, c.Cap)
}

type TieredElasticityProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityProfileStep = (*TieredElasticityProfileAdjuster)(nil)

func (tepa *TieredElasticityProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tepa.Bounds))
}

func (tepa *TieredElasticityProfileAdjuster) Adjust(item *ElasticityProfile, value float64) float64 {
	for index := range len(tepa.Bounds) {
		if value <= tepa.Bounds[index] && index < len(tepa.Rates) {
			return value * tepa.Rates[index]
		}
	}
	return value
}

type RoundingElasticityProfileAdjuster struct {
	Step float64
}

var _ ElasticityProfileStep = (*RoundingElasticityProfileAdjuster)(nil)

func (r *RoundingElasticityProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityProfileAdjuster) Adjust(item *ElasticityProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ElasticityProfileEngine runs the elasticity profile steps in order and keeps a trace of each.
type ElasticityProfileEngine struct {
	Steps   []ElasticityProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityProfileEngine) Price(item *ElasticityProfile) float64 {
	current := item.NetExposure()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityProfileEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityProfileEngine) EvaluateAll(items []*ElasticityProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultElasticityProfileEngine() *ElasticityProfileEngine {
	return &ElasticityProfileEngine{
		Steps: []ElasticityProfileStep{
			&CapElasticityProfileAdjuster{Cap: 2405.0},
			&TieredElasticityProfileAdjuster{Bounds: []float64{3763.0, 7163.0}, Rates: []float64{0.9, 1.09}},
			&RoundingElasticityProfileAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 90042.3,
	}
}

// ElasticityProfileView how screens and exports show a elasticity profile.
type ElasticityProfileView struct {
	Code           string
	LabelText      string
	WindowDaysText string
	Currency       string
	GraceDaysText  string
	Reviewer       string
	Summary        string
	PinnedText     string
	PackSizeText   string
	Phone          string
	StatusLabel    string
}

func ToElasticityProfileView(item *ElasticityProfile) *ElasticityProfileView {
	return &ElasticityProfileView{
		Code:           item.Code,
		LabelText:      item.Label,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Currency:       text.Truncate(item.Currency, 64),
		GraceDaysText:  strconv.Itoa(item.GraceDays),
		Reviewer:       item.Reviewer,
		Summary:        text.Truncate(item.Summary, 120),
		PinnedText:     fmt.Sprintf("%v", item.Pinned),
		PackSizeText:   strconv.Itoa(item.PackSize),
		Phone:          text.Truncate(item.Phone, 80),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityProfileViews(items []*ElasticityProfile) []*ElasticityProfileView {
	views := []*ElasticityProfileView{}
	for _, item := range items {
		views = append(views, ToElasticityProfileView(item))
	}
	return views
}

func SumElasticityProfileView(view *ElasticityProfileView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedGraceDays) + float64(parsedPackSize), nil
}

// NormalizeElasticityProfileCode puts a elasticity profile code in its canonical EP- form.
func NormalizeElasticityProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EP-") {
		return clean
	}
	return fmt.Sprintf("EP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeElasticityProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ElasticityProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ElasticityProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
