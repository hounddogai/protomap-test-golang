package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingRangeReviewAssignmentStatus where a pending range review assignment is in its life cycle.
type PendingRangeReviewAssignmentStatus string

const (
	PendingRangeReviewAssignmentStatusNew     PendingRangeReviewAssignmentStatus = "new"
	PendingRangeReviewAssignmentStatusQueued  PendingRangeReviewAssignmentStatus = "queued"
	PendingRangeReviewAssignmentStatusRunning PendingRangeReviewAssignmentStatus = "running"
	PendingRangeReviewAssignmentStatusDone    PendingRangeReviewAssignmentStatus = "done"
	PendingRangeReviewAssignmentStatusFailed  PendingRangeReviewAssignmentStatus = "failed"
)

// PendingRangeReviewAssignment is a pending range review assignment. Its code is unique within a tenant.
type PendingRangeReviewAssignment struct {
	Code      string
	Name      string
	ShelfCode string
	Approved  bool
	Visible   bool
	Cost      float64
	OwnerID   string
	Summary   string
	Title     string
	Status    PendingRangeReviewAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingRangeReviewAssignment) IsTerminal() bool {
	switch p.Status {
	case PendingRangeReviewAssignmentStatusFailed:
		return true
	}
	return false
}

func (p *PendingRangeReviewAssignment) CanMoveTo(next PendingRangeReviewAssignmentStatus) bool {
	switch p.Status {
	case PendingRangeReviewAssignmentStatusNew:
		switch next {
		case PendingRangeReviewAssignmentStatusDone, PendingRangeReviewAssignmentStatusFailed:
			return true
		}
		return false
	case PendingRangeReviewAssignmentStatusQueued:
		return next == PendingRangeReviewAssignmentStatusRunning || next == PendingRangeReviewAssignmentStatusDone
	case PendingRangeReviewAssignmentStatusRunning:
		switch next {
		case PendingRangeReviewAssignmentStatusDone, PendingRangeReviewAssignmentStatusFailed:
			return true
		}
		return false
	case PendingRangeReviewAssignmentStatusDone:
		switch next {
		case PendingRangeReviewAssignmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingRangeReviewAssignment) MoveTo(next PendingRangeReviewAssignmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending range review assignment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingRangeReviewAssignment) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PendingRangeReviewAssignment) MeasuredValue() float64 {
	return p.Cost
}

func (p *PendingRangeReviewAssignment) Copy() *PendingRangeReviewAssignment {
	return &PendingRangeReviewAssignment{
		Code:      p.Code,
		Name:      p.Name,
		ShelfCode: p.ShelfCode,
		Approved:  p.Approved,
		Visible:   p.Visible,
		Cost:      p.Cost,
		OwnerID:   p.OwnerID,
		Summary:   p.Summary,
		Title:     p.Title,
		Status:    p.Status,
	}
}

func (p *PendingRangeReviewAssignment) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingRangeReviewAssignment starts a pending range review assignment in status new.
func NewPendingRangeReviewAssignment(code string, name string) *PendingRangeReviewAssignment {
	return &PendingRangeReviewAssignment{
		Code:      code,
		Name:      name,
		ShelfCode: "",
		Approved:  false,
		Visible:   false,
		Cost:      0.0,
		OwnerID:   "",
		Summary:   "",
		Title:     "",
		Status:    PendingRangeReviewAssignmentStatusNew,
	}
}

// PendingRangeReviewAssignmentStore keeps pending range review assignments by code.
type PendingRangeReviewAssignmentStore interface {
	Find(code string) (*PendingRangeReviewAssignment, bool)
	Save(item *PendingRangeReviewAssignment)
	Remove(code string) bool
	List() []*PendingRangeReviewAssignment
}

// MemoryPendingRangeReviewAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryPendingRangeReviewAssignmentStore struct {
	Items map[string]*PendingRangeReviewAssignment
	Order []string
}

var _ PendingRangeReviewAssignmentStore = (*MemoryPendingRangeReviewAssignmentStore)(nil)

