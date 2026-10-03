package variance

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

// LegacyFeeQuotaStatus where a legacy fee quota is in its life cycle.
type LegacyFeeQuotaStatus string

const (
	LegacyFeeQuotaStatusNew     LegacyFeeQuotaStatus = "new"
	LegacyFeeQuotaStatusQueued  LegacyFeeQuotaStatus = "queued"
	LegacyFeeQuotaStatusRunning LegacyFeeQuotaStatus = "running"
	LegacyFeeQuotaStatusDone    LegacyFeeQuotaStatus = "done"
	LegacyFeeQuotaStatusFailed  LegacyFeeQuotaStatus = "failed"
)

// LegacyFeeQuota is one legacy fee quota, with what the planners need to act on it.
type LegacyFeeQuota struct {
	Code        string
	Label       string
	ExternalRef string
	Channel     string
	ListPrice   float64
	Status      LegacyFeeQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyFeeQuota) IsTerminal() bool {
	switch l.Status {
	case LegacyFeeQuotaStatusFailed:
		return true
	}
	return false
}

func (l *LegacyFeeQuota) CanMoveTo(next LegacyFeeQuotaStatus) bool {
	switch l.Status {
	case LegacyFeeQuotaStatusNew:
		switch next {
		case LegacyFeeQuotaStatusQueued, LegacyFeeQuotaStatusDone:
			return true
		}
		return false
	case LegacyFeeQuotaStatusQueued:
		return next == LegacyFeeQuotaStatusRunning
	case LegacyFeeQuotaStatusRunning:
		return next == LegacyFeeQuotaStatusDone || next == LegacyFeeQuotaStatusFailed
	case LegacyFeeQuotaStatusDone:
		return next == LegacyFeeQuotaStatusFailed
	}
	return false
}

func (l *LegacyFeeQuota) MoveTo(next LegacyFeeQuotaStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy fee quota %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyFeeQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *LegacyFeeQuota) MeasuredValue() float64 {
	return l.ListPrice
}

func (l *LegacyFeeQuota) Copy() *LegacyFeeQuota {
	return &LegacyFeeQuota{
		Code:        l.Code,
		Label:       l.Label,
		ExternalRef: l.ExternalRef,
		Channel:     l.Channel,
		ListPrice:   l.ListPrice,
		Status:      l.Status,
	}
}

func (l *LegacyFeeQuota) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyFeeQuota starts a legacy fee quota in status new.
func NewLegacyFeeQuota(code string, label string) *LegacyFeeQuota {
	return &LegacyFeeQuota{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Channel:     "",
		ListPrice:   0.0,
		Status:      LegacyFeeQuotaStatusNew,
	}
}

// LegacyFeeQuotaRule is a rule a legacy fee quota must pass. Check returns its problems, or none.
type LegacyFeeQuotaRule interface {
	Check(item *LegacyFeeQuota) []string
}

type LegacyFeeQuotaListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyFeeQuotaRule = (*LegacyFeeQuotaListPriceRangeRule)(nil)

