// Package tier holds the seasonal demand tier records of replenishment's demand work, and the rules, stores,
// and calculations around them.
package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalDemandTierStatus where a seasonal demand tier is in its life cycle.
type SeasonalDemandTierStatus string

const (
	SeasonalDemandTierStatusRequested SeasonalDemandTierStatus = "requested"
	SeasonalDemandTierStatusGranted   SeasonalDemandTierStatus = "granted"
	SeasonalDemandTierStatusRevoked   SeasonalDemandTierStatus = "revoked"
	SeasonalDemandTierStatusExpired   SeasonalDemandTierStatus = "expired"
)

// SeasonalDemandTier is a seasonal demand tier. Its code is unique within a tenant.
type SeasonalDemandTier struct {
	Code      string
	Name      string
	Source    string
	BatchSize int
	VendorID  string
	StoreID   string
	Status    SeasonalDemandTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalDemandTier) IsTerminal() bool {
	switch s.Status {
	case SeasonalDemandTierStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalDemandTier) CanMoveTo(next SeasonalDemandTierStatus) bool {
	switch s.Status {
	case SeasonalDemandTierStatusRequested:
		return next == SeasonalDemandTierStatusGranted || next == SeasonalDemandTierStatusExpired
	case SeasonalDemandTierStatusGranted:
		return next == SeasonalDemandTierStatusRevoked
	case SeasonalDemandTierStatusRevoked:
		switch next {
		case SeasonalDemandTierStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalDemandTier) MoveTo(next SeasonalDemandTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal demand tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalDemandTier) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *SeasonalDemandTier) MeasuredValue() float64 {
	return float64(s.BatchSize)
}

func (s *SeasonalDemandTier) Copy() *SeasonalDemandTier {
	return &SeasonalDemandTier{
		Code:      s.Code,
		Name:      s.Name,
		Source:    s.Source,
		BatchSize: s.BatchSize,
		VendorID:  s.VendorID,
		StoreID:   s.StoreID,
		Status:    s.Status,
	}
}

func (s *SeasonalDemandTier) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewSeasonalDemandTier starts a seasonal demand tier in status requested.
func NewSeasonalDemandTier(code string, name string) *SeasonalDemandTier {
	return &SeasonalDemandTier{
		Code:      code,
		Name:      name,
		Source:    "",
		BatchSize: 0,
		VendorID:  "",
		StoreID:   "",
		Status:    SeasonalDemandTierStatusRequested,
	}
}

// SeasonalDemandTierRule is a rule a seasonal demand tier must pass. Check returns its problems, or none.
type SeasonalDemandTierRule interface {
	Check(item *SeasonalDemandTier) []string
}

type SeasonalDemandTierVendorIDLengthRule struct {
	MaxLength int
}

var _ SeasonalDemandTierRule = (*SeasonalDemandTierVendorIDLengthRule)(nil)

func (s *SeasonalDemandTierVendorIDLengthRule) Check(item *SeasonalDemandTier) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalDemandTierBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ SeasonalDemandTierRule = (*SeasonalDemandTierBatchSizeRangeRule)(nil)

func (s *SeasonalDemandTierBatchSizeRangeRule) Check(item *SeasonalDemandTier) []string {
	value := item.BatchSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalDemandTierCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalDemandTierRule = (*SeasonalDemandTierCodeLengthRule)(nil)

func (s *SeasonalDemandTierCodeLengthRule) Check(item *SeasonalDemandTier) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalDemandTierRequiredSourceRule struct {
	Message string
}

var _ SeasonalDemandTierRule = (*SeasonalDemandTierRequiredSourceRule)(nil)

func (s *SeasonalDemandTierRequiredSourceRule) Check(item *SeasonalDemandTier) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalDemandTierValidator runs every rule of a seasonal demand tier.
type SeasonalDemandTierValidator struct {
	Rules []SeasonalDemandTierRule
}

func (s *SeasonalDemandTierValidator) Validate(item *SeasonalDemandTier) []string {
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

func (s *SeasonalDemandTierValidator) RequireValid(item *SeasonalDemandTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalDemandTierValidator) ValidateAll(items []*SeasonalDemandTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalDemandTierValidator() *SeasonalDemandTierValidator {
	return &SeasonalDemandTierValidator{
		Rules: []SeasonalDemandTierRule{
			&SeasonalDemandTierVendorIDLengthRule{MaxLength: 32},
			&SeasonalDemandTierBatchSizeRangeRule{Min: 16, Max: 64},
			&SeasonalDemandTierCodeLengthRule{MaxLength: 32},
			&SeasonalDemandTierRequiredSourceRule{Message: "seasonal demand tier needs this field"},
		},
	}
}

// SeasonalDemandTierStore keeps seasonal demand tiers by code.
type SeasonalDemandTierStore interface {
	Find(code string) (*SeasonalDemandTier, bool)
	Save(item *SeasonalDemandTier)
	Remove(code string) bool
	List() []*SeasonalDemandTier
}

// MemorySeasonalDemandTierStore keeps records in memory, in the order they were first saved.
type MemorySeasonalDemandTierStore struct {
	Items map[string]*SeasonalDemandTier
	Order []string
}

var _ SeasonalDemandTierStore = (*MemorySeasonalDemandTierStore)(nil)

func (m *MemorySeasonalDemandTierStore) Find(code string) (*SeasonalDemandTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalDemandTierStore) Save(item *SeasonalDemandTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalDemandTierStore) Remove(code string) bool {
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

func (m *MemorySeasonalDemandTierStore) List() []*SeasonalDemandTier {
	out := []*SeasonalDemandTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalDemandTierStore() SeasonalDemandTierStore {
	return &MemorySeasonalDemandTierStore{Items: map[string]*SeasonalDemandTier{}, Order: []string{}}
}

// CachedSeasonalDemandTierStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalDemandTierStore struct {
	Inner  SeasonalDemandTierStore
	Cache  *cache.TTLCache[*SeasonalDemandTier]
	Hits   int
	Misses int
}

var _ SeasonalDemandTierStore = (*CachedSeasonalDemandTierStore)(nil)

func (c *CachedSeasonalDemandTierStore) Find(code string) (*SeasonalDemandTier, bool) {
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

func (c *CachedSeasonalDemandTierStore) Save(item *SeasonalDemandTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalDemandTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalDemandTierStore) List() []*SeasonalDemandTier {
	return c.Inner.List()
}

func NewCachedSeasonalDemandTierStore(inner SeasonalDemandTierStore, ttl int, clockValue clock.Clock) SeasonalDemandTierStore {
	return &CachedSeasonalDemandTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalDemandTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalDemandTierQuery selects seasonal demand tiers. Empty fields match all.
type SeasonalDemandTierQuery struct {
	Source       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *SeasonalDemandTierQuery) Matches(item *SeasonalDemandTier) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalDemandTierQuery) Apply(items []*SeasonalDemandTier) []*SeasonalDemandTier {
	matched := collections.Filter(items, func(candidate *SeasonalDemandTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalDemandTiers(store SeasonalDemandTierStore, query *SeasonalDemandTierQuery) []*SeasonalDemandTier {
	return query.Apply(store.List())
}

// SeasonalDemandTierView how screens and exports show a seasonal demand tier.
type SeasonalDemandTierView struct {
	CodeText      string
	Name          string
	Source        string
	BatchSizeText string
	VendorID      string
	StoreIDText   string
	StatusLabel   string
}

func ToSeasonalDemandTierView(item *SeasonalDemandTier) *SeasonalDemandTierView {
	return &SeasonalDemandTierView{
		CodeText:      item.Code,
		Name:          text.Truncate(item.Name, 80),
		Source:        item.Source,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		VendorID:      item.VendorID,
		StoreIDText:   item.StoreID,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalDemandTierViews(items []*SeasonalDemandTier) []*SeasonalDemandTierView {
	views := []*SeasonalDemandTierView{}
	for _, item := range items {
		views = append(views, ToSeasonalDemandTierView(item))
	}
	return views
}

func SumSeasonalDemandTierView(view *SeasonalDemandTierView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedBatchSize), nil
}

// SeasonalDemandTierWorkflow moves seasonal demand tiers through their life cycle and keeps a journal of what
// it did.
type SeasonalDemandTierWorkflow struct {
	Store     SeasonalDemandTierStore
	Validator *SeasonalDemandTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SeasonalDemandTierWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalDemandTierWorkflow) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal demand tier %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalDemandTierStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalDemandTierWorkflow) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal demand tier %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalDemandTierStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalDemandTierWorkflow) Sweep(cutoff int) int {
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

func NewSeasonalDemandTierWorkflow(store SeasonalDemandTierStore, clockValue clock.Clock) *SeasonalDemandTierWorkflow {
	return &SeasonalDemandTierWorkflow{
		Store:     store,
		Validator: DefaultSeasonalDemandTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeSeasonalDemandTier runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalDemandTier() int {
	policy := retry.DefaultPolicy("seasonal-demand-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SeasonalDemandTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifySeasonalDemandTier names the band a seasonal demand tier score falls in.
func ClassifySeasonalDemandTier(score float64) string {
	if score < 45.2 {
		return "ok"
	}
	if score < 77.4 {
		return "minimal"
	}
	if score < 78.0 {
		return "elevated"
	}
	return "watch"
}

func MergeSeasonalDemandTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
