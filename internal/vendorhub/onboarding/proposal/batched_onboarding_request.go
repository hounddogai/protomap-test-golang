package proposal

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

// BatchedOnboardingRequestStatus where a batched onboarding request is in its life cycle.
type BatchedOnboardingRequestStatus string

const (
	BatchedOnboardingRequestStatusNew     BatchedOnboardingRequestStatus = "new"
	BatchedOnboardingRequestStatusQueued  BatchedOnboardingRequestStatus = "queued"
	BatchedOnboardingRequestStatusRunning BatchedOnboardingRequestStatus = "running"
	BatchedOnboardingRequestStatusDone    BatchedOnboardingRequestStatus = "done"
	BatchedOnboardingRequestStatusFailed  BatchedOnboardingRequestStatus = "failed"
)

// BatchedOnboardingRequest is a batched onboarding request. Its code is unique within a tenant.
type BatchedOnboardingRequest struct {
	Code      string
	Title     string
	Currency  string
	Threshold float64
	Reviewer  string
	Limit     int
	PromoCode string
	BatchSize int
	Checksum  string
	Status    BatchedOnboardingRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedOnboardingRequest) IsTerminal() bool {
	switch b.Status {
	case BatchedOnboardingRequestStatusFailed:
		return true
	}
	return false
}

