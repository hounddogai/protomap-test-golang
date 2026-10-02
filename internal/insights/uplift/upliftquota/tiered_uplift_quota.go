// Package upliftquota holds the tiered uplift quota records of insights's uplift work, and the rules, stores,
// and calculations around them.
package upliftquota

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

// TieredUpliftQuotaStatus where a tiered uplift quota is in its life cycle.
type TieredUpliftQuotaStatus string

const (
	TieredUpliftQuotaStatusRequested TieredUpliftQuotaStatus = "requested"
	TieredUpliftQuotaStatusGranted   TieredUpliftQuotaStatus = "granted"
	TieredUpliftQuotaStatusRevoked   TieredUpliftQuotaStatus = "revoked"
	TieredUpliftQuotaStatusExpired   TieredUpliftQuotaStatus = "expired"
)

// TieredUpliftQuota is a tiered uplift quota as the uplift team keeps it.
type TieredUpliftQuota struct {
	Code            string
	Title           string
	Aisle           string
	LeadTimeDays    int
	Capacity        int
	MarginRate      float64
	TaxCode         string
	Label           string
	DurationMinutes int
	Source          string
	Status          TieredUpliftQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tuq *TieredUpliftQuota) IsTerminal() bool {
	switch tuq.Status {
	case TieredUpliftQuotaStatusExpired:
		return true
	}
	return false
}

func (tuq *TieredUpliftQuota) CanMoveTo(next TieredUpliftQuotaStatus) bool {
	switch tuq.Status {
	case TieredUpliftQuotaStatusRequested:
		return next == TieredUpliftQuotaStatusGranted
	case TieredUpliftQuotaStatusGranted:
		switch next {
		case TieredUpliftQuotaStatusRevoked:
			return true
		}
		return false
	case TieredUpliftQuotaStatusRevoked:
		return next == TieredUpliftQuotaStatusExpired
	}
	return false
}

func (tuq *TieredUpliftQuota) MoveTo(next TieredUpliftQuotaStatus) error {
	if !tuq.CanMoveTo(next) {
		return fmt.Errorf("tiered uplift quota %v cannot move from %v to %v", tuq.Code, tuq.Status, next)
	}
	tuq.Status = next
	return nil
}

func (tuq *TieredUpliftQuota) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", tuq.Code, tuq.Title)
}

func (tuq *TieredUpliftQuota) ProjectedVolume() float64 {
	return math.Round((float64(tuq.DurationMinutes)-tuq.MarginRate)*100) / 100
}

func (tuq *TieredUpliftQuota) Copy() *TieredUpliftQuota {
	return &TieredUpliftQuota{
		Code:            tuq.Code,
		Title:           tuq.Title,
		Aisle:           tuq.Aisle,
		LeadTimeDays:    tuq.LeadTimeDays,
		Capacity:        tuq.Capacity,
		MarginRate:      tuq.MarginRate,
		TaxCode:         tuq.TaxCode,
		Label:           tuq.Label,
		DurationMinutes: tuq.DurationMinutes,
		Source:          tuq.Source,
		Status:          tuq.Status,
	}
}

func (tuq *TieredUpliftQuota) GroupKey() string {
	return text.Normalize(tuq.Source)
}

// NewTieredUpliftQuota starts a tiered uplift quota in status requested.
func NewTieredUpliftQuota(code string, title string) *TieredUpliftQuota {
	return &TieredUpliftQuota{
		Code:            code,
		Title:           title,
		Aisle:           "",
		LeadTimeDays:    0,
		Capacity:        0,
		MarginRate:      0.0,
		TaxCode:         "",
		Label:           "",
		DurationMinutes: 0,
		Source:          "",
		Status:          TieredUpliftQuotaStatusRequested,
	}
}

// TieredUpliftQuotaRule is a rule a tiered uplift quota must pass. Check returns its problems, or none.
type TieredUpliftQuotaRule interface {
	Check(item *TieredUpliftQuota) []string
}

type TieredUpliftQuotaRequiredCodeRule struct {
	Message string
}

