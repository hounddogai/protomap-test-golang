package manifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementAuditStatus where a settlement audit is in its life cycle.
type SettlementAuditStatus string

const (
	SettlementAuditStatusPlanned    SettlementAuditStatus = "planned"
	SettlementAuditStatusScheduled  SettlementAuditStatus = "scheduled"
	SettlementAuditStatusInProgress SettlementAuditStatus = "in_progress"
	SettlementAuditStatusCompleted  SettlementAuditStatus = "completed"
	SettlementAuditStatusCancelled  SettlementAuditStatus = "cancelled"
)

// SettlementAudit is a settlement audit. Its code is unique within a tenant.
type SettlementAudit struct {
	Code       string
	Name       string
	Minimum    float64
	SKU        string
	ListPrice  float64
	BasketSize int
	Attempts   int
	GraceDays  int
	ShelfCode  string
	Reviewer   string
	Summary    string
	Status     SettlementAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementAudit) IsTerminal() bool {
	switch s.Status {
	case SettlementAuditStatusCancelled:
		return true
	}
	return false
}

func (s *SettlementAudit) CanMoveTo(next SettlementAuditStatus) bool {
	switch s.Status {
	case SettlementAuditStatusPlanned:
		return next == SettlementAuditStatusCancelled
	case SettlementAuditStatusScheduled:
		switch next {
		case SettlementAuditStatusInProgress:
			return true
		}
		return false
	case SettlementAuditStatusInProgress:
		switch next {
		case SettlementAuditStatusCancelled:
			return true
		}
		return false
	case SettlementAuditStatusCompleted:
		switch next {
		case SettlementAuditStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementAudit) MoveTo(next SettlementAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementAudit) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *SettlementAudit) EffectiveLoad() float64 {
	return math.Round((float64(s.BasketSize)-float64(s.Attempts))*100) / 100
}

func (s *SettlementAudit) Copy() *SettlementAudit {
	return &SettlementAudit{
		Code:       s.Code,
		Name:       s.Name,
		Minimum:    s.Minimum,
		SKU:        s.SKU,
		ListPrice:  s.ListPrice,
		BasketSize: s.BasketSize,
		Attempts:   s.Attempts,
		GraceDays:  s.GraceDays,
		ShelfCode:  s.ShelfCode,
		Reviewer:   s.Reviewer,
		Summary:    s.Summary,
		Status:     s.Status,
	}
}

func (s *SettlementAudit) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementAudit starts a settlement audit in status planned.
func NewSettlementAudit(code string, name string) *SettlementAudit {
	return &SettlementAudit{
		Code:       code,
		Name:       name,
		Minimum:    0.0,
		SKU:        "",
		ListPrice:  0.0,
		BasketSize: 0,
		Attempts:   0,
		GraceDays:  0,
		ShelfCode:  "",
		Reviewer:   "",
		Summary:    "",
		Status:     SettlementAuditStatusPlanned,
	}
}

// SettlementAuditRule is a rule a settlement audit must pass. Check returns its problems, or none.
type SettlementAuditRule interface {
	Check(item *SettlementAudit) []string
}

type SettlementAuditRequiredCodeRule struct {
	Message string
}

var _ SettlementAuditRule = (*SettlementAuditRequiredCodeRule)(nil)

func (s *SettlementAuditRequiredCodeRule) Check(item *SettlementAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementAuditRequiredShelfCodeRule struct {
	Message string
}

var _ SettlementAuditRule = (*SettlementAuditRequiredShelfCodeRule)(nil)

func (s *SettlementAuditRequiredShelfCodeRule) Check(item *SettlementAudit) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementAuditAllowedSKURule struct {
	Allowed []string
}

var _ SettlementAuditRule = (*SettlementAuditAllowedSKURule)(nil)

func (s *SettlementAuditAllowedSKURule) Check(item *SettlementAudit) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is blocked", item.SKU)}
	}
	return []string{}
}

type SettlementAuditCodeLengthRule struct {
	MaxLength int
}

var _ SettlementAuditRule = (*SettlementAuditCodeLengthRule)(nil)

func (s *SettlementAuditCodeLengthRule) Check(item *SettlementAudit) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SettlementAuditValidator runs every rule of a settlement audit.
type SettlementAuditValidator struct {
	Rules []SettlementAuditRule
}

