// Package score holds the handover score records of storeops's handover work, and the rules, stores, and
// calculations around them.
package score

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverScoreStatus where a handover score is in its life cycle.
type HandoverScoreStatus string

const (
	HandoverScoreStatusProposed  HandoverScoreStatus = "proposed"
	HandoverScoreStatusApproved  HandoverScoreStatus = "approved"
	HandoverScoreStatusRejected  HandoverScoreStatus = "rejected"
	HandoverScoreStatusWithdrawn HandoverScoreStatus = "withdrawn"
)

// HandoverScore is one handover score, with what the planners need to act on it.
type HandoverScore struct {
	Code      string
	Title     string
	Aisle     string
	Channel   string
	Weight    float64
	Active    bool
	Margin    float64
	Threshold float64
	Status    HandoverScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverScore) IsTerminal() bool {
	switch h.Status {
	case HandoverScoreStatusWithdrawn:
		return true
	}
	return false
}

func (h *HandoverScore) CanMoveTo(next HandoverScoreStatus) bool {
	switch h.Status {
	case HandoverScoreStatusProposed:
		return next == HandoverScoreStatusApproved || next == HandoverScoreStatusRejected
	case HandoverScoreStatusApproved:
		switch next {
		case HandoverScoreStatusRejected, HandoverScoreStatusWithdrawn:
			return true
		}
		return false
	case HandoverScoreStatusRejected:
		switch next {
		case HandoverScoreStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverScore) MoveTo(next HandoverScoreStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover score %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverScore) Label() string {
	return fmt.Sprintf("%v %v", "handover score", h.Code)
}

func (h *HandoverScore) NetExposure() float64 {
	return math.Round(h.Threshold*h.Weight*100) / 100
}

func (h *HandoverScore) Copy() *HandoverScore {
	return &HandoverScore{
		Code:      h.Code,
		Title:     h.Title,
		Aisle:     h.Aisle,
		Channel:   h.Channel,
		Weight:    h.Weight,
		Active:    h.Active,
		Margin:    h.Margin,
		Threshold: h.Threshold,
		Status:    h.Status,
	}
}

func (h *HandoverScore) GroupKey() string {
	return text.Normalize(h.Channel)
}

// NewHandoverScore starts a handover score in status proposed.
func NewHandoverScore(code string, title string) *HandoverScore {
	return &HandoverScore{
		Code:      code,
		Title:     title,
		Aisle:     "",
		Channel:   "",
		Weight:    0.0,
		Active:    false,
		Margin:    0.0,
		Threshold: 0.0,
		Status:    HandoverScoreStatusProposed,
	}
}

// HandoverScoreRule is a rule a handover score must pass. Check returns its problems, or none.
type HandoverScoreRule interface {
	Check(item *HandoverScore) []string
}

type HandoverScoreActiveGuardRule struct {
	Limit float64
}

var _ HandoverScoreRule = (*HandoverScoreActiveGuardRule)(nil)

func (h *HandoverScoreActiveGuardRule) Check(item *HandoverScore) []string {
	if item.Active && item.Weight > h.Limit {
		return []string{fmt.Sprintf("weight %v exceeds %v while active", item.Weight, h.Limit)}
	}
	return []string{}
}

type HandoverScoreRequiredChannelRule struct {
	Message string
}

var _ HandoverScoreRule = (*HandoverScoreRequiredChannelRule)(nil)

func (h *HandoverScoreRequiredChannelRule) Check(item *HandoverScore) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverScoreThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverScoreRule = (*HandoverScoreThresholdRangeRule)(nil)

func (h *HandoverScoreThresholdRangeRule) Check(item *HandoverScore) []string {
	value := item.Threshold
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverScoreWeightRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverScoreRule = (*HandoverScoreWeightRangeRule)(nil)

func (h *HandoverScoreWeightRangeRule) Check(item *HandoverScore) []string {
	value := item.Weight
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

// HandoverScoreValidator runs every rule of a handover score.
type HandoverScoreValidator struct {
	Rules []HandoverScoreRule
}

func (h *HandoverScoreValidator) Validate(item *HandoverScore) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (h *HandoverScoreValidator) RequireValid(item *HandoverScore) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverScoreValidator) ValidateAll(items []*HandoverScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverScoreValidator() *HandoverScoreValidator {
	return &HandoverScoreValidator{
		Rules: []HandoverScoreRule{
			&HandoverScoreActiveGuardRule{Limit: 2.7},
			&HandoverScoreRequiredChannelRule{Message: "handover score needs this field"},
			&HandoverScoreThresholdRangeRule{Min: 9.5, Max: 449.4},
			&HandoverScoreWeightRangeRule{Min: 2.6, Max: 2017.3},
		},
	}
}

// HandoverScoreStore keeps handover scores by code.
type HandoverScoreStore interface {
	Find(code string) (*HandoverScore, bool)
	Save(item *HandoverScore)
	Remove(code string) bool
	List() []*HandoverScore
}

// MemoryHandoverScoreStore keeps records in memory, in the order they were first saved.
type MemoryHandoverScoreStore struct {
	Items map[string]*HandoverScore
	Order []string
}

var _ HandoverScoreStore = (*MemoryHandoverScoreStore)(nil)

func (m *MemoryHandoverScoreStore) Find(code string) (*HandoverScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverScoreStore) Save(item *HandoverScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverScoreStore) Remove(code string) bool {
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

func (m *MemoryHandoverScoreStore) List() []*HandoverScore {
	out := []*HandoverScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverScoreStore() HandoverScoreStore {
	return &MemoryHandoverScoreStore{Items: map[string]*HandoverScore{}, Order: []string{}}
}

// CachedHandoverScoreStore serves reads from a short-lived cache in front of another store.
type CachedHandoverScoreStore struct {
	Inner  HandoverScoreStore
	Cache  *cache.TTLCache[*HandoverScore]
	Hits   int
	Misses int
}

var _ HandoverScoreStore = (*CachedHandoverScoreStore)(nil)

func (c *CachedHandoverScoreStore) Find(code string) (*HandoverScore, bool) {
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

func (c *CachedHandoverScoreStore) Save(item *HandoverScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverScoreStore) List() []*HandoverScore {
	return c.Inner.List()
}

func NewCachedHandoverScoreStore(inner HandoverScoreStore, ttl int, clockValue clock.Clock) HandoverScoreStore {
	return &CachedHandoverScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverScore](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverScoreQuery selects handover scores. Empty fields match all.
type HandoverScoreQuery struct {
	Channel   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (h *HandoverScoreQuery) Matches(item *HandoverScore) bool {
	if h.Channel != "" && text.Normalize(item.Channel) != text.Normalize(h.Channel) {
		return false
	}
	if item.Weight < h.MinWeight {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverScoreQuery) Apply(items []*HandoverScore) []*HandoverScore {
	matched := collections.Filter(items, func(candidate *HandoverScore) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverScores(store HandoverScoreStore, query *HandoverScoreQuery) []*HandoverScore {
	return query.Apply(store.List())
}

// HandoverScoreAdjuster is one step of the handover score calculation.
type HandoverScoreAdjuster interface {
	Describe() string
	Adjust(item *HandoverScore, value float64) float64
}

type TieredHandoverScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverScoreAdjuster = (*TieredHandoverScoreAdjuster)(nil)

func (thsa *TieredHandoverScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thsa.Bounds))
}

func (thsa *TieredHandoverScoreAdjuster) Adjust(item *HandoverScore, value float64) float64 {
	for index := range len(thsa.Bounds) {
		if value <= thsa.Bounds[index] && index < len(thsa.Rates) {
			return value * thsa.Rates[index]
		}
	}
	return value
}

type PercentHandoverScoreAdjuster struct {
	Percent float64
}

var _ HandoverScoreAdjuster = (*PercentHandoverScoreAdjuster)(nil)

func (p *PercentHandoverScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverScoreAdjuster) Adjust(item *HandoverScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelHandoverScoreAdjuster struct {
	Factors map[string]float64
}

var _ HandoverScoreAdjuster = (*ChannelHandoverScoreAdjuster)(nil)

func (c *ChannelHandoverScoreAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelHandoverScoreAdjuster) Adjust(item *HandoverScore, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedHandoverScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverScoreAdjuster = (*FlaggedHandoverScoreAdjuster)(nil)

func (f *FlaggedHandoverScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverScoreAdjuster) Adjust(item *HandoverScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapHandoverScoreAdjuster struct {
	Cap float64
}

var _ HandoverScoreAdjuster = (*CapHandoverScoreAdjuster)(nil)

func (c *CapHandoverScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverScoreAdjuster) Adjust(item *HandoverScore, value float64) float64 {
	return min(value, c.Cap)
}

// HandoverScoreEngine runs the handover score steps in order and keeps a trace of each.
type HandoverScoreEngine struct {
	Steps   []HandoverScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverScoreEngine) Run(item *HandoverScore) float64 {
	current := item.NetExposure()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverScoreEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverScoreEngine) EvaluateAll(items []*HandoverScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoverScoreEngine(flagsValue *flags.Registry) *HandoverScoreEngine {
	return &HandoverScoreEngine{
		Steps: []HandoverScoreAdjuster{
			&TieredHandoverScoreAdjuster{
				Bounds: []float64{2015.0, 5580.0, 6532.0},
				Rates:  []float64{0.86, 0.98, 0.88},
			},
			&PercentHandoverScoreAdjuster{Percent: -7.7},
			&ChannelHandoverScoreAdjuster{Factors: map[string]float64{"retail": 1.38}},
			&FlaggedHandoverScoreAdjuster{Flags: flagsValue, Flag: "handover-score-seasonal", Percent: 6.0},
			&CapHandoverScoreAdjuster{Cap: 28725.0},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 52854.8,
	}
}

// HandoverScoreReport totals of handover scores by channel.
type HandoverScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverScoreReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoverScoreReport(title string, items []*HandoverScore, clockValue clock.Clock) *HandoverScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &HandoverScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverScoreService moves handover scores through their life cycle and keeps a journal of what it did.
type HandoverScoreService struct {
	Store     HandoverScoreStore
	Validator *HandoverScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverScoreEngine
}

func (h *HandoverScoreService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverScoreService) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover score %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverScoreStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (h *HandoverScoreService) Settle(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover score %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverScoreStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (h *HandoverScoreService) Score(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover score %v not found", code)
	}
	result := h.Engine.Run(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverScoreService) Scan(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoverScoreService(store HandoverScoreStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoverScoreService {
	return &HandoverScoreService{
		Store:     store,
		Validator: DefaultHandoverScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverScoreEngine(flagsValue),
	}
}

func HandoverScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func HandoverScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyHandoverScore names the band a handover score score falls in.
func ClassifyHandoverScore(scoreValue float64) string {
	if scoreValue < 5.6 {
		return "minimal"
	}
	if scoreValue < 45.6 {
		return "watch"
	}
	if scoreValue < 69.6 {
		return "critical"
	}
	if scoreValue < 78.6 {
		return "medium"
	}
	return "elevated"
}