var _ TieredUpliftQuotaRule = (*TieredUpliftQuotaRequiredCodeRule)(nil)

func (tuqrcr *TieredUpliftQuotaRequiredCodeRule) Check(item *TieredUpliftQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tuqrcr.Message}
	}
	return []string{}
}

type TieredUpliftQuotaDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ TieredUpliftQuotaRule = (*TieredUpliftQuotaDurationMinutesRangeRule)(nil)

func (tuqdmrr *TieredUpliftQuotaDurationMinutesRangeRule) Check(item *TieredUpliftQuota) []string {
	value := item.DurationMinutes
	if value < tuqdmrr.Min || value > tuqdmrr.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, tuqdmrr.Min, tuqdmrr.Max)}
	}
	return []string{}
}

type TieredUpliftQuotaLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ TieredUpliftQuotaRule = (*TieredUpliftQuotaLeadTimeDaysRangeRule)(nil)

func (tuqltdrr *TieredUpliftQuotaLeadTimeDaysRangeRule) Check(item *TieredUpliftQuota) []string {
	value := item.LeadTimeDays
	if value < tuqltdrr.Min || value > tuqltdrr.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, tuqltdrr.Min, tuqltdrr.Max)}
	}
	return []string{}
}

type TieredUpliftQuotaCodePrefixRule struct {
	Prefix string
}

var _ TieredUpliftQuotaRule = (*TieredUpliftQuotaCodePrefixRule)(nil)

func (tuqcpr *TieredUpliftQuotaCodePrefixRule) Check(item *TieredUpliftQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tuqcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tuqcpr.Prefix)}
	}
	return []string{}
}

// TieredUpliftQuotaValidator runs every rule of a tiered uplift quota.
type TieredUpliftQuotaValidator struct {
	Rules []TieredUpliftQuotaRule
}

