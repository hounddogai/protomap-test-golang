// Package mapping holds the settlement mapping records of ledgerops's settlement work, and the rules, stores,
// and calculations around them.
package mapping

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementMappingStatus where a settlement mapping is in its life cycle.
type SettlementMappingStatus string

const (
	SettlementMappingStatusOpen     SettlementMappingStatus = "open"
	SettlementMappingStatusInReview SettlementMappingStatus = "in_review"
	SettlementMappingStatusResolved SettlementMappingStatus = "resolved"
	SettlementMappingStatusReopened SettlementMappingStatus = "reopened"
	SettlementMappingStatusArchived SettlementMappingStatus = "archived"
)

// SettlementMapping is the record of a settlement mapping and its current status.
type SettlementMapping struct {
	Code            string
	Label           string
	PromoCode       string
	Approved        bool
	Retries         int
	DurationMinutes int
	ExternalRef     string
	Phone           string
	Status          SettlementMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementMapping) IsTerminal() bool {
	switch s.Status {
	case SettlementMappingStatusArchived:
		return true
	}
	return false
}

func (s *SettlementMapping) CanMoveTo(next SettlementMappingStatus) bool {
	switch s.Status {
	case SettlementMappingStatusOpen:
		return next == SettlementMappingStatusInReview || next == SettlementMappingStatusArchived
	case SettlementMappingStatusInReview:
		return next == SettlementMappingStatusArchived
	case SettlementMappingStatusResolved:
		switch next {
		case SettlementMappingStatusReopened, SettlementMappingStatusArchived:
			return true
		}
		return false
	case SettlementMappingStatusReopened:
		return next == SettlementMappingStatusArchived
	}
	return false
}

func (s *SettlementMapping) MoveTo(next SettlementMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementMapping) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "settlement mapping", s.Code)
}

func (s *SettlementMapping) AdjustedVolume() float64 {
	return math.Round((float64(s.Retries)-float64(s.DurationMinutes))*100) / 100
}

func (s *SettlementMapping) Copy() *SettlementMapping {
	return &SettlementMapping{
		Code:            s.Code,
		Label:           s.Label,
		PromoCode:       s.PromoCode,
		Approved:        s.Approved,
		Retries:         s.Retries,
		DurationMinutes: s.DurationMinutes,
		ExternalRef:     s.ExternalRef,
		Phone:           s.Phone,
		Status:          s.Status,
	}
}

func (s *SettlementMapping) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementMapping starts a settlement mapping in status open.
func NewSettlementMapping(code string, label string) *SettlementMapping {
	return &SettlementMapping{
		Code:            code,
		Label:           label,
		PromoCode:       "",
		Approved:        false,
		Retries:         0,
		DurationMinutes: 0,
		ExternalRef:     "",
		Phone:           "",
		Status:          SettlementMappingStatusOpen,
	}
}

// SettlementMappingStore keeps settlement mappings by code.
type SettlementMappingStore interface {
	Find(code string) (*SettlementMapping, bool)
	Save(item *SettlementMapping)
	Remove(code string) bool
	List() []*SettlementMapping
}

// MemorySettlementMappingStore keeps records in memory, in the order they were first saved.
type MemorySettlementMappingStore struct {
	Items map[string]*SettlementMapping
	Order []string
}

var _ SettlementMappingStore = (*MemorySettlementMappingStore)(nil)

