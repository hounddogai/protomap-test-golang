package overrideitem

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistTierStatus where a stylist tier is in its life cycle.
type StylistTierStatus string

const (
	StylistTierStatusNew     StylistTierStatus = "new"
	StylistTierStatusQueued  StylistTierStatus = "queued"
	StylistTierStatusRunning StylistTierStatus = "running"
	StylistTierStatusDone    StylistTierStatus = "done"
	StylistTierStatusFailed  StylistTierStatus = "failed"
)

// StylistTier is the record of a stylist tier and its current status.
type StylistTier struct {
	Code        string
	Title       string
	Checksum    string
	OwnerID     string
	Description string
	Timezone    string
	VendorID    string
	ListPrice   float64
	Status      StylistTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistTier) IsTerminal() bool {
	switch s.Status {
	case StylistTierStatusFailed:
		return true
	}
	return false
}

func (s *StylistTier) CanMoveTo(next StylistTierStatus) bool {
	switch s.Status {
	case StylistTierStatusNew:
		return next == StylistTierStatusQueued || next == StylistTierStatusRunning
	case StylistTierStatusQueued:
		switch next {
		case StylistTierStatusRunning, StylistTierStatusFailed:
			return true
		}
		return false
	case StylistTierStatusRunning:
		switch next {
		case StylistTierStatusDone, StylistTierStatusFailed:
			return true
		}
		return false
	case StylistTierStatusDone:
		return next == StylistTierStatusFailed
	}
	return false
}

func (s *StylistTier) MoveTo(next StylistTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistTier) Label() string {
	return fmt.Sprintf("%v %v", "stylist tier", s.Code)
}

func (s *StylistTier) MeasuredValue() float64 {
	return s.ListPrice
}

func (s *StylistTier) Copy() *StylistTier {
	return &StylistTier{
		Code:        s.Code,
		Title:       s.Title,
		Checksum:    s.Checksum,
		OwnerID:     s.OwnerID,
		Description: s.Description,
		Timezone:    s.Timezone,
		VendorID:    s.VendorID,
		ListPrice:   s.ListPrice,
		Status:      s.Status,
	}
}

func (s *StylistTier) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStylistTier starts a stylist tier in status new.
func NewStylistTier(code string, title string) *StylistTier {
	return &StylistTier{
		Code:        code,
		Title:       title,
		Checksum:    "",
		OwnerID:     "",
		Description: "",
		Timezone:    "",
		VendorID:    "",
		ListPrice:   0.0,
		Status:      StylistTierStatusNew,
	}
}

// StylistTierRule is a rule a stylist tier must pass. Check returns its problems, or none.
type StylistTierRule interface {
	Check(item *StylistTier) []string
}

type StylistTierChecksumLengthRule struct {
	MaxLength int
}

var _ StylistTierRule = (*StylistTierChecksumLengthRule)(nil)

func (s *StylistTierChecksumLengthRule) Check(item *StylistTier) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistTierRequiredOwnerIDRule struct {
	Message string
}

var _ StylistTierRule = (*StylistTierRequiredOwnerIDRule)(nil)

func (s *StylistTierRequiredOwnerIDRule) Check(item *StylistTier) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistTierCodePrefixRule struct {
	Prefix string
}

var _ StylistTierRule = (*StylistTierCodePrefixRule)(nil)

