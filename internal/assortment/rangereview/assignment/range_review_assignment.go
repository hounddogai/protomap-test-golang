// Package assignment holds the range review assignment records of assortment's range review work, and the
// rules, stores, and calculations around them.
package assignment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewAssignmentStatus where a range review assignment is in its life cycle.
type RangeReviewAssignmentStatus string

const (
	RangeReviewAssignmentStatusProposed  RangeReviewAssignmentStatus = "proposed"
	RangeReviewAssignmentStatusApproved  RangeReviewAssignmentStatus = "approved"
	RangeReviewAssignmentStatusRejected  RangeReviewAssignmentStatus = "rejected"
	RangeReviewAssignmentStatusWithdrawn RangeReviewAssignmentStatus = "withdrawn"
)

// RangeReviewAssignment is a range review assignment as the range review team keeps it.
type RangeReviewAssignment struct {
	Code      string
	Label     string
	ListPrice float64
	Tags      []string
	GraceDays int
	UpdatedAt int
	Country   string
	Status    RangeReviewAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewAssignment) IsTerminal() bool {
	switch r.Status {
	case RangeReviewAssignmentStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewAssignment) CanMoveTo(next RangeReviewAssignmentStatus) bool {
	switch r.Status {
	case RangeReviewAssignmentStatusProposed:
		switch next {
		case RangeReviewAssignmentStatusApproved, RangeReviewAssignmentStatusRejected:
			return true
		}
		return false
	case RangeReviewAssignmentStatusApproved:
		switch next {
		case RangeReviewAssignmentStatusRejected, RangeReviewAssignmentStatusWithdrawn:
			return true
		}
		return false
	case RangeReviewAssignmentStatusRejected:
		return next == RangeReviewAssignmentStatusWithdrawn
	}
	return false
}

func (r *RangeReviewAssignment) MoveTo(next RangeReviewAssignmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review assignment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "range review assignment", r.Code)
}

func (r *RangeReviewAssignment) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RangeReviewAssignment) ProjectedVolume() float64 {
	return math.Round((r.ListPrice+float64(r.UpdatedAt))*100) / 100
}

func (r *RangeReviewAssignment) Copy() *RangeReviewAssignment {
	return &RangeReviewAssignment{
		Code:      r.Code,
		Label:     r.Label,
		ListPrice: r.ListPrice,
		Tags:      r.Tags,
		GraceDays: r.GraceDays,
		UpdatedAt: r.UpdatedAt,
		Country:   r.Country,
		Status:    r.Status,
	}
}

func (r *RangeReviewAssignment) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRangeReviewAssignment starts a range review assignment in status proposed.
func NewRangeReviewAssignment(code string, label string) *RangeReviewAssignment {
	return &RangeReviewAssignment{
		Code:      code,
		Label:     label,
		ListPrice: 0.0,
		Tags:      []string{},
		GraceDays: 0,
		UpdatedAt: 0,
		Country:   "",
		Status:    RangeReviewAssignmentStatusProposed,
	}
}

// RangeReviewAssignmentStore keeps range review assignments by code.
type RangeReviewAssignmentStore interface {
	Find(code string) (*RangeReviewAssignment, bool)
	Save(item *RangeReviewAssignment)
	Remove(code string) bool
	List() []*RangeReviewAssignment
}

// MemoryRangeReviewAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewAssignmentStore struct {
	Items map[string]*RangeReviewAssignment
	Order []string
}

var _ RangeReviewAssignmentStore = (*MemoryRangeReviewAssignmentStore)(nil)

func (m *MemoryRangeReviewAssignmentStore) Find(code string) (*RangeReviewAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewAssignmentStore) Save(item *RangeReviewAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewAssignmentStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewAssignmentStore) List() []*RangeReviewAssignment {
	out := []*RangeReviewAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewAssignmentStore() RangeReviewAssignmentStore {
	return &MemoryRangeReviewAssignmentStore{Items: map[string]*RangeReviewAssignment{}, Order: []string{}}
}

// CachedRangeReviewAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewAssignmentStore struct {
	Inner  RangeReviewAssignmentStore
	Cache  *cache.TTLCache[*RangeReviewAssignment]
	Hits   int
	Misses int
}

var _ RangeReviewAssignmentStore = (*CachedRangeReviewAssignmentStore)(nil)

