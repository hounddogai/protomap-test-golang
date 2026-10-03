// Package claim holds the batched buy box claim records of marketplace's buy box work, and the rules, stores,
// and calculations around them.
package claim

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedBuyBoxClaimStatus where a batched buy box claim is in its life cycle.
type BatchedBuyBoxClaimStatus string

const (
	BatchedBuyBoxClaimStatusNew     BatchedBuyBoxClaimStatus = "new"
	BatchedBuyBoxClaimStatusQueued  BatchedBuyBoxClaimStatus = "queued"
	BatchedBuyBoxClaimStatusRunning BatchedBuyBoxClaimStatus = "running"
	BatchedBuyBoxClaimStatusDone    BatchedBuyBoxClaimStatus = "done"
	BatchedBuyBoxClaimStatusFailed  BatchedBuyBoxClaimStatus = "failed"
)

// BatchedBuyBoxClaim is the record of a batched buy box claim and its current status.
type BatchedBuyBoxClaim struct {
	Code         string
	Label        string
	Segment      string
	LeadTimeDays int
	Ceiling      float64
	UpdatedAt    int
	ReorderPoint int
	PromoCode    string
	Status       BatchedBuyBoxClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedBuyBoxClaim) IsTerminal() bool {
	switch b.Status {
	case BatchedBuyBoxClaimStatusFailed:
		return true
	}
	return false
}

func (b *BatchedBuyBoxClaim) CanMoveTo(next BatchedBuyBoxClaimStatus) bool {
	switch b.Status {
	case BatchedBuyBoxClaimStatusNew:
		return next == BatchedBuyBoxClaimStatusQueued || next == BatchedBuyBoxClaimStatusDone
	case BatchedBuyBoxClaimStatusQueued:
		return next == BatchedBuyBoxClaimStatusDone || next == BatchedBuyBoxClaimStatusFailed
	case BatchedBuyBoxClaimStatusRunning:
		return next == BatchedBuyBoxClaimStatusFailed
	case BatchedBuyBoxClaimStatusDone:
		return next == BatchedBuyBoxClaimStatusFailed
	}
	return false
}

func (b *BatchedBuyBoxClaim) MoveTo(next BatchedBuyBoxClaimStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched buy box claim %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedBuyBoxClaim) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BatchedBuyBoxClaim) AdjustedExposure() float64 {
	return math.Round((float64(b.ReorderPoint)-float64(b.UpdatedAt))*100) / 100
}

func (b *BatchedBuyBoxClaim) Copy() *BatchedBuyBoxClaim {
	return &BatchedBuyBoxClaim{
		Code:         b.Code,
		Label:        b.Label,
		Segment:      b.Segment,
		LeadTimeDays: b.LeadTimeDays,
		Ceiling:      b.Ceiling,
		UpdatedAt:    b.UpdatedAt,
		ReorderPoint: b.ReorderPoint,
		PromoCode:    b.PromoCode,
		Status:       b.Status,
	}
}

func (b *BatchedBuyBoxClaim) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBatchedBuyBoxClaim starts a batched buy box claim in status new.
func NewBatchedBuyBoxClaim(code string, label string) *BatchedBuyBoxClaim {
	return &BatchedBuyBoxClaim{
		Code:         code,
		Label:        label,
		Segment:      "",
		LeadTimeDays: 0,
		Ceiling:      0.0,
		UpdatedAt:    0,
		ReorderPoint: 0,
		PromoCode:    "",
		Status:       BatchedBuyBoxClaimStatusNew,
	}
}

// BatchedBuyBoxClaimRule is a rule a batched buy box claim must pass. Check returns its problems, or none.
type BatchedBuyBoxClaimRule interface {
	Check(item *BatchedBuyBoxClaim) []string
}

type BatchedBuyBoxClaimRequiredCodeRule struct {
	Message string
}

var _ BatchedBuyBoxClaimRule = (*BatchedBuyBoxClaimRequiredCodeRule)(nil)

func (b *BatchedBuyBoxClaimRequiredCodeRule) Check(item *BatchedBuyBoxClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedBuyBoxClaimCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedBuyBoxClaimRule = (*BatchedBuyBoxClaimCeilingRangeRule)(nil)

func (b *BatchedBuyBoxClaimCeilingRangeRule) Check(item *BatchedBuyBoxClaim) []string {
	value := item.Ceiling
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedBuyBoxClaimLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ BatchedBuyBoxClaimRule = (*BatchedBuyBoxClaimLeadTimeDaysRangeRule)(nil)

func (b *BatchedBuyBoxClaimLeadTimeDaysRangeRule) Check(item *BatchedBuyBoxClaim) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, b.Max))
	}
	return problems
}

