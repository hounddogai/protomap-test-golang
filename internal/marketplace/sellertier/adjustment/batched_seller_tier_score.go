package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedSellerTierScoreStatus where a batched seller tier score is in its life cycle.
type BatchedSellerTierScoreStatus string

const (
	BatchedSellerTierScoreStatusRequested BatchedSellerTierScoreStatus = "requested"
	BatchedSellerTierScoreStatusGranted   BatchedSellerTierScoreStatus = "granted"
	BatchedSellerTierScoreStatusRevoked   BatchedSellerTierScoreStatus = "revoked"
	BatchedSellerTierScoreStatusExpired   BatchedSellerTierScoreStatus = "expired"
)

// BatchedSellerTierScore is a batched seller tier score. Its code is unique within a tenant.
type BatchedSellerTierScore struct {
	Code         string
	Name         string
	Cost         float64
	PackSize     int
	ContactEmail string
	Phone        string
	Status       BatchedSellerTierScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedSellerTierScore) IsTerminal() bool {
	switch b.Status {
	case BatchedSellerTierScoreStatusExpired:
		return true
	}
	return false
}

func (b *BatchedSellerTierScore) CanMoveTo(next BatchedSellerTierScoreStatus) bool {
	switch b.Status {
	case BatchedSellerTierScoreStatusRequested:
		switch next {
		case BatchedSellerTierScoreStatusExpired:
			return true
		}
		return false
	case BatchedSellerTierScoreStatusGranted:
		switch next {
		case BatchedSellerTierScoreStatusRevoked:
			return true
		}
		return false
	case BatchedSellerTierScoreStatusRevoked:
		switch next {
		case BatchedSellerTierScoreStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedSellerTierScore) MoveTo(next BatchedSellerTierScoreStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched seller tier score %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedSellerTierScore) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Name)
}

func (b *BatchedSellerTierScore) WeightedVolume() float64 {
	return math.Round((b.Cost+float64(b.PackSize))*100) / 100
}

func (b *BatchedSellerTierScore) Copy() *BatchedSellerTierScore {
	return &BatchedSellerTierScore{
		Code:         b.Code,
		Name:         b.Name,
		Cost:         b.Cost,
		PackSize:     b.PackSize,
		ContactEmail: b.ContactEmail,
		Phone:        b.Phone,
		Status:       b.Status,
	}
}

func (b *BatchedSellerTierScore) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedSellerTierScore starts a batched seller tier score in status requested.
func NewBatchedSellerTierScore(code string, name string) *BatchedSellerTierScore {
	return &BatchedSellerTierScore{
		Code:         code,
		Name:         name,
		Cost:         0.0,
		PackSize:     0,
		ContactEmail: "",
		Phone:        "",
		Status:       BatchedSellerTierScoreStatusRequested,
	}
}

// BatchedSellerTierScoreRule is a rule a batched seller tier score must pass. Check returns its problems, or
// none.
type BatchedSellerTierScoreRule interface {
	Check(item *BatchedSellerTierScore) []string
}

type BatchedSellerTierScoreNameLengthRule struct {
	MaxLength int
}

var _ BatchedSellerTierScoreRule = (*BatchedSellerTierScoreNameLengthRule)(nil)

func (b *BatchedSellerTierScoreNameLengthRule) Check(item *BatchedSellerTierScore) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedSellerTierScoreCostRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedSellerTierScoreRule = (*BatchedSellerTierScoreCostRangeRule)(nil)

