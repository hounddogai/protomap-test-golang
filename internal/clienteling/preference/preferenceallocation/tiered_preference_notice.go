package preferenceallocation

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

// TieredPreferenceNoticeStatus where a tiered preference notice is in its life cycle.
type TieredPreferenceNoticeStatus string

const (
	TieredPreferenceNoticeStatusRequested TieredPreferenceNoticeStatus = "requested"
	TieredPreferenceNoticeStatusGranted   TieredPreferenceNoticeStatus = "granted"
	TieredPreferenceNoticeStatusRevoked   TieredPreferenceNoticeStatus = "revoked"
	TieredPreferenceNoticeStatusExpired   TieredPreferenceNoticeStatus = "expired"
)

// TieredPreferenceNotice is one tiered preference notice, with what the planners need to act on it.
type TieredPreferenceNotice struct {
	Code     string
	Title    string
	Timezone string
	Version  int
	Segment  string
	Label    string
	Currency string
	VendorID string
	Status   TieredPreferenceNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpn *TieredPreferenceNotice) IsTerminal() bool {
	switch tpn.Status {
	case TieredPreferenceNoticeStatusExpired:
		return true
	}
	return false
}

func (tpn *TieredPreferenceNotice) CanMoveTo(next TieredPreferenceNoticeStatus) bool {
	switch tpn.Status {
	case TieredPreferenceNoticeStatusRequested:
		return next == TieredPreferenceNoticeStatusExpired
	case TieredPreferenceNoticeStatusGranted:
		switch next {
		case TieredPreferenceNoticeStatusExpired:
			return true
		}
		return false
	case TieredPreferenceNoticeStatusRevoked:
		return next == TieredPreferenceNoticeStatusExpired
	}
	return false
}

func (tpn *TieredPreferenceNotice) MoveTo(next TieredPreferenceNoticeStatus) error {
	if !tpn.CanMoveTo(next) {
		return fmt.Errorf("tiered preference notice %v cannot move from %v to %v", tpn.Code, tpn.Status, next)
	}
	tpn.Status = next
	tpn.Version += 1
	return nil
}

func (tpn *TieredPreferenceNotice) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "tiered preference notice", tpn.Code)
}

func (tpn *TieredPreferenceNotice) MeasuredValue() float64 {
	return float64(tpn.Version)
}

func (tpn *TieredPreferenceNotice) Copy() *TieredPreferenceNotice {
	return &TieredPreferenceNotice{
		Code:     tpn.Code,
		Title:    tpn.Title,
		Timezone: tpn.Timezone,
		Version:  tpn.Version,
		Segment:  tpn.Segment,
		Label:    tpn.Label,
		Currency: tpn.Currency,
		VendorID: tpn.VendorID,
		Status:   tpn.Status,
	}
}

func (tpn *TieredPreferenceNotice) GroupKey() string {
	return text.Normalize(tpn.Segment)
}

// NewTieredPreferenceNotice starts a tiered preference notice in status requested.
func NewTieredPreferenceNotice(code string, title string) *TieredPreferenceNotice {
	return &TieredPreferenceNotice{
		Code:     code,
		Title:    title,
		Timezone: "",
		Version:  0,
		Segment:  "",
		Label:    "",
		Currency: "",
		VendorID: "",
		Status:   TieredPreferenceNoticeStatusRequested,
	}
}

// TieredPreferenceNoticeRule is a rule a tiered preference notice must pass. Check returns its problems, or
// none.
type TieredPreferenceNoticeRule interface {
	Check(item *TieredPreferenceNotice) []string
}

type TieredPreferenceNoticeRequiredTimezoneRule struct {
	Message string
}

var _ TieredPreferenceNoticeRule = (*TieredPreferenceNoticeRequiredTimezoneRule)(nil)

func (tpnrtr *TieredPreferenceNoticeRequiredTimezoneRule) Check(item *TieredPreferenceNotice) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{tpnrtr.Message}
	}
	return []string{}
}

type TieredPreferenceNoticeRequiredTitleRule struct {
	Message string
}

var _ TieredPreferenceNoticeRule = (*TieredPreferenceNoticeRequiredTitleRule)(nil)

func (tpnrtr *TieredPreferenceNoticeRequiredTitleRule) Check(item *TieredPreferenceNotice) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tpnrtr.Message}
	}
	return []string{}
}

type TieredPreferenceNoticeCodePrefixRule struct {
	Prefix string
}

var _ TieredPreferenceNoticeRule = (*TieredPreferenceNoticeCodePrefixRule)(nil)

func (tpncpr *TieredPreferenceNoticeCodePrefixRule) Check(item *TieredPreferenceNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tpncpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tpncpr.Prefix)}
	}
	return []string{}
}

type TieredPreferenceNoticeRequiredSegmentRule struct {
	Message string
}

var _ TieredPreferenceNoticeRule = (*TieredPreferenceNoticeRequiredSegmentRule)(nil)

