// Package review holds the pending payout hold review records of marketplace's payout hold work, and the
// rules, stores, and calculations around them.
package review

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingPayoutHoldReviewStatus where a pending payout hold review is in its life cycle.
type PendingPayoutHoldReviewStatus string

const (
	PendingPayoutHoldReviewStatusCreated   PendingPayoutHoldReviewStatus = "created"
	PendingPayoutHoldReviewStatusValidated PendingPayoutHoldReviewStatus = "validated"
	PendingPayoutHoldReviewStatusPublished PendingPayoutHoldReviewStatus = "published"
	PendingPayoutHoldReviewStatusRetired   PendingPayoutHoldReviewStatus = "retired"
)

// PendingPayoutHoldReview is one pending payout hold review, with what the planners need to act on it.
type PendingPayoutHoldReview struct {
	Code      string
	Label     string
	Sequence  int
	ListPrice float64
	ExpiresAt int
	Status    PendingPayoutHoldReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingPayoutHoldReview) IsTerminal() bool {
	switch p.Status {
	case PendingPayoutHoldReviewStatusRetired:
		return true
	}
	return false
}

func (p *PendingPayoutHoldReview) CanMoveTo(next PendingPayoutHoldReviewStatus) bool {
	switch p.Status {
	case PendingPayoutHoldReviewStatusCreated:
		switch next {
		case PendingPayoutHoldReviewStatusRetired:
			return true
		}
		return false
	case PendingPayoutHoldReviewStatusValidated:
		return next == PendingPayoutHoldReviewStatusPublished || next == PendingPayoutHoldReviewStatusRetired
	case PendingPayoutHoldReviewStatusPublished:
		return next == PendingPayoutHoldReviewStatusRetired
	}
	return false
}

func (p *PendingPayoutHoldReview) MoveTo(next PendingPayoutHoldReviewStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending payout hold review %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PendingPayoutHoldReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "pending payout hold review", p.Code)
}

func (p *PendingPayoutHoldReview) EffectiveVolume() float64 {
	return math.Round(p.ListPrice*float64(p.Sequence)*100) / 100
}

func (p *PendingPayoutHoldReview) Copy() *PendingPayoutHoldReview {
	return &PendingPayoutHoldReview{
		Code:      p.Code,
		Label:     p.Label,
		Sequence:  p.Sequence,
		ListPrice: p.ListPrice,
		ExpiresAt: p.ExpiresAt,
		Status:    p.Status,
	}
}

func (p *PendingPayoutHoldReview) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingPayoutHoldReview starts a pending payout hold review in status created.
func NewPendingPayoutHoldReview(code string, label string) *PendingPayoutHoldReview {
	return &PendingPayoutHoldReview{
		Code:      code,
		Label:     label,
		Sequence:  0,
		ListPrice: 0.0,
		ExpiresAt: 0,
		Status:    PendingPayoutHoldReviewStatusCreated,
	}
}

// PendingPayoutHoldReviewStore keeps pending payout hold reviews by code.
type PendingPayoutHoldReviewStore interface {
	Find(code string) (*PendingPayoutHoldReview, bool)
	Save(item *PendingPayoutHoldReview)
	Remove(code string) bool
	List() []*PendingPayoutHoldReview
}

// MemoryPendingPayoutHoldReviewStore keeps records in memory, in the order they were first saved.
type MemoryPendingPayoutHoldReviewStore struct {
	Items map[string]*PendingPayoutHoldReview
	Order []string
}

var _ PendingPayoutHoldReviewStore = (*MemoryPendingPayoutHoldReviewStore)(nil)

