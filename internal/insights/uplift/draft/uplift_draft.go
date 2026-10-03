// Package draft holds the uplift draft records of insights's uplift work, and the rules, stores, and
// calculations around them.
package draft

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftDraftStatus where a uplift draft is in its life cycle.
type UpliftDraftStatus string

const (
	UpliftDraftStatusProposed  UpliftDraftStatus = "proposed"
	UpliftDraftStatusApproved  UpliftDraftStatus = "approved"
	UpliftDraftStatusRejected  UpliftDraftStatus = "rejected"
	UpliftDraftStatusWithdrawn UpliftDraftStatus = "withdrawn"
)

// UpliftDraft is the record of a uplift draft and its current status.
type UpliftDraft struct {
	Code            string
	Title           string
	Score           float64
	Quantity        int
	DurationMinutes int
	Priority        int
	Timezone        string
	Budget          float64
	UpdatedAt       int
	Region          string
	ShelfCode       string
	Status          UpliftDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftDraft) IsTerminal() bool {
	switch u.Status {
	case UpliftDraftStatusWithdrawn:
		return true
	}
	return false
}

func (u *UpliftDraft) CanMoveTo(next UpliftDraftStatus) bool {
	switch u.Status {
	case UpliftDraftStatusProposed:
		return next == UpliftDraftStatusApproved || next == UpliftDraftStatusRejected
	case UpliftDraftStatusApproved:
		switch next {
		case UpliftDraftStatusWithdrawn:
			return true
		}
		return false
	case UpliftDraftStatusRejected:
		return next == UpliftDraftStatusWithdrawn
	}
	return false
}

