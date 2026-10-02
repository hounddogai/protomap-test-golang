package schedule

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

// ManualChargebackGroupStatus where a manual chargeback group is in its life cycle.
type ManualChargebackGroupStatus string

const (
	ManualChargebackGroupStatusPlanned    ManualChargebackGroupStatus = "planned"
	ManualChargebackGroupStatusScheduled  ManualChargebackGroupStatus = "scheduled"
	ManualChargebackGroupStatusInProgress ManualChargebackGroupStatus = "in_progress"
	ManualChargebackGroupStatusCompleted  ManualChargebackGroupStatus = "completed"
	ManualChargebackGroupStatusCancelled  ManualChargebackGroupStatus = "cancelled"
)

// ManualChargebackGroup is one manual chargeback group, with what the planners need to act on it.
type ManualChargebackGroup struct {
	Code     string
	Name     string
	Quantity int
	StartsAt int
	Approved bool
	Active   bool
	Cost     float64
	VendorID string
	Status   ManualChargebackGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualChargebackGroup) IsTerminal() bool {
	switch m.Status {
	case ManualChargebackGroupStatusCancelled:
		return true
	}
	return false
}

func (m *ManualChargebackGroup) CanMoveTo(next ManualChargebackGroupStatus) bool {
	switch m.Status {
	case ManualChargebackGroupStatusPlanned:
		return next == ManualChargebackGroupStatusScheduled
	case ManualChargebackGroupStatusScheduled:
		switch next {
		case ManualChargebackGroupStatusCompleted:
			return true
		}
		return false
	case ManualChargebackGroupStatusInProgress:
		switch next {
		case ManualChargebackGroupStatusCancelled:
			return true
		}
		return false
	case ManualChargebackGroupStatusCompleted:
		return next == ManualChargebackGroupStatusCancelled
	}
	return false
}

func (m *ManualChargebackGroup) MoveTo(next ManualChargebackGroupStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual chargeback group %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.StartsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualChargebackGroup) Label() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Name)
}

func (m *ManualChargebackGroup) ProjectedTotal() float64 {
	return math.Round(float64(m.Quantity)*float64(m.StartsAt)*100) / 100
}

func (m *ManualChargebackGroup) Copy() *ManualChargebackGroup {
	return &ManualChargebackGroup{
		Code:     m.Code,
		Name:     m.Name,
		Quantity: m.Quantity,
		StartsAt: m.StartsAt,
		Approved: m.Approved,
		Active:   m.Active,
		Cost:     m.Cost,
		VendorID: m.VendorID,
		Status:   m.Status,
	}
}

func (m *ManualChargebackGroup) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualChargebackGroup starts a manual chargeback group in status planned.
func NewManualChargebackGroup(code string, name string) *ManualChargebackGroup {
	return &ManualChargebackGroup{
		Code:     code,
		Name:     name,
		Quantity: 0,
		StartsAt: 0,
		Approved: false,
		Active:   false,
		Cost:     0.0,
		VendorID: "",
		Status:   ManualChargebackGroupStatusPlanned,
	}
}

// ManualChargebackGroupRule is a rule a manual chargeback group must pass. Check returns its problems, or
// none.
type ManualChargebackGroupRule interface {
	Check(item *ManualChargebackGroup) []string
}

type ManualChargebackGroupRequiredNameRule struct {
	Message string
}

var _ ManualChargebackGroupRule = (*ManualChargebackGroupRequiredNameRule)(nil)

