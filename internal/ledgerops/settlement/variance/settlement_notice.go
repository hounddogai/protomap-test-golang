package variance

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementNoticeStatus where a settlement notice is in its life cycle.
type SettlementNoticeStatus string

const (
	SettlementNoticeStatusDraft     SettlementNoticeStatus = "draft"
	SettlementNoticeStatusPending   SettlementNoticeStatus = "pending"
	SettlementNoticeStatusActive    SettlementNoticeStatus = "active"
	SettlementNoticeStatusSuspended SettlementNoticeStatus = "suspended"
	SettlementNoticeStatusClosed    SettlementNoticeStatus = "closed"
)

// SettlementNotice is a settlement notice as the settlement team keeps it.
type SettlementNotice struct {
	Code     string
	Label    string
	Tags     []string
	SKU      string
	Weight   float64
	Title    string
	Amount   float64
	Channel  string
	Checksum string
	Status   SettlementNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementNotice) IsTerminal() bool {
	switch s.Status {
	case SettlementNoticeStatusClosed:
		return true
	}
	return false
}

func (s *SettlementNotice) CanMoveTo(next SettlementNoticeStatus) bool {
	switch s.Status {
	case SettlementNoticeStatusDraft:
		switch next {
		case SettlementNoticeStatusClosed:
			return true
		}
		return false
	case SettlementNoticeStatusPending:
		switch next {
		case SettlementNoticeStatusActive:
			return true
		}
		return false
	case SettlementNoticeStatusActive:
		return next == SettlementNoticeStatusSuspended || next == SettlementNoticeStatusClosed
	case SettlementNoticeStatusSuspended:
		return next == SettlementNoticeStatusClosed
	}
	return false
}

func (s *SettlementNotice) MoveTo(next SettlementNoticeStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement notice %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementNotice) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "settlement notice", s.Code)
}

func (s *SettlementNotice) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SettlementNotice) AdjustedVolume() float64 {
	return math.Round((s.Weight+s.Amount)*100) / 100
}

func (s *SettlementNotice) Copy() *SettlementNotice {
	return &SettlementNotice{
		Code:     s.Code,
		Label:    s.Label,
		Tags:     s.Tags,
		SKU:      s.SKU,
		Weight:   s.Weight,
		Title:    s.Title,
		Amount:   s.Amount,
		Channel:  s.Channel,
		Checksum: s.Checksum,
		Status:   s.Status,
	}
}

func (s *SettlementNotice) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewSettlementNotice starts a settlement notice in status draft.
func NewSettlementNotice(code string, label string) *SettlementNotice {
	return &SettlementNotice{
		Code:     code,
		Label:    label,
		Tags:     []string{},
		SKU:      "",
		Weight:   0.0,
		Title:    "",
		Amount:   0.0,
		Channel:  "",
		Checksum: "",
		Status:   SettlementNoticeStatusDraft,
	}
}

// SettlementNoticeRule is a rule a settlement notice must pass. Check returns its problems, or none.
type SettlementNoticeRule interface {
	Check(item *SettlementNotice) []string
}

type SettlementNoticeTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ SettlementNoticeRule = (*SettlementNoticeTagsLimitRule)(nil)

func (s *SettlementNoticeTagsLimitRule) Check(item *SettlementNotice) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type SettlementNoticeLabelLengthRule struct {
	MaxLength int
}

var _ SettlementNoticeRule = (*SettlementNoticeLabelLengthRule)(nil)

func (s *SettlementNoticeLabelLengthRule) Check(item *SettlementNotice) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementNoticeSKULengthRule struct {
	MaxLength int
}

var _ SettlementNoticeRule = (*SettlementNoticeSKULengthRule)(nil)