func (m *MemoryPendingPayoutHoldReviewStore) Find(code string) (*PendingPayoutHoldReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingPayoutHoldReviewStore) Save(item *PendingPayoutHoldReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingPayoutHoldReviewStore) Remove(code string) bool {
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

func (m *MemoryPendingPayoutHoldReviewStore) List() []*PendingPayoutHoldReview {
	out := []*PendingPayoutHoldReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingPayoutHoldReviewStore() PendingPayoutHoldReviewStore {
	return &MemoryPendingPayoutHoldReviewStore{Items: map[string]*PendingPayoutHoldReview{}, Order: []string{}}
}

// CachedPendingPayoutHoldReviewStore serves reads from a short-lived cache in front of another store.
type CachedPendingPayoutHoldReviewStore struct {
	Inner  PendingPayoutHoldReviewStore
	Cache  *cache.TTLCache[*PendingPayoutHoldReview]
	Hits   int
	Misses int
}

var _ PendingPayoutHoldReviewStore = (*CachedPendingPayoutHoldReviewStore)(nil)

func (c *CachedPendingPayoutHoldReviewStore) Find(code string) (*PendingPayoutHoldReview, bool) {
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

func (c *CachedPendingPayoutHoldReviewStore) Save(item *PendingPayoutHoldReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingPayoutHoldReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingPayoutHoldReviewStore) List() []*PendingPayoutHoldReview {
	return c.Inner.List()
}

func NewCachedPendingPayoutHoldReviewStore(inner PendingPayoutHoldReviewStore, ttl int, clockValue clock.Clock) PendingPayoutHoldReviewStore {
	return &CachedPendingPayoutHoldReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingPayoutHoldReview](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingPayoutHoldReviewQuery selects pending payout hold reviews. Empty fields match all.
type PendingPayoutHoldReviewQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (p *PendingPayoutHoldReviewQuery) Matches(item *PendingPayoutHoldReview) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.ExpiresAt < p.MinExpiresAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingPayoutHoldReviewQuery) Apply(items []*PendingPayoutHoldReview) []*PendingPayoutHoldReview {
	matched := collections.Filter(items, func(candidate *PendingPayoutHoldReview) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingPayoutHoldReviews(store PendingPayoutHoldReviewStore, query *PendingPayoutHoldReviewQuery) []*PendingPayoutHoldReview {
	return query.Apply(store.List())
}

// PendingPayoutHoldReviewAdjuster is one step of the pending payout hold review calculation.
type PendingPayoutHoldReviewAdjuster interface {
	Describe() string
	Adjust(item *PendingPayoutHoldReview, value float64) float64
}

type FlaggedPendingPayoutHoldReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingPayoutHoldReviewAdjuster = (*FlaggedPendingPayoutHoldReviewAdjuster)(nil)

func (f *FlaggedPendingPayoutHoldReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingPayoutHoldReviewAdjuster) Adjust(item *PendingPayoutHoldReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPendingPayoutHoldReviewAdjuster struct {
	Cap float64
}

var _ PendingPayoutHoldReviewAdjuster = (*CapPendingPayoutHoldReviewAdjuster)(nil)

func (c *CapPendingPayoutHoldReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingPayoutHoldReviewAdjuster) Adjust(item *PendingPayoutHoldReview, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPendingPayoutHoldReviewAdjuster struct {
	Minimum float64
}

var _ PendingPayoutHoldReviewAdjuster = (*MinimumPendingPayoutHoldReviewAdjuster)(nil)

func (m *MinimumPendingPayoutHoldReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingPayoutHoldReviewAdjuster) Adjust(item *PendingPayoutHoldReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingPayoutHoldReviewEngine runs the pending payout hold review steps in order and keeps a trace of each.
type PendingPayoutHoldReviewEngine struct {
	Steps   []PendingPayoutHoldReviewAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingPayoutHoldReviewEngine) Compute(item *PendingPayoutHoldReview) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingPayoutHoldReviewEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingPayoutHoldReviewEngine) EvaluateAll(items []*PendingPayoutHoldReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingPayoutHoldReviewEngine(flagsValue *flags.Registry) *PendingPayoutHoldReviewEngine {
	return &PendingPayoutHoldReviewEngine{
		Steps: []PendingPayoutHoldReviewAdjuster{
			&FlaggedPendingPayoutHoldReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-payout-hold-review-tiered",
				Percent: -3.2,
			},
			&CapPendingPayoutHoldReviewAdjuster{Cap: 33879.0},
			&MinimumPendingPayoutHoldReviewAdjuster{Minimum: 11.9},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 59296.4,
	}
}

// PendingPayoutHoldReviewView how screens and exports show a pending payout hold review.
type PendingPayoutHoldReviewView struct {
	CodeText      string
	LabelText     string
	Sequence      string
	ListPriceText string
	ExpiresAtText string
	StatusLabel   string
}

func ToPendingPayoutHoldReviewView(item *PendingPayoutHoldReview) *PendingPayoutHoldReviewView {
	return &PendingPayoutHoldReviewView{
		CodeText:      item.Code,
		LabelText:     item.Label,
		Sequence:      strconv.Itoa(item.Sequence),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPendingPayoutHoldReviewViews(items []*PendingPayoutHoldReview) []*PendingPayoutHoldReviewView {
	views := []*PendingPayoutHoldReviewView{}
	for _, item := range items {
		views = append(views, ToPendingPayoutHoldReviewView(item))
	}
	return views
}

func SumPendingPayoutHoldReviewView(view *PendingPayoutHoldReviewView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedSequence) + parsedListPrice + float64(parsedExpiresAt), nil
}

// PendingPayoutHoldReviewReport totals of pending payout hold reviews by label.
type PendingPayoutHoldReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingPayoutHoldReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingPayoutHoldReviewReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPendingPayoutHoldReviewReport(title string, items []*PendingPayoutHoldReview, clockValue clock.Clock) *PendingPayoutHoldReviewReport {
	groups := collections.GroupBy(items, func(entry *PendingPayoutHoldReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingPayoutHoldReview) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingPayoutHoldReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyPendingPayoutHoldReview names the band a pending payout hold review score falls in.
func ClassifyPendingPayoutHoldReview(score float64) string {
	if score < 35.1 {
		return "elevated"
	}
	if score < 72.3 {
		return "critical"
	}
	if score < 80.1 {
		return "minimal"
	}
	if score < 80.8 {
		return "low"
	}
	return "ok"
}

// PendingPayoutHoldReviewBudgetFit counts how many amounts fit in a budget of 35619.0, in order.
func PendingPayoutHoldReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 35619.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePendingPayoutHoldReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
