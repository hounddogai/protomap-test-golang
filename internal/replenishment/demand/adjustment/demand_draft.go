package adjustment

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

// DemandDraftStatus where a demand draft is in its life cycle.
type DemandDraftStatus string

const (
	DemandDraftStatusNew     DemandDraftStatus = "new"
	DemandDraftStatusQueued  DemandDraftStatus = "queued"
	DemandDraftStatusRunning DemandDraftStatus = "running"
	DemandDraftStatusDone    DemandDraftStatus = "done"
	DemandDraftStatusFailed  DemandDraftStatus = "failed"
)

// DemandDraft is one demand draft, with what the planners need to act on it.
type DemandDraft struct {
	Code     string
	Label    string
	Discount float64
	SKU      string
	Amount   float64
	Status   DemandDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandDraft) IsTerminal() bool {
	switch d.Status {
	case DemandDraftStatusFailed:
		return true
	}
	return false
}

func (d *DemandDraft) CanMoveTo(next DemandDraftStatus) bool {
	switch d.Status {
	case DemandDraftStatusNew:
		return next == DemandDraftStatusRunning
	case DemandDraftStatusQueued:
		switch next {
		case DemandDraftStatusDone:
			return true
		}
		return false
	case DemandDraftStatusRunning:
		switch next {
		case DemandDraftStatusDone, DemandDraftStatusFailed:
			return true
		}
		return false
	case DemandDraftStatusDone:
		return next == DemandDraftStatusFailed
	}
	return false
}

func (d *DemandDraft) MoveTo(next DemandDraftStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand draft %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "demand draft", d.Code)
}

func (d *DemandDraft) AdjustedTotal() float64 {
	return math.Round((d.Discount-d.Amount)*100) / 100
}

func (d *DemandDraft) Copy() *DemandDraft {
	return &DemandDraft{
		Code:     d.Code,
		Label:    d.Label,
		Discount: d.Discount,
		SKU:      d.SKU,
		Amount:   d.Amount,
		Status:   d.Status,
	}
}

func (d *DemandDraft) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDemandDraft starts a demand draft in status new.
func NewDemandDraft(code string, label string) *DemandDraft {
	return &DemandDraft{
		Code:     code,
		Label:    label,
		Discount: 0.0,
		SKU:      "",
		Amount:   0.0,
		Status:   DemandDraftStatusNew,
	}
}

// DemandDraftStore keeps demand drafts by code.
type DemandDraftStore interface {
	Find(code string) (*DemandDraft, bool)
	Save(item *DemandDraft)
	Remove(code string) bool
	List() []*DemandDraft
}

// MemoryDemandDraftStore keeps records in memory, in the order they were first saved.
type MemoryDemandDraftStore struct {
	Items map[string]*DemandDraft
	Order []string
}

var _ DemandDraftStore = (*MemoryDemandDraftStore)(nil)

func (m *MemoryDemandDraftStore) Find(code string) (*DemandDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandDraftStore) Save(item *DemandDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandDraftStore) Remove(code string) bool {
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

func (m *MemoryDemandDraftStore) List() []*DemandDraft {
	out := []*DemandDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandDraftStore() DemandDraftStore {
	return &MemoryDemandDraftStore{Items: map[string]*DemandDraft{}, Order: []string{}}
}

// CachedDemandDraftStore serves reads from a short-lived cache in front of another store.
type CachedDemandDraftStore struct {
	Inner  DemandDraftStore
	Cache  *cache.TTLCache[*DemandDraft]
	Hits   int
	Misses int
}

var _ DemandDraftStore = (*CachedDemandDraftStore)(nil)

func (c *CachedDemandDraftStore) Find(code string) (*DemandDraft, bool) {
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

func (c *CachedDemandDraftStore) Save(item *DemandDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandDraftStore) List() []*DemandDraft {
	return c.Inner.List()
}

func NewCachedDemandDraftStore(inner DemandDraftStore, ttl int, clockValue clock.Clock) DemandDraftStore {
	return &CachedDemandDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandDraftQuery selects demand drafts. Empty fields match all.
type DemandDraftQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (d *DemandDraftQuery) Matches(item *DemandDraft) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Amount < d.MinAmount {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandDraftQuery) Apply(items []*DemandDraft) []*DemandDraft {
	matched := collections.Filter(items, func(candidate *DemandDraft) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandDrafts(store DemandDraftStore, query *DemandDraftQuery) []*DemandDraft {
	return query.Apply(store.List())
}

// DemandDraftAdjuster is one step of the demand draft calculation.
type DemandDraftAdjuster interface {
	Describe() string
	Adjust(item *DemandDraft, value float64) float64
}

type FlaggedDemandDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandDraftAdjuster = (*FlaggedDemandDraftAdjuster)(nil)

func (f *FlaggedDemandDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandDraftAdjuster) Adjust(item *DemandDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDemandDraftAdjuster struct {
	Cap float64
}

var _ DemandDraftAdjuster = (*CapDemandDraftAdjuster)(nil)

func (c *CapDemandDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandDraftAdjuster) Adjust(item *DemandDraft, value float64) float64 {
	return min(value, c.Cap)
}

type LabelDemandDraftAdjuster struct {
	Factors map[string]float64
}

var _ DemandDraftAdjuster = (*LabelDemandDraftAdjuster)(nil)

func (l *LabelDemandDraftAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDemandDraftAdjuster) Adjust(item *DemandDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DemandDraftEngine runs the demand draft steps in order and keeps a trace of each.
type DemandDraftEngine struct {
	Steps   []DemandDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandDraftEngine) Evaluate(item *DemandDraft) float64 {
	current := item.AdjustedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandDraftEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandDraftEngine) EvaluateAll(items []*DemandDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandDraftEngine(flagsValue *flags.Registry) *DemandDraftEngine {
	return &DemandDraftEngine{
		Steps: []DemandDraftAdjuster{
			&FlaggedDemandDraftAdjuster{Flags: flagsValue, Flag: "demand-draft-fallback", Percent: 8.1},
			&CapDemandDraftAdjuster{Cap: 21406.0},
			&LabelDemandDraftAdjuster{
				Factors: map[string]float64{"east": 1.22, "retail": 1.08, "central": 0.87},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 81295.5,
	}
}

// DemandDraftView how screens and exports show a demand draft.
type DemandDraftView struct {
	Code        string
	Label       string
	Discount    string
	SKU         string
	Amount      string
	StatusLabel string
}

func ToDemandDraftView(item *DemandDraft) *DemandDraftView {
	return &DemandDraftView{
		Code:        text.Truncate(item.Code, 40),
		Label:       item.Label,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		SKU:         item.SKU,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDemandDraftViews(items []*DemandDraft) []*DemandDraftView {
	views := []*DemandDraftView{}
	for _, item := range items {
		views = append(views, ToDemandDraftView(item))
	}
	return views
}

func SumDemandDraftView(view *DemandDraftView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedDiscount + parsedAmount, nil
}

// DemandDraftBudgetFit counts how many amounts fit in a budget of 47844.0, in order.
func DemandDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47844.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DemandDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func MergeDemandDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