func (b *BatchedOnboardingRequest) CanMoveTo(next BatchedOnboardingRequestStatus) bool {
	switch b.Status {
	case BatchedOnboardingRequestStatusNew:
		switch next {
		case BatchedOnboardingRequestStatusRunning:
			return true
		}
		return false
	case BatchedOnboardingRequestStatusQueued:
		switch next {
		case BatchedOnboardingRequestStatusDone, BatchedOnboardingRequestStatusFailed:
			return true
		}
		return false
	case BatchedOnboardingRequestStatusRunning:
		switch next {
		case BatchedOnboardingRequestStatusFailed:
			return true
		}
		return false
	case BatchedOnboardingRequestStatusDone:
		switch next {
		case BatchedOnboardingRequestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedOnboardingRequest) MoveTo(next BatchedOnboardingRequestStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched onboarding request %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedOnboardingRequest) Label() string {
	return fmt.Sprintf("%v %v", "batched onboarding request", b.Code)
}

func (b *BatchedOnboardingRequest) EffectiveValue() float64 {
	return math.Round((b.Threshold+float64(b.BatchSize))*100) / 100
}

func (b *BatchedOnboardingRequest) Copy() *BatchedOnboardingRequest {
	return &BatchedOnboardingRequest{
		Code:      b.Code,
		Title:     b.Title,
		Currency:  b.Currency,
		Threshold: b.Threshold,
		Reviewer:  b.Reviewer,
		Limit:     b.Limit,
		PromoCode: b.PromoCode,
		BatchSize: b.BatchSize,
		Checksum:  b.Checksum,
		Status:    b.Status,
	}
}

func (b *BatchedOnboardingRequest) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedOnboardingRequest starts a batched onboarding request in status new.
func NewBatchedOnboardingRequest(code string, title string) *BatchedOnboardingRequest {
	return &BatchedOnboardingRequest{
		Code:      code,
		Title:     title,
		Currency:  "",
		Threshold: 0.0,
		Reviewer:  "",
		Limit:     0,
		PromoCode: "",
		BatchSize: 0,
		Checksum:  "",
		Status:    BatchedOnboardingRequestStatusNew,
	}
}

// BatchedOnboardingRequestRule is a rule a batched onboarding request must pass. Check returns its problems,
// or none.
type BatchedOnboardingRequestRule interface {
	Check(item *BatchedOnboardingRequest) []string
}

type BatchedOnboardingRequestRequiredTitleRule struct {
	Message string
}

var _ BatchedOnboardingRequestRule = (*BatchedOnboardingRequestRequiredTitleRule)(nil)

func (b *BatchedOnboardingRequestRequiredTitleRule) Check(item *BatchedOnboardingRequest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedOnboardingRequestLimitRangeRule struct {
	Min int
	Max int
}

var _ BatchedOnboardingRequestRule = (*BatchedOnboardingRequestLimitRangeRule)(nil)

func (b *BatchedOnboardingRequestLimitRangeRule) Check(item *BatchedOnboardingRequest) []string {
	value := item.Limit
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedOnboardingRequestAllowedCodeRule struct {
	Allowed []string
}

var _ BatchedOnboardingRequestRule = (*BatchedOnboardingRequestAllowedCodeRule)(nil)

func (b *BatchedOnboardingRequestAllowedCodeRule) Check(item *BatchedOnboardingRequest) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type BatchedOnboardingRequestTitleLengthRule struct {
	MaxLength int
}

var _ BatchedOnboardingRequestRule = (*BatchedOnboardingRequestTitleLengthRule)(nil)

func (b *BatchedOnboardingRequestTitleLengthRule) Check(item *BatchedOnboardingRequest) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedOnboardingRequestValidator runs every rule of a batched onboarding request.
type BatchedOnboardingRequestValidator struct {
	Rules []BatchedOnboardingRequestRule
}

func (b *BatchedOnboardingRequestValidator) Validate(item *BatchedOnboardingRequest) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedOnboardingRequestValidator) RequireValid(item *BatchedOnboardingRequest) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedOnboardingRequestValidator) ValidateAll(items []*BatchedOnboardingRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedOnboardingRequestValidator() *BatchedOnboardingRequestValidator {
	return &BatchedOnboardingRequestValidator{
		Rules: []BatchedOnboardingRequestRule{
			&BatchedOnboardingRequestRequiredTitleRule{Message: "batched onboarding request needs a value"},
			&BatchedOnboardingRequestLimitRangeRule{Min: 255, Max: 86400},
			&BatchedOnboardingRequestAllowedCodeRule{Allowed: []string{"weighted", "rolling", "adaptive"}},
			&BatchedOnboardingRequestTitleLengthRule{MaxLength: 64},
		},
	}
}

// BatchedOnboardingRequestStore keeps batched onboarding requests by code.
type BatchedOnboardingRequestStore interface {
	Find(code string) (*BatchedOnboardingRequest, bool)
	Save(item *BatchedOnboardingRequest)
	Remove(code string) bool
	List() []*BatchedOnboardingRequest
}

// MemoryBatchedOnboardingRequestStore keeps records in memory, in the order they were first saved.
type MemoryBatchedOnboardingRequestStore struct {
	Items map[string]*BatchedOnboardingRequest
	Order []string
}

var _ BatchedOnboardingRequestStore = (*MemoryBatchedOnboardingRequestStore)(nil)

func (m *MemoryBatchedOnboardingRequestStore) Find(code string) (*BatchedOnboardingRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedOnboardingRequestStore) Save(item *BatchedOnboardingRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedOnboardingRequestStore) Remove(code string) bool {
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

func (m *MemoryBatchedOnboardingRequestStore) List() []*BatchedOnboardingRequest {
	out := []*BatchedOnboardingRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedOnboardingRequestStore() BatchedOnboardingRequestStore {
	return &MemoryBatchedOnboardingRequestStore{
		Items: map[string]*BatchedOnboardingRequest{},
		Order: []string{},
	}
}

// CachedBatchedOnboardingRequestStore serves reads from a short-lived cache in front of another store.
type CachedBatchedOnboardingRequestStore struct {
	Inner  BatchedOnboardingRequestStore
	Cache  *cache.TTLCache[*BatchedOnboardingRequest]
	Hits   int
	Misses int
}

var _ BatchedOnboardingRequestStore = (*CachedBatchedOnboardingRequestStore)(nil)

func (c *CachedBatchedOnboardingRequestStore) Find(code string) (*BatchedOnboardingRequest, bool) {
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

func (c *CachedBatchedOnboardingRequestStore) Save(item *BatchedOnboardingRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedOnboardingRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedOnboardingRequestStore) List() []*BatchedOnboardingRequest {
	return c.Inner.List()
}

func NewCachedBatchedOnboardingRequestStore(inner BatchedOnboardingRequestStore, ttl int, clockValue clock.Clock) BatchedOnboardingRequestStore {
	return &CachedBatchedOnboardingRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedOnboardingRequest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedOnboardingRequestQuery selects batched onboarding requests. Empty fields match all.
type BatchedOnboardingRequestQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (b *BatchedOnboardingRequestQuery) Matches(item *BatchedOnboardingRequest) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.BatchSize < b.MinBatchSize {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedOnboardingRequestQuery) Apply(items []*BatchedOnboardingRequest) []*BatchedOnboardingRequest {
	matched := collections.Filter(items, func(candidate *BatchedOnboardingRequest) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedOnboardingRequests(store BatchedOnboardingRequestStore, query *BatchedOnboardingRequestQuery) []*BatchedOnboardingRequest {
	return query.Apply(store.List())
}

// BatchedOnboardingRequestModifier is one step of the batched onboarding request calculation.
type BatchedOnboardingRequestModifier interface {
	Describe() string
	Adjust(item *BatchedOnboardingRequest, value float64) float64
}

type TitleBatchedOnboardingRequestAdjuster struct {
	Factors map[string]float64
}

var _ BatchedOnboardingRequestModifier = (*TitleBatchedOnboardingRequestAdjuster)(nil)

func (tbora *TitleBatchedOnboardingRequestAdjuster) Describe() string {
	return "by title"
}

func (tbora *TitleBatchedOnboardingRequestAdjuster) Adjust(item *BatchedOnboardingRequest, value float64) float64 {
	factor, ok := tbora.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingBatchedOnboardingRequestAdjuster struct {
	Step float64
}

var _ BatchedOnboardingRequestModifier = (*RoundingBatchedOnboardingRequestAdjuster)(nil)

func (r *RoundingBatchedOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedOnboardingRequestAdjuster) Adjust(item *BatchedOnboardingRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredBatchedOnboardingRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedOnboardingRequestModifier = (*TieredBatchedOnboardingRequestAdjuster)(nil)

func (tbora *TieredBatchedOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbora.Bounds))
}

func (tbora *TieredBatchedOnboardingRequestAdjuster) Adjust(item *BatchedOnboardingRequest, value float64) float64 {
	for index := range len(tbora.Bounds) {
		if value <= tbora.Bounds[index] && index < len(tbora.Rates) {
			return value * tbora.Rates[index]
		}
	}
	return value
}

type PercentBatchedOnboardingRequestAdjuster struct {
	Percent float64
}

var _ BatchedOnboardingRequestModifier = (*PercentBatchedOnboardingRequestAdjuster)(nil)

func (p *PercentBatchedOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedOnboardingRequestAdjuster) Adjust(item *BatchedOnboardingRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedBatchedOnboardingRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedOnboardingRequestModifier = (*FlaggedBatchedOnboardingRequestAdjuster)(nil)

func (f *FlaggedBatchedOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedOnboardingRequestAdjuster) Adjust(item *BatchedOnboardingRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// BatchedOnboardingRequestEngine runs the batched onboarding request steps in order and keeps a trace of
// each.
type BatchedOnboardingRequestEngine struct {
	Steps   []BatchedOnboardingRequestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedOnboardingRequestEngine) Compute(item *BatchedOnboardingRequest) float64 {
	current := item.EffectiveValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedOnboardingRequestEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedOnboardingRequestEngine) EvaluateAll(items []*BatchedOnboardingRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBatchedOnboardingRequestEngine(flagsValue *flags.Registry) *BatchedOnboardingRequestEngine {
	return &BatchedOnboardingRequestEngine{
		Steps: []BatchedOnboardingRequestModifier{
			&TitleBatchedOnboardingRequestAdjuster{Factors: map[string]float64{"west": 1.04}},
			&RoundingBatchedOnboardingRequestAdjuster{Step: 0.5},
			&TieredBatchedOnboardingRequestAdjuster{
				Bounds: []float64{1730.0, 1836.0, 1914.0, 5520.0},
				Rates:  []float64{0.87, 0.88, 0.93, 0.85},
			},
			&PercentBatchedOnboardingRequestAdjuster{Percent: 18.7},
			&FlaggedBatchedOnboardingRequestAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-onboarding-request-primary",
				Percent: -2.1,
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 3958.1,
	}
}

// BatchedOnboardingRequestReport totals of batched onboarding requests by title.
type BatchedOnboardingRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedOnboardingRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedOnboardingRequestReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedOnboardingRequestReport(title string, items []*BatchedOnboardingRequest, clockValue clock.Clock) *BatchedOnboardingRequestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &BatchedOnboardingRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeBatchedOnboardingRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeBatchedOnboardingRequestCode puts a batched onboarding request code in its canonical BOR- form.
func NormalizeBatchedOnboardingRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BOR-") {
		return clean
	}
	return fmt.Sprintf("BOR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// BatchedOnboardingRequestBudgetFit counts how many amounts fit in a budget of 70035.0, in order.
func BatchedOnboardingRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70035.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBatchedOnboardingRequest names the band a batched onboarding request score falls in.
func ClassifyBatchedOnboardingRequest(score float64) string {
	if score < 8.4 {
		return "critical"
	}
	if score < 85.4 {
		return "ok"
	}
	if score < 86.3 {
		return "high"
	}
	return "minimal"
}
