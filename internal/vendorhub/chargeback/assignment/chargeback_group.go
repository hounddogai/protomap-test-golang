package assignment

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

// ChargebackGroupStatus where a chargeback group is in its life cycle.
type ChargebackGroupStatus string

const (
	ChargebackGroupStatusRequested ChargebackGroupStatus = "requested"
	ChargebackGroupStatusGranted   ChargebackGroupStatus = "granted"
	ChargebackGroupStatusRevoked   ChargebackGroupStatus = "revoked"
	ChargebackGroupStatusExpired   ChargebackGroupStatus = "expired"
)

// ChargebackGroup is the record of a chargeback group and its current status.
type ChargebackGroup struct {
	Code         string
	Name         string
	PromoCode    string
	VendorID     string
	DiscountRate float64
	Discount     float64
	Status       ChargebackGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackGroup) IsTerminal() bool {
	switch c.Status {
	case ChargebackGroupStatusExpired:
		return true
	}
	return false
}

func (c *ChargebackGroup) CanMoveTo(next ChargebackGroupStatus) bool {
	switch c.Status {
	case ChargebackGroupStatusRequested:
		switch next {
		case ChargebackGroupStatusRevoked, ChargebackGroupStatusExpired:
			return true
		}
		return false
	case ChargebackGroupStatusGranted:
		switch next {
		case ChargebackGroupStatusRevoked, ChargebackGroupStatusExpired:
			return true
		}
		return false
	case ChargebackGroupStatusRevoked:
		return next == ChargebackGroupStatusExpired
	}
	return false
}

func (c *ChargebackGroup) MoveTo(next ChargebackGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackGroup) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *ChargebackGroup) AdjustedVolume() float64 {
	return math.Round((c.DiscountRate-c.Discount)*100) / 100
}

func (c *ChargebackGroup) Copy() *ChargebackGroup {
	return &ChargebackGroup{
		Code:         c.Code,
		Name:         c.Name,
		PromoCode:    c.PromoCode,
		VendorID:     c.VendorID,
		DiscountRate: c.DiscountRate,
		Discount:     c.Discount,
		Status:       c.Status,
	}
}

func (c *ChargebackGroup) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewChargebackGroup starts a chargeback group in status requested.
func NewChargebackGroup(code string, name string) *ChargebackGroup {
	return &ChargebackGroup{
		Code:         code,
		Name:         name,
		PromoCode:    "",
		VendorID:     "",
		DiscountRate: 0.0,
		Discount:     0.0,
		Status:       ChargebackGroupStatusRequested,
	}
}

// ChargebackGroupRule is a rule a chargeback group must pass. Check returns its problems, or none.
type ChargebackGroupRule interface {
	Check(item *ChargebackGroup) []string
}

type ChargebackGroupNameLengthRule struct {
	MaxLength int
}

var _ ChargebackGroupRule = (*ChargebackGroupNameLengthRule)(nil)

func (c *ChargebackGroupNameLengthRule) Check(item *ChargebackGroup) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackGroupCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackGroupRule = (*ChargebackGroupCodeLengthRule)(nil)

func (c *ChargebackGroupCodeLengthRule) Check(item *ChargebackGroup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackGroupDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackGroupRule = (*ChargebackGroupDiscountRateRangeRule)(nil)

func (c *ChargebackGroupDiscountRateRangeRule) Check(item *ChargebackGroup) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, c.Max))
	}
	return problems
}

type ChargebackGroupRequiredVendorIDRule struct {
	Message string
}

var _ ChargebackGroupRule = (*ChargebackGroupRequiredVendorIDRule)(nil)

func (c *ChargebackGroupRequiredVendorIDRule) Check(item *ChargebackGroup) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackGroupAllowedNameRule struct {
	Allowed []string
}

var _ ChargebackGroupRule = (*ChargebackGroupAllowedNameRule)(nil)

func (c *ChargebackGroupAllowedNameRule) Check(item *ChargebackGroup) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

