package snapshot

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

// LenientTransferSummaryStatus where a lenient transfer summary is in its life cycle.
type LenientTransferSummaryStatus string

const (
	LenientTransferSummaryStatusRequested LenientTransferSummaryStatus = "requested"
	LenientTransferSummaryStatusGranted   LenientTransferSummaryStatus = "granted"
	LenientTransferSummaryStatusRevoked   LenientTransferSummaryStatus = "revoked"
	LenientTransferSummaryStatusExpired   LenientTransferSummaryStatus = "expired"
)

// LenientTransferSummary is a lenient transfer summary as the transfer team keeps it.
type LenientTransferSummary struct {
	Code      string
	Label     string
	Budget    float64
	Quantity  int
	StartsAt  int
	Country   string
	PromoCode string
	Status    LenientTransferSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientTransferSummary) IsTerminal() bool {
	switch l.Status {
	case LenientTransferSummaryStatusExpired:
		return true
	}
	return false
}

func (l *LenientTransferSummary) CanMoveTo(next LenientTransferSummaryStatus) bool {
	switch l.Status {
	case LenientTransferSummaryStatusRequested:
		switch next {
		case LenientTransferSummaryStatusGranted:
			return true
		}
		return false
	case LenientTransferSummaryStatusGranted:
		return next == LenientTransferSummaryStatusRevoked || next == LenientTransferSummaryStatusExpired
	case LenientTransferSummaryStatusRevoked:
		return next == LenientTransferSummaryStatusExpired
	}
	return false
}

func (l *LenientTransferSummary) MoveTo(next LenientTransferSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient transfer summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientTransferSummary) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *LenientTransferSummary) WeightedVolume() float64 {
	return math.Round(float64(l.Quantity)*l.Budget*100) / 100
}

func (l *LenientTransferSummary) Copy() *LenientTransferSummary {
	return &LenientTransferSummary{
		Code:      l.Code,
		Label:     l.Label,
		Budget:    l.Budget,
		Quantity:  l.Quantity,
		StartsAt:  l.StartsAt,
		Country:   l.Country,
		PromoCode: l.PromoCode,
		Status:    l.Status,
	}
}

func (l *LenientTransferSummary) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLenientTransferSummary starts a lenient transfer summary in status requested.
func NewLenientTransferSummary(code string, label string) *LenientTransferSummary {
	return &LenientTransferSummary{
		Code:      code,
		Label:     label,
		Budget:    0.0,
		Quantity:  0,
		StartsAt:  0,
		Country:   "",
		PromoCode: "",
		Status:    LenientTransferSummaryStatusRequested,
	}
}

// LenientTransferSummaryStore keeps lenient transfer summaries by code.
type LenientTransferSummaryStore interface {
	Find(code string) (*LenientTransferSummary, bool)
	Save(item *LenientTransferSummary)
	Remove(code string) bool
	List() []*LenientTransferSummary
}

// MemoryLenientTransferSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLenientTransferSummaryStore struct {
	Items map[string]*LenientTransferSummary
	Order []string
}

var _ LenientTransferSummaryStore = (*MemoryLenientTransferSummaryStore)(nil)