func (c *CachedRangeReviewAssignmentStore) Find(code string) (*RangeReviewAssignment, bool) {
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

func (c *CachedRangeReviewAssignmentStore) Save(item *RangeReviewAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewAssignmentStore) List() []*RangeReviewAssignment {
	return c.Inner.List()
}

func NewCachedRangeReviewAssignmentStore(inner RangeReviewAssignmentStore, ttl int, clockValue clock.Clock) RangeReviewAssignmentStore {
	return &CachedRangeReviewAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewAssignmentQuery selects range review assignments. Empty fields match all.
type RangeReviewAssignmentQuery struct {
	Country      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (r *RangeReviewAssignmentQuery) Matches(item *RangeReviewAssignment) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.UpdatedAt < r.MinUpdatedAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewAssignmentQuery) Apply(items []*RangeReviewAssignment) []*RangeReviewAssignment {
	matched := collections.Filter(items, func(candidate *RangeReviewAssignment) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewAssignments(store RangeReviewAssignmentStore, query *RangeReviewAssignmentQuery) []*RangeReviewAssignment {
	return query.Apply(store.List())
}

// RangeReviewAssignmentAdjuster is one step of the range review assignment calculation.
type RangeReviewAssignmentAdjuster interface {
	Describe() string
	Adjust(item *RangeReviewAssignment, value float64) float64
}

type FlaggedRangeReviewAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewAssignmentAdjuster = (*FlaggedRangeReviewAssignmentAdjuster)(nil)

func (f *FlaggedRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewAssignmentAdjuster) Adjust(item *RangeReviewAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRangeReviewAssignmentAdjuster struct {
	Cap float64
}

var _ RangeReviewAssignmentAdjuster = (*CapRangeReviewAssignmentAdjuster)(nil)

func (c *CapRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewAssignmentAdjuster) Adjust(item *RangeReviewAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRangeReviewAssignmentAdjuster struct {
	Minimum float64
}

var _ RangeReviewAssignmentAdjuster = (*MinimumRangeReviewAssignmentAdjuster)(nil)

func (m *MinimumRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRangeReviewAssignmentAdjuster) Adjust(item *RangeReviewAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RangeReviewAssignmentEngine runs the range review assignment steps in order and keeps a trace of each.
type RangeReviewAssignmentEngine struct {
	Steps   []RangeReviewAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewAssignmentEngine) Run(item *RangeReviewAssignment) float64 {
	current := item.ProjectedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RangeReviewAssignmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewAssignmentEngine) EvaluateAll(items []*RangeReviewAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRangeReviewAssignmentEngine(flagsValue *flags.Registry) *RangeReviewAssignmentEngine {
	return &RangeReviewAssignmentEngine{
		Steps: []RangeReviewAssignmentAdjuster{
			&FlaggedRangeReviewAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-assignment-primary",
				Percent: 3.7,
			},
			&CapRangeReviewAssignmentAdjuster{Cap: 40882.0},
			&MinimumRangeReviewAssignmentAdjuster{Minimum: 36.6},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 12586.7,
	}
}

// RangeReviewAssignmentView how screens and exports show a range review assignment.
type RangeReviewAssignmentView struct {
	Code          string
	Label         string
	ListPriceText string
	GraceDays     string
	UpdatedAt     string
	Country       string
	StatusLabel   string
}

func ToRangeReviewAssignmentView(item *RangeReviewAssignment) *RangeReviewAssignmentView {
	return &RangeReviewAssignmentView{
		Code:          item.Code,
		Label:         item.Label,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		GraceDays:     strconv.Itoa(item.GraceDays),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		Country:       text.Truncate(item.Country, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewAssignmentViews(items []*RangeReviewAssignment) []*RangeReviewAssignmentView {
	views := []*RangeReviewAssignmentView{}
	for _, item := range items {
		views = append(views, ToRangeReviewAssignmentView(item))
	}
	return views
}

func SumRangeReviewAssignmentView(view *RangeReviewAssignmentView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedListPrice + float64(parsedGraceDays) + float64(parsedUpdatedAt), nil
}

func RangeReviewAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeRangeReviewAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyRangeReviewAssignment names the band a range review assignment score falls in.
func ClassifyRangeReviewAssignment(score float64) string {
	if score < 27.5 {
		return "low"
	}
	if score < 71.1 {
		return "critical"
	}
	return "elevated"
}

// RangeReviewAssignmentBudgetFit counts how many amounts fit in a budget of 13288.0, in order.
func RangeReviewAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13288.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