func (tpnrsr *TieredPreferenceNoticeRequiredSegmentRule) Check(item *TieredPreferenceNotice) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{tpnrsr.Message}
	}
	return []string{}
}

// TieredPreferenceNoticeValidator runs every rule of a tiered preference notice.
type TieredPreferenceNoticeValidator struct {
	Rules []TieredPreferenceNoticeRule
}

func (tpnv *TieredPreferenceNoticeValidator) Validate(item *TieredPreferenceNotice) []string {
	problems := []string{}
	for _, rule := range tpnv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tpnv *TieredPreferenceNoticeValidator) RequireValid(item *TieredPreferenceNotice) error {
	problems := tpnv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpnv *TieredPreferenceNoticeValidator) ValidateAll(items []*TieredPreferenceNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpnv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPreferenceNoticeValidator() *TieredPreferenceNoticeValidator {
	return &TieredPreferenceNoticeValidator{
		Rules: []TieredPreferenceNoticeRule{
			&TieredPreferenceNoticeRequiredTimezoneRule{Message: "tiered preference notice needs an entry"},
			&TieredPreferenceNoticeRequiredTitleRule{Message: "tiered preference notice needs a value"},
			&TieredPreferenceNoticeCodePrefixRule{Prefix: "REF"},
			&TieredPreferenceNoticeRequiredSegmentRule{Message: "tiered preference notice needs an entry"},
		},
	}
}

// TieredPreferenceNoticeStore keeps tiered preference notices by code.
type TieredPreferenceNoticeStore interface {
	Find(code string) (*TieredPreferenceNotice, bool)
	Save(item *TieredPreferenceNotice)
	Remove(code string) bool
	List() []*TieredPreferenceNotice
}

// MemoryTieredPreferenceNoticeStore keeps records in memory, in the order they were first saved.
type MemoryTieredPreferenceNoticeStore struct {
	Items map[string]*TieredPreferenceNotice
	Order []string
}

var _ TieredPreferenceNoticeStore = (*MemoryTieredPreferenceNoticeStore)(nil)

func (m *MemoryTieredPreferenceNoticeStore) Find(code string) (*TieredPreferenceNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPreferenceNoticeStore) Save(item *TieredPreferenceNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPreferenceNoticeStore) Remove(code string) bool {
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

func (m *MemoryTieredPreferenceNoticeStore) List() []*TieredPreferenceNotice {
	out := []*TieredPreferenceNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPreferenceNoticeStore() TieredPreferenceNoticeStore {
	return &MemoryTieredPreferenceNoticeStore{Items: map[string]*TieredPreferenceNotice{}, Order: []string{}}
}

// CachedTieredPreferenceNoticeStore serves reads from a short-lived cache in front of another store.
type CachedTieredPreferenceNoticeStore struct {
	Inner  TieredPreferenceNoticeStore
	Cache  *cache.TTLCache[*TieredPreferenceNotice]
	Hits   int
	Misses int
}

var _ TieredPreferenceNoticeStore = (*CachedTieredPreferenceNoticeStore)(nil)

func (c *CachedTieredPreferenceNoticeStore) Find(code string) (*TieredPreferenceNotice, bool) {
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

func (c *CachedTieredPreferenceNoticeStore) Save(item *TieredPreferenceNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPreferenceNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPreferenceNoticeStore) List() []*TieredPreferenceNotice {
	return c.Inner.List()
}

func NewCachedTieredPreferenceNoticeStore(inner TieredPreferenceNoticeStore, ttl int, clockValue clock.Clock) TieredPreferenceNoticeStore {
	return &CachedTieredPreferenceNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPreferenceNotice](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPreferenceNoticeQuery selects tiered preference notices. Empty fields match all.
type TieredPreferenceNoticeQuery struct {
	Segment    string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (tpnq *TieredPreferenceNoticeQuery) Matches(item *TieredPreferenceNotice) bool {
	if tpnq.Segment != "" && text.Normalize(item.Segment) != text.Normalize(tpnq.Segment) {
		return false
	}
	if item.Version < tpnq.MinVersion {
		return false
	}
	if len(tpnq.Statuses) > 0 && !slices.Contains(tpnq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpnq *TieredPreferenceNoticeQuery) Apply(items []*TieredPreferenceNotice) []*TieredPreferenceNotice {
	matched := collections.Filter(items, func(candidate *TieredPreferenceNotice) bool { return tpnq.Matches(candidate) })
	if tpnq.Limit > 0 && len(matched) > tpnq.Limit {
		return collections.Take(matched, tpnq.Limit)
	}
	return matched
}

func FindTieredPreferenceNotices(store TieredPreferenceNoticeStore, query *TieredPreferenceNoticeQuery) []*TieredPreferenceNotice {
	return query.Apply(store.List())
}

// TieredPreferenceNoticeStep is one step of the tiered preference notice calculation.
type TieredPreferenceNoticeStep interface {
	Describe() string
	Adjust(item *TieredPreferenceNotice, value float64) float64
}

type PercentTieredPreferenceNoticeAdjuster struct {
	Percent float64
}

var _ TieredPreferenceNoticeStep = (*PercentTieredPreferenceNoticeAdjuster)(nil)

func (p *PercentTieredPreferenceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredPreferenceNoticeAdjuster) Adjust(item *TieredPreferenceNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPreferenceNoticeVersionOffsetAdjuster struct {
	Weight float64
}

var _ TieredPreferenceNoticeStep = (*TieredPreferenceNoticeVersionOffsetAdjuster)(nil)

func (tpnvoa *TieredPreferenceNoticeVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", tpnvoa.Weight)
}

func (tpnvoa *TieredPreferenceNoticeVersionOffsetAdjuster) Adjust(item *TieredPreferenceNotice, value float64) float64 {
	return value + float64(item.Version)*tpnvoa.Weight
}

type TieredTieredPreferenceNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredPreferenceNoticeStep = (*TieredTieredPreferenceNoticeAdjuster)(nil)

func (ttpna *TieredTieredPreferenceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttpna.Bounds))
}

func (ttpna *TieredTieredPreferenceNoticeAdjuster) Adjust(item *TieredPreferenceNotice, value float64) float64 {
	for index := range len(ttpna.Bounds) {
		if value <= ttpna.Bounds[index] && index < len(ttpna.Rates) {
			return value * ttpna.Rates[index]
		}
	}
	return value
}

type MinimumTieredPreferenceNoticeAdjuster struct {
	Minimum float64
}

var _ TieredPreferenceNoticeStep = (*MinimumTieredPreferenceNoticeAdjuster)(nil)

func (m *MinimumTieredPreferenceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredPreferenceNoticeAdjuster) Adjust(item *TieredPreferenceNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTieredPreferenceNoticeAdjuster struct {
	Step float64
}

var _ TieredPreferenceNoticeStep = (*RoundingTieredPreferenceNoticeAdjuster)(nil)

func (r *RoundingTieredPreferenceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredPreferenceNoticeAdjuster) Adjust(item *TieredPreferenceNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TieredPreferenceNoticeEngine runs the tiered preference notice steps in order and keeps a trace of each.
type TieredPreferenceNoticeEngine struct {
	Steps   []TieredPreferenceNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpne *TieredPreferenceNoticeEngine) Compute(item *TieredPreferenceNotice) float64 {
	current := item.MeasuredValue()
	tpne.Trace = []string{}
	for index := range len(tpne.Steps) {
		step := tpne.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tpne.Trace = append(tpne.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tpne.Floor {
		return tpne.Floor
	}
	if current > tpne.Ceiling {
		return tpne.Ceiling
	}
	return current
}

func (tpne *TieredPreferenceNoticeEngine) Explain() string {
	return strings.Join(tpne.Trace, "\n")
}

func (tpne *TieredPreferenceNoticeEngine) EvaluateAll(items []*TieredPreferenceNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpne.Compute(item)
	}
	return results
}

func DefaultTieredPreferenceNoticeEngine() *TieredPreferenceNoticeEngine {
	return &TieredPreferenceNoticeEngine{
		Steps: []TieredPreferenceNoticeStep{
			&PercentTieredPreferenceNoticeAdjuster{Percent: -14.7},
			&TieredPreferenceNoticeVersionOffsetAdjuster{Weight: 0.6},
			&TieredTieredPreferenceNoticeAdjuster{
				Bounds: []float64{4881.0, 5858.0, 6153.0},
				Rates:  []float64{1.16, 1.17, 1.03},
			},
			&MinimumTieredPreferenceNoticeAdjuster{Minimum: 41.9},
			&RoundingTieredPreferenceNoticeAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 57951.9,
	}
}

// TieredPreferenceNoticeReport totals of tiered preference notices by segment.
type TieredPreferenceNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tpnr *TieredPreferenceNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tpnr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tpnr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tpnr *TieredPreferenceNoticeReport) Render() string {
	tableValue := table.NewTable(tpnr.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tpnr.Totals)) {
		total := tpnr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tpnr.Totals)) {
		total := tpnr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tpnr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredPreferenceNoticeReport(title string, items []*TieredPreferenceNotice, clockValue clock.Clock) *TieredPreferenceNoticeReport {
	groups := collections.GroupBy(items, func(entry *TieredPreferenceNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredPreferenceNotice) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredPreferenceNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredPreferenceNoticeBudgetFit counts how many amounts fit in a budget of 59575.0, in order.
func TieredPreferenceNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59575.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TieredPreferenceNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeTieredPreferenceNotice runs the default retry policy against a probe that succeeds late.
func ProbeTieredPreferenceNotice() int {
	policy := retry.DefaultPolicy("tiered-preference-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