func (tuqv *TieredUpliftQuotaValidator) Validate(item *TieredUpliftQuota) []string {
	problems := []string{}
	for _, rule := range tuqv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tuqv *TieredUpliftQuotaValidator) RequireValid(item *TieredUpliftQuota) error {
	problems := tuqv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tuqv *TieredUpliftQuotaValidator) ValidateAll(items []*TieredUpliftQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tuqv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredUpliftQuotaValidator() *TieredUpliftQuotaValidator {
	return &TieredUpliftQuotaValidator{
		Rules: []TieredUpliftQuotaRule{
			&TieredUpliftQuotaRequiredCodeRule{Message: "tiered uplift quota needs this field"},
			&TieredUpliftQuotaDurationMinutesRangeRule{Min: 32, Max: 64},
			&TieredUpliftQuotaLeadTimeDaysRangeRule{Min: 32, Max: 64},
			&TieredUpliftQuotaCodePrefixRule{Prefix: "X"},
		},
	}
}

// TieredUpliftQuotaStore keeps tiered uplift quotas by code.
type TieredUpliftQuotaStore interface {
	Find(code string) (*TieredUpliftQuota, bool)
	Save(item *TieredUpliftQuota)
	Remove(code string) bool
	List() []*TieredUpliftQuota
}

// MemoryTieredUpliftQuotaStore keeps records in memory, in the order they were first saved.
type MemoryTieredUpliftQuotaStore struct {
	Items map[string]*TieredUpliftQuota
	Order []string
}

var _ TieredUpliftQuotaStore = (*MemoryTieredUpliftQuotaStore)(nil)

func (m *MemoryTieredUpliftQuotaStore) Find(code string) (*TieredUpliftQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredUpliftQuotaStore) Save(item *TieredUpliftQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredUpliftQuotaStore) Remove(code string) bool {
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

func (m *MemoryTieredUpliftQuotaStore) List() []*TieredUpliftQuota {
	out := []*TieredUpliftQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredUpliftQuotaStore() TieredUpliftQuotaStore {
	return &MemoryTieredUpliftQuotaStore{Items: map[string]*TieredUpliftQuota{}, Order: []string{}}
}

// CachedTieredUpliftQuotaStore serves reads from a short-lived cache in front of another store.
type CachedTieredUpliftQuotaStore struct {
	Inner  TieredUpliftQuotaStore
	Cache  *cache.TTLCache[*TieredUpliftQuota]
	Hits   int
	Misses int
}

var _ TieredUpliftQuotaStore = (*CachedTieredUpliftQuotaStore)(nil)

func (c *CachedTieredUpliftQuotaStore) Find(code string) (*TieredUpliftQuota, bool) {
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

func (c *CachedTieredUpliftQuotaStore) Save(item *TieredUpliftQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredUpliftQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredUpliftQuotaStore) List() []*TieredUpliftQuota {
	return c.Inner.List()
}

func NewCachedTieredUpliftQuotaStore(inner TieredUpliftQuotaStore, ttl int, clockValue clock.Clock) TieredUpliftQuotaStore {
	return &CachedTieredUpliftQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredUpliftQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredUpliftQuotaQuery selects tiered uplift quotas. Empty fields match all.
type TieredUpliftQuotaQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (tuqq *TieredUpliftQuotaQuery) Matches(item *TieredUpliftQuota) bool {
	if tuqq.Source != "" && text.Normalize(item.Source) != text.Normalize(tuqq.Source) {
		return false
	}
	if item.MarginRate < tuqq.MinMarginRate {
		return false
	}
	if len(tuqq.Statuses) > 0 && !slices.Contains(tuqq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tuqq *TieredUpliftQuotaQuery) Apply(items []*TieredUpliftQuota) []*TieredUpliftQuota {
	matched := collections.Filter(items, func(candidate *TieredUpliftQuota) bool { return tuqq.Matches(candidate) })
	if tuqq.Limit > 0 && len(matched) > tuqq.Limit {
		return collections.Take(matched, tuqq.Limit)
	}
	return matched
}

func FindTieredUpliftQuotas(store TieredUpliftQuotaStore, query *TieredUpliftQuotaQuery) []*TieredUpliftQuota {
	return query.Apply(store.List())
}

// TieredUpliftQuotaView how screens and exports show a tiered uplift quota.
type TieredUpliftQuotaView struct {
	CodeText        string
	Title           string
	AisleText       string
	LeadTimeDays    string
	Capacity        string
	MarginRate      string
	TaxCodeText     string
	LabelText       string
	DurationMinutes string
	Source          string
	StatusLabel     string
}

func ToTieredUpliftQuotaView(item *TieredUpliftQuota) *TieredUpliftQuotaView {
	return &TieredUpliftQuotaView{
		CodeText:        item.Code,
		Title:           item.Title,
		AisleText:       item.Aisle,
		LeadTimeDays:    strconv.Itoa(item.LeadTimeDays),
		Capacity:        strconv.Itoa(item.Capacity),
		MarginRate:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		TaxCodeText:     text.Truncate(item.TaxCode, 40),
		LabelText:       item.Label,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Source:          item.Source,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredUpliftQuotaViews(items []*TieredUpliftQuota) []*TieredUpliftQuotaView {
	views := []*TieredUpliftQuotaView{}
	for _, item := range items {
		views = append(views, ToTieredUpliftQuotaView(item))
	}
	return views
}

func SumTieredUpliftQuotaView(view *TieredUpliftQuotaView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedCapacity) + parsedMarginRate, nil
}

// TieredUpliftQuotaReport totals of tiered uplift quotas by source.
type TieredUpliftQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tuqr *TieredUpliftQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tuqr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tuqr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tuqr *TieredUpliftQuotaReport) Render() string {
	tableValue := table.NewTable(tuqr.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tuqr.Totals)) {
		total := tuqr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tuqr.Totals)) {
		total := tuqr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tuqr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredUpliftQuotaReport(title string, items []*TieredUpliftQuota, clockValue clock.Clock) *TieredUpliftQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &TieredUpliftQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func TieredUpliftQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeTieredUpliftQuota runs the default retry policy against a probe that succeeds late.
func ProbeTieredUpliftQuota() int {
	policy := retry.DefaultPolicy("tiered-uplift-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TieredUpliftQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeTieredUpliftQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
