package zonecheckpoint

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

// PriceZoneDraftStatus where a price zone draft is in its life cycle.
type PriceZoneDraftStatus string

const (
	PriceZoneDraftStatusOpen     PriceZoneDraftStatus = "open"
	PriceZoneDraftStatusInReview PriceZoneDraftStatus = "in_review"
	PriceZoneDraftStatusResolved PriceZoneDraftStatus = "resolved"
	PriceZoneDraftStatusReopened PriceZoneDraftStatus = "reopened"
	PriceZoneDraftStatusArchived PriceZoneDraftStatus = "archived"
)

// PriceZoneDraft is the record of a price zone draft and its current status.
type PriceZoneDraft struct {
	Code      string
	Name      string
	CreatedAt int
	Budget    float64
	StoreID   string
	Summary   string
	Margin    float64
	Status    PriceZoneDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneDraft) IsTerminal() bool {
	switch p.Status {
	case PriceZoneDraftStatusArchived:
		return true
	}
	return false
}

func (p *PriceZoneDraft) CanMoveTo(next PriceZoneDraftStatus) bool {
	switch p.Status {
	case PriceZoneDraftStatusOpen:
		return next == PriceZoneDraftStatusReopened
	case PriceZoneDraftStatusInReview:
		switch next {
		case PriceZoneDraftStatusReopened:
			return true
		}
		return false
	case PriceZoneDraftStatusResolved:
		return next == PriceZoneDraftStatusReopened || next == PriceZoneDraftStatusArchived
	case PriceZoneDraftStatusReopened:
		return next == PriceZoneDraftStatusArchived
	}
	return false
}

func (p *PriceZoneDraft) MoveTo(next PriceZoneDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PriceZoneDraft) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PriceZoneDraft) ProjectedVolume() float64 {
	return math.Round(p.Margin*float64(p.CreatedAt)*100) / 100
}

func (p *PriceZoneDraft) Copy() *PriceZoneDraft {
	return &PriceZoneDraft{
		Code:      p.Code,
		Name:      p.Name,
		CreatedAt: p.CreatedAt,
		Budget:    p.Budget,
		StoreID:   p.StoreID,
		Summary:   p.Summary,
		Margin:    p.Margin,
		Status:    p.Status,
	}
}

func (p *PriceZoneDraft) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceZoneDraft starts a price zone draft in status open.
func NewPriceZoneDraft(code string, name string) *PriceZoneDraft {
	return &PriceZoneDraft{
		Code:      code,
		Name:      name,
		CreatedAt: 0,
		Budget:    0.0,
		StoreID:   "",
		Summary:   "",
		Margin:    0.0,
		Status:    PriceZoneDraftStatusOpen,
	}
}

// PriceZoneDraftStore keeps price zone drafts by code.
type PriceZoneDraftStore interface {
	Find(code string) (*PriceZoneDraft, bool)
	Save(item *PriceZoneDraft)
	Remove(code string) bool
	List() []*PriceZoneDraft
}

// MemoryPriceZoneDraftStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneDraftStore struct {
	Items map[string]*PriceZoneDraft
	Order []string
}

var _ PriceZoneDraftStore = (*MemoryPriceZoneDraftStore)(nil)

func (m *MemoryPriceZoneDraftStore) Find(code string) (*PriceZoneDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneDraftStore) Save(item *PriceZoneDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneDraftStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneDraftStore) List() []*PriceZoneDraft {
	out := []*PriceZoneDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneDraftStore() PriceZoneDraftStore {
	return &MemoryPriceZoneDraftStore{Items: map[string]*PriceZoneDraft{}, Order: []string{}}
}

// CachedPriceZoneDraftStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneDraftStore struct {
	Inner  PriceZoneDraftStore
	Cache  *cache.TTLCache[*PriceZoneDraft]
	Hits   int
	Misses int
}

var _ PriceZoneDraftStore = (*CachedPriceZoneDraftStore)(nil)

