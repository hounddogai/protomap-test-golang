package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldAllocationStatus where a payout hold allocation is in its life cycle.
type PayoutHoldAllocationStatus string

const (
	PayoutHoldAllocationStatusDraft     PayoutHoldAllocationStatus = "draft"
	PayoutHoldAllocationStatusPending   PayoutHoldAllocationStatus = "pending"
	PayoutHoldAllocationStatusActive    PayoutHoldAllocationStatus = "active"
	PayoutHoldAllocationStatusSuspended PayoutHoldAllocationStatus = "suspended"
	PayoutHoldAllocationStatusClosed    PayoutHoldAllocationStatus = "closed"
)

// PayoutHoldAllocation is a payout hold allocation as the payout hold team keeps it.
type PayoutHoldAllocation struct {
	Code   string
	Title  string
	Score  float64
	Ratio  float64
	Label  string
	Status PayoutHoldAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldAllocation) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldAllocationStatusClosed:
		return true
	}
	return false
}

func (p *PayoutHoldAllocation) CanMoveTo(next PayoutHoldAllocationStatus) bool {
	switch p.Status {
	case PayoutHoldAllocationStatusDraft:
		return next == PayoutHoldAllocationStatusPending
	case PayoutHoldAllocationStatusPending:
		switch next {
		case PayoutHoldAllocationStatusSuspended, PayoutHoldAllocationStatusClosed:
			return true
		}
		return false
	case PayoutHoldAllocationStatusActive:
		return next == PayoutHoldAllocationStatusSuspended || next == PayoutHoldAllocationStatusClosed
	case PayoutHoldAllocationStatusSuspended:
		switch next {
		case PayoutHoldAllocationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldAllocation) MoveTo(next PayoutHoldAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PayoutHoldAllocation) ProjectedTotal() float64 {
	return math.Round(p.Score*p.Ratio*100) / 100
}

func (p *PayoutHoldAllocation) Copy() *PayoutHoldAllocation {
	return &PayoutHoldAllocation{
		Code:   p.Code,
		Title:  p.Title,
		Score:  p.Score,
		Ratio:  p.Ratio,
		Label:  p.Label,
		Status: p.Status,
	}
}

func (p *PayoutHoldAllocation) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPayoutHoldAllocation starts a payout hold allocation in status draft.
func NewPayoutHoldAllocation(code string, title string) *PayoutHoldAllocation {
	return &PayoutHoldAllocation{
		Code:   code,
		Title:  title,
		Score:  0.0,
		Ratio:  0.0,
		Label:  "",
		Status: PayoutHoldAllocationStatusDraft,
	}
}

// PayoutHoldAllocationRule is a rule a payout hold allocation must pass. Check returns its problems, or none.
type PayoutHoldAllocationRule interface {
	Check(item *PayoutHoldAllocation) []string
}

type PayoutHoldAllocationScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldAllocationRule = (*PayoutHoldAllocationScoreRangeRule)(nil)

func (p *PayoutHoldAllocationScoreRangeRule) Check(item *PayoutHoldAllocation) []string {
	value := item.Score
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldAllocationRequiredTitleRule struct {
	Message string
}

var _ PayoutHoldAllocationRule = (*PayoutHoldAllocationRequiredTitleRule)(nil)

func (p *PayoutHoldAllocationRequiredTitleRule) Check(item *PayoutHoldAllocation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldAllocationRequiredLabelRule struct {
	Message string
}

var _ PayoutHoldAllocationRule = (*PayoutHoldAllocationRequiredLabelRule)(nil)

func (p *PayoutHoldAllocationRequiredLabelRule) Check(item *PayoutHoldAllocation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldAllocationValidator runs every rule of a payout hold allocation.
type PayoutHoldAllocationValidator struct {
	Rules []PayoutHoldAllocationRule
}

func (p *PayoutHoldAllocationValidator) Validate(item *PayoutHoldAllocation) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldAllocationValidator) RequireValid(item *PayoutHoldAllocation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldAllocationValidator) ValidateAll(items []*PayoutHoldAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldAllocationValidator() *PayoutHoldAllocationValidator {
	return &PayoutHoldAllocationValidator{
		Rules: []PayoutHoldAllocationRule{
			&PayoutHoldAllocationScoreRangeRule{Min: 7.8, Max: 4784.7},
			&PayoutHoldAllocationRequiredTitleRule{Message: "payout hold allocation needs an entry"},
			&PayoutHoldAllocationRequiredLabelRule{Message: "payout hold allocation needs an entry"},
		},
	}
}

// PayoutHoldAllocationStore keeps payout hold allocations by code.
type PayoutHoldAllocationStore interface {
	Find(code string) (*PayoutHoldAllocation, bool)
	Save(item *PayoutHoldAllocation)
	Remove(code string) bool
	List() []*PayoutHoldAllocation
}

// MemoryPayoutHoldAllocationStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldAllocationStore struct {
	Items map[string]*PayoutHoldAllocation
	Order []string
}

var _ PayoutHoldAllocationStore = (*MemoryPayoutHoldAllocationStore)(nil)

func (m *MemoryPayoutHoldAllocationStore) Find(code string) (*PayoutHoldAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldAllocationStore) Save(item *PayoutHoldAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldAllocationStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldAllocationStore) List() []*PayoutHoldAllocation {
	out := []*PayoutHoldAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldAllocationStore() PayoutHoldAllocationStore {
	return &MemoryPayoutHoldAllocationStore{Items: map[string]*PayoutHoldAllocation{}, Order: []string{}}
}

// CachedPayoutHoldAllocationStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldAllocationStore struct {
	Inner  PayoutHoldAllocationStore
	Cache  *cache.TTLCache[*PayoutHoldAllocation]
	Hits   int
	Misses int
}

var _ PayoutHoldAllocationStore = (*CachedPayoutHoldAllocationStore)(nil)

func (c *CachedPayoutHoldAllocationStore) Find(code string) (*PayoutHoldAllocation, bool) {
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

func (c *CachedPayoutHoldAllocationStore) Save(item *PayoutHoldAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldAllocationStore) List() []*PayoutHoldAllocation {
	return c.Inner.List()
}

func NewCachedPayoutHoldAllocationStore(inner PayoutHoldAllocationStore, ttl int, clockValue clock.Clock) PayoutHoldAllocationStore {
	return &CachedPayoutHoldAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldAllocation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldAllocationQuery selects payout hold allocations. Empty fields match all.
type PayoutHoldAllocationQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldAllocationQuery) Matches(item *PayoutHoldAllocation) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Score < p.MinScore {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldAllocationQuery) Apply(items []*PayoutHoldAllocation) []*PayoutHoldAllocation {
	matched := collections.Filter(items, func(candidate *PayoutHoldAllocation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldAllocations(store PayoutHoldAllocationStore, query *PayoutHoldAllocationQuery) []*PayoutHoldAllocation {
	return query.Apply(store.List())
}

// PayoutHoldAllocationModifier is one step of the payout hold allocation calculation.
type PayoutHoldAllocationModifier interface {
	Describe() string
	Adjust(item *PayoutHoldAllocation, value float64) float64
}

type TitlePayoutHoldAllocationAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldAllocationModifier = (*TitlePayoutHoldAllocationAdjuster)(nil)

func (tphaa *TitlePayoutHoldAllocationAdjuster) Describe() string {
	return "by title"
}

func (tphaa *TitlePayoutHoldAllocationAdjuster) Adjust(item *PayoutHoldAllocation, value float64) float64 {
	factor, ok := tphaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPayoutHoldAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldAllocationModifier = (*FlaggedPayoutHoldAllocationAdjuster)(nil)

func (f *FlaggedPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldAllocationAdjuster) Adjust(item *PayoutHoldAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPayoutHoldAllocationAdjuster struct {
	Minimum float64
}

var _ PayoutHoldAllocationModifier = (*MinimumPayoutHoldAllocationAdjuster)(nil)

func (m *MinimumPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldAllocationAdjuster) Adjust(item *PayoutHoldAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PayoutHoldAllocationEngine runs the payout hold allocation steps in order and keeps a trace of each.
type PayoutHoldAllocationEngine struct {
	Steps   []PayoutHoldAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldAllocationEngine) Evaluate(item *PayoutHoldAllocation) float64 {
	current := item.ProjectedTotal()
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

func (p *PayoutHoldAllocationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldAllocationEngine) EvaluateAll(items []*PayoutHoldAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPayoutHoldAllocationEngine(flagsValue *flags.Registry) *PayoutHoldAllocationEngine {
	return &PayoutHoldAllocationEngine{
		Steps: []PayoutHoldAllocationModifier{
			&TitlePayoutHoldAllocationAdjuster{Factors: map[string]float64{"central": 1.17, "east": 1.19}},
			&FlaggedPayoutHoldAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "payout-hold-allocation-scheduled",
				Percent: -4.4,
			},
			&MinimumPayoutHoldAllocationAdjuster{Minimum: 41.9},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 57834.4,
	}
}

// PayoutHoldAllocationView how screens and exports show a payout hold allocation.
type PayoutHoldAllocationView struct {
	Code        string
	Title       string
	ScoreText   string
	RatioText   string
	Label       string
	StatusLabel string
}

func ToPayoutHoldAllocationView(item *PayoutHoldAllocation) *PayoutHoldAllocationView {
	return &PayoutHoldAllocationView{
		Code:        text.Truncate(item.Code, 80),
		Title:       text.Truncate(item.Title, 64),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Label:       item.Label,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldAllocationViews(items []*PayoutHoldAllocation) []*PayoutHoldAllocationView {
	views := []*PayoutHoldAllocationView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldAllocationView(item))
	}
	return views
}

func SumPayoutHoldAllocationView(view *PayoutHoldAllocationView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedScore + parsedRatio, nil
}

// PayoutHoldAllocationReport totals of payout hold allocations by title.
type PayoutHoldAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldAllocationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPayoutHoldAllocationReport(title string, items []*PayoutHoldAllocation, clockValue clock.Clock) *PayoutHoldAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &PayoutHoldAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePayoutHoldAllocation runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldAllocation() int {
	policy := retry.DefaultPolicy("payout-hold-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PayoutHoldAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizePayoutHoldAllocationCode puts a payout hold allocation code in its canonical PHA- form.
func NormalizePayoutHoldAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHA-") {
		return clean
	}
	return fmt.Sprintf("PHA-%v", strings.ReplaceAll(clean, " ", "-"))
}