// ChargebackGroupValidator runs every rule of a chargeback group.
type ChargebackGroupValidator struct {
	Rules []ChargebackGroupRule
}

func (c *ChargebackGroupValidator) Validate(item *ChargebackGroup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackGroupValidator) RequireValid(item *ChargebackGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackGroupValidator) ValidateAll(items []*ChargebackGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackGroupValidator() *ChargebackGroupValidator {
	return &ChargebackGroupValidator{
		Rules: []ChargebackGroupRule{
			&ChargebackGroupNameLengthRule{MaxLength: 120},
			&ChargebackGroupCodeLengthRule{MaxLength: 1000},
			&ChargebackGroupDiscountRateRangeRule{Min: 5.0, Max: 2975.2},
			&ChargebackGroupRequiredVendorIDRule{Message: "chargeback group needs a value"},
			&ChargebackGroupAllowedNameRule{Allowed: []string{"adaptive"}},
		},
	}
}

// ChargebackGroupStore keeps chargeback groups by code.
type ChargebackGroupStore interface {
	Find(code string) (*ChargebackGroup, bool)
	Save(item *ChargebackGroup)
	Remove(code string) bool
	List() []*ChargebackGroup
}

// MemoryChargebackGroupStore keeps records in memory, in the order they were first saved.
type MemoryChargebackGroupStore struct {
	Items map[string]*ChargebackGroup
	Order []string
}

var _ ChargebackGroupStore = (*MemoryChargebackGroupStore)(nil)

func (m *MemoryChargebackGroupStore) Find(code string) (*ChargebackGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackGroupStore) Save(item *ChargebackGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackGroupStore) Remove(code string) bool {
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

func (m *MemoryChargebackGroupStore) List() []*ChargebackGroup {
	out := []*ChargebackGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackGroupStore() ChargebackGroupStore {
	return &MemoryChargebackGroupStore{Items: map[string]*ChargebackGroup{}, Order: []string{}}
}

// CachedChargebackGroupStore serves reads from a short-lived cache in front of another store.
type CachedChargebackGroupStore struct {
	Inner  ChargebackGroupStore
	Cache  *cache.TTLCache[*ChargebackGroup]
	Hits   int
	Misses int
}

var _ ChargebackGroupStore = (*CachedChargebackGroupStore)(nil)

func (c *CachedChargebackGroupStore) Find(code string) (*ChargebackGroup, bool) {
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

func (c *CachedChargebackGroupStore) Save(item *ChargebackGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackGroupStore) List() []*ChargebackGroup {
	return c.Inner.List()
}

func NewCachedChargebackGroupStore(inner ChargebackGroupStore, ttl int, clockValue clock.Clock) ChargebackGroupStore {
	return &CachedChargebackGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackGroupQuery selects chargeback groups. Empty fields match all.
type ChargebackGroupQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (c *ChargebackGroupQuery) Matches(item *ChargebackGroup) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.DiscountRate < c.MinDiscountRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackGroupQuery) Apply(items []*ChargebackGroup) []*ChargebackGroup {
	matched := collections.Filter(items, func(candidate *ChargebackGroup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackGroups(store ChargebackGroupStore, query *ChargebackGroupQuery) []*ChargebackGroup {
	return query.Apply(store.List())
}

// ChargebackGroupStep is one step of the chargeback group calculation.
type ChargebackGroupStep interface {
	Describe() string
	Adjust(item *ChargebackGroup, value float64) float64
}

type CapChargebackGroupAdjuster struct {
	Cap float64
}

var _ ChargebackGroupStep = (*CapChargebackGroupAdjuster)(nil)

func (c *CapChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackGroupAdjuster) Adjust(item *ChargebackGroup, value float64) float64 {
	return min(value, c.Cap)
}

type NameChargebackGroupAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackGroupStep = (*NameChargebackGroupAdjuster)(nil)

func (n *NameChargebackGroupAdjuster) Describe() string {
	return "by name"
}

func (n *NameChargebackGroupAdjuster) Adjust(item *ChargebackGroup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingChargebackGroupAdjuster struct {
	Step float64
}

var _ ChargebackGroupStep = (*RoundingChargebackGroupAdjuster)(nil)

func (r *RoundingChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackGroupAdjuster) Adjust(item *ChargebackGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChargebackGroupAdjuster struct {
	Minimum float64
}

var _ ChargebackGroupStep = (*MinimumChargebackGroupAdjuster)(nil)

func (m *MinimumChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackGroupAdjuster) Adjust(item *ChargebackGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChargebackGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackGroupStep = (*FlaggedChargebackGroupAdjuster)(nil)

func (f *FlaggedChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackGroupAdjuster) Adjust(item *ChargebackGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentChargebackGroupAdjuster struct {
	Percent float64
}

var _ ChargebackGroupStep = (*PercentChargebackGroupAdjuster)(nil)

func (p *PercentChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackGroupAdjuster) Adjust(item *ChargebackGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ChargebackGroupEngine runs the chargeback group steps in order and keeps a trace of each.
type ChargebackGroupEngine struct {
	Steps   []ChargebackGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackGroupEngine) Compute(item *ChargebackGroup) float64 {
	current := item.AdjustedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackGroupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackGroupEngine) EvaluateAll(items []*ChargebackGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChargebackGroupEngine(flagsValue *flags.Registry) *ChargebackGroupEngine {
	return &ChargebackGroupEngine{
		Steps: []ChargebackGroupStep{
			&CapChargebackGroupAdjuster{Cap: 25878.0},
			&NameChargebackGroupAdjuster{
				Factors: map[string]float64{"retail": 1.36, "central": 1.3, "south": 0.97},
			},
			&RoundingChargebackGroupAdjuster{Step: 0.5},
			&MinimumChargebackGroupAdjuster{Minimum: 10.7},
			&FlaggedChargebackGroupAdjuster{Flags: flagsValue, Flag: "chargeback-group-legacy", Percent: -0.4},
			&PercentChargebackGroupAdjuster{Percent: 4.4},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 30974.8,
	}
}

// ChargebackGroupView how screens and exports show a chargeback group.
type ChargebackGroupView struct {
	Code         string
	Name         string
	PromoCode    string
	VendorID     string
	DiscountRate string
	Discount     string
	StatusLabel  string
}

func ToChargebackGroupView(item *ChargebackGroup) *ChargebackGroupView {
	return &ChargebackGroupView{
		Code:         item.Code,
		Name:         item.Name,
		PromoCode:    item.PromoCode,
		VendorID:     text.Truncate(item.VendorID, 80),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackGroupViews(items []*ChargebackGroup) []*ChargebackGroupView {
	views := []*ChargebackGroupView{}
	for _, item := range items {
		views = append(views, ToChargebackGroupView(item))
	}
	return views
}

func SumChargebackGroupView(view *ChargebackGroupView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscountRate + parsedDiscount, nil
}

// ChargebackGroupService moves chargeback groups through their life cycle and keeps a journal of what it did.
type ChargebackGroupService struct {
	Store     ChargebackGroupStore
	Validator *ChargebackGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackGroupEngine
}

func (c *ChargebackGroupService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackGroupService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback group %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackGroupStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ChargebackGroupService) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback group %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackGroupStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ChargebackGroupService) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback group %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackGroupService) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewChargebackGroupService(store ChargebackGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChargebackGroupService {
	return &ChargebackGroupService{
		Store:     store,
		Validator: DefaultChargebackGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackGroupEngine(flagsValue),
	}
}

func ChargebackGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChargebackGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeChargebackGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyChargebackGroup names the band a chargeback group score falls in.
func ClassifyChargebackGroup(score float64) string {
	if score < 3.1 {
		return "minimal"
	}
	if score < 18.1 {
		return "elevated"
	}
	if score < 43.5 {
		return "ok"
	}
	return "watch"
}