func (m *MemorySettlementMappingStore) Find(code string) (*SettlementMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementMappingStore) Save(item *SettlementMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementMappingStore) Remove(code string) bool {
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

func (m *MemorySettlementMappingStore) List() []*SettlementMapping {
	out := []*SettlementMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementMappingStore() SettlementMappingStore {
	return &MemorySettlementMappingStore{Items: map[string]*SettlementMapping{}, Order: []string{}}
}

// CachedSettlementMappingStore serves reads from a short-lived cache in front of another store.
type CachedSettlementMappingStore struct {
	Inner  SettlementMappingStore
	Cache  *cache.TTLCache[*SettlementMapping]
	Hits   int
	Misses int
}

var _ SettlementMappingStore = (*CachedSettlementMappingStore)(nil)

func (c *CachedSettlementMappingStore) Find(code string) (*SettlementMapping, bool) {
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

func (c *CachedSettlementMappingStore) Save(item *SettlementMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementMappingStore) List() []*SettlementMapping {
	return c.Inner.List()
}

func NewCachedSettlementMappingStore(inner SettlementMappingStore, ttl int, clockValue clock.Clock) SettlementMappingStore {
	return &CachedSettlementMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementMappingQuery selects settlement mappings. Empty fields match all.
type SettlementMappingQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *SettlementMappingQuery) Matches(item *SettlementMapping) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementMappingQuery) Apply(items []*SettlementMapping) []*SettlementMapping {
	matched := collections.Filter(items, func(candidate *SettlementMapping) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementMappings(store SettlementMappingStore, query *SettlementMappingQuery) []*SettlementMapping {
	return query.Apply(store.List())
}

// SettlementMappingAdjuster is one step of the settlement mapping calculation.
type SettlementMappingAdjuster interface {
	Describe() string
	Adjust(item *SettlementMapping, value float64) float64
}

type TieredSettlementMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementMappingAdjuster = (*TieredSettlementMappingAdjuster)(nil)

func (tsma *TieredSettlementMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsma.Bounds))
}

func (tsma *TieredSettlementMappingAdjuster) Adjust(item *SettlementMapping, value float64) float64 {
	for index := range len(tsma.Bounds) {
		if value <= tsma.Bounds[index] && index < len(tsma.Rates) {
			return value * tsma.Rates[index]
		}
	}
	return value
}

type LabelSettlementMappingAdjuster struct {
	Factors map[string]float64
}

var _ SettlementMappingAdjuster = (*LabelSettlementMappingAdjuster)(nil)

func (l *LabelSettlementMappingAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSettlementMappingAdjuster) Adjust(item *SettlementMapping, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type SettlementMappingDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ SettlementMappingAdjuster = (*SettlementMappingDurationMinutesOffsetAdjuster)(nil)

func (s *SettlementMappingDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", s.Weight)
}

func (s *SettlementMappingDurationMinutesOffsetAdjuster) Adjust(item *SettlementMapping, value float64) float64 {
	return value + float64(item.DurationMinutes)*s.Weight
}

type PercentSettlementMappingAdjuster struct {
	Percent float64
}

var _ SettlementMappingAdjuster = (*PercentSettlementMappingAdjuster)(nil)

func (p *PercentSettlementMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementMappingAdjuster) Adjust(item *SettlementMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SettlementMappingEngine runs the settlement mapping steps in order and keeps a trace of each.
type SettlementMappingEngine struct {
	Steps   []SettlementMappingAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementMappingEngine) Compute(item *SettlementMapping) float64 {
	current := item.AdjustedVolume()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SettlementMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementMappingEngine) EvaluateAll(items []*SettlementMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSettlementMappingEngine() *SettlementMappingEngine {
	return &SettlementMappingEngine{
		Steps: []SettlementMappingAdjuster{
			&TieredSettlementMappingAdjuster{Bounds: []float64{556.0, 2738.0}, Rates: []float64{1.01, 1.04}},
			&LabelSettlementMappingAdjuster{
				Factors: map[string]float64{"west": 0.82, "north": 1.35, "east": 0.8},
			},
			&SettlementMappingDurationMinutesOffsetAdjuster{Weight: 1.77},
			&PercentSettlementMappingAdjuster{Percent: 11.6},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 44925.4,
	}
}

// SettlementMappingView how screens and exports show a settlement mapping.
type SettlementMappingView struct {
	CodeText            string
	Label               string
	PromoCodeText       string
	Approved            string
	Retries             string
	DurationMinutesText string
	ExternalRef         string
	Phone               string
	StatusLabel         string
}

func ToSettlementMappingView(item *SettlementMapping) *SettlementMappingView {
	return &SettlementMappingView{
		CodeText:            item.Code,
		Label:               item.Label,
		PromoCodeText:       text.Truncate(item.PromoCode, 80),
		Approved:            fmt.Sprintf("%v", item.Approved),
		Retries:             strconv.Itoa(item.Retries),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		ExternalRef:         item.ExternalRef,
		Phone:               item.Phone,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementMappingViews(items []*SettlementMapping) []*SettlementMappingView {
	views := []*SettlementMappingView{}
	for _, item := range items {
		views = append(views, ToSettlementMappingView(item))
	}
	return views
}

func SumSettlementMappingView(view *SettlementMappingView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedRetries) + float64(parsedDurationMinutes), nil
}

// ClassifySettlementMapping names the band a settlement mapping score falls in.
func ClassifySettlementMapping(score float64) string {
	if score < 17.9 {
		return "critical"
	}
	if score < 31.6 {
		return "medium"
	}
	if score < 94.3 {
		return "watch"
	}
	return "high"
}

func MergeSettlementMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SettlementMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
