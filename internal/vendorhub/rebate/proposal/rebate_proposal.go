// Package proposal holds the rebate proposal records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateProposalStatus where a rebate proposal is in its life cycle.
type RebateProposalStatus string

const (
	RebateProposalStatusNew     RebateProposalStatus = "new"
	RebateProposalStatusQueued  RebateProposalStatus = "queued"
	RebateProposalStatusRunning RebateProposalStatus = "running"
	RebateProposalStatusDone    RebateProposalStatus = "done"
	RebateProposalStatusFailed  RebateProposalStatus = "failed"
)

// RebateProposal is one rebate proposal, with what the planners need to act on it.
type RebateProposal struct {
	Code        string
	Label       string
	EndsAt      int
	Currency    string
	BasketSize  int
	Ratio       float64
	Retries     int
	ExternalRef string
	StoreID     string
	Source      string
	Status      RebateProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateProposal) IsTerminal() bool {
	switch r.Status {
	case RebateProposalStatusFailed:
		return true
	}
	return false
}

func (r *RebateProposal) CanMoveTo(next RebateProposalStatus) bool {
	switch r.Status {
	case RebateProposalStatusNew:
		switch next {
		case RebateProposalStatusRunning:
			return true
		}
		return false
	case RebateProposalStatusQueued:
		switch next {
		case RebateProposalStatusRunning, RebateProposalStatusFailed:
			return true
		}
		return false
	case RebateProposalStatusRunning:
		return next == RebateProposalStatusFailed
	case RebateProposalStatusDone:
		return next == RebateProposalStatusFailed
	}
	return false
}

func (r *RebateProposal) MoveTo(next RebateProposalStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate proposal %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RebateProposal) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RebateProposal) EffectiveVolume() float64 {
	return math.Round((float64(r.Retries)+float64(r.BasketSize))*100) / 100
}

func (r *RebateProposal) Copy() *RebateProposal {
	return &RebateProposal{
		Code:        r.Code,
		Label:       r.Label,
		EndsAt:      r.EndsAt,
		Currency:    r.Currency,
		BasketSize:  r.BasketSize,
		Ratio:       r.Ratio,
		Retries:     r.Retries,
		ExternalRef: r.ExternalRef,
		StoreID:     r.StoreID,
		Source:      r.Source,
		Status:      r.Status,
	}
}

func (r *RebateProposal) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRebateProposal starts a rebate proposal in status new.
func NewRebateProposal(code string, label string) *RebateProposal {
	return &RebateProposal{
		Code:        code,
		Label:       label,
		EndsAt:      0,
		Currency:    "",
		BasketSize:  0,
		Ratio:       0.0,
		Retries:     0,
		ExternalRef: "",
		StoreID:     "",
		Source:      "",
		Status:      RebateProposalStatusNew,
	}
}

// RebateProposalRule is a rule a rebate proposal must pass. Check returns its problems, or none.
type RebateProposalRule interface {
	Check(item *RebateProposal) []string
}

type RebateProposalRetriesRangeRule struct {
	Min int
	Max int
}

var _ RebateProposalRule = (*RebateProposalRetriesRangeRule)(nil)

func (r *RebateProposalRetriesRangeRule) Check(item *RebateProposal) []string {
	value := item.Retries
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RebateProposalCodePrefixRule struct {
	Prefix string
}

var _ RebateProposalRule = (*RebateProposalCodePrefixRule)(nil)

func (r *RebateProposalCodePrefixRule) Check(item *RebateProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateProposalAllowedStoreIDRule struct {
	Allowed []string
}

var _ RebateProposalRule = (*RebateProposalAllowedStoreIDRule)(nil)

func (r *RebateProposalAllowedStoreIDRule) Check(item *RebateProposal) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is duplicated", item.StoreID)}
	}
	return []string{}
}

type RebateProposalEndsAtRangeRule struct {
	Min int
	Max int
}

var _ RebateProposalRule = (*RebateProposalEndsAtRangeRule)(nil)