func (m *MemoryLenientTransferSummaryStore) Find(code string) (*LenientTransferSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientTransferSummaryStore) Save(item *LenientTransferSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientTransferSummaryStore) Remove(code string) bool {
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

func (m *MemoryLenientTransferSummaryStore) List() []*LenientTransferSummary {
	out := []*LenientTransferSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientTransferSummaryStore() LenientTransferSummaryStore {
	return &MemoryLenientTransferSummaryStore{Items: map[string]*LenientTransferSummary{}, Order: []string{}}
}

// CachedLenientTransferSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLenientTransferSummaryStore struct {
	Inner  LenientTransferSummaryStore
	Cache  *cache.TTLCache[*LenientTransferSummary]
	Hits   int
	Misses int
}

var _ LenientTransferSummaryStore = (*CachedLenientTransferSummaryStore)(nil)

func (c *CachedLenientTransferSummaryStore) Find(code string) (*LenientTransferSummary, bool) {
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

func (c *CachedLenientTransferSummaryStore) Save(item *LenientTransferSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientTransferSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientTransferSummaryStore) List() []*LenientTransferSummary {
	return c.Inner.List()
}

func NewCachedLenientTransferSummaryStore(inner LenientTransferSummaryStore, ttl int, clockValue clock.Clock) LenientTransferSummaryStore {
	return &CachedLenientTransferSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientTransferSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientTransferSummaryQuery selects lenient transfer summaries. Empty fields match all.
type LenientTransferSummaryQuery struct {
	Country   string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (l *LenientTransferSummaryQuery) Matches(item *LenientTransferSummary) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Budget < l.MinBudget {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientTransferSummaryQuery) Apply(items []*LenientTransferSummary) []*LenientTransferSummary {
	matched := collections.Filter(items, func(candidate *LenientTransferSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientTransferSummaries(store LenientTransferSummaryStore, query *LenientTransferSummaryQuery) []*LenientTransferSummary {
	return query.Apply(store.List())
}

// LenientTransferSummaryFactor is one step of the lenient transfer summary calculation.
type LenientTransferSummaryFactor interface {
	Describe() string
	Adjust(item *LenientTransferSummary, value float64) float64
}

type CountryLenientTransferSummaryAdjuster struct {
	Factors map[string]float64
}

var _ LenientTransferSummaryFactor = (*CountryLenientTransferSummaryAdjuster)(nil)

func (c *CountryLenientTransferSummaryAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLenientTransferSummaryAdjuster) Adjust(item *LenientTransferSummary, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedLenientTransferSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientTransferSummaryFactor = (*FlaggedLenientTransferSummaryAdjuster)(nil)

func (f *FlaggedLenientTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientTransferSummaryAdjuster) Adjust(item *LenientTransferSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LenientTransferSummaryBudgetOffsetAdjuster struct {
	Weight float64
}

var _ LenientTransferSummaryFactor = (*LenientTransferSummaryBudgetOffsetAdjuster)(nil)

func (l *LenientTransferSummaryBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", l.Weight)
}

func (l *LenientTransferSummaryBudgetOffsetAdjuster) Adjust(item *LenientTransferSummary, value float64) float64 {
	return value + item.Budget*l.Weight
}

type RoundingLenientTransferSummaryAdjuster struct {
	Step float64
}

var _ LenientTransferSummaryFactor = (*RoundingLenientTransferSummaryAdjuster)(nil)

func (r *RoundingLenientTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientTransferSummaryAdjuster) Adjust(item *LenientTransferSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLenientTransferSummaryAdjuster struct {
	Percent float64
}

var _ LenientTransferSummaryFactor = (*PercentLenientTransferSummaryAdjuster)(nil)

func (p *PercentLenientTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientTransferSummaryAdjuster) Adjust(item *LenientTransferSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LenientTransferSummaryEngine runs the lenient transfer summary steps in order and keeps a trace of each.
type LenientTransferSummaryEngine struct {
	Steps   []LenientTransferSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientTransferSummaryEngine) Run(item *LenientTransferSummary) float64 {
	current := item.WeightedVolume()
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

func (l *LenientTransferSummaryEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientTransferSummaryEngine) EvaluateAll(items []*LenientTransferSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientTransferSummaryEngine(flagsValue *flags.Registry) *LenientTransferSummaryEngine {
	return &LenientTransferSummaryEngine{
		Steps: []LenientTransferSummaryFactor{
			&CountryLenientTransferSummaryAdjuster{Factors: map[string]float64{"online": 1.25, "west": 0.99}},
			&FlaggedLenientTransferSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-transfer-summary-fallback",
				Percent: 2.5,
			},
			&LenientTransferSummaryBudgetOffsetAdjuster{Weight: 1.78},
			&RoundingLenientTransferSummaryAdjuster{Step: 1.0},
			&PercentLenientTransferSummaryAdjuster{Percent: 15.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 77185.8,
	}
}

// LenientTransferSummaryView how screens and exports show a lenient transfer summary.
type LenientTransferSummaryView struct {
	Code          string
	Label         string
	Budget        string
	QuantityText  string
	StartsAt      string
	Country       string
	PromoCodeText string
	StatusLabel   string
}

func ToLenientTransferSummaryView(item *LenientTransferSummary) *LenientTransferSummaryView {
	return &LenientTransferSummaryView{
		Code:          item.Code,
		Label:         item.Label,
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		QuantityText:  strconv.Itoa(item.Quantity),
		StartsAt:      strconv.Itoa(item.StartsAt),
		Country:       item.Country,
		PromoCodeText: text.Truncate(item.PromoCode, 80),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientTransferSummaryViews(items []*LenientTransferSummary) []*LenientTransferSummaryView {
	views := []*LenientTransferSummaryView{}
	for _, item := range items {
		views = append(views, ToLenientTransferSummaryView(item))
	}
	return views
}

func SumLenientTransferSummaryView(view *LenientTransferSummaryView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedBudget + float64(parsedQuantity) + float64(parsedStartsAt), nil
}

// LenientTransferSummaryReport totals of lenient transfer summaries by country.
type LenientTransferSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientTransferSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientTransferSummaryReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientTransferSummaryReport(title string, items []*LenientTransferSummary, clockValue clock.Clock) *LenientTransferSummaryReport {
	groups := collections.GroupBy(items, func(entry *LenientTransferSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientTransferSummary) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientTransferSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LenientTransferSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ClassifyLenientTransferSummary names the band a lenient transfer summary score falls in.
func ClassifyLenientTransferSummary(score float64) string {
	if score < 25.5 {
		return "critical"
	}
	if score < 74.2 {
		return "medium"
	}
	return "watch"
}

// NormalizeLenientTransferSummaryCode puts a lenient transfer summary code in its canonical LTS- form.
func NormalizeLenientTransferSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LTS-") {
		return clean
	}
	return fmt.Sprintf("LTS-%v", strings.ReplaceAll(clean, " ", "-"))
}
