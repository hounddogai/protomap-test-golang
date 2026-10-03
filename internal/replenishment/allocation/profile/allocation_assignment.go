package profile

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationAssignmentStatus where a allocation assignment is in its life cycle.
type AllocationAssignmentStatus string

const (
	AllocationAssignmentStatusDraft     AllocationAssignmentStatus = "draft"
	AllocationAssignmentStatusPending   AllocationAssignmentStatus = "pending"
	AllocationAssignmentStatusActive    AllocationAssignmentStatus = "active"
	AllocationAssignmentStatusSuspended AllocationAssignmentStatus = "suspended"
	AllocationAssignmentStatusClosed    AllocationAssignmentStatus = "closed"
)

// AllocationAssignment is one allocation assignment, with what the planners need to act on it.
type AllocationAssignment struct {
	Code     string
	Title    string
	Sequence int
	PackSize int
	Weight   float64
	Status   AllocationAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationAssignment) IsTerminal() bool {
	switch a.Status {
	case AllocationAssignmentStatusClosed:
		return true
	}
	return false
}

func (a *AllocationAssignment) CanMoveTo(next AllocationAssignmentStatus) bool {
	switch a.Status {
	case AllocationAssignmentStatusDraft:
		switch next {
		case AllocationAssignmentStatusActive, AllocationAssignmentStatusClosed:
			return true
		}
		return false
	case AllocationAssignmentStatusPending:
		switch next {
		case AllocationAssignmentStatusActive:
			return true
		}
		return false
	case AllocationAssignmentStatusActive:
		switch next {
		case AllocationAssignmentStatusSuspended, AllocationAssignmentStatusClosed:
			return true
		}
		return false
	case AllocationAssignmentStatusSuspended:
		return next == AllocationAssignmentStatusClosed
	}
	return false
}

func (a *AllocationAssignment) MoveTo(next AllocationAssignmentStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation assignment %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationAssignment) Label() string {
	return fmt.Sprintf("%v %v", "allocation assignment", a.Code)
}

func (a *AllocationAssignment) ProjectedVolume() float64 {
	return math.Round((float64(a.Sequence)-float64(a.PackSize))*100) / 100
}

func (a *AllocationAssignment) Copy() *AllocationAssignment {
	return &AllocationAssignment{
		Code:     a.Code,
		Title:    a.Title,
		Sequence: a.Sequence,
		PackSize: a.PackSize,
		Weight:   a.Weight,
		Status:   a.Status,
	}
}

func (a *AllocationAssignment) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAllocationAssignment starts a allocation assignment in status draft.
func NewAllocationAssignment(code string, title string) *AllocationAssignment {
	return &AllocationAssignment{
		Code:     code,
		Title:    title,
		Sequence: 0,
		PackSize: 0,
		Weight:   0.0,
		Status:   AllocationAssignmentStatusDraft,
	}
}

// AllocationAssignmentStore keeps allocation assignments by code.
type AllocationAssignmentStore interface {
	Find(code string) (*AllocationAssignment, bool)
	Save(item *AllocationAssignment)
	Remove(code string) bool
	List() []*AllocationAssignment
}

// MemoryAllocationAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryAllocationAssignmentStore struct {
	Items map[string]*AllocationAssignment
	Order []string
}

var _ AllocationAssignmentStore = (*MemoryAllocationAssignmentStore)(nil)