func (m *ManualChargebackGroupRequiredNameRule) Check(item *ManualChargebackGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualChargebackGroupCodePrefixRule struct {
	Prefix string
}

var _ ManualChargebackGroupRule = (*ManualChargebackGroupCodePrefixRule)(nil)

func (m *ManualChargebackGroupCodePrefixRule) Check(item *ManualChargebackGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualChargebackGroupApprovedGuardRule struct {
	Limit int
}

var _ ManualChargebackGroupRule = (*ManualChargebackGroupApprovedGuardRule)(nil)

func (m *ManualChargebackGroupApprovedGuardRule) Check(item *ManualChargebackGroup) []string {
	if item.Approved && item.Quantity > m.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while approved", item.Quantity, m.Limit)}
	}
	return []string{}
}

type ManualChargebackGroupRequiredCodeRule struct {
	Message string
}

var _ ManualChargebackGroupRule = (*ManualChargebackGroupRequiredCodeRule)(nil)

func (m *ManualChargebackGroupRequiredCodeRule) Check(item *ManualChargebackGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualChargebackGroupValidator runs every rule of a manual chargeback group.
type ManualChargebackGroupValidator struct {
	Rules []ManualChargebackGroupRule
}

func (m *ManualChargebackGroupValidator) Validate(item *ManualChargebackGroup) []string {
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

func (m *ManualChargebackGroupValidator) RequireValid(item *ManualChargebackGroup) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualChargebackGroupValidator) ValidateAll(items []*ManualChargebackGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualChargebackGroupValidator() *ManualChargebackGroupValidator {
	return &ManualChargebackGroupValidator{
		Rules: []ManualChargebackGroupRule{
			&ManualChargebackGroupRequiredNameRule{Message: "manual chargeback group needs an entry"},
			&ManualChargebackGroupCodePrefixRule{Prefix: "Q"},
			&ManualChargebackGroupApprovedGuardRule{Limit: 16},
			&ManualChargebackGroupRequiredCodeRule{Message: "manual chargeback group needs this field"},
		},
	}
}

// ManualChargebackGroupStore keeps manual chargeback groups by code.
type ManualChargebackGroupStore interface {
	Find(code string) (*ManualChargebackGroup, bool)
	Save(item *ManualChargebackGroup)
	Remove(code string) bool
	List() []*ManualChargebackGroup
}

// MemoryManualChargebackGroupStore keeps records in memory, in the order they were first saved.
type MemoryManualChargebackGroupStore struct {
	Items map[string]*ManualChargebackGroup
	Order []string
}

var _ ManualChargebackGroupStore = (*MemoryManualChargebackGroupStore)(nil)

func (m *MemoryManualChargebackGroupStore) Find(code string) (*ManualChargebackGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualChargebackGroupStore) Save(item *ManualChargebackGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualChargebackGroupStore) Remove(code string) bool {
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

func (m *MemoryManualChargebackGroupStore) List() []*ManualChargebackGroup {
	out := []*ManualChargebackGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualChargebackGroupStore() ManualChargebackGroupStore {
	return &MemoryManualChargebackGroupStore{Items: map[string]*ManualChargebackGroup{}, Order: []string{}}
}

// CachedManualChargebackGroupStore serves reads from a short-lived cache in front of another store.
type CachedManualChargebackGroupStore struct {
	Inner  ManualChargebackGroupStore
	Cache  *cache.TTLCache[*ManualChargebackGroup]
	Hits   int
	Misses int
}

var _ ManualChargebackGroupStore = (*CachedManualChargebackGroupStore)(nil)

func (c *CachedManualChargebackGroupStore) Find(code string) (*ManualChargebackGroup, bool) {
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

func (c *CachedManualChargebackGroupStore) Save(item *ManualChargebackGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualChargebackGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualChargebackGroupStore) List() []*ManualChargebackGroup {
	return c.Inner.List()
}

func NewCachedManualChargebackGroupStore(inner ManualChargebackGroupStore, ttl int, clockValue clock.Clock) ManualChargebackGroupStore {
	return &CachedManualChargebackGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualChargebackGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualChargebackGroupQuery selects manual chargeback groups. Empty fields match all.
type ManualChargebackGroupQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (m *ManualChargebackGroupQuery) Matches(item *ManualChargebackGroup) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.Cost < m.MinCost {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualChargebackGroupQuery) Apply(items []*ManualChargebackGroup) []*ManualChargebackGroup {
	matched := collections.Filter(items, func(candidate *ManualChargebackGroup) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualChargebackGroups(store ManualChargebackGroupStore, query *ManualChargebackGroupQuery) []*ManualChargebackGroup {
	return query.Apply(store.List())
}

// ManualChargebackGroupModifier is one step of the manual chargeback group calculation.
type ManualChargebackGroupModifier interface {
	Describe() string
	Adjust(item *ManualChargebackGroup, value float64) float64
}

type TieredManualChargebackGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualChargebackGroupModifier = (*TieredManualChargebackGroupAdjuster)(nil)

func (tmcga *TieredManualChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmcga.Bounds))
}

func (tmcga *TieredManualChargebackGroupAdjuster) Adjust(item *ManualChargebackGroup, value float64) float64 {
	for index := range len(tmcga.Bounds) {
		if value <= tmcga.Bounds[index] && index < len(tmcga.Rates) {
			return value * tmcga.Rates[index]
		}
	}
	return value
}

type ManualChargebackGroupStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ ManualChargebackGroupModifier = (*ManualChargebackGroupStartsAtOffsetAdjuster)(nil)

func (m *ManualChargebackGroupStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", m.Weight)
}

func (m *ManualChargebackGroupStartsAtOffsetAdjuster) Adjust(item *ManualChargebackGroup, value float64) float64 {
	return value + float64(item.StartsAt)*m.Weight
}

type CapManualChargebackGroupAdjuster struct {
	Cap float64
}

var _ ManualChargebackGroupModifier = (*CapManualChargebackGroupAdjuster)(nil)

func (c *CapManualChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualChargebackGroupAdjuster) Adjust(item *ManualChargebackGroup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingManualChargebackGroupAdjuster struct {
	Step float64
}

var _ ManualChargebackGroupModifier = (*RoundingManualChargebackGroupAdjuster)(nil)

func (r *RoundingManualChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualChargebackGroupAdjuster) Adjust(item *ManualChargebackGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumManualChargebackGroupAdjuster struct {
	Minimum float64
}

var _ ManualChargebackGroupModifier = (*MinimumManualChargebackGroupAdjuster)(nil)

func (m *MinimumManualChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualChargebackGroupAdjuster) Adjust(item *ManualChargebackGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameManualChargebackGroupAdjuster struct {
	Factors map[string]float64
}

var _ ManualChargebackGroupModifier = (*NameManualChargebackGroupAdjuster)(nil)

func (n *NameManualChargebackGroupAdjuster) Describe() string {
	return "by name"
}

func (n *NameManualChargebackGroupAdjuster) Adjust(item *ManualChargebackGroup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ManualChargebackGroupEngine runs the manual chargeback group steps in order and keeps a trace of each.
type ManualChargebackGroupEngine struct {
	Steps   []ManualChargebackGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualChargebackGroupEngine) Price(item *ManualChargebackGroup) float64 {
	current := item.ProjectedTotal()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualChargebackGroupEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualChargebackGroupEngine) EvaluateAll(items []*ManualChargebackGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultManualChargebackGroupEngine() *ManualChargebackGroupEngine {
	return &ManualChargebackGroupEngine{
		Steps: []ManualChargebackGroupModifier{
			&TieredManualChargebackGroupAdjuster{
				Bounds: []float64{1917.0, 3644.0},
				Rates:  []float64{0.82, 0.86},
			},
			&ManualChargebackGroupStartsAtOffsetAdjuster{Weight: 1.01},
			&CapManualChargebackGroupAdjuster{Cap: 21721.0},
			&RoundingManualChargebackGroupAdjuster{Step: 5.0},
			&MinimumManualChargebackGroupAdjuster{Minimum: 46.3},
			&NameManualChargebackGroupAdjuster{Factors: map[string]float64{"online": 1.16}},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 76983.1,
	}
}

// ManualChargebackGroupView how screens and exports show a manual chargeback group.
type ManualChargebackGroupView struct {
	Code         string
	Name         string
	Quantity     string
	StartsAtText string
	ApprovedText string
	ActiveText   string
	Cost         string
	VendorID     string
	StatusLabel  string
}

func ToManualChargebackGroupView(item *ManualChargebackGroup) *ManualChargebackGroupView {
	return &ManualChargebackGroupView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		Quantity:     strconv.Itoa(item.Quantity),
		StartsAtText: strconv.Itoa(item.StartsAt),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		VendorID:     item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToManualChargebackGroupViews(items []*ManualChargebackGroup) []*ManualChargebackGroupView {
	views := []*ManualChargebackGroupView{}
	for _, item := range items {
		views = append(views, ToManualChargebackGroupView(item))
	}
	return views
}

func SumManualChargebackGroupView(view *ManualChargebackGroupView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedStartsAt) + parsedCost, nil
}

// ManualChargebackGroupDesk moves manual chargeback groups through their life cycle and keeps a journal of
// what it did.
type ManualChargebackGroupDesk struct {
	Store     ManualChargebackGroupStore
	Validator *ManualChargebackGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualChargebackGroupEngine
}

func (m *ManualChargebackGroupDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualChargebackGroupDesk) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual chargeback group %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualChargebackGroupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *ManualChargebackGroupDesk) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual chargeback group %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualChargebackGroupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *ManualChargebackGroupDesk) Evaluate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual chargeback group %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualChargebackGroupDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualChargebackGroupDesk(store ManualChargebackGroupStore, clockValue clock.Clock) *ManualChargebackGroupDesk {
	return &ManualChargebackGroupDesk{
		Store:     store,
		Validator: DefaultManualChargebackGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualChargebackGroupEngine(),
	}
}

func MergeManualChargebackGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ManualChargebackGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ManualChargebackGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyManualChargebackGroup names the band a manual chargeback group score falls in.
func ClassifyManualChargebackGroup(score float64) string {
	if score < 18.3 {
		return "high"
	}
	if score < 26.4 {
		return "low"
	}
	if score < 47.1 {
		return "elevated"
	}
	return "ok"
}