func (m *MemoryPendingRangeReviewAssignmentStore) Find(code string) (*PendingRangeReviewAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingRangeReviewAssignmentStore) Save(item *PendingRangeReviewAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingRangeReviewAssignmentStore) Remove(code string) bool {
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

func (m *MemoryPendingRangeReviewAssignmentStore) List() []*PendingRangeReviewAssignment {
	out := []*PendingRangeReviewAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingRangeReviewAssignmentStore() PendingRangeReviewAssignmentStore {
	return &MemoryPendingRangeReviewAssignmentStore{
		Items: map[string]*PendingRangeReviewAssignment{},
		Order: []string{},
	}
}

// CachedPendingRangeReviewAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedPendingRangeReviewAssignmentStore struct {
	Inner  PendingRangeReviewAssignmentStore
	Cache  *cache.TTLCache[*PendingRangeReviewAssignment]
	Hits   int
	Misses int
}

var _ PendingRangeReviewAssignmentStore = (*CachedPendingRangeReviewAssignmentStore)(nil)

func (c *CachedPendingRangeReviewAssignmentStore) Find(code string) (*PendingRangeReviewAssignment, bool) {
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

func (c *CachedPendingRangeReviewAssignmentStore) Save(item *PendingRangeReviewAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingRangeReviewAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingRangeReviewAssignmentStore) List() []*PendingRangeReviewAssignment {
	return c.Inner.List()
}

func NewCachedPendingRangeReviewAssignmentStore(inner PendingRangeReviewAssignmentStore, ttl int, clockValue clock.Clock) PendingRangeReviewAssignmentStore {
	return &CachedPendingRangeReviewAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingRangeReviewAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingRangeReviewAssignmentQuery selects pending range review assignments. Empty fields match all.
type PendingRangeReviewAssignmentQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (p *PendingRangeReviewAssignmentQuery) Matches(item *PendingRangeReviewAssignment) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Cost < p.MinCost {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingRangeReviewAssignmentQuery) Apply(items []*PendingRangeReviewAssignment) []*PendingRangeReviewAssignment {
	matched := collections.Filter(items, func(candidate *PendingRangeReviewAssignment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingRangeReviewAssignments(store PendingRangeReviewAssignmentStore, query *PendingRangeReviewAssignmentQuery) []*PendingRangeReviewAssignment {
	return query.Apply(store.List())
}

// PendingRangeReviewAssignmentStep is one step of the pending range review assignment calculation.
type PendingRangeReviewAssignmentStep interface {
	Describe() string
	Adjust(item *PendingRangeReviewAssignment, value float64) float64
}

type PendingRangeReviewAssignmentCostOffsetAdjuster struct {
	Weight float64
}

var _ PendingRangeReviewAssignmentStep = (*PendingRangeReviewAssignmentCostOffsetAdjuster)(nil)

func (p *PendingRangeReviewAssignmentCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PendingRangeReviewAssignmentCostOffsetAdjuster) Adjust(item *PendingRangeReviewAssignment, value float64) float64 {
	return value + item.Cost*p.Weight
}

type CapPendingRangeReviewAssignmentAdjuster struct {
	Cap float64
}

var _ PendingRangeReviewAssignmentStep = (*CapPendingRangeReviewAssignmentAdjuster)(nil)

func (c *CapPendingRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingRangeReviewAssignmentAdjuster) Adjust(item *PendingRangeReviewAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPendingRangeReviewAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingRangeReviewAssignmentStep = (*TieredPendingRangeReviewAssignmentAdjuster)(nil)

func (tprraa *TieredPendingRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tprraa.Bounds))
}

func (tprraa *TieredPendingRangeReviewAssignmentAdjuster) Adjust(item *PendingRangeReviewAssignment, value float64) float64 {
	for index := range len(tprraa.Bounds) {
		if value <= tprraa.Bounds[index] && index < len(tprraa.Rates) {
			return value * tprraa.Rates[index]
		}
	}
	return value
}

type NamePendingRangeReviewAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ PendingRangeReviewAssignmentStep = (*NamePendingRangeReviewAssignmentAdjuster)(nil)

func (n *NamePendingRangeReviewAssignmentAdjuster) Describe() string {
	return "by name"
}

func (n *NamePendingRangeReviewAssignmentAdjuster) Adjust(item *PendingRangeReviewAssignment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPendingRangeReviewAssignmentAdjuster struct {
	Minimum float64
}

var _ PendingRangeReviewAssignmentStep = (*MinimumPendingRangeReviewAssignmentAdjuster)(nil)

func (m *MinimumPendingRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingRangeReviewAssignmentAdjuster) Adjust(item *PendingRangeReviewAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingRangeReviewAssignmentEngine runs the pending range review assignment steps in order and keeps a
// trace of each.
type PendingRangeReviewAssignmentEngine struct {
	Steps   []PendingRangeReviewAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingRangeReviewAssignmentEngine) Price(item *PendingRangeReviewAssignment) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingRangeReviewAssignmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingRangeReviewAssignmentEngine) EvaluateAll(items []*PendingRangeReviewAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPendingRangeReviewAssignmentEngine() *PendingRangeReviewAssignmentEngine {
	return &PendingRangeReviewAssignmentEngine{
		Steps: []PendingRangeReviewAssignmentStep{
			&PendingRangeReviewAssignmentCostOffsetAdjuster{Weight: 0.51},
			&CapPendingRangeReviewAssignmentAdjuster{Cap: 10758.0},
			&TieredPendingRangeReviewAssignmentAdjuster{
				Bounds: []float64{2882.0, 8010.0, 8849.0},
				Rates:  []float64{1.08, 1.06, 0.94},
			},
			&NamePendingRangeReviewAssignmentAdjuster{Factors: map[string]float64{"east": 1.4}},
			&MinimumPendingRangeReviewAssignmentAdjuster{Minimum: 44.5},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 12902.6,
	}
}

// PendingRangeReviewAssignmentView how screens and exports show a pending range review assignment.
type PendingRangeReviewAssignmentView struct {
	CodeText     string
	NameText     string
	ShelfCode    string
	ApprovedText string
	Visible      string
	Cost         string
	OwnerID      string
	SummaryText  string
	Title        string
	StatusLabel  string
}

func ToPendingRangeReviewAssignmentView(item *PendingRangeReviewAssignment) *PendingRangeReviewAssignmentView {
	return &PendingRangeReviewAssignmentView{
		CodeText:     text.Truncate(item.Code, 120),
		NameText:     item.Name,
		ShelfCode:    item.ShelfCode,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Visible:      fmt.Sprintf("%v", item.Visible),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		OwnerID:      text.Truncate(item.OwnerID, 80),
		SummaryText:  item.Summary,
		Title:        text.Truncate(item.Title, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingRangeReviewAssignmentViews(items []*PendingRangeReviewAssignment) []*PendingRangeReviewAssignmentView {
	views := []*PendingRangeReviewAssignmentView{}
	for _, item := range items {
		views = append(views, ToPendingRangeReviewAssignmentView(item))
	}
	return views
}

func SumPendingRangeReviewAssignmentView(view *PendingRangeReviewAssignmentView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCost, nil
}

// PendingRangeReviewAssignmentReport totals of pending range review assignments by name.
type PendingRangeReviewAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingRangeReviewAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingRangeReviewAssignmentReport) Render() string {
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

func BuildPendingRangeReviewAssignmentReport(title string, items []*PendingRangeReviewAssignment, clockValue clock.Clock) *PendingRangeReviewAssignmentReport {
	groups := collections.GroupBy(items, func(entry *PendingRangeReviewAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingRangeReviewAssignment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingRangeReviewAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PendingRangeReviewAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizePendingRangeReviewAssignmentCode puts a pending range review assignment code in its canonical
// PRRA- form.
func NormalizePendingRangeReviewAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PRRA-") {
		return clean
	}
	return fmt.Sprintf("PRRA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePendingRangeReviewAssignment runs the default retry policy against a probe that succeeds late.
func ProbePendingRangeReviewAssignment() int {
	policy := retry.DefaultPolicy("pending-range-review-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
