// Package agreement holds the manual order proposal agreement records of replenishment's order proposal work,
// and the rules, stores, and calculations around them.
package agreement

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

// ManualOrderProposalAgreementStatus where a manual order proposal agreement is in its life cycle.
type ManualOrderProposalAgreementStatus string

const (
	ManualOrderProposalAgreementStatusRequested ManualOrderProposalAgreementStatus = "requested"
	ManualOrderProposalAgreementStatusGranted   ManualOrderProposalAgreementStatus = "granted"
	ManualOrderProposalAgreementStatusRevoked   ManualOrderProposalAgreementStatus = "revoked"
	ManualOrderProposalAgreementStatusExpired   ManualOrderProposalAgreementStatus = "expired"
)

// ManualOrderProposalAgreement is the record of a manual order proposal agreement and its current status.
type ManualOrderProposalAgreement struct {
	Code       string
	Title      string
	Tags       []string
	Cost       float64
	Attributes map[string]string
	BatchSize  int
	Priority   int
	StoreID    string
	Unit       string
	Status     ManualOrderProposalAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualOrderProposalAgreement) IsTerminal() bool {
	switch m.Status {
	case ManualOrderProposalAgreementStatusExpired:
		return true
	}
	return false
}

func (m *ManualOrderProposalAgreement) CanMoveTo(next ManualOrderProposalAgreementStatus) bool {
	switch m.Status {
	case ManualOrderProposalAgreementStatusRequested:
		switch next {
		case ManualOrderProposalAgreementStatusRevoked, ManualOrderProposalAgreementStatusExpired:
			return true
		}
		return false
	case ManualOrderProposalAgreementStatusGranted:
		switch next {
		case ManualOrderProposalAgreementStatusRevoked, ManualOrderProposalAgreementStatusExpired:
			return true
		}
		return false
	case ManualOrderProposalAgreementStatusRevoked:
		switch next {
		case ManualOrderProposalAgreementStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (m *ManualOrderProposalAgreement) MoveTo(next ManualOrderProposalAgreementStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual order proposal agreement %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualOrderProposalAgreement) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Title)
}

func (m *ManualOrderProposalAgreement) HasTag(tag string) bool {
	for _, candidate := range m.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (m *ManualOrderProposalAgreement) Attribute(key string, fallback string) string {
	found, ok := m.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (m *ManualOrderProposalAgreement) EffectiveLoad() float64 {
	return math.Round(m.Cost*float64(m.BatchSize)*100) / 100
}

func (m *ManualOrderProposalAgreement) Copy() *ManualOrderProposalAgreement {
	return &ManualOrderProposalAgreement{
		Code:       m.Code,
		Title:      m.Title,
		Tags:       m.Tags,
		Cost:       m.Cost,
		Attributes: m.Attributes,
		BatchSize:  m.BatchSize,
		Priority:   m.Priority,
		StoreID:    m.StoreID,
		Unit:       m.Unit,
		Status:     m.Status,
	}
}

func (m *ManualOrderProposalAgreement) GroupKey() string {
	return text.Normalize(m.Unit)
}

// NewManualOrderProposalAgreement starts a manual order proposal agreement in status requested.
func NewManualOrderProposalAgreement(code string, title string) *ManualOrderProposalAgreement {
	return &ManualOrderProposalAgreement{
		Code:       code,
		Title:      title,
		Tags:       []string{},
		Cost:       0.0,
		Attributes: map[string]string{},
		BatchSize:  0,
		Priority:   0,
		StoreID:    "",
		Unit:       "",
		Status:     ManualOrderProposalAgreementStatusRequested,
	}
}

// ManualOrderProposalAgreementRule is a rule a manual order proposal agreement must pass. Check returns its
// problems, or none.
type ManualOrderProposalAgreementRule interface {
	Check(item *ManualOrderProposalAgreement) []string
}

type ManualOrderProposalAgreementRequiredTitleRule struct {
	Message string
}

var _ ManualOrderProposalAgreementRule = (*ManualOrderProposalAgreementRequiredTitleRule)(nil)

func (m *ManualOrderProposalAgreementRequiredTitleRule) Check(item *ManualOrderProposalAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualOrderProposalAgreementPriorityRangeRule struct {
	Min int
	Max int
}

var _ ManualOrderProposalAgreementRule = (*ManualOrderProposalAgreementPriorityRangeRule)(nil)

func (m *ManualOrderProposalAgreementPriorityRangeRule) Check(item *ManualOrderProposalAgreement) []string {
	value := item.Priority
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualOrderProposalAgreementStoreIDLengthRule struct {
	MaxLength int
}

var _ ManualOrderProposalAgreementRule = (*ManualOrderProposalAgreementStoreIDLengthRule)(nil)

func (m *ManualOrderProposalAgreementStoreIDLengthRule) Check(item *ManualOrderProposalAgreement) []string {
	size := len(item.StoreID)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualOrderProposalAgreementBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ ManualOrderProposalAgreementRule = (*ManualOrderProposalAgreementBatchSizeRangeRule)(nil)

func (m *ManualOrderProposalAgreementBatchSizeRangeRule) Check(item *ManualOrderProposalAgreement) []string {
	value := item.BatchSize
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, m.Max))
	}
	return problems
}

// ManualOrderProposalAgreementValidator runs every rule of a manual order proposal agreement.
type ManualOrderProposalAgreementValidator struct {
	Rules []ManualOrderProposalAgreementRule
}

func (m *ManualOrderProposalAgreementValidator) Validate(item *ManualOrderProposalAgreement) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualOrderProposalAgreementValidator) RequireValid(item *ManualOrderProposalAgreement) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualOrderProposalAgreementValidator) ValidateAll(items []*ManualOrderProposalAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualOrderProposalAgreementValidator() *ManualOrderProposalAgreementValidator {
	return &ManualOrderProposalAgreementValidator{
		Rules: []ManualOrderProposalAgreementRule{
			&ManualOrderProposalAgreementRequiredTitleRule{
				Message: "manual order proposal agreement needs a value",
			},
			&ManualOrderProposalAgreementPriorityRangeRule{Min: 80, Max: 120},
			&ManualOrderProposalAgreementStoreIDLengthRule{MaxLength: 86400},
			&ManualOrderProposalAgreementBatchSizeRangeRule{Min: 32, Max: 1000},
		},
	}
}

// ManualOrderProposalAgreementStore keeps manual order proposal agreements by code.
type ManualOrderProposalAgreementStore interface {
	Find(code string) (*ManualOrderProposalAgreement, bool)
	Save(item *ManualOrderProposalAgreement)
	Remove(code string) bool
	List() []*ManualOrderProposalAgreement
}

// MemoryManualOrderProposalAgreementStore keeps records in memory, in the order they were first saved.
type MemoryManualOrderProposalAgreementStore struct {
	Items map[string]*ManualOrderProposalAgreement
	Order []string
}

var _ ManualOrderProposalAgreementStore = (*MemoryManualOrderProposalAgreementStore)(nil)

func (m *MemoryManualOrderProposalAgreementStore) Find(code string) (*ManualOrderProposalAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualOrderProposalAgreementStore) Save(item *ManualOrderProposalAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualOrderProposalAgreementStore) Remove(code string) bool {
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

func (m *MemoryManualOrderProposalAgreementStore) List() []*ManualOrderProposalAgreement {
	out := []*ManualOrderProposalAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualOrderProposalAgreementStore() ManualOrderProposalAgreementStore {
	return &MemoryManualOrderProposalAgreementStore{
		Items: map[string]*ManualOrderProposalAgreement{},
		Order: []string{},
	}
}

// CachedManualOrderProposalAgreementStore serves reads from a short-lived cache in front of another store.
type CachedManualOrderProposalAgreementStore struct {
	Inner  ManualOrderProposalAgreementStore
	Cache  *cache.TTLCache[*ManualOrderProposalAgreement]
	Hits   int
	Misses int
}

var _ ManualOrderProposalAgreementStore = (*CachedManualOrderProposalAgreementStore)(nil)

func (c *CachedManualOrderProposalAgreementStore) Find(code string) (*ManualOrderProposalAgreement, bool) {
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

func (c *CachedManualOrderProposalAgreementStore) Save(item *ManualOrderProposalAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualOrderProposalAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualOrderProposalAgreementStore) List() []*ManualOrderProposalAgreement {
	return c.Inner.List()
}

func NewCachedManualOrderProposalAgreementStore(inner ManualOrderProposalAgreementStore, ttl int, clockValue clock.Clock) ManualOrderProposalAgreementStore {
	return &CachedManualOrderProposalAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualOrderProposalAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualOrderProposalAgreementQuery selects manual order proposal agreements. Empty fields match all.
type ManualOrderProposalAgreementQuery struct {
	Unit        string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (m *ManualOrderProposalAgreementQuery) Matches(item *ManualOrderProposalAgreement) bool {
	if m.Unit != "" && text.Normalize(item.Unit) != text.Normalize(m.Unit) {
		return false
	}
	if item.Priority < m.MinPriority {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualOrderProposalAgreementQuery) Apply(items []*ManualOrderProposalAgreement) []*ManualOrderProposalAgreement {
	matched := collections.Filter(items, func(candidate *ManualOrderProposalAgreement) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualOrderProposalAgreements(store ManualOrderProposalAgreementStore, query *ManualOrderProposalAgreementQuery) []*ManualOrderProposalAgreement {
	return query.Apply(store.List())
}

// ManualOrderProposalAgreementAdjuster is one step of the manual order proposal agreement calculation.
type ManualOrderProposalAgreementAdjuster interface {
	Describe() string
	Adjust(item *ManualOrderProposalAgreement, value float64) float64
}

type TieredManualOrderProposalAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualOrderProposalAgreementAdjuster = (*TieredManualOrderProposalAgreementAdjuster)(nil)

func (tmopaa *TieredManualOrderProposalAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmopaa.Bounds))
}

func (tmopaa *TieredManualOrderProposalAgreementAdjuster) Adjust(item *ManualOrderProposalAgreement, value float64) float64 {
	for index := range len(tmopaa.Bounds) {
		if value <= tmopaa.Bounds[index] && index < len(tmopaa.Rates) {
			return value * tmopaa.Rates[index]
		}
	}
	return value
}

type RoundingManualOrderProposalAgreementAdjuster struct {
	Step float64
}

var _ ManualOrderProposalAgreementAdjuster = (*RoundingManualOrderProposalAgreementAdjuster)(nil)

func (r *RoundingManualOrderProposalAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualOrderProposalAgreementAdjuster) Adjust(item *ManualOrderProposalAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitManualOrderProposalAgreementAdjuster struct {
	Factors map[string]float64
}

var _ ManualOrderProposalAgreementAdjuster = (*UnitManualOrderProposalAgreementAdjuster)(nil)

func (u *UnitManualOrderProposalAgreementAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitManualOrderProposalAgreementAdjuster) Adjust(item *ManualOrderProposalAgreement, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentManualOrderProposalAgreementAdjuster struct {
	Percent float64
}

var _ ManualOrderProposalAgreementAdjuster = (*PercentManualOrderProposalAgreementAdjuster)(nil)

func (p *PercentManualOrderProposalAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualOrderProposalAgreementAdjuster) Adjust(item *ManualOrderProposalAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ManualOrderProposalAgreementEngine runs the manual order proposal agreement steps in order and keeps a
// trace of each.
type ManualOrderProposalAgreementEngine struct {
	Steps   []ManualOrderProposalAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualOrderProposalAgreementEngine) Run(item *ManualOrderProposalAgreement) float64 {
	current := item.EffectiveLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualOrderProposalAgreementEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualOrderProposalAgreementEngine) EvaluateAll(items []*ManualOrderProposalAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualOrderProposalAgreementEngine() *ManualOrderProposalAgreementEngine {
	return &ManualOrderProposalAgreementEngine{
		Steps: []ManualOrderProposalAgreementAdjuster{
			&TieredManualOrderProposalAgreementAdjuster{
				Bounds: []float64{1580.0, 6525.0, 6726.0, 7244.0},
				Rates:  []float64{0.99, 1.11, 0.95, 1.13},
			},
			&RoundingManualOrderProposalAgreementAdjuster{Step: 5.0},
			&UnitManualOrderProposalAgreementAdjuster{
				Factors: map[string]float64{"central": 1.32, "south": 1.17},
			},
			&PercentManualOrderProposalAgreementAdjuster{Percent: -22.4},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 10400.4,
	}
}

func ManualOrderProposalAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergeManualOrderProposalAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyManualOrderProposalAgreement names the band a manual order proposal agreement score falls in.
func ClassifyManualOrderProposalAgreement(score float64) string {
	if score < 16.5 {
		return "ok"
	}
	if score < 39.4 {
		return "elevated"
	}
	return "minimal"
}

func ManualOrderProposalAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