func (r *RebateProposalEndsAtRangeRule) Check(item *RebateProposal) []string {
	value := item.EndsAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RebateProposalValidator runs every rule of a rebate proposal.
type RebateProposalValidator struct {
	Rules []RebateProposalRule
}

func (r *RebateProposalValidator) Validate(item *RebateProposal) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateProposalValidator) RequireValid(item *RebateProposal) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateProposalValidator) ValidateAll(items []*RebateProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateProposalValidator() *RebateProposalValidator {
	return &RebateProposalValidator{
		Rules: []RebateProposalRule{
			&RebateProposalRetriesRangeRule{Min: 64, Max: 3600},
			&RebateProposalCodePrefixRule{Prefix: "OPS"},
			&RebateProposalAllowedStoreIDRule{Allowed: []string{"seasonal", "default", "rolling"}},
			&RebateProposalEndsAtRangeRule{Min: 255, Max: 3600},
		},
	}
}

// RebateProposalStore keeps rebate proposals by code.
type RebateProposalStore interface {
	Find(code string) (*RebateProposal, bool)
	Save(item *RebateProposal)
	Remove(code string) bool
	List() []*RebateProposal
}

// MemoryRebateProposalStore keeps records in memory, in the order they were first saved.
type MemoryRebateProposalStore struct {
	Items map[string]*RebateProposal
	Order []string
}

var _ RebateProposalStore = (*MemoryRebateProposalStore)(nil)

func (m *MemoryRebateProposalStore) Find(code string) (*RebateProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateProposalStore) Save(item *RebateProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateProposalStore) Remove(code string) bool {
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

func (m *MemoryRebateProposalStore) List() []*RebateProposal {
	out := []*RebateProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateProposalStore() RebateProposalStore {
	return &MemoryRebateProposalStore{Items: map[string]*RebateProposal{}, Order: []string{}}
}

// CachedRebateProposalStore serves reads from a short-lived cache in front of another store.
type CachedRebateProposalStore struct {
	Inner  RebateProposalStore
	Cache  *cache.TTLCache[*RebateProposal]
	Hits   int
	Misses int
}

var _ RebateProposalStore = (*CachedRebateProposalStore)(nil)

func (c *CachedRebateProposalStore) Find(code string) (*RebateProposal, bool) {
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

func (c *CachedRebateProposalStore) Save(item *RebateProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateProposalStore) List() []*RebateProposal {
	return c.Inner.List()
}

func NewCachedRebateProposalStore(inner RebateProposalStore, ttl int, clockValue clock.Clock) RebateProposalStore {
	return &CachedRebateProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateProposalQuery selects rebate proposals. Empty fields match all.
type RebateProposalQuery struct {
	Source     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (r *RebateProposalQuery) Matches(item *RebateProposal) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Retries < r.MinRetries {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateProposalQuery) Apply(items []*RebateProposal) []*RebateProposal {
	matched := collections.Filter(items, func(candidate *RebateProposal) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateProposals(store RebateProposalStore, query *RebateProposalQuery) []*RebateProposal {
	return query.Apply(store.List())
}

// RebateProposalStep is one step of the rebate proposal calculation.
type RebateProposalStep interface {
	Describe() string
	Adjust(item *RebateProposal, value float64) float64
}

type MinimumRebateProposalAdjuster struct {
	Minimum float64
}

var _ RebateProposalStep = (*MinimumRebateProposalAdjuster)(nil)

func (m *MinimumRebateProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateProposalAdjuster) Adjust(item *RebateProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingRebateProposalAdjuster struct {
	Step float64
}

var _ RebateProposalStep = (*RoundingRebateProposalAdjuster)(nil)

func (r *RoundingRebateProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateProposalAdjuster) Adjust(item *RebateProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRebateProposalAdjuster struct {
	Cap float64
}

var _ RebateProposalStep = (*CapRebateProposalAdjuster)(nil)

func (c *CapRebateProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateProposalAdjuster) Adjust(item *RebateProposal, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRebateProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateProposalStep = (*TieredRebateProposalAdjuster)(nil)

func (trpa *TieredRebateProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trpa.Bounds))
}

func (trpa *TieredRebateProposalAdjuster) Adjust(item *RebateProposal, value float64) float64 {
	for index := range len(trpa.Bounds) {
		if value <= trpa.Bounds[index] && index < len(trpa.Rates) {
			return value * trpa.Rates[index]
		}
	}
	return value
}

// RebateProposalEngine runs the rebate proposal steps in order and keeps a trace of each.
type RebateProposalEngine struct {
	Steps   []RebateProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateProposalEngine) Price(item *RebateProposal) float64 {
	current := item.EffectiveVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateProposalEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateProposalEngine) EvaluateAll(items []*RebateProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRebateProposalEngine() *RebateProposalEngine {
	return &RebateProposalEngine{
		Steps: []RebateProposalStep{
			&MinimumRebateProposalAdjuster{Minimum: 4.6},
			&RoundingRebateProposalAdjuster{Step: 0.5},
			&CapRebateProposalAdjuster{Cap: 32060.0},
			&TieredRebateProposalAdjuster{
				Bounds: []float64{3218.0, 5068.0, 6241.0},
				Rates:  []float64{0.83, 0.82, 1.09},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 37476.2,
	}
}

// RebateProposalView how screens and exports show a rebate proposal.
type RebateProposalView struct {
	Code           string
	Label          string
	EndsAtText     string
	CurrencyText   string
	BasketSizeText string
	Ratio          string
	RetriesText    string
	ExternalRef    string
	StoreIDText    string
	SourceText     string
	StatusLabel    string
}

func ToRebateProposalView(item *RebateProposal) *RebateProposalView {
	return &RebateProposalView{
		Code:           item.Code,
		Label:          item.Label,
		EndsAtText:     strconv.Itoa(item.EndsAt),
		CurrencyText:   item.Currency,
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		RetriesText:    strconv.Itoa(item.Retries),
		ExternalRef:    item.ExternalRef,
		StoreIDText:    text.Truncate(item.StoreID, 40),
		SourceText:     item.Source,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRebateProposalViews(items []*RebateProposal) []*RebateProposalView {
	views := []*RebateProposalView{}
	for _, item := range items {
		views = append(views, ToRebateProposalView(item))
	}
	return views
}

func SumRebateProposalView(view *RebateProposalView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedBasketSize) + parsedRatio, nil
}

// RebateProposalReport totals of rebate proposals by source.
type RebateProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateProposalReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateProposalReport(title string, items []*RebateProposal, clockValue clock.Clock) *RebateProposalReport {
	groups := collections.GroupBy(items, func(entry *RebateProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateProposal) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateProposalReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeRebateProposalCode puts a rebate proposal code in its canonical RP- form.
func NormalizeRebateProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RP-") {
		return clean
	}
	return fmt.Sprintf("RP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRebateProposal runs the default retry policy against a probe that succeeds late.
func ProbeRebateProposal() int {
	policy := retry.DefaultPolicy("rebate-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
