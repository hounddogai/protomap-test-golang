// Package segment holds the lookbook segment records of clienteling's lookbook work, and the rules, stores,
// and calculations around them.
package segment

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

// LookbookSegmentStatus where a lookbook segment is in its life cycle.
type LookbookSegmentStatus string

const (
	LookbookSegmentStatusDraft     LookbookSegmentStatus = "draft"
	LookbookSegmentStatusPending   LookbookSegmentStatus = "pending"
	LookbookSegmentStatusActive    LookbookSegmentStatus = "active"
	LookbookSegmentStatusSuspended LookbookSegmentStatus = "suspended"
	LookbookSegmentStatusClosed    LookbookSegmentStatus = "closed"
)

// LookbookSegment is a lookbook segment as the lookbook team keeps it.
type LookbookSegment struct {
	Code      string
	Name      string
	Category  string
	Score     float64
	Revision  int
	Sequence  int
	Maximum   float64
	VendorID  string
	GraceDays int
	Label     string
	Status    LookbookSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookSegment) IsTerminal() bool {
	switch l.Status {
	case LookbookSegmentStatusClosed:
		return true
	}
	return false
}

func (l *LookbookSegment) CanMoveTo(next LookbookSegmentStatus) bool {
	switch l.Status {
	case LookbookSegmentStatusDraft:
		switch next {
		case LookbookSegmentStatusClosed:
			return true
		}
		return false
	case LookbookSegmentStatusPending:
		switch next {
		case LookbookSegmentStatusActive:
			return true
		}
		return false
	case LookbookSegmentStatusActive:
		return next == LookbookSegmentStatusSuspended
	case LookbookSegmentStatusSuspended:
		switch next {
		case LookbookSegmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookSegment) MoveTo(next LookbookSegmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook segment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LookbookSegment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LookbookSegment) NetExposure() float64 {
	return math.Round((float64(l.Revision)-l.Score)*100) / 100
}

func (l *LookbookSegment) Copy() *LookbookSegment {
	return &LookbookSegment{
		Code:      l.Code,
		Name:      l.Name,
		Category:  l.Category,
		Score:     l.Score,
		Revision:  l.Revision,
		Sequence:  l.Sequence,
		Maximum:   l.Maximum,
		VendorID:  l.VendorID,
		GraceDays: l.GraceDays,
		Label:     l.Label,
		Status:    l.Status,
	}
}

func (l *LookbookSegment) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLookbookSegment starts a lookbook segment in status draft.
func NewLookbookSegment(code string, name string) *LookbookSegment {
	return &LookbookSegment{
		Code:      code,
		Name:      name,
		Category:  "",
		Score:     0.0,
		Revision:  0,
		Sequence:  0,
		Maximum:   0.0,
		VendorID:  "",
		GraceDays: 0,
		Label:     "",
		Status:    LookbookSegmentStatusDraft,
	}
}

// LookbookSegmentStore keeps lookbook segments by code.
type LookbookSegmentStore interface {
	Find(code string) (*LookbookSegment, bool)
	Save(item *LookbookSegment)
	Remove(code string) bool
	List() []*LookbookSegment
}

// MemoryLookbookSegmentStore keeps records in memory, in the order they were first saved.
type MemoryLookbookSegmentStore struct {
	Items map[string]*LookbookSegment
	Order []string
}

var _ LookbookSegmentStore = (*MemoryLookbookSegmentStore)(nil)

func (m *MemoryLookbookSegmentStore) Find(code string) (*LookbookSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookSegmentStore) Save(item *LookbookSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookSegmentStore) Remove(code string) bool {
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

func (m *MemoryLookbookSegmentStore) List() []*LookbookSegment {
	out := []*LookbookSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookSegmentStore() LookbookSegmentStore {
	return &MemoryLookbookSegmentStore{Items: map[string]*LookbookSegment{}, Order: []string{}}
}

// CachedLookbookSegmentStore serves reads from a short-lived cache in front of another store.
type CachedLookbookSegmentStore struct {
	Inner  LookbookSegmentStore
	Cache  *cache.TTLCache[*LookbookSegment]
	Hits   int
	Misses int
}

var _ LookbookSegmentStore = (*CachedLookbookSegmentStore)(nil)

func (c *CachedLookbookSegmentStore) Find(code string) (*LookbookSegment, bool) {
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

func (c *CachedLookbookSegmentStore) Save(item *LookbookSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookSegmentStore) List() []*LookbookSegment {
	return c.Inner.List()
}

func NewCachedLookbookSegmentStore(inner LookbookSegmentStore, ttl int, clockValue clock.Clock) LookbookSegmentStore {
	return &CachedLookbookSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookSegment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookSegmentQuery selects lookbook segments. Empty fields match all.
type LookbookSegmentQuery struct {
	Category    string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (l *LookbookSegmentQuery) Matches(item *LookbookSegment) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Sequence < l.MinSequence {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookSegmentQuery) Apply(items []*LookbookSegment) []*LookbookSegment {
	matched := collections.Filter(items, func(candidate *LookbookSegment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookSegments(store LookbookSegmentStore, query *LookbookSegmentQuery) []*LookbookSegment {
	return query.Apply(store.List())
}

// LookbookSegmentStep is one step of the lookbook segment calculation.
type LookbookSegmentStep interface {
	Describe() string
	Adjust(item *LookbookSegment, value float64) float64
}

type TieredLookbookSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookSegmentStep = (*TieredLookbookSegmentAdjuster)(nil)

func (tlsa *TieredLookbookSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlsa.Bounds))
}

func (tlsa *TieredLookbookSegmentAdjuster) Adjust(item *LookbookSegment, value float64) float64 {
	for index := range len(tlsa.Bounds) {
		if value <= tlsa.Bounds[index] && index < len(tlsa.Rates) {
			return value * tlsa.Rates[index]
		}
	}
	return value
}

type LookbookSegmentMaximumOffsetAdjuster struct {
	Weight float64
}

var _ LookbookSegmentStep = (*LookbookSegmentMaximumOffsetAdjuster)(nil)

func (l *LookbookSegmentMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", l.Weight)
}

func (l *LookbookSegmentMaximumOffsetAdjuster) Adjust(item *LookbookSegment, value float64) float64 {
	return value + item.Maximum*l.Weight
}

type RoundingLookbookSegmentAdjuster struct {
	Step float64
}

var _ LookbookSegmentStep = (*RoundingLookbookSegmentAdjuster)(nil)

func (r *RoundingLookbookSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookSegmentAdjuster) Adjust(item *LookbookSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLookbookSegmentAdjuster struct {
	Minimum float64
}

var _ LookbookSegmentStep = (*MinimumLookbookSegmentAdjuster)(nil)

func (m *MinimumLookbookSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookSegmentAdjuster) Adjust(item *LookbookSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedLookbookSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookSegmentStep = (*FlaggedLookbookSegmentAdjuster)(nil)

func (f *FlaggedLookbookSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookSegmentAdjuster) Adjust(item *LookbookSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LookbookSegmentEngine runs the lookbook segment steps in order and keeps a trace of each.
type LookbookSegmentEngine struct {
	Steps   []LookbookSegmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookSegmentEngine) Evaluate(item *LookbookSegment) float64 {
	current := item.NetExposure()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookSegmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookSegmentEngine) EvaluateAll(items []*LookbookSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLookbookSegmentEngine(flagsValue *flags.Registry) *LookbookSegmentEngine {
	return &LookbookSegmentEngine{
		Steps: []LookbookSegmentStep{
			&TieredLookbookSegmentAdjuster{
				Bounds: []float64{1054.0, 3963.0, 8870.0},
				Rates:  []float64{1.1, 1.09, 1.02},
			},
			&LookbookSegmentMaximumOffsetAdjuster{Weight: 1.45},
			&RoundingLookbookSegmentAdjuster{Step: 0.05},
			&MinimumLookbookSegmentAdjuster{Minimum: 19.1},
			&FlaggedLookbookSegmentAdjuster{Flags: flagsValue, Flag: "lookbook-segment-seasonal", Percent: -9.8},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 51616.9,
	}
}

// LookbookSegmentView how screens and exports show a lookbook segment.
type LookbookSegmentView struct {
	Code         string
	NameText     string
	Category     string
	ScoreText    string
	RevisionText string
	SequenceText string
	Maximum      string
	VendorID     string
	GraceDays    string
	Label        string
	StatusLabel  string
}

func ToLookbookSegmentView(item *LookbookSegment) *LookbookSegmentView {
	return &LookbookSegmentView{
		Code:         item.Code,
		NameText:     text.Truncate(item.Name, 120),
		Category:     item.Category,
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		RevisionText: strconv.Itoa(item.Revision),
		SequenceText: strconv.Itoa(item.Sequence),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		VendorID:     text.Truncate(item.VendorID, 80),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Label:        item.Label,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookSegmentViews(items []*LookbookSegment) []*LookbookSegmentView {
	views := []*LookbookSegmentView{}
	for _, item := range items {
		views = append(views, ToLookbookSegmentView(item))
	}
	return views
}

func SumLookbookSegmentView(view *LookbookSegmentView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedScore + float64(parsedRevision) + float64(parsedSequence), nil
}

func LookbookSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// LookbookSegmentBudgetFit counts how many amounts fit in a budget of 90391.0, in order.
func LookbookSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90391.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