func (s *SettlementNoticeSKULengthRule) Check(item *SettlementNotice) []string {
	size := len(item.SKU)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementNoticeTitleLengthRule struct {
	MaxLength int
}

var _ SettlementNoticeRule = (*SettlementNoticeTitleLengthRule)(nil)

func (s *SettlementNoticeTitleLengthRule) Check(item *SettlementNotice) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SettlementNoticeValidator runs every rule of a settlement notice.
type SettlementNoticeValidator struct {
	Rules []SettlementNoticeRule
}

func (s *SettlementNoticeValidator) Validate(item *SettlementNotice) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SettlementNoticeValidator) RequireValid(item *SettlementNotice) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementNoticeValidator) ValidateAll(items []*SettlementNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementNoticeValidator() *SettlementNoticeValidator {
	return &SettlementNoticeValidator{
		Rules: []SettlementNoticeRule{
			&SettlementNoticeTagsLimitRule{MaxCount: 1000, Banned: []string{"manual", "weighted"}},
			&SettlementNoticeLabelLengthRule{MaxLength: 3600},
			&SettlementNoticeSKULengthRule{MaxLength: 16},
			&SettlementNoticeTitleLengthRule{MaxLength: 255},
		},
	}
}

// SettlementNoticeStore keeps settlement notices by code.
type SettlementNoticeStore interface {
	Find(code string) (*SettlementNotice, bool)
	Save(item *SettlementNotice)
	Remove(code string) bool
	List() []*SettlementNotice
}

// MemorySettlementNoticeStore keeps records in memory, in the order they were first saved.
type MemorySettlementNoticeStore struct {
	Items map[string]*SettlementNotice
	Order []string
}

var _ SettlementNoticeStore = (*MemorySettlementNoticeStore)(nil)

func (m *MemorySettlementNoticeStore) Find(code string) (*SettlementNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementNoticeStore) Save(item *SettlementNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementNoticeStore) Remove(code string) bool {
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

func (m *MemorySettlementNoticeStore) List() []*SettlementNotice {
	out := []*SettlementNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementNoticeStore() SettlementNoticeStore {
	return &MemorySettlementNoticeStore{Items: map[string]*SettlementNotice{}, Order: []string{}}
}

// CachedSettlementNoticeStore serves reads from a short-lived cache in front of another store.
type CachedSettlementNoticeStore struct {
	Inner  SettlementNoticeStore
	Cache  *cache.TTLCache[*SettlementNotice]
	Hits   int
	Misses int
}

var _ SettlementNoticeStore = (*CachedSettlementNoticeStore)(nil)

func (c *CachedSettlementNoticeStore) Find(code string) (*SettlementNotice, bool) {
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

func (c *CachedSettlementNoticeStore) Save(item *SettlementNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementNoticeStore) List() []*SettlementNotice {
	return c.Inner.List()
}

func NewCachedSettlementNoticeStore(inner SettlementNoticeStore, ttl int, clockValue clock.Clock) SettlementNoticeStore {
	return &CachedSettlementNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementNoticeQuery selects settlement notices. Empty fields match all.
type SettlementNoticeQuery struct {
	Channel   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *SettlementNoticeQuery) Matches(item *SettlementNotice) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementNoticeQuery) Apply(items []*SettlementNotice) []*SettlementNotice {
	matched := collections.Filter(items, func(candidate *SettlementNotice) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementNotices(store SettlementNoticeStore, query *SettlementNoticeQuery) []*SettlementNotice {
	return query.Apply(store.List())
}

// SettlementNoticeFactor is one step of the settlement notice calculation.
type SettlementNoticeFactor interface {
	Describe() string
	Adjust(item *SettlementNotice, value float64) float64
}

type SettlementNoticeWeightOffsetAdjuster struct {
	Weight float64
}

var _ SettlementNoticeFactor = (*SettlementNoticeWeightOffsetAdjuster)(nil)

func (s *SettlementNoticeWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", s.Weight)
}

func (s *SettlementNoticeWeightOffsetAdjuster) Adjust(item *SettlementNotice, value float64) float64 {
	return value + item.Weight*s.Weight
}

type MinimumSettlementNoticeAdjuster struct {
	Minimum float64
}

var _ SettlementNoticeFactor = (*MinimumSettlementNoticeAdjuster)(nil)

func (m *MinimumSettlementNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementNoticeAdjuster) Adjust(item *SettlementNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSettlementNoticeAdjuster struct {
	Percent float64
}

var _ SettlementNoticeFactor = (*PercentSettlementNoticeAdjuster)(nil)

func (p *PercentSettlementNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementNoticeAdjuster) Adjust(item *SettlementNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelSettlementNoticeAdjuster struct {
	Factors map[string]float64
}

var _ SettlementNoticeFactor = (*ChannelSettlementNoticeAdjuster)(nil)

func (c *ChannelSettlementNoticeAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelSettlementNoticeAdjuster) Adjust(item *SettlementNotice, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SettlementNoticeEngine runs the settlement notice steps in order and keeps a trace of each.
type SettlementNoticeEngine struct {
	Steps   []SettlementNoticeFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementNoticeEngine) Compute(item *SettlementNotice) float64 {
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

func (s *SettlementNoticeEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementNoticeEngine) EvaluateAll(items []*SettlementNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSettlementNoticeEngine() *SettlementNoticeEngine {
	return &SettlementNoticeEngine{
		Steps: []SettlementNoticeFactor{
			&SettlementNoticeWeightOffsetAdjuster{Weight: 0.06},
			&MinimumSettlementNoticeAdjuster{Minimum: 3.8},
			&PercentSettlementNoticeAdjuster{Percent: -6.1},
			&ChannelSettlementNoticeAdjuster{Factors: map[string]float64{"central": 1.33}},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 10869.9,
	}
}

func MergeSettlementNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// SettlementNoticeBudgetFit counts how many amounts fit in a budget of 15360.0, in order.
func SettlementNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15360.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
