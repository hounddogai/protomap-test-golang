package slot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultHandoverScoreStatus where a default handover score is in its life cycle.
type DefaultHandoverScoreStatus string

const (
	DefaultHandoverScoreStatusProposed  DefaultHandoverScoreStatus = "proposed"
	DefaultHandoverScoreStatusApproved  DefaultHandoverScoreStatus = "approved"
	DefaultHandoverScoreStatusRejected  DefaultHandoverScoreStatus = "rejected"
	DefaultHandoverScoreStatusWithdrawn DefaultHandoverScoreStatus = "withdrawn"
)

// DefaultHandoverScore is a default handover score. Its code is unique within a tenant.
type DefaultHandoverScore struct {
	Code        string
	Title       string
	Summary     string
	Tags        []string
	EndsAt      int
	Quantity    int
	UnitPrice   float64
	ExpiresAt   int
	Description string
	MarginRate  float64
	Approved    bool
	Status      DefaultHandoverScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultHandoverScore) IsTerminal() bool {
	switch d.Status {
	case DefaultHandoverScoreStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultHandoverScore) CanMoveTo(next DefaultHandoverScoreStatus) bool {
	switch d.Status {
	case DefaultHandoverScoreStatusProposed:
		return next == DefaultHandoverScoreStatusApproved || next == DefaultHandoverScoreStatusWithdrawn
	case DefaultHandoverScoreStatusApproved:
		switch next {
		case DefaultHandoverScoreStatusWithdrawn:
			return true
		}
		return false
	case DefaultHandoverScoreStatusRejected:
		switch next {
		case DefaultHandoverScoreStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultHandoverScore) MoveTo(next DefaultHandoverScoreStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default handover score %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultHandoverScore) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DefaultHandoverScore) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DefaultHandoverScore) AdjustedLoad() float64 {
	return math.Round((d.UnitPrice-float64(d.ExpiresAt))*100) / 100
}

func (d *DefaultHandoverScore) Copy() *DefaultHandoverScore {
	return &DefaultHandoverScore{
		Code:        d.Code,
		Title:       d.Title,
		Summary:     d.Summary,
		Tags:        d.Tags,
		EndsAt:      d.EndsAt,
		Quantity:    d.Quantity,
		UnitPrice:   d.UnitPrice,
		ExpiresAt:   d.ExpiresAt,
		Description: d.Description,
		MarginRate:  d.MarginRate,
		Approved:    d.Approved,
		Status:      d.Status,
	}
}

func (d *DefaultHandoverScore) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultHandoverScore starts a default handover score in status proposed.
func NewDefaultHandoverScore(code string, title string) *DefaultHandoverScore {
	return &DefaultHandoverScore{
		Code:        code,
		Title:       title,
		Summary:     "",
		Tags:        []string{},
		EndsAt:      0,
		Quantity:    0,
		UnitPrice:   0.0,
		ExpiresAt:   0,
		Description: "",
		MarginRate:  0.0,
		Approved:    false,
		Status:      DefaultHandoverScoreStatusProposed,
	}
}

// DefaultHandoverScoreStore keeps default handover scores by code.
type DefaultHandoverScoreStore interface {
	Find(code string) (*DefaultHandoverScore, bool)
	Save(item *DefaultHandoverScore)
	Remove(code string) bool
	List() []*DefaultHandoverScore
}

// MemoryDefaultHandoverScoreStore keeps records in memory, in the order they were first saved.
type MemoryDefaultHandoverScoreStore struct {
	Items map[string]*DefaultHandoverScore
	Order []string
}

var _ DefaultHandoverScoreStore = (*MemoryDefaultHandoverScoreStore)(nil)

func (m *MemoryDefaultHandoverScoreStore) Find(code string) (*DefaultHandoverScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultHandoverScoreStore) Save(item *DefaultHandoverScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultHandoverScoreStore) Remove(code string) bool {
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

func (m *MemoryDefaultHandoverScoreStore) List() []*DefaultHandoverScore {
	out := []*DefaultHandoverScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultHandoverScoreStore() DefaultHandoverScoreStore {
	return &MemoryDefaultHandoverScoreStore{Items: map[string]*DefaultHandoverScore{}, Order: []string{}}
}

// CachedDefaultHandoverScoreStore serves reads from a short-lived cache in front of another store.
type CachedDefaultHandoverScoreStore struct {
	Inner  DefaultHandoverScoreStore
	Cache  *cache.TTLCache[*DefaultHandoverScore]
	Hits   int
	Misses int
}

var _ DefaultHandoverScoreStore = (*CachedDefaultHandoverScoreStore)(nil)

func (c *CachedDefaultHandoverScoreStore) Find(code string) (*DefaultHandoverScore, bool) {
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

func (c *CachedDefaultHandoverScoreStore) Save(item *DefaultHandoverScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultHandoverScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultHandoverScoreStore) List() []*DefaultHandoverScore {
	return c.Inner.List()
}

func NewCachedDefaultHandoverScoreStore(inner DefaultHandoverScoreStore, ttl int, clockValue clock.Clock) DefaultHandoverScoreStore {
	return &CachedDefaultHandoverScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultHandoverScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultHandoverScoreQuery selects default handover scores. Empty fields match all.
type DefaultHandoverScoreQuery struct {
	Title        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (d *DefaultHandoverScoreQuery) Matches(item *DefaultHandoverScore) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.ExpiresAt < d.MinExpiresAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultHandoverScoreQuery) Apply(items []*DefaultHandoverScore) []*DefaultHandoverScore {
	matched := collections.Filter(items, func(candidate *DefaultHandoverScore) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultHandoverScores(store DefaultHandoverScoreStore, query *DefaultHandoverScoreQuery) []*DefaultHandoverScore {
	return query.Apply(store.List())
}

// DefaultHandoverScoreAdjuster is one step of the default handover score calculation.
type DefaultHandoverScoreAdjuster interface {
	Describe() string
	Adjust(item *DefaultHandoverScore, value float64) float64
}

type FlaggedDefaultHandoverScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultHandoverScoreAdjuster = (*FlaggedDefaultHandoverScoreAdjuster)(nil)

func (f *FlaggedDefaultHandoverScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultHandoverScoreAdjuster) Adjust(item *DefaultHandoverScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DefaultHandoverScoreUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ DefaultHandoverScoreAdjuster = (*DefaultHandoverScoreUnitPriceOffsetAdjuster)(nil)

func (d *DefaultHandoverScoreUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", d.Weight)
}

func (d *DefaultHandoverScoreUnitPriceOffsetAdjuster) Adjust(item *DefaultHandoverScore, value float64) float64 {
	return value + item.UnitPrice*d.Weight
}

type PercentDefaultHandoverScoreAdjuster struct {
	Percent float64
}

var _ DefaultHandoverScoreAdjuster = (*PercentDefaultHandoverScoreAdjuster)(nil)

func (p *PercentDefaultHandoverScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultHandoverScoreAdjuster) Adjust(item *DefaultHandoverScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultHandoverScoreEngine runs the default handover score steps in order and keeps a trace of each.
type DefaultHandoverScoreEngine struct {
	Steps   []DefaultHandoverScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultHandoverScoreEngine) Evaluate(item *DefaultHandoverScore) float64 {
	current := item.AdjustedLoad()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultHandoverScoreEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultHandoverScoreEngine) EvaluateAll(items []*DefaultHandoverScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultHandoverScoreEngine(flagsValue *flags.Registry) *DefaultHandoverScoreEngine {
	return &DefaultHandoverScoreEngine{
		Steps: []DefaultHandoverScoreAdjuster{
			&FlaggedDefaultHandoverScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "default-handover-score-global",
				Percent: 0.4,
			},
			&DefaultHandoverScoreUnitPriceOffsetAdjuster{Weight: 0.44},
			&PercentDefaultHandoverScoreAdjuster{Percent: -19.5},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 33370.4,
	}
}

// DefaultHandoverScoreView how screens and exports show a default handover score.
type DefaultHandoverScoreView struct {
	Code            string
	Title           string
	Summary         string
	EndsAt          string
	Quantity        string
	UnitPriceText   string
	ExpiresAt       string
	DescriptionText string
	MarginRate      string
	Approved        string
	StatusLabel     string
}

func ToDefaultHandoverScoreView(item *DefaultHandoverScore) *DefaultHandoverScoreView {
	return &DefaultHandoverScoreView{
		Code:            text.Truncate(item.Code, 120),
		Title:           text.Truncate(item.Title, 80),
		Summary:         item.Summary,
		EndsAt:          strconv.Itoa(item.EndsAt),
		Quantity:        strconv.Itoa(item.Quantity),
		UnitPriceText:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		DescriptionText: item.Description,
		MarginRate:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Approved:        fmt.Sprintf("%v", item.Approved),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultHandoverScoreViews(items []*DefaultHandoverScore) []*DefaultHandoverScoreView {
	views := []*DefaultHandoverScoreView{}
	for _, item := range items {
		views = append(views, ToDefaultHandoverScoreView(item))
	}
	return views
}

func SumDefaultHandoverScoreView(view *DefaultHandoverScoreView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedQuantity) + parsedUnitPrice, nil
}

// DefaultHandoverScoreReport totals of default handover scores by title.
type DefaultHandoverScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultHandoverScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultHandoverScoreReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultHandoverScoreReport(title string, items []*DefaultHandoverScore, clockValue clock.Clock) *DefaultHandoverScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &DefaultHandoverScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultHandoverScore names the band a default handover score score falls in.
func ClassifyDefaultHandoverScore(score float64) string {
	if score < 15.0 {
		return "low"
	}
	if score < 25.9 {
		return "medium"
	}
	if score < 33.4 {
		return "critical"
	}
	if score < 49.4 {
		return "watch"
	}
	return "high"
}

func DefaultHandoverScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeDefaultHandoverScoreCode puts a default handover score code in its canonical DHS- form.
func NormalizeDefaultHandoverScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DHS-") {
		return clean
	}
	return fmt.Sprintf("DHS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeDefaultHandoverScore runs the default retry policy against a probe that succeeds late.
func ProbeDefaultHandoverScore() int {
	policy := retry.DefaultPolicy("default-handover-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