func (c *CachedPriceZoneDraftStore) Find(code string) (*PriceZoneDraft, bool) {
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

func (c *CachedPriceZoneDraftStore) Save(item *PriceZoneDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneDraftStore) List() []*PriceZoneDraft {
	return c.Inner.List()
}

func NewCachedPriceZoneDraftStore(inner PriceZoneDraftStore, ttl int, clockValue clock.Clock) PriceZoneDraftStore {
	return &CachedPriceZoneDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneDraftQuery selects price zone drafts. Empty fields match all.
type PriceZoneDraftQuery struct {
	Name         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (p *PriceZoneDraftQuery) Matches(item *PriceZoneDraft) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.CreatedAt < p.MinCreatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneDraftQuery) Apply(items []*PriceZoneDraft) []*PriceZoneDraft {
	matched := collections.Filter(items, func(candidate *PriceZoneDraft) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneDrafts(store PriceZoneDraftStore, query *PriceZoneDraftQuery) []*PriceZoneDraft {
	return query.Apply(store.List())
}

// PriceZoneDraftAdjuster is one step of the price zone draft calculation.
type PriceZoneDraftAdjuster interface {
	Describe() string
	Adjust(item *PriceZoneDraft, value float64) float64
}

type MinimumPriceZoneDraftAdjuster struct {
	Minimum float64
}

var _ PriceZoneDraftAdjuster = (*MinimumPriceZoneDraftAdjuster)(nil)

func (m *MinimumPriceZoneDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneDraftAdjuster) Adjust(item *PriceZoneDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPriceZoneDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneDraftAdjuster = (*FlaggedPriceZoneDraftAdjuster)(nil)

func (f *FlaggedPriceZoneDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneDraftAdjuster) Adjust(item *PriceZoneDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NamePriceZoneDraftAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneDraftAdjuster = (*NamePriceZoneDraftAdjuster)(nil)

func (n *NamePriceZoneDraftAdjuster) Describe() string {
	return "by name"
}

func (n *NamePriceZoneDraftAdjuster) Adjust(item *PriceZoneDraft, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentPriceZoneDraftAdjuster struct {
	Percent float64
}

var _ PriceZoneDraftAdjuster = (*PercentPriceZoneDraftAdjuster)(nil)

func (p *PercentPriceZoneDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneDraftAdjuster) Adjust(item *PriceZoneDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PriceZoneDraftEngine runs the price zone draft steps in order and keeps a trace of each.
type PriceZoneDraftEngine struct {
	Steps   []PriceZoneDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneDraftEngine) Compute(item *PriceZoneDraft) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceZoneDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneDraftEngine) EvaluateAll(items []*PriceZoneDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceZoneDraftEngine(flagsValue *flags.Registry) *PriceZoneDraftEngine {
	return &PriceZoneDraftEngine{
		Steps: []PriceZoneDraftAdjuster{
			&MinimumPriceZoneDraftAdjuster{Minimum: 23.9},
			&FlaggedPriceZoneDraftAdjuster{Flags: flagsValue, Flag: "price-zone-draft-rolling", Percent: -0.3},
			&NamePriceZoneDraftAdjuster{Factors: map[string]float64{"retail": 1.07, "east": 1.19}},
			&PercentPriceZoneDraftAdjuster{Percent: -24.2},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 94587.1,
	}
}

// PriceZoneDraftView how screens and exports show a price zone draft.
type PriceZoneDraftView struct {
	CodeText    string
	Name        string
	CreatedAt   string
	BudgetText  string
	StoreID     string
	Summary     string
	Margin      string
	StatusLabel string
}

func ToPriceZoneDraftView(item *PriceZoneDraft) *PriceZoneDraftView {
	return &PriceZoneDraftView{
		CodeText:    text.Truncate(item.Code, 80),
		Name:        text.Truncate(item.Name, 80),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StoreID:     text.Truncate(item.StoreID, 120),
		Summary:     item.Summary,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneDraftViews(items []*PriceZoneDraft) []*PriceZoneDraftView {
	views := []*PriceZoneDraftView{}
	for _, item := range items {
		views = append(views, ToPriceZoneDraftView(item))
	}
	return views
}

func SumPriceZoneDraftView(view *PriceZoneDraftView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedCreatedAt) + parsedBudget + parsedMargin, nil
}

func PriceZoneDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.1
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PriceZoneDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyPriceZoneDraft names the band a price zone draft score falls in.
func ClassifyPriceZoneDraft(score float64) string {
	if score < 65.6 {
		return "critical"
	}
	if score < 84.1 {
		return "medium"
	}
	if score < 95.1 {
		return "high"
	}
	return "elevated"
}
