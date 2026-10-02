package digest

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

// TieredPlanogramAssignmentStatus where a tiered planogram assignment is in its life cycle.
type TieredPlanogramAssignmentStatus string

const (
	TieredPlanogramAssignmentStatusNew     TieredPlanogramAssignmentStatus = "new"
	TieredPlanogramAssignmentStatusQueued  TieredPlanogramAssignmentStatus = "queued"
	TieredPlanogramAssignmentStatusRunning TieredPlanogramAssignmentStatus = "running"
	TieredPlanogramAssignmentStatusDone    TieredPlanogramAssignmentStatus = "done"
	TieredPlanogramAssignmentStatusFailed  TieredPlanogramAssignmentStatus = "failed"
)

// TieredPlanogramAssignment is the record of a tiered planogram assignment and its current status.
type TieredPlanogramAssignment struct {
	Code       string
	Title      string
	Version    int
	Brand      string
	MarginRate float64
	Source     string
	Status     TieredPlanogramAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpa *TieredPlanogramAssignment) IsTerminal() bool {
	switch tpa.Status {
	case TieredPlanogramAssignmentStatusFailed:
		return true
	}
	return false
}

func (tpa *TieredPlanogramAssignment) CanMoveTo(next TieredPlanogramAssignmentStatus) bool {
	switch tpa.Status {
	case TieredPlanogramAssignmentStatusNew:
		return next == TieredPlanogramAssignmentStatusQueued || next == TieredPlanogramAssignmentStatusDone
	case TieredPlanogramAssignmentStatusQueued:
		switch next {
		case TieredPlanogramAssignmentStatusRunning:
			return true
		}
		return false
	case TieredPlanogramAssignmentStatusRunning:
		switch next {
		case TieredPlanogramAssignmentStatusDone, TieredPlanogramAssignmentStatusFailed:
			return true
		}
		return false
	case TieredPlanogramAssignmentStatusDone:
		switch next {
		case TieredPlanogramAssignmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (tpa *TieredPlanogramAssignment) MoveTo(next TieredPlanogramAssignmentStatus) error {
	if !tpa.CanMoveTo(next) {
		return fmt.Errorf("tiered planogram assignment %v cannot move from %v to %v", tpa.Code, tpa.Status, next)
	}
	tpa.Status = next
	tpa.Version += 1
	return nil
}

func (tpa *TieredPlanogramAssignment) Label() string {
	return fmt.Sprintf("%v [%v]", tpa.Code, tpa.Title)
}

func (tpa *TieredPlanogramAssignment) EffectiveVolume() float64 {
	return math.Round((tpa.MarginRate-float64(tpa.Version))*100) / 100
}

func (tpa *TieredPlanogramAssignment) Copy() *TieredPlanogramAssignment {
	return &TieredPlanogramAssignment{
		Code:       tpa.Code,
		Title:      tpa.Title,
		Version:    tpa.Version,
		Brand:      tpa.Brand,
		MarginRate: tpa.MarginRate,
		Source:     tpa.Source,
		Status:     tpa.Status,
	}
}

func (tpa *TieredPlanogramAssignment) GroupKey() string {
	return text.Normalize(tpa.Source)
}

// NewTieredPlanogramAssignment starts a tiered planogram assignment in status new.
func NewTieredPlanogramAssignment(code string, title string) *TieredPlanogramAssignment {
	return &TieredPlanogramAssignment{
		Code:       code,
		Title:      title,
		Version:    0,
		Brand:      "",
		MarginRate: 0.0,
		Source:     "",
		Status:     TieredPlanogramAssignmentStatusNew,
	}
}

// TieredPlanogramAssignmentStore keeps tiered planogram assignments by code.
type TieredPlanogramAssignmentStore interface {
	Find(code string) (*TieredPlanogramAssignment, bool)
	Save(item *TieredPlanogramAssignment)
	Remove(code string) bool
	List() []*TieredPlanogramAssignment
}

// MemoryTieredPlanogramAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryTieredPlanogramAssignmentStore struct {
	Items map[string]*TieredPlanogramAssignment
	Order []string
}

var _ TieredPlanogramAssignmentStore = (*MemoryTieredPlanogramAssignmentStore)(nil)

func (m *MemoryTieredPlanogramAssignmentStore) Find(code string) (*TieredPlanogramAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPlanogramAssignmentStore) Save(item *TieredPlanogramAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPlanogramAssignmentStore) Remove(code string) bool {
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

func (m *MemoryTieredPlanogramAssignmentStore) List() []*TieredPlanogramAssignment {
	out := []*TieredPlanogramAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPlanogramAssignmentStore() TieredPlanogramAssignmentStore {
	return &MemoryTieredPlanogramAssignmentStore{
		Items: map[string]*TieredPlanogramAssignment{},
		Order: []string{},
	}
}

// CachedTieredPlanogramAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedTieredPlanogramAssignmentStore struct {
	Inner  TieredPlanogramAssignmentStore
	Cache  *cache.TTLCache[*TieredPlanogramAssignment]
	Hits   int
	Misses int
}

var _ TieredPlanogramAssignmentStore = (*CachedTieredPlanogramAssignmentStore)(nil)

func (c *CachedTieredPlanogramAssignmentStore) Find(code string) (*TieredPlanogramAssignment, bool) {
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

func (c *CachedTieredPlanogramAssignmentStore) Save(item *TieredPlanogramAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPlanogramAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPlanogramAssignmentStore) List() []*TieredPlanogramAssignment {
	return c.Inner.List()
}

func NewCachedTieredPlanogramAssignmentStore(inner TieredPlanogramAssignmentStore, ttl int, clockValue clock.Clock) TieredPlanogramAssignmentStore {
	return &CachedTieredPlanogramAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPlanogramAssignment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPlanogramAssignmentQuery selects tiered planogram assignments. Empty fields match all.
type TieredPlanogramAssignmentQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (tpaq *TieredPlanogramAssignmentQuery) Matches(item *TieredPlanogramAssignment) bool {
	if tpaq.Source != "" && text.Normalize(item.Source) != text.Normalize(tpaq.Source) {
		return false
	}
	if item.MarginRate < tpaq.MinMarginRate {
		return false
	}
	if len(tpaq.Statuses) > 0 && !slices.Contains(tpaq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpaq *TieredPlanogramAssignmentQuery) Apply(items []*TieredPlanogramAssignment) []*TieredPlanogramAssignment {
	matched := collections.Filter(items, func(candidate *TieredPlanogramAssignment) bool { return tpaq.Matches(candidate) })
	if tpaq.Limit > 0 && len(matched) > tpaq.Limit {
		return collections.Take(matched, tpaq.Limit)
	}
	return matched
}

func FindTieredPlanogramAssignments(store TieredPlanogramAssignmentStore, query *TieredPlanogramAssignmentQuery) []*TieredPlanogramAssignment {
	return query.Apply(store.List())
}

// TieredPlanogramAssignmentStep is one step of the tiered planogram assignment calculation.
type TieredPlanogramAssignmentStep interface {
	Describe() string
	Adjust(item *TieredPlanogramAssignment, value float64) float64
}

type FlaggedTieredPlanogramAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredPlanogramAssignmentStep = (*FlaggedTieredPlanogramAssignmentAdjuster)(nil)

func (f *FlaggedTieredPlanogramAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredPlanogramAssignmentAdjuster) Adjust(item *TieredPlanogramAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumTieredPlanogramAssignmentAdjuster struct {
	Minimum float64
}

var _ TieredPlanogramAssignmentStep = (*MinimumTieredPlanogramAssignmentAdjuster)(nil)

func (m *MinimumTieredPlanogramAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredPlanogramAssignmentAdjuster) Adjust(item *TieredPlanogramAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTieredPlanogramAssignmentAdjuster struct {
	Step float64
}

var _ TieredPlanogramAssignmentStep = (*RoundingTieredPlanogramAssignmentAdjuster)(nil)

func (r *RoundingTieredPlanogramAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredPlanogramAssignmentAdjuster) Adjust(item *TieredPlanogramAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TieredPlanogramAssignmentEngine runs the tiered planogram assignment steps in order and keeps a trace of
// each.
type TieredPlanogramAssignmentEngine struct {
	Steps   []TieredPlanogramAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpae *TieredPlanogramAssignmentEngine) Compute(item *TieredPlanogramAssignment) float64 {
	current := item.EffectiveVolume()
	tpae.Trace = []string{}
	for _, step := range tpae.Steps {
		next := step.Adjust(item, current)
		tpae.Trace = append(tpae.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tpae.Floor, tpae.Ceiling)
}

func (tpae *TieredPlanogramAssignmentEngine) Explain() string {
	return strings.Join(tpae.Trace, "\n")
}

func (tpae *TieredPlanogramAssignmentEngine) EvaluateAll(items []*TieredPlanogramAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpae.Compute(item)
	}
	return results
}

func DefaultTieredPlanogramAssignmentEngine(flagsValue *flags.Registry) *TieredPlanogramAssignmentEngine {
	return &TieredPlanogramAssignmentEngine{
		Steps: []TieredPlanogramAssignmentStep{
			&FlaggedTieredPlanogramAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-planogram-assignment-adaptive",
				Percent: 1.9,
			},
			&MinimumTieredPlanogramAssignmentAdjuster{Minimum: 22.7},
			&RoundingTieredPlanogramAssignmentAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 51832.7,
	}
}

// TieredPlanogramAssignmentView how screens and exports show a tiered planogram assignment.
type TieredPlanogramAssignmentView struct {
	CodeText    string
	Title       string
	Version     string
	Brand       string
	MarginRate  string
	SourceText  string
	StatusLabel string
}

func ToTieredPlanogramAssignmentView(item *TieredPlanogramAssignment) *TieredPlanogramAssignmentView {
	return &TieredPlanogramAssignmentView{
		CodeText:    item.Code,
		Title:       item.Title,
		Version:     strconv.Itoa(item.Version),
		Brand:       item.Brand,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		SourceText:  item.Source,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTieredPlanogramAssignmentViews(items []*TieredPlanogramAssignment) []*TieredPlanogramAssignmentView {
	views := []*TieredPlanogramAssignmentView{}
	for _, item := range items {
		views = append(views, ToTieredPlanogramAssignmentView(item))
	}
	return views
}

func SumTieredPlanogramAssignmentView(view *TieredPlanogramAssignmentView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedVersion) + parsedMarginRate, nil
}

func TieredPlanogramAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyTieredPlanogramAssignment names the band a tiered planogram assignment score falls in.
func ClassifyTieredPlanogramAssignment(score float64) string {
	if score < 23.9 {
		return "low"
	}
	if score < 94.6 {
		return "critical"
	}
	return "elevated"
}

func MergeTieredPlanogramAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
