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

// PendingOutreachDraftStatus where a pending outreach draft is in its life cycle.
type PendingOutreachDraftStatus string

const (
	PendingOutreachDraftStatusRequested PendingOutreachDraftStatus = "requested"
	PendingOutreachDraftStatusGranted   PendingOutreachDraftStatus = "granted"
	PendingOutreachDraftStatusRevoked   PendingOutreachDraftStatus = "revoked"
	PendingOutreachDraftStatusExpired   PendingOutreachDraftStatus = "expired"
)

// PendingOutreachDraft is the record of a pending outreach draft and its current status.
type PendingOutreachDraft struct {
	Code         string
	Title        string
	Capacity     int
	Notes        string
	WindowDays   int
	DiscountRate float64
	Status       PendingOutreachDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingOutreachDraft) IsTerminal() bool {
	switch p.Status {
	case PendingOutreachDraftStatusExpired:
		return true
	}
	return false
}

func (p *PendingOutreachDraft) CanMoveTo(next PendingOutreachDraftStatus) bool {
	switch p.Status {
	case PendingOutreachDraftStatusRequested:
		return next == PendingOutreachDraftStatusGranted || next == PendingOutreachDraftStatusRevoked
	case PendingOutreachDraftStatusGranted:
		switch next {
		case PendingOutreachDraftStatusRevoked, PendingOutreachDraftStatusExpired:
			return true
		}
		return false
	case PendingOutreachDraftStatusRevoked:
		switch next {
		case PendingOutreachDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingOutreachDraft) MoveTo(next PendingOutreachDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending outreach draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingOutreachDraft) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PendingOutreachDraft) NetExposure() float64 {
	return math.Round(float64(p.WindowDays)*float64(p.Capacity)*100) / 100
}

func (p *PendingOutreachDraft) Copy() *PendingOutreachDraft {
	return &PendingOutreachDraft{
		Code:         p.Code,
		Title:        p.Title,
		Capacity:     p.Capacity,
		Notes:        p.Notes,
		WindowDays:   p.WindowDays,
		DiscountRate: p.DiscountRate,
		Status:       p.Status,
	}
}

func (p *PendingOutreachDraft) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingOutreachDraft starts a pending outreach draft in status requested.
func NewPendingOutreachDraft(code string, title string) *PendingOutreachDraft {
	return &PendingOutreachDraft{
		Code:         code,
		Title:        title,
		Capacity:     0,
		Notes:        "",
		WindowDays:   0,
		DiscountRate: 0.0,
		Status:       PendingOutreachDraftStatusRequested,
	}
}

// PendingOutreachDraftStore keeps pending outreach drafts by code.
type PendingOutreachDraftStore interface {
	Find(code string) (*PendingOutreachDraft, bool)
	Save(item *PendingOutreachDraft)
	Remove(code string) bool
	List() []*PendingOutreachDraft
}

// MemoryPendingOutreachDraftStore keeps records in memory, in the order they were first saved.
type MemoryPendingOutreachDraftStore struct {
	Items map[string]*PendingOutreachDraft
	Order []string
}

var _ PendingOutreachDraftStore = (*MemoryPendingOutreachDraftStore)(nil)

func (m *MemoryPendingOutreachDraftStore) Find(code string) (*PendingOutreachDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingOutreachDraftStore) Save(item *PendingOutreachDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingOutreachDraftStore) Remove(code string) bool {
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

func (m *MemoryPendingOutreachDraftStore) List() []*PendingOutreachDraft {
	out := []*PendingOutreachDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingOutreachDraftStore() PendingOutreachDraftStore {
	return &MemoryPendingOutreachDraftStore{Items: map[string]*PendingOutreachDraft{}, Order: []string{}}
}

// CachedPendingOutreachDraftStore serves reads from a short-lived cache in front of another store.
type CachedPendingOutreachDraftStore struct {
	Inner  PendingOutreachDraftStore
	Cache  *cache.TTLCache[*PendingOutreachDraft]
	Hits   int
	Misses int
}

var _ PendingOutreachDraftStore = (*CachedPendingOutreachDraftStore)(nil)

func (c *CachedPendingOutreachDraftStore) Find(code string) (*PendingOutreachDraft, bool) {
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

func (c *CachedPendingOutreachDraftStore) Save(item *PendingOutreachDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingOutreachDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingOutreachDraftStore) List() []*PendingOutreachDraft {
	return c.Inner.List()
}

func NewCachedPendingOutreachDraftStore(inner PendingOutreachDraftStore, ttl int, clockValue clock.Clock) PendingOutreachDraftStore {
	return &CachedPendingOutreachDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingOutreachDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingOutreachDraftQuery selects pending outreach drafts. Empty fields match all.
type PendingOutreachDraftQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (p *PendingOutreachDraftQuery) Matches(item *PendingOutreachDraft) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.DiscountRate < p.MinDiscountRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingOutreachDraftQuery) Apply(items []*PendingOutreachDraft) []*PendingOutreachDraft {
	matched := collections.Filter(items, func(candidate *PendingOutreachDraft) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingOutreachDrafts(store PendingOutreachDraftStore, query *PendingOutreachDraftQuery) []*PendingOutreachDraft {
	return query.Apply(store.List())
}

// PendingOutreachDraftStep is one step of the pending outreach draft calculation.
type PendingOutreachDraftStep interface {
	Describe() string
	Adjust(item *PendingOutreachDraft, value float64) float64
}

type TieredPendingOutreachDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingOutreachDraftStep = (*TieredPendingOutreachDraftAdjuster)(nil)

func (tpoda *TieredPendingOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpoda.Bounds))
}

func (tpoda *TieredPendingOutreachDraftAdjuster) Adjust(item *PendingOutreachDraft, value float64) float64 {
	for index := range len(tpoda.Bounds) {
		if value <= tpoda.Bounds[index] && index < len(tpoda.Rates) {
			return value * tpoda.Rates[index]
		}
	}
	return value
}

type PercentPendingOutreachDraftAdjuster struct {
	Percent float64
}

var _ PendingOutreachDraftStep = (*PercentPendingOutreachDraftAdjuster)(nil)

func (p *PercentPendingOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingOutreachDraftAdjuster) Adjust(item *PendingOutreachDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPendingOutreachDraftAdjuster struct {
	Step float64
}

var _ PendingOutreachDraftStep = (*RoundingPendingOutreachDraftAdjuster)(nil)

func (r *RoundingPendingOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingOutreachDraftAdjuster) Adjust(item *PendingOutreachDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPendingOutreachDraftAdjuster struct {
	Cap float64
}

var _ PendingOutreachDraftStep = (*CapPendingOutreachDraftAdjuster)(nil)

func (c *CapPendingOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingOutreachDraftAdjuster) Adjust(item *PendingOutreachDraft, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPendingOutreachDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingOutreachDraftStep = (*FlaggedPendingOutreachDraftAdjuster)(nil)

func (f *FlaggedPendingOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingOutreachDraftAdjuster) Adjust(item *PendingOutreachDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PendingOutreachDraftCapacityOffsetAdjuster struct {
	Weight float64
}

var _ PendingOutreachDraftStep = (*PendingOutreachDraftCapacityOffsetAdjuster)(nil)

func (p *PendingOutreachDraftCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", p.Weight)
}

func (p *PendingOutreachDraftCapacityOffsetAdjuster) Adjust(item *PendingOutreachDraft, value float64) float64 {
	return value + float64(item.Capacity)*p.Weight
}

// PendingOutreachDraftEngine runs the pending outreach draft steps in order and keeps a trace of each.
type PendingOutreachDraftEngine struct {
	Steps   []PendingOutreachDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingOutreachDraftEngine) Evaluate(item *PendingOutreachDraft) float64 {
	current := item.NetExposure()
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

func (p *PendingOutreachDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingOutreachDraftEngine) EvaluateAll(items []*PendingOutreachDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingOutreachDraftEngine(flagsValue *flags.Registry) *PendingOutreachDraftEngine {
	return &PendingOutreachDraftEngine{
		Steps: []PendingOutreachDraftStep{
			&TieredPendingOutreachDraftAdjuster{
				Bounds: []float64{2828.0, 9004.0, 9198.0, 9618.0},
				Rates:  []float64{1.17, 1.16, 1.16, 0.85},
			},
			&PercentPendingOutreachDraftAdjuster{Percent: -6.9},
			&RoundingPendingOutreachDraftAdjuster{Step: 0.1},
			&CapPendingOutreachDraftAdjuster{Cap: 45111.0},
			&FlaggedPendingOutreachDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-outreach-draft-adaptive",
				Percent: -5.2,
			},
			&PendingOutreachDraftCapacityOffsetAdjuster{Weight: 1.49},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 63095.1,
	}
}

// PendingOutreachDraftView how screens and exports show a pending outreach draft.
type PendingOutreachDraftView struct {
	Code           string
	Title          string
	Capacity       string
	NotesText      string
	WindowDaysText string
	DiscountRate   string
	StatusLabel    string
}

func ToPendingOutreachDraftView(item *PendingOutreachDraft) *PendingOutreachDraftView {
	return &PendingOutreachDraftView{
		Code:           item.Code,
		Title:          item.Title,
		Capacity:       strconv.Itoa(item.Capacity),
		NotesText:      text.Truncate(item.Notes, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		DiscountRate:   strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPendingOutreachDraftViews(items []*PendingOutreachDraft) []*PendingOutreachDraftView {
	views := []*PendingOutreachDraftView{}
	for _, item := range items {
		views = append(views, ToPendingOutreachDraftView(item))
	}
	return views
}

func SumPendingOutreachDraftView(view *PendingOutreachDraftView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedWindowDays) + parsedDiscountRate, nil
}

func PendingOutreachDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizePendingOutreachDraftCode puts a pending outreach draft code in its canonical POD- form.
func NormalizePendingOutreachDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "POD-") {
		return clean
	}
	return fmt.Sprintf("POD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PendingOutreachDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func MergePendingOutreachDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