func (u *UpliftDraft) MoveTo(next UpliftDraftStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift draft %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (u *UpliftDraft) Label() string {
	return fmt.Sprintf("%v (%v)", u.Code, u.Title)
}

func (u *UpliftDraft) AdjustedValue() float64 {
	return math.Round((float64(u.Priority)-float64(u.Quantity))*100) / 100
}

func (u *UpliftDraft) Copy() *UpliftDraft {
	return &UpliftDraft{
		Code:            u.Code,
		Title:           u.Title,
		Score:           u.Score,
		Quantity:        u.Quantity,
		DurationMinutes: u.DurationMinutes,
		Priority:        u.Priority,
		Timezone:        u.Timezone,
		Budget:          u.Budget,
		UpdatedAt:       u.UpdatedAt,
		Region:          u.Region,
		ShelfCode:       u.ShelfCode,
		Status:          u.Status,
	}
}

func (u *UpliftDraft) GroupKey() string {
	return text.Normalize(u.Region)
}

// NewUpliftDraft starts a uplift draft in status proposed.
func NewUpliftDraft(code string, title string) *UpliftDraft {
	return &UpliftDraft{
		Code:            code,
		Title:           title,
		Score:           0.0,
		Quantity:        0,
		DurationMinutes: 0,
		Priority:        0,
		Timezone:        "",
		Budget:          0.0,
		UpdatedAt:       0,
		Region:          "",
		ShelfCode:       "",
		Status:          UpliftDraftStatusProposed,
	}
}

// UpliftDraftStore keeps uplift drafts by code.
type UpliftDraftStore interface {
	Find(code string) (*UpliftDraft, bool)
	Save(item *UpliftDraft)
	Remove(code string) bool
	List() []*UpliftDraft
}

// MemoryUpliftDraftStore keeps records in memory, in the order they were first saved.
type MemoryUpliftDraftStore struct {
	Items map[string]*UpliftDraft
	Order []string
}

var _ UpliftDraftStore = (*MemoryUpliftDraftStore)(nil)

func (m *MemoryUpliftDraftStore) Find(code string) (*UpliftDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftDraftStore) Save(item *UpliftDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftDraftStore) Remove(code string) bool {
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

func (m *MemoryUpliftDraftStore) List() []*UpliftDraft {
	out := []*UpliftDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftDraftStore() UpliftDraftStore {
	return &MemoryUpliftDraftStore{Items: map[string]*UpliftDraft{}, Order: []string{}}
}

// CachedUpliftDraftStore serves reads from a short-lived cache in front of another store.
type CachedUpliftDraftStore struct {
	Inner  UpliftDraftStore
	Cache  *cache.TTLCache[*UpliftDraft]
	Hits   int
	Misses int
}

var _ UpliftDraftStore = (*CachedUpliftDraftStore)(nil)

func (c *CachedUpliftDraftStore) Find(code string) (*UpliftDraft, bool) {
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

func (c *CachedUpliftDraftStore) Save(item *UpliftDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftDraftStore) List() []*UpliftDraft {
	return c.Inner.List()
}

func NewCachedUpliftDraftStore(inner UpliftDraftStore, ttl int, clockValue clock.Clock) UpliftDraftStore {
	return &CachedUpliftDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftDraftQuery selects uplift drafts. Empty fields match all.
type UpliftDraftQuery struct {
	Region      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (u *UpliftDraftQuery) Matches(item *UpliftDraft) bool {
	if u.Region != "" && text.Normalize(item.Region) != text.Normalize(u.Region) {
		return false
	}
	if item.Quantity < u.MinQuantity {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftDraftQuery) Apply(items []*UpliftDraft) []*UpliftDraft {
	matched := collections.Filter(items, func(candidate *UpliftDraft) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftDrafts(store UpliftDraftStore, query *UpliftDraftQuery) []*UpliftDraft {
	return query.Apply(store.List())
}

// UpliftDraftModifier is one step of the uplift draft calculation.
type UpliftDraftModifier interface {
	Describe() string
	Adjust(item *UpliftDraft, value float64) float64
}

type PercentUpliftDraftAdjuster struct {
	Percent float64
}

var _ UpliftDraftModifier = (*PercentUpliftDraftAdjuster)(nil)

func (p *PercentUpliftDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftDraftAdjuster) Adjust(item *UpliftDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingUpliftDraftAdjuster struct {
	Step float64
}

var _ UpliftDraftModifier = (*RoundingUpliftDraftAdjuster)(nil)

func (r *RoundingUpliftDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftDraftAdjuster) Adjust(item *UpliftDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedUpliftDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftDraftModifier = (*FlaggedUpliftDraftAdjuster)(nil)

func (f *FlaggedUpliftDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftDraftAdjuster) Adjust(item *UpliftDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapUpliftDraftAdjuster struct {
	Cap float64
}

var _ UpliftDraftModifier = (*CapUpliftDraftAdjuster)(nil)

func (c *CapUpliftDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftDraftAdjuster) Adjust(item *UpliftDraft, value float64) float64 {
	return min(value, c.Cap)
}

type UpliftDraftDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ UpliftDraftModifier = (*UpliftDraftDurationMinutesOffsetAdjuster)(nil)

func (u *UpliftDraftDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", u.Weight)
}

func (u *UpliftDraftDurationMinutesOffsetAdjuster) Adjust(item *UpliftDraft, value float64) float64 {
	return value + float64(item.DurationMinutes)*u.Weight
}

type TieredUpliftDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftDraftModifier = (*TieredUpliftDraftAdjuster)(nil)

func (tuda *TieredUpliftDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuda.Bounds))
}

func (tuda *TieredUpliftDraftAdjuster) Adjust(item *UpliftDraft, value float64) float64 {
	for index := range len(tuda.Bounds) {
		if value <= tuda.Bounds[index] && index < len(tuda.Rates) {
			return value * tuda.Rates[index]
		}
	}
	return value
}

// UpliftDraftEngine runs the uplift draft steps in order and keeps a trace of each.
type UpliftDraftEngine struct {
	Steps   []UpliftDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftDraftEngine) Run(item *UpliftDraft) float64 {
	current := item.AdjustedValue()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftDraftEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftDraftEngine) EvaluateAll(items []*UpliftDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftDraftEngine(flagsValue *flags.Registry) *UpliftDraftEngine {
	return &UpliftDraftEngine{
		Steps: []UpliftDraftModifier{
			&PercentUpliftDraftAdjuster{Percent: 15.5},
			&RoundingUpliftDraftAdjuster{Step: 0.05},
			&FlaggedUpliftDraftAdjuster{Flags: flagsValue, Flag: "uplift-draft-legacy", Percent: -6.0},
			&CapUpliftDraftAdjuster{Cap: 20760.0},
			&UpliftDraftDurationMinutesOffsetAdjuster{Weight: 1.03},
			&TieredUpliftDraftAdjuster{
				Bounds: []float64{3440.0, 7723.0, 7858.0, 9996.0},
				Rates:  []float64{0.97, 0.82, 1.05, 0.94},
			},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 52910.1,
	}
}

// UpliftDraftView how screens and exports show a uplift draft.
type UpliftDraftView struct {
	Code            string
	Title           string
	Score           string
	Quantity        string
	DurationMinutes string
	PriorityText    string
	Timezone        string
	Budget          string
	UpdatedAt       string
	Region          string
	ShelfCode       string
	StatusLabel     string
}

func ToUpliftDraftView(item *UpliftDraft) *UpliftDraftView {
	return &UpliftDraftView{
		Code:            text.Truncate(item.Code, 64),
		Title:           item.Title,
		Score:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		Quantity:        strconv.Itoa(item.Quantity),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		PriorityText:    strconv.Itoa(item.Priority),
		Timezone:        item.Timezone,
		Budget:          strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		Region:          item.Region,
		ShelfCode:       item.ShelfCode,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftDraftViews(items []*UpliftDraft) []*UpliftDraftView {
	views := []*UpliftDraftView{}
	for _, item := range items {
		views = append(views, ToUpliftDraftView(item))
	}
	return views
}

func SumUpliftDraftView(view *UpliftDraftView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedScore + float64(parsedQuantity) + float64(parsedDurationMinutes), nil
}

// ProbeUpliftDraft runs the default retry policy against a probe that succeeds late.
func ProbeUpliftDraft() int {
	policy := retry.DefaultPolicy("uplift-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func UpliftDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func UpliftDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.1
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