func (l *LegacyFeeQuotaListPriceRangeRule) Check(item *LegacyFeeQuota) []string {
	value := item.ListPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyFeeQuotaCodePrefixRule struct {
	Prefix string
}

var _ LegacyFeeQuotaRule = (*LegacyFeeQuotaCodePrefixRule)(nil)

func (l *LegacyFeeQuotaCodePrefixRule) Check(item *LegacyFeeQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyFeeQuotaExternalRefLengthRule struct {
	MaxLength int
}

var _ LegacyFeeQuotaRule = (*LegacyFeeQuotaExternalRefLengthRule)(nil)

func (l *LegacyFeeQuotaExternalRefLengthRule) Check(item *LegacyFeeQuota) []string {
	size := len(item.ExternalRef)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyFeeQuotaRequiredChannelRule struct {
	Message string
}

var _ LegacyFeeQuotaRule = (*LegacyFeeQuotaRequiredChannelRule)(nil)

func (l *LegacyFeeQuotaRequiredChannelRule) Check(item *LegacyFeeQuota) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyFeeQuotaValidator runs every rule of a legacy fee quota.
type LegacyFeeQuotaValidator struct {
	Rules []LegacyFeeQuotaRule
}

func (l *LegacyFeeQuotaValidator) Validate(item *LegacyFeeQuota) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyFeeQuotaValidator) RequireValid(item *LegacyFeeQuota) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyFeeQuotaValidator) ValidateAll(items []*LegacyFeeQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyFeeQuotaValidator() *LegacyFeeQuotaValidator {
	return &LegacyFeeQuotaValidator{
		Rules: []LegacyFeeQuotaRule{
			&LegacyFeeQuotaListPriceRangeRule{Min: 3.5, Max: 3968.1},
			&LegacyFeeQuotaCodePrefixRule{Prefix: "ACM"},
			&LegacyFeeQuotaExternalRefLengthRule{MaxLength: 1000},
			&LegacyFeeQuotaRequiredChannelRule{Message: "legacy fee quota needs an entry"},
		},
	}
}

// LegacyFeeQuotaStore keeps legacy fee quotas by code.
type LegacyFeeQuotaStore interface {
	Find(code string) (*LegacyFeeQuota, bool)
	Save(item *LegacyFeeQuota)
	Remove(code string) bool
	List() []*LegacyFeeQuota
}

// MemoryLegacyFeeQuotaStore keeps records in memory, in the order they were first saved.
type MemoryLegacyFeeQuotaStore struct {
	Items map[string]*LegacyFeeQuota
	Order []string
}

var _ LegacyFeeQuotaStore = (*MemoryLegacyFeeQuotaStore)(nil)

func (m *MemoryLegacyFeeQuotaStore) Find(code string) (*LegacyFeeQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyFeeQuotaStore) Save(item *LegacyFeeQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyFeeQuotaStore) Remove(code string) bool {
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

func (m *MemoryLegacyFeeQuotaStore) List() []*LegacyFeeQuota {
	out := []*LegacyFeeQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyFeeQuotaStore() LegacyFeeQuotaStore {
	return &MemoryLegacyFeeQuotaStore{Items: map[string]*LegacyFeeQuota{}, Order: []string{}}
}

// CachedLegacyFeeQuotaStore serves reads from a short-lived cache in front of another store.
type CachedLegacyFeeQuotaStore struct {
	Inner  LegacyFeeQuotaStore
	Cache  *cache.TTLCache[*LegacyFeeQuota]
	Hits   int
	Misses int
}

var _ LegacyFeeQuotaStore = (*CachedLegacyFeeQuotaStore)(nil)

func (c *CachedLegacyFeeQuotaStore) Find(code string) (*LegacyFeeQuota, bool) {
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

func (c *CachedLegacyFeeQuotaStore) Save(item *LegacyFeeQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyFeeQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyFeeQuotaStore) List() []*LegacyFeeQuota {
	return c.Inner.List()
}

func NewCachedLegacyFeeQuotaStore(inner LegacyFeeQuotaStore, ttl int, clockValue clock.Clock) LegacyFeeQuotaStore {
	return &CachedLegacyFeeQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyFeeQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyFeeQuotaQuery selects legacy fee quotas. Empty fields match all.
type LegacyFeeQuotaQuery struct {
	Channel      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *LegacyFeeQuotaQuery) Matches(item *LegacyFeeQuota) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyFeeQuotaQuery) Apply(items []*LegacyFeeQuota) []*LegacyFeeQuota {
	matched := collections.Filter(items, func(candidate *LegacyFeeQuota) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyFeeQuotas(store LegacyFeeQuotaStore, query *LegacyFeeQuotaQuery) []*LegacyFeeQuota {
	return query.Apply(store.List())
}

// LegacyFeeQuotaAdjuster is one step of the legacy fee quota calculation.
type LegacyFeeQuotaAdjuster interface {
	Describe() string
	Adjust(item *LegacyFeeQuota, value float64) float64
}

type LegacyFeeQuotaListPriceOffsetAdjuster struct {
	Weight float64
}

var _ LegacyFeeQuotaAdjuster = (*LegacyFeeQuotaListPriceOffsetAdjuster)(nil)

func (l *LegacyFeeQuotaListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", l.Weight)
}

func (l *LegacyFeeQuotaListPriceOffsetAdjuster) Adjust(item *LegacyFeeQuota, value float64) float64 {
	return value + item.ListPrice*l.Weight
}

type CapLegacyFeeQuotaAdjuster struct {
	Cap float64
}

var _ LegacyFeeQuotaAdjuster = (*CapLegacyFeeQuotaAdjuster)(nil)

func (c *CapLegacyFeeQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyFeeQuotaAdjuster) Adjust(item *LegacyFeeQuota, value float64) float64 {
	return min(value, c.Cap)
}

type PercentLegacyFeeQuotaAdjuster struct {
	Percent float64
}

var _ LegacyFeeQuotaAdjuster = (*PercentLegacyFeeQuotaAdjuster)(nil)

func (p *PercentLegacyFeeQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyFeeQuotaAdjuster) Adjust(item *LegacyFeeQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelLegacyFeeQuotaAdjuster struct {
	Factors map[string]float64
}

var _ LegacyFeeQuotaAdjuster = (*ChannelLegacyFeeQuotaAdjuster)(nil)

func (c *ChannelLegacyFeeQuotaAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelLegacyFeeQuotaAdjuster) Adjust(item *LegacyFeeQuota, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingLegacyFeeQuotaAdjuster struct {
	Step float64
}

var _ LegacyFeeQuotaAdjuster = (*RoundingLegacyFeeQuotaAdjuster)(nil)

func (r *RoundingLegacyFeeQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyFeeQuotaAdjuster) Adjust(item *LegacyFeeQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedLegacyFeeQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyFeeQuotaAdjuster = (*FlaggedLegacyFeeQuotaAdjuster)(nil)

func (f *FlaggedLegacyFeeQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyFeeQuotaAdjuster) Adjust(item *LegacyFeeQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LegacyFeeQuotaEngine runs the legacy fee quota steps in order and keeps a trace of each.
type LegacyFeeQuotaEngine struct {
	Steps   []LegacyFeeQuotaAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyFeeQuotaEngine) Run(item *LegacyFeeQuota) float64 {
	current := item.MeasuredValue()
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

func (l *LegacyFeeQuotaEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyFeeQuotaEngine) EvaluateAll(items []*LegacyFeeQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyFeeQuotaEngine(flagsValue *flags.Registry) *LegacyFeeQuotaEngine {
	return &LegacyFeeQuotaEngine{
		Steps: []LegacyFeeQuotaAdjuster{
			&LegacyFeeQuotaListPriceOffsetAdjuster{Weight: 0.09},
			&CapLegacyFeeQuotaAdjuster{Cap: 41347.0},
			&PercentLegacyFeeQuotaAdjuster{Percent: -24.1},
			&ChannelLegacyFeeQuotaAdjuster{
				Factors: map[string]float64{"retail": 0.71, "west": 0.95, "east": 0.9},
			},
			&RoundingLegacyFeeQuotaAdjuster{Step: 0.05},
			&FlaggedLegacyFeeQuotaAdjuster{Flags: flagsValue, Flag: "legacy-fee-quota-capped", Percent: 8.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 73442.5,
	}
}

// LegacyFeeQuotaView how screens and exports show a legacy fee quota.
type LegacyFeeQuotaView struct {
	Code            string
	Label           string
	ExternalRefText string
	Channel         string
	ListPrice       string
	StatusLabel     string
}

func ToLegacyFeeQuotaView(item *LegacyFeeQuota) *LegacyFeeQuotaView {
	return &LegacyFeeQuotaView{
		Code:            item.Code,
		Label:           item.Label,
		ExternalRefText: text.Truncate(item.ExternalRef, 80),
		Channel:         text.Truncate(item.Channel, 40),
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyFeeQuotaViews(items []*LegacyFeeQuota) []*LegacyFeeQuotaView {
	views := []*LegacyFeeQuotaView{}
	for _, item := range items {
		views = append(views, ToLegacyFeeQuotaView(item))
	}
	return views
}

func SumLegacyFeeQuotaView(view *LegacyFeeQuotaView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// LegacyFeeQuotaReport totals of legacy fee quotas by channel.
type LegacyFeeQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyFeeQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyFeeQuotaReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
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

func BuildLegacyFeeQuotaReport(title string, items []*LegacyFeeQuota, clockValue clock.Clock) *LegacyFeeQuotaReport {
	groups := collections.GroupBy(items, func(entry *LegacyFeeQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyFeeQuota) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyFeeQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func LegacyFeeQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.99
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeLegacyFeeQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLegacyFeeQuotaCode puts a legacy fee quota code in its canonical LFQ- form.
func NormalizeLegacyFeeQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LFQ-") {
		return clean
	}
	return fmt.Sprintf("LFQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeLegacyFeeQuota runs the default retry policy against a probe that succeeds late.
func ProbeLegacyFeeQuota() int {
	policy := retry.DefaultPolicy("legacy-fee-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