func (s *StylistTierCodePrefixRule) Check(item *StylistTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// StylistTierValidator runs every rule of a stylist tier.
type StylistTierValidator struct {
	Rules []StylistTierRule
}

func (s *StylistTierValidator) Validate(item *StylistTier) []string {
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

func (s *StylistTierValidator) RequireValid(item *StylistTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistTierValidator) ValidateAll(items []*StylistTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistTierValidator() *StylistTierValidator {
	return &StylistTierValidator{
		Rules: []StylistTierRule{
			&StylistTierChecksumLengthRule{MaxLength: 255},
			&StylistTierRequiredOwnerIDRule{Message: "stylist tier needs an entry"},
			&StylistTierCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// StylistTierStore keeps stylist tiers by code.
type StylistTierStore interface {
	Find(code string) (*StylistTier, bool)
	Save(item *StylistTier)
	Remove(code string) bool
	List() []*StylistTier
}

// MemoryStylistTierStore keeps records in memory, in the order they were first saved.
type MemoryStylistTierStore struct {
	Items map[string]*StylistTier
	Order []string
}

var _ StylistTierStore = (*MemoryStylistTierStore)(nil)

func (m *MemoryStylistTierStore) Find(code string) (*StylistTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistTierStore) Save(item *StylistTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistTierStore) Remove(code string) bool {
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

func (m *MemoryStylistTierStore) List() []*StylistTier {
	out := []*StylistTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistTierStore() StylistTierStore {
	return &MemoryStylistTierStore{Items: map[string]*StylistTier{}, Order: []string{}}
}

// CachedStylistTierStore serves reads from a short-lived cache in front of another store.
type CachedStylistTierStore struct {
	Inner  StylistTierStore
	Cache  *cache.TTLCache[*StylistTier]
	Hits   int
	Misses int
}

var _ StylistTierStore = (*CachedStylistTierStore)(nil)

func (c *CachedStylistTierStore) Find(code string) (*StylistTier, bool) {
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

func (c *CachedStylistTierStore) Save(item *StylistTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistTierStore) List() []*StylistTier {
	return c.Inner.List()
}

func NewCachedStylistTierStore(inner StylistTierStore, ttl int, clockValue clock.Clock) StylistTierStore {
	return &CachedStylistTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistTierQuery selects stylist tiers. Empty fields match all.
type StylistTierQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *StylistTierQuery) Matches(item *StylistTier) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistTierQuery) Apply(items []*StylistTier) []*StylistTier {
	matched := collections.Filter(items, func(candidate *StylistTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistTiers(store StylistTierStore, query *StylistTierQuery) []*StylistTier {
	return query.Apply(store.List())
}

// StylistTierModifier is one step of the stylist tier calculation.
type StylistTierModifier interface {
	Describe() string
	Adjust(item *StylistTier, value float64) float64
}

type StylistTierListPriceOffsetAdjuster struct {
	Weight float64
}

var _ StylistTierModifier = (*StylistTierListPriceOffsetAdjuster)(nil)

func (s *StylistTierListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", s.Weight)
}

func (s *StylistTierListPriceOffsetAdjuster) Adjust(item *StylistTier, value float64) float64 {
	return value + item.ListPrice*s.Weight
}

type MinimumStylistTierAdjuster struct {
	Minimum float64
}

var _ StylistTierModifier = (*MinimumStylistTierAdjuster)(nil)

func (m *MinimumStylistTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistTierAdjuster) Adjust(item *StylistTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleStylistTierAdjuster struct {
	Factors map[string]float64
}

var _ StylistTierModifier = (*TitleStylistTierAdjuster)(nil)

func (tsta *TitleStylistTierAdjuster) Describe() string {
	return "by title"
}

func (tsta *TitleStylistTierAdjuster) Adjust(item *StylistTier, value float64) float64 {
	factor, ok := tsta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// StylistTierEngine runs the stylist tier steps in order and keeps a trace of each.
type StylistTierEngine struct {
	Steps   []StylistTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistTierEngine) Compute(item *StylistTier) float64 {
	current := item.MeasuredValue()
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

func (s *StylistTierEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistTierEngine) EvaluateAll(items []*StylistTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistTierEngine() *StylistTierEngine {
	return &StylistTierEngine{
		Steps: []StylistTierModifier{
			&StylistTierListPriceOffsetAdjuster{Weight: 0.16},
			&MinimumStylistTierAdjuster{Minimum: 6.3},
			&TitleStylistTierAdjuster{Factors: map[string]float64{"retail": 0.99, "online": 0.74, "west": 1.13}},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 34998.5,
	}
}

// StylistTierView how screens and exports show a stylist tier.
type StylistTierView struct {
	Code        string
	TitleText   string
	Checksum    string
	OwnerID     string
	Description string
	Timezone    string
	VendorID    string
	ListPrice   string
	StatusLabel string
}

func ToStylistTierView(item *StylistTier) *StylistTierView {
	return &StylistTierView{
		Code:        item.Code,
		TitleText:   item.Title,
		Checksum:    item.Checksum,
		OwnerID:     text.Truncate(item.OwnerID, 120),
		Description: text.Truncate(item.Description, 40),
		Timezone:    item.Timezone,
		VendorID:    item.VendorID,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToStylistTierViews(items []*StylistTier) []*StylistTierView {
	views := []*StylistTierView{}
	for _, item := range items {
		views = append(views, ToStylistTierView(item))
	}
	return views
}

func SumStylistTierView(view *StylistTierView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// StylistTierWorkflow moves stylist tiers through their life cycle and keeps a journal of what it did.
type StylistTierWorkflow struct {
	Store     StylistTierStore
	Validator *StylistTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistTierEngine
}

func (s *StylistTierWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistTierWorkflow) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist tier %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistTierStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *StylistTierWorkflow) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist tier %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistTierStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *StylistTierWorkflow) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist tier %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistTierWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewStylistTierWorkflow(store StylistTierStore, clockValue clock.Clock) *StylistTierWorkflow {
	return &StylistTierWorkflow{
		Store:     store,
		Validator: DefaultStylistTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistTierEngine(),
	}
}

// ProbeStylistTier runs the default retry policy against a probe that succeeds late.
func ProbeStylistTier() int {
	policy := retry.DefaultPolicy("stylist-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// StylistTierBudgetFit counts how many amounts fit in a budget of 14222.0, in order.
func StylistTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14222.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