func (b *BatchedSellerTierScoreCostRangeRule) Check(item *BatchedSellerTierScore) []string {
	value := item.Cost
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedSellerTierScoreContactEmailLengthRule struct {
	MaxLength int
}

var _ BatchedSellerTierScoreRule = (*BatchedSellerTierScoreContactEmailLengthRule)(nil)

func (b *BatchedSellerTierScoreContactEmailLengthRule) Check(item *BatchedSellerTierScore) []string {
	size := len(item.ContactEmail)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedSellerTierScoreValidator runs every rule of a batched seller tier score.
type BatchedSellerTierScoreValidator struct {
	Rules []BatchedSellerTierScoreRule
}

func (b *BatchedSellerTierScoreValidator) Validate(item *BatchedSellerTierScore) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedSellerTierScoreValidator) RequireValid(item *BatchedSellerTierScore) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedSellerTierScoreValidator) ValidateAll(items []*BatchedSellerTierScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedSellerTierScoreValidator() *BatchedSellerTierScoreValidator {
	return &BatchedSellerTierScoreValidator{
		Rules: []BatchedSellerTierScoreRule{
			&BatchedSellerTierScoreNameLengthRule{MaxLength: 255},
			&BatchedSellerTierScoreCostRangeRule{Min: 9.1, Max: 1822.4},
			&BatchedSellerTierScoreContactEmailLengthRule{MaxLength: 1000},
		},
	}
}

// BatchedSellerTierScoreStore keeps batched seller tier scores by code.
type BatchedSellerTierScoreStore interface {
	Find(code string) (*BatchedSellerTierScore, bool)
	Save(item *BatchedSellerTierScore)
	Remove(code string) bool
	List() []*BatchedSellerTierScore
}

// MemoryBatchedSellerTierScoreStore keeps records in memory, in the order they were first saved.
type MemoryBatchedSellerTierScoreStore struct {
	Items map[string]*BatchedSellerTierScore
	Order []string
}

var _ BatchedSellerTierScoreStore = (*MemoryBatchedSellerTierScoreStore)(nil)

func (m *MemoryBatchedSellerTierScoreStore) Find(code string) (*BatchedSellerTierScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedSellerTierScoreStore) Save(item *BatchedSellerTierScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedSellerTierScoreStore) Remove(code string) bool {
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

func (m *MemoryBatchedSellerTierScoreStore) List() []*BatchedSellerTierScore {
	out := []*BatchedSellerTierScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedSellerTierScoreStore() BatchedSellerTierScoreStore {
	return &MemoryBatchedSellerTierScoreStore{Items: map[string]*BatchedSellerTierScore{}, Order: []string{}}
}

// CachedBatchedSellerTierScoreStore serves reads from a short-lived cache in front of another store.
type CachedBatchedSellerTierScoreStore struct {
	Inner  BatchedSellerTierScoreStore
	Cache  *cache.TTLCache[*BatchedSellerTierScore]
	Hits   int
	Misses int
}

var _ BatchedSellerTierScoreStore = (*CachedBatchedSellerTierScoreStore)(nil)

func (c *CachedBatchedSellerTierScoreStore) Find(code string) (*BatchedSellerTierScore, bool) {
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

func (c *CachedBatchedSellerTierScoreStore) Save(item *BatchedSellerTierScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedSellerTierScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedSellerTierScoreStore) List() []*BatchedSellerTierScore {
	return c.Inner.List()
}

func NewCachedBatchedSellerTierScoreStore(inner BatchedSellerTierScoreStore, ttl int, clockValue clock.Clock) BatchedSellerTierScoreStore {
	return &CachedBatchedSellerTierScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedSellerTierScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedSellerTierScoreQuery selects batched seller tier scores. Empty fields match all.
type BatchedSellerTierScoreQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (b *BatchedSellerTierScoreQuery) Matches(item *BatchedSellerTierScore) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Cost < b.MinCost {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedSellerTierScoreQuery) Apply(items []*BatchedSellerTierScore) []*BatchedSellerTierScore {
	matched := collections.Filter(items, func(candidate *BatchedSellerTierScore) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedSellerTierScores(store BatchedSellerTierScoreStore, query *BatchedSellerTierScoreQuery) []*BatchedSellerTierScore {
	return query.Apply(store.List())
}

// BatchedSellerTierScoreAdjuster is one step of the batched seller tier score calculation.
type BatchedSellerTierScoreAdjuster interface {
	Describe() string
	Adjust(item *BatchedSellerTierScore, value float64) float64
}

type CapBatchedSellerTierScoreAdjuster struct {
	Cap float64
}

var _ BatchedSellerTierScoreAdjuster = (*CapBatchedSellerTierScoreAdjuster)(nil)

func (c *CapBatchedSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedSellerTierScoreAdjuster) Adjust(item *BatchedSellerTierScore, value float64) float64 {
	return min(value, c.Cap)
}

type BatchedSellerTierScorePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ BatchedSellerTierScoreAdjuster = (*BatchedSellerTierScorePackSizeOffsetAdjuster)(nil)

func (b *BatchedSellerTierScorePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", b.Weight)
}

func (b *BatchedSellerTierScorePackSizeOffsetAdjuster) Adjust(item *BatchedSellerTierScore, value float64) float64 {
	return value + float64(item.PackSize)*b.Weight
}

type MinimumBatchedSellerTierScoreAdjuster struct {
	Minimum float64
}

var _ BatchedSellerTierScoreAdjuster = (*MinimumBatchedSellerTierScoreAdjuster)(nil)

func (m *MinimumBatchedSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedSellerTierScoreAdjuster) Adjust(item *BatchedSellerTierScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentBatchedSellerTierScoreAdjuster struct {
	Percent float64
}

var _ BatchedSellerTierScoreAdjuster = (*PercentBatchedSellerTierScoreAdjuster)(nil)

func (p *PercentBatchedSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedSellerTierScoreAdjuster) Adjust(item *BatchedSellerTierScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameBatchedSellerTierScoreAdjuster struct {
	Factors map[string]float64
}

var _ BatchedSellerTierScoreAdjuster = (*NameBatchedSellerTierScoreAdjuster)(nil)

func (n *NameBatchedSellerTierScoreAdjuster) Describe() string {
	return "by name"
}

func (n *NameBatchedSellerTierScoreAdjuster) Adjust(item *BatchedSellerTierScore, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingBatchedSellerTierScoreAdjuster struct {
	Step float64
}

var _ BatchedSellerTierScoreAdjuster = (*RoundingBatchedSellerTierScoreAdjuster)(nil)

func (r *RoundingBatchedSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedSellerTierScoreAdjuster) Adjust(item *BatchedSellerTierScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BatchedSellerTierScoreEngine runs the batched seller tier score steps in order and keeps a trace of each.
type BatchedSellerTierScoreEngine struct {
	Steps   []BatchedSellerTierScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedSellerTierScoreEngine) Evaluate(item *BatchedSellerTierScore) float64 {
	current := item.WeightedVolume()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedSellerTierScoreEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedSellerTierScoreEngine) EvaluateAll(items []*BatchedSellerTierScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBatchedSellerTierScoreEngine() *BatchedSellerTierScoreEngine {
	return &BatchedSellerTierScoreEngine{
		Steps: []BatchedSellerTierScoreAdjuster{
			&CapBatchedSellerTierScoreAdjuster{Cap: 9447.0},
			&BatchedSellerTierScorePackSizeOffsetAdjuster{Weight: 0.69},
			&MinimumBatchedSellerTierScoreAdjuster{Minimum: 27.0},
			&PercentBatchedSellerTierScoreAdjuster{Percent: 10.2},
			&NameBatchedSellerTierScoreAdjuster{Factors: map[string]float64{"central": 1.15}},
			&RoundingBatchedSellerTierScoreAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 76269.4,
	}
}

// NormalizeBatchedSellerTierScoreCode puts a batched seller tier score code in its canonical BSTS- form.
func NormalizeBatchedSellerTierScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BSTS-") {
		return clean
	}
	return fmt.Sprintf("BSTS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BatchedSellerTierScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BatchedSellerTierScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