func (m *MemoryAllocationAssignmentStore) Find(code string) (*AllocationAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationAssignmentStore) Save(item *AllocationAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationAssignmentStore) Remove(code string) bool {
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

func (m *MemoryAllocationAssignmentStore) List() []*AllocationAssignment {
	out := []*AllocationAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationAssignmentStore() AllocationAssignmentStore {
	return &MemoryAllocationAssignmentStore{Items: map[string]*AllocationAssignment{}, Order: []string{}}
}

// CachedAllocationAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedAllocationAssignmentStore struct {
	Inner  AllocationAssignmentStore
	Cache  *cache.TTLCache[*AllocationAssignment]
	Hits   int
	Misses int
}

var _ AllocationAssignmentStore = (*CachedAllocationAssignmentStore)(nil)

func (c *CachedAllocationAssignmentStore) Find(code string) (*AllocationAssignment, bool) {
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

func (c *CachedAllocationAssignmentStore) Save(item *AllocationAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationAssignmentStore) List() []*AllocationAssignment {
	return c.Inner.List()
}

func NewCachedAllocationAssignmentStore(inner AllocationAssignmentStore, ttl int, clockValue clock.Clock) AllocationAssignmentStore {
	return &CachedAllocationAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationAssignmentQuery selects allocation assignments. Empty fields match all.
type AllocationAssignmentQuery struct {
	Title     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (a *AllocationAssignmentQuery) Matches(item *AllocationAssignment) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Weight < a.MinWeight {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationAssignmentQuery) Apply(items []*AllocationAssignment) []*AllocationAssignment {
	matched := collections.Filter(items, func(candidate *AllocationAssignment) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationAssignments(store AllocationAssignmentStore, query *AllocationAssignmentQuery) []*AllocationAssignment {
	return query.Apply(store.List())
}

// AllocationAssignmentAdjuster is one step of the allocation assignment calculation.
type AllocationAssignmentAdjuster interface {
	Describe() string
	Adjust(item *AllocationAssignment, value float64) float64
}

type CapAllocationAssignmentAdjuster struct {
	Cap float64
}

var _ AllocationAssignmentAdjuster = (*CapAllocationAssignmentAdjuster)(nil)

func (c *CapAllocationAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationAssignmentAdjuster) Adjust(item *AllocationAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentAllocationAssignmentAdjuster struct {
	Percent float64
}

var _ AllocationAssignmentAdjuster = (*PercentAllocationAssignmentAdjuster)(nil)

func (p *PercentAllocationAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationAssignmentAdjuster) Adjust(item *AllocationAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedAllocationAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationAssignmentAdjuster = (*FlaggedAllocationAssignmentAdjuster)(nil)

func (f *FlaggedAllocationAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationAssignmentAdjuster) Adjust(item *AllocationAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AllocationAssignmentEngine runs the allocation assignment steps in order and keeps a trace of each.
type AllocationAssignmentEngine struct {
	Steps   []AllocationAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationAssignmentEngine) Price(item *AllocationAssignment) float64 {
	current := item.ProjectedVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationAssignmentEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationAssignmentEngine) EvaluateAll(items []*AllocationAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationAssignmentEngine(flagsValue *flags.Registry) *AllocationAssignmentEngine {
	return &AllocationAssignmentEngine{
		Steps: []AllocationAssignmentAdjuster{
			&CapAllocationAssignmentAdjuster{Cap: 44812.0},
			&PercentAllocationAssignmentAdjuster{Percent: 2.7},
			&FlaggedAllocationAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-assignment-rolling",
				Percent: 8.2,
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 1776.4,
	}
}

// AllocationAssignmentView how screens and exports show a allocation assignment.
type AllocationAssignmentView struct {
	CodeText    string
	TitleText   string
	Sequence    string
	PackSize    string
	Weight      string
	StatusLabel string
}

func ToAllocationAssignmentView(item *AllocationAssignment) *AllocationAssignmentView {
	return &AllocationAssignmentView{
		CodeText:    text.Truncate(item.Code, 120),
		TitleText:   text.Truncate(item.Title, 80),
		Sequence:    strconv.Itoa(item.Sequence),
		PackSize:    strconv.Itoa(item.PackSize),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationAssignmentViews(items []*AllocationAssignment) []*AllocationAssignmentView {
	views := []*AllocationAssignmentView{}
	for _, item := range items {
		views = append(views, ToAllocationAssignmentView(item))
	}
	return views
}

func SumAllocationAssignmentView(view *AllocationAssignmentView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedSequence) + float64(parsedPackSize) + parsedWeight, nil
}

func AllocationAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AllocationAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