// BatchedBuyBoxClaimValidator runs every rule of a batched buy box claim.
type BatchedBuyBoxClaimValidator struct {
	Rules []BatchedBuyBoxClaimRule
}

func (b *BatchedBuyBoxClaimValidator) Validate(item *BatchedBuyBoxClaim) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedBuyBoxClaimValidator) RequireValid(item *BatchedBuyBoxClaim) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedBuyBoxClaimValidator) ValidateAll(items []*BatchedBuyBoxClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedBuyBoxClaimValidator() *BatchedBuyBoxClaimValidator {
	return &BatchedBuyBoxClaimValidator{
		Rules: []BatchedBuyBoxClaimRule{
			&BatchedBuyBoxClaimRequiredCodeRule{Message: "batched buy box claim needs this field"},
			&BatchedBuyBoxClaimCeilingRangeRule{Min: 7.4, Max: 4669.2},
			&BatchedBuyBoxClaimLeadTimeDaysRangeRule{Min: 80, Max: 86400},
		},
	}
}

// BatchedBuyBoxClaimStore keeps batched buy box claims by code.
type BatchedBuyBoxClaimStore interface {
	Find(code string) (*BatchedBuyBoxClaim, bool)
	Save(item *BatchedBuyBoxClaim)
	Remove(code string) bool
	List() []*BatchedBuyBoxClaim
}

// MemoryBatchedBuyBoxClaimStore keeps records in memory, in the order they were first saved.
type MemoryBatchedBuyBoxClaimStore struct {
	Items map[string]*BatchedBuyBoxClaim
	Order []string
}

var _ BatchedBuyBoxClaimStore = (*MemoryBatchedBuyBoxClaimStore)(nil)

func (m *MemoryBatchedBuyBoxClaimStore) Find(code string) (*BatchedBuyBoxClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedBuyBoxClaimStore) Save(item *BatchedBuyBoxClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedBuyBoxClaimStore) Remove(code string) bool {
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

func (m *MemoryBatchedBuyBoxClaimStore) List() []*BatchedBuyBoxClaim {
	out := []*BatchedBuyBoxClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedBuyBoxClaimStore() BatchedBuyBoxClaimStore {
	return &MemoryBatchedBuyBoxClaimStore{Items: map[string]*BatchedBuyBoxClaim{}, Order: []string{}}
}

// CachedBatchedBuyBoxClaimStore serves reads from a short-lived cache in front of another store.
type CachedBatchedBuyBoxClaimStore struct {
	Inner  BatchedBuyBoxClaimStore
	Cache  *cache.TTLCache[*BatchedBuyBoxClaim]
	Hits   int
	Misses int
}

var _ BatchedBuyBoxClaimStore = (*CachedBatchedBuyBoxClaimStore)(nil)

func (c *CachedBatchedBuyBoxClaimStore) Find(code string) (*BatchedBuyBoxClaim, bool) {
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

func (c *CachedBatchedBuyBoxClaimStore) Save(item *BatchedBuyBoxClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedBuyBoxClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedBuyBoxClaimStore) List() []*BatchedBuyBoxClaim {
	return c.Inner.List()
}

func NewCachedBatchedBuyBoxClaimStore(inner BatchedBuyBoxClaimStore, ttl int, clockValue clock.Clock) BatchedBuyBoxClaimStore {
	return &CachedBatchedBuyBoxClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedBuyBoxClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedBuyBoxClaimQuery selects batched buy box claims. Empty fields match all.
type BatchedBuyBoxClaimQuery struct {
	Segment         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (b *BatchedBuyBoxClaimQuery) Matches(item *BatchedBuyBoxClaim) bool {
	if b.Segment != "" && text.Normalize(item.Segment) != text.Normalize(b.Segment) {
		return false
	}
	if item.LeadTimeDays < b.MinLeadTimeDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedBuyBoxClaimQuery) Apply(items []*BatchedBuyBoxClaim) []*BatchedBuyBoxClaim {
	matched := collections.Filter(items, func(candidate *BatchedBuyBoxClaim) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedBuyBoxClaims(store BatchedBuyBoxClaimStore, query *BatchedBuyBoxClaimQuery) []*BatchedBuyBoxClaim {
	return query.Apply(store.List())
}

// BatchedBuyBoxClaimModifier is one step of the batched buy box claim calculation.
type BatchedBuyBoxClaimModifier interface {
	Describe() string
	Adjust(item *BatchedBuyBoxClaim, value float64) float64
}

type RoundingBatchedBuyBoxClaimAdjuster struct {
	Step float64
}

var _ BatchedBuyBoxClaimModifier = (*RoundingBatchedBuyBoxClaimAdjuster)(nil)

func (r *RoundingBatchedBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedBuyBoxClaimAdjuster) Adjust(item *BatchedBuyBoxClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapBatchedBuyBoxClaimAdjuster struct {
	Cap float64
}

var _ BatchedBuyBoxClaimModifier = (*CapBatchedBuyBoxClaimAdjuster)(nil)

func (c *CapBatchedBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedBuyBoxClaimAdjuster) Adjust(item *BatchedBuyBoxClaim, value float64) float64 {
	return min(value, c.Cap)
}

type SegmentBatchedBuyBoxClaimAdjuster struct {
	Factors map[string]float64
}

var _ BatchedBuyBoxClaimModifier = (*SegmentBatchedBuyBoxClaimAdjuster)(nil)

func (s *SegmentBatchedBuyBoxClaimAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentBatchedBuyBoxClaimAdjuster) Adjust(item *BatchedBuyBoxClaim, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentBatchedBuyBoxClaimAdjuster struct {
	Percent float64
}

var _ BatchedBuyBoxClaimModifier = (*PercentBatchedBuyBoxClaimAdjuster)(nil)

func (p *PercentBatchedBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedBuyBoxClaimAdjuster) Adjust(item *BatchedBuyBoxClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumBatchedBuyBoxClaimAdjuster struct {
	Minimum float64
}

var _ BatchedBuyBoxClaimModifier = (*MinimumBatchedBuyBoxClaimAdjuster)(nil)

func (m *MinimumBatchedBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedBuyBoxClaimAdjuster) Adjust(item *BatchedBuyBoxClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BatchedBuyBoxClaimEngine runs the batched buy box claim steps in order and keeps a trace of each.
type BatchedBuyBoxClaimEngine struct {
	Steps   []BatchedBuyBoxClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedBuyBoxClaimEngine) Run(item *BatchedBuyBoxClaim) float64 {
	current := item.AdjustedExposure()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedBuyBoxClaimEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedBuyBoxClaimEngine) EvaluateAll(items []*BatchedBuyBoxClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedBuyBoxClaimEngine() *BatchedBuyBoxClaimEngine {
	return &BatchedBuyBoxClaimEngine{
		Steps: []BatchedBuyBoxClaimModifier{
			&RoundingBatchedBuyBoxClaimAdjuster{Step: 5.0},
			&CapBatchedBuyBoxClaimAdjuster{Cap: 40846.0},
			&SegmentBatchedBuyBoxClaimAdjuster{Factors: map[string]float64{"retail": 0.83, "west": 1.08}},
			&PercentBatchedBuyBoxClaimAdjuster{Percent: -17.5},
			&MinimumBatchedBuyBoxClaimAdjuster{Minimum: 4.7},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 14722.7,
	}
}

// BatchedBuyBoxClaimView how screens and exports show a batched buy box claim.
type BatchedBuyBoxClaimView struct {
	CodeText     string
	Label        string
	Segment      string
	LeadTimeDays string
	Ceiling      string
	UpdatedAt    string
	ReorderPoint string
	PromoCode    string
	StatusLabel  string
}

func ToBatchedBuyBoxClaimView(item *BatchedBuyBoxClaim) *BatchedBuyBoxClaimView {
	return &BatchedBuyBoxClaimView{
		CodeText:     item.Code,
		Label:        text.Truncate(item.Label, 64),
		Segment:      item.Segment,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		PromoCode:    item.PromoCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedBuyBoxClaimViews(items []*BatchedBuyBoxClaim) []*BatchedBuyBoxClaimView {
	views := []*BatchedBuyBoxClaimView{}
	for _, item := range items {
		views = append(views, ToBatchedBuyBoxClaimView(item))
	}
	return views
}

func SumBatchedBuyBoxClaimView(view *BatchedBuyBoxClaimView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedCeiling + float64(parsedUpdatedAt), nil
}

func BatchedBuyBoxClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeBatchedBuyBoxClaimCode puts a batched buy box claim code in its canonical BBBC- form.
func NormalizeBatchedBuyBoxClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBBC-") {
		return clean
	}
	return fmt.Sprintf("BBBC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BatchedBuyBoxClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