func (s *SettlementAuditValidator) Validate(item *SettlementAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementAuditValidator) RequireValid(item *SettlementAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementAuditValidator) ValidateAll(items []*SettlementAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementAuditValidator() *SettlementAuditValidator {
	return &SettlementAuditValidator{
		Rules: []SettlementAuditRule{
			&SettlementAuditRequiredCodeRule{Message: "settlement audit needs an entry"},
			&SettlementAuditRequiredShelfCodeRule{Message: "settlement audit needs an entry"},
			&SettlementAuditAllowedSKURule{Allowed: []string{"tiered", "legacy"}},
			&SettlementAuditCodeLengthRule{MaxLength: 120},
		},
	}
}

// SettlementAuditStore keeps settlement audits by code.
type SettlementAuditStore interface {
	Find(code string) (*SettlementAudit, bool)
	Save(item *SettlementAudit)
	Remove(code string) bool
	List() []*SettlementAudit
}

// MemorySettlementAuditStore keeps records in memory, in the order they were first saved.
type MemorySettlementAuditStore struct {
	Items map[string]*SettlementAudit
	Order []string
}

var _ SettlementAuditStore = (*MemorySettlementAuditStore)(nil)

func (m *MemorySettlementAuditStore) Find(code string) (*SettlementAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementAuditStore) Save(item *SettlementAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementAuditStore) Remove(code string) bool {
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

func (m *MemorySettlementAuditStore) List() []*SettlementAudit {
	out := []*SettlementAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementAuditStore() SettlementAuditStore {
	return &MemorySettlementAuditStore{Items: map[string]*SettlementAudit{}, Order: []string{}}
}

// CachedSettlementAuditStore serves reads from a short-lived cache in front of another store.
type CachedSettlementAuditStore struct {
	Inner  SettlementAuditStore
	Cache  *cache.TTLCache[*SettlementAudit]
	Hits   int
	Misses int
}

var _ SettlementAuditStore = (*CachedSettlementAuditStore)(nil)

func (c *CachedSettlementAuditStore) Find(code string) (*SettlementAudit, bool) {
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

func (c *CachedSettlementAuditStore) Save(item *SettlementAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementAuditStore) List() []*SettlementAudit {
	return c.Inner.List()
}

func NewCachedSettlementAuditStore(inner SettlementAuditStore, ttl int, clockValue clock.Clock) SettlementAuditStore {
	return &CachedSettlementAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementAuditQuery selects settlement audits. Empty fields match all.
type SettlementAuditQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *SettlementAuditQuery) Matches(item *SettlementAudit) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementAuditQuery) Apply(items []*SettlementAudit) []*SettlementAudit {
	matched := collections.Filter(items, func(candidate *SettlementAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementAudits(store SettlementAuditStore, query *SettlementAuditQuery) []*SettlementAudit {
	return query.Apply(store.List())
}

// SettlementAuditAdjuster is one step of the settlement audit calculation.
type SettlementAuditAdjuster interface {
	Describe() string
	Adjust(item *SettlementAudit, value float64) float64
}

type FlaggedSettlementAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementAuditAdjuster = (*FlaggedSettlementAuditAdjuster)(nil)

func (f *FlaggedSettlementAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementAuditAdjuster) Adjust(item *SettlementAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSettlementAuditAdjuster struct {
	Cap float64
}

var _ SettlementAuditAdjuster = (*CapSettlementAuditAdjuster)(nil)

func (c *CapSettlementAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementAuditAdjuster) Adjust(item *SettlementAudit, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingSettlementAuditAdjuster struct {
	Step float64
}

var _ SettlementAuditAdjuster = (*RoundingSettlementAuditAdjuster)(nil)

func (r *RoundingSettlementAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSettlementAuditAdjuster) Adjust(item *SettlementAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumSettlementAuditAdjuster struct {
	Minimum float64
}

var _ SettlementAuditAdjuster = (*MinimumSettlementAuditAdjuster)(nil)

func (m *MinimumSettlementAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementAuditAdjuster) Adjust(item *SettlementAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameSettlementAuditAdjuster struct {
	Factors map[string]float64
}

var _ SettlementAuditAdjuster = (*NameSettlementAuditAdjuster)(nil)

func (n *NameSettlementAuditAdjuster) Describe() string {
	return "by name"
}

func (n *NameSettlementAuditAdjuster) Adjust(item *SettlementAudit, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSettlementAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementAuditAdjuster = (*TieredSettlementAuditAdjuster)(nil)

func (tsaa *TieredSettlementAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaa.Bounds))
}

func (tsaa *TieredSettlementAuditAdjuster) Adjust(item *SettlementAudit, value float64) float64 {
	for index := range len(tsaa.Bounds) {
		if value <= tsaa.Bounds[index] && index < len(tsaa.Rates) {
			return value * tsaa.Rates[index]
		}
	}
	return value
}

// SettlementAuditEngine runs the settlement audit steps in order and keeps a trace of each.
type SettlementAuditEngine struct {
	Steps   []SettlementAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementAuditEngine) Run(item *SettlementAudit) float64 {
	current := item.EffectiveLoad()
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

func (s *SettlementAuditEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementAuditEngine) EvaluateAll(items []*SettlementAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSettlementAuditEngine(flagsValue *flags.Registry) *SettlementAuditEngine {
	return &SettlementAuditEngine{
		Steps: []SettlementAuditAdjuster{
			&FlaggedSettlementAuditAdjuster{Flags: flagsValue, Flag: "settlement-audit-strict", Percent: -8.4},
			&CapSettlementAuditAdjuster{Cap: 27755.0},
			&RoundingSettlementAuditAdjuster{Step: 1.0},
			&MinimumSettlementAuditAdjuster{Minimum: 46.1},
			&NameSettlementAuditAdjuster{Factors: map[string]float64{"west": 0.72, "north": 0.99}},
			&TieredSettlementAuditAdjuster{
				Bounds: []float64{370.0, 5211.0, 6574.0},
				Rates:  []float64{1.07, 1.03, 1.15},
			},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 3388.1,
	}
}

// SettlementAuditView how screens and exports show a settlement audit.
type SettlementAuditView struct {
	CodeText      string
	Name          string
	Minimum       string
	SKUText       string
	ListPriceText string
	BasketSize    string
	AttemptsText  string
	GraceDays     string
	ShelfCode     string
	Reviewer      string
	Summary       string
	StatusLabel   string
}

func ToSettlementAuditView(item *SettlementAudit) *SettlementAuditView {
	return &SettlementAuditView{
		CodeText:      text.Truncate(item.Code, 80),
		Name:          item.Name,
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		SKUText:       item.SKU,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		BasketSize:    strconv.Itoa(item.BasketSize),
		AttemptsText:  strconv.Itoa(item.Attempts),
		GraceDays:     strconv.Itoa(item.GraceDays),
		ShelfCode:     text.Truncate(item.ShelfCode, 80),
		Reviewer:      item.Reviewer,
		Summary:       item.Summary,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementAuditViews(items []*SettlementAudit) []*SettlementAuditView {
	views := []*SettlementAuditView{}
	for _, item := range items {
		views = append(views, ToSettlementAuditView(item))
	}
	return views
}

func SumSettlementAuditView(view *SettlementAuditView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedMinimum + parsedListPrice + float64(parsedBasketSize), nil
}

// SettlementAuditService moves settlement audits through their life cycle and keeps a journal of what it did.
type SettlementAuditService struct {
	Store     SettlementAuditStore
	Validator *SettlementAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementAuditEngine
}

func (s *SettlementAuditService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementAuditService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementAuditStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SettlementAuditService) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementAuditStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SettlementAuditService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement audit %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementAuditService) ReviewStale(cutoff int) int {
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

func NewSettlementAuditService(store SettlementAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *SettlementAuditService {
	return &SettlementAuditService{
		Store:     store,
		Validator: DefaultSettlementAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementAuditEngine(flagsValue),
	}
}

func MergeSettlementAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifySettlementAudit names the band a settlement audit score falls in.
func ClassifySettlementAudit(score float64) string {
	if score < 33.3 {
		return "elevated"
	}
	if score < 38.0 {
		return "watch"
	}
	if score < 58.1 {
		return "medium"
	}
	return "ok"
}
