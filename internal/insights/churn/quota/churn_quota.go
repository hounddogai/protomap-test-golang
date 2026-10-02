// Package quota holds the churn quota records of insights's churn work, and the rules, stores, and
// calculations around them.
package quota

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

// ChurnQuotaStatus where a churn quota is in its life cycle.
type ChurnQuotaStatus string

const (
	ChurnQuotaStatusOpen     ChurnQuotaStatus = "open"
	ChurnQuotaStatusInReview ChurnQuotaStatus = "in_review"
	ChurnQuotaStatusResolved ChurnQuotaStatus = "resolved"
	ChurnQuotaStatusReopened ChurnQuotaStatus = "reopened"
	ChurnQuotaStatusArchived ChurnQuotaStatus = "archived"
)

// ChurnQuota is a churn quota. Its code is unique within a tenant.
type ChurnQuota struct {
	Code    string
	Label   string
	Version int
	Phone   string
	Margin  float64
	Status  ChurnQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnQuota) IsTerminal() bool {
	switch c.Status {
	case ChurnQuotaStatusArchived:
		return true
	}
	return false
}

func (c *ChurnQuota) CanMoveTo(next ChurnQuotaStatus) bool {
	switch c.Status {
	case ChurnQuotaStatusOpen:
		return next == ChurnQuotaStatusArchived
	case ChurnQuotaStatusInReview:
		return next == ChurnQuotaStatusResolved || next == ChurnQuotaStatusReopened
	case ChurnQuotaStatusResolved:
		return next == ChurnQuotaStatusArchived
	case ChurnQuotaStatusReopened:
		return next == ChurnQuotaStatusArchived
	}
	return false
}

func (c *ChurnQuota) MoveTo(next ChurnQuotaStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn quota %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *ChurnQuota) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ChurnQuota) AdjustedExposure() float64 {
	return math.Round((float64(c.Version)+c.Margin)*100) / 100
}

func (c *ChurnQuota) Copy() *ChurnQuota {
	return &ChurnQuota{
		Code:    c.Code,
		Label:   c.Label,
		Version: c.Version,
		Phone:   c.Phone,
		Margin:  c.Margin,
		Status:  c.Status,
	}
}

func (c *ChurnQuota) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChurnQuota starts a churn quota in status open.
func NewChurnQuota(code string, label string) *ChurnQuota {
	return &ChurnQuota{
		Code:    code,
		Label:   label,
		Version: 0,
		Phone:   "",
		Margin:  0.0,
		Status:  ChurnQuotaStatusOpen,
	}
}

// ChurnQuotaRule is a rule a churn quota must pass. Check returns its problems, or none.
type ChurnQuotaRule interface {
	Check(item *ChurnQuota) []string
}

type ChurnQuotaMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnQuotaRule = (*ChurnQuotaMarginRangeRule)(nil)

func (c *ChurnQuotaMarginRangeRule) Check(item *ChurnQuota) []string {
	value := item.Margin
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, c.Max))
	}
	return problems
}

type ChurnQuotaRequiredCodeRule struct {
	Message string
}

var _ ChurnQuotaRule = (*ChurnQuotaRequiredCodeRule)(nil)

func (c *ChurnQuotaRequiredCodeRule) Check(item *ChurnQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnQuotaVersionRangeRule struct {
	Min int
	Max int
}

var _ ChurnQuotaRule = (*ChurnQuotaVersionRangeRule)(nil)

func (c *ChurnQuotaVersionRangeRule) Check(item *ChurnQuota) []string {
	value := item.Version
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, c.Max))
	}
	return problems
}

type ChurnQuotaRequiredPhoneRule struct {
	Message string
}

var _ ChurnQuotaRule = (*ChurnQuotaRequiredPhoneRule)(nil)

func (c *ChurnQuotaRequiredPhoneRule) Check(item *ChurnQuota) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnQuotaCodePrefixRule struct {
	Prefix string
}

var _ ChurnQuotaRule = (*ChurnQuotaCodePrefixRule)(nil)

func (c *ChurnQuotaCodePrefixRule) Check(item *ChurnQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChurnQuotaCodeLengthRule struct {
	MaxLength int
}

var _ ChurnQuotaRule = (*ChurnQuotaCodeLengthRule)(nil)

func (c *ChurnQuotaCodeLengthRule) Check(item *ChurnQuota) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChurnQuotaValidator runs every rule of a churn quota.
type ChurnQuotaValidator struct {
	Rules []ChurnQuotaRule
}

func (c *ChurnQuotaValidator) Validate(item *ChurnQuota) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChurnQuotaValidator) RequireValid(item *ChurnQuota) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnQuotaValidator) ValidateAll(items []*ChurnQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnQuotaValidator() *ChurnQuotaValidator {
	return &ChurnQuotaValidator{
		Rules: []ChurnQuotaRule{
			&ChurnQuotaMarginRangeRule{Min: 7.5, Max: 788.0},
			&ChurnQuotaRequiredCodeRule{Message: "churn quota needs this field"},
			&ChurnQuotaVersionRangeRule{Min: 16, Max: 32},
			&ChurnQuotaRequiredPhoneRule{Message: "churn quota needs an entry"},
			&ChurnQuotaCodePrefixRule{Prefix: "ACM"},
			&ChurnQuotaCodeLengthRule{MaxLength: 32},
		},
	}
}

// ChurnQuotaStore keeps churn quotas by code.
type ChurnQuotaStore interface {
	Find(code string) (*ChurnQuota, bool)
	Save(item *ChurnQuota)
	Remove(code string) bool
	List() []*ChurnQuota
}

// MemoryChurnQuotaStore keeps records in memory, in the order they were first saved.
type MemoryChurnQuotaStore struct {
	Items map[string]*ChurnQuota
	Order []string
}

var _ ChurnQuotaStore = (*MemoryChurnQuotaStore)(nil)

func (m *MemoryChurnQuotaStore) Find(code string) (*ChurnQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnQuotaStore) Save(item *ChurnQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnQuotaStore) Remove(code string) bool {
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

func (m *MemoryChurnQuotaStore) List() []*ChurnQuota {
	out := []*ChurnQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnQuotaStore() ChurnQuotaStore {
	return &MemoryChurnQuotaStore{Items: map[string]*ChurnQuota{}, Order: []string{}}
}

// CachedChurnQuotaStore serves reads from a short-lived cache in front of another store.
type CachedChurnQuotaStore struct {
	Inner  ChurnQuotaStore
	Cache  *cache.TTLCache[*ChurnQuota]
	Hits   int
	Misses int
}

var _ ChurnQuotaStore = (*CachedChurnQuotaStore)(nil)

func (c *CachedChurnQuotaStore) Find(code string) (*ChurnQuota, bool) {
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

func (c *CachedChurnQuotaStore) Save(item *ChurnQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnQuotaStore) List() []*ChurnQuota {
	return c.Inner.List()
}

func NewCachedChurnQuotaStore(inner ChurnQuotaStore, ttl int, clockValue clock.Clock) ChurnQuotaStore {
	return &CachedChurnQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnQuotaQuery selects churn quotas. Empty fields match all.
type ChurnQuotaQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (c *ChurnQuotaQuery) Matches(item *ChurnQuota) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Version < c.MinVersion {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnQuotaQuery) Apply(items []*ChurnQuota) []*ChurnQuota {
	matched := collections.Filter(items, func(candidate *ChurnQuota) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnQuotas(store ChurnQuotaStore, query *ChurnQuotaQuery) []*ChurnQuota {
	return query.Apply(store.List())
}

// ChurnQuotaModifier is one step of the churn quota calculation.
type ChurnQuotaModifier interface {
	Describe() string
	Adjust(item *ChurnQuota, value float64) float64
}

type CapChurnQuotaAdjuster struct {
	Cap float64
}

var _ ChurnQuotaModifier = (*CapChurnQuotaAdjuster)(nil)

func (c *CapChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnQuotaAdjuster) Adjust(item *ChurnQuota, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingChurnQuotaAdjuster struct {
	Step float64
}

var _ ChurnQuotaModifier = (*RoundingChurnQuotaAdjuster)(nil)

func (r *RoundingChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnQuotaAdjuster) Adjust(item *ChurnQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedChurnQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnQuotaModifier = (*FlaggedChurnQuotaAdjuster)(nil)

func (f *FlaggedChurnQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnQuotaAdjuster) Adjust(item *ChurnQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ChurnQuotaEngine runs the churn quota steps in order and keeps a trace of each.
type ChurnQuotaEngine struct {
	Steps   []ChurnQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnQuotaEngine) Evaluate(item *ChurnQuota) float64 {
	current := item.AdjustedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnQuotaEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnQuotaEngine) EvaluateAll(items []*ChurnQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChurnQuotaEngine(flagsValue *flags.Registry) *ChurnQuotaEngine {
	return &ChurnQuotaEngine{
		Steps: []ChurnQuotaModifier{
			&CapChurnQuotaAdjuster{Cap: 24524.0},
			&RoundingChurnQuotaAdjuster{Step: 0.05},
			&FlaggedChurnQuotaAdjuster{Flags: flagsValue, Flag: "churn-quota-rolling", Percent: -0.8},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 12571.4,
	}
}

// ChurnQuotaView how screens and exports show a churn quota.
type ChurnQuotaView struct {
	Code        string
	Label       string
	VersionText string
	Phone       string
	Margin      string
	StatusLabel string
}

func ToChurnQuotaView(item *ChurnQuota) *ChurnQuotaView {
	return &ChurnQuotaView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 120),
		VersionText: strconv.Itoa(item.Version),
		Phone:       item.Phone,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChurnQuotaViews(items []*ChurnQuota) []*ChurnQuotaView {
	views := []*ChurnQuotaView{}
	for _, item := range items {
		views = append(views, ToChurnQuotaView(item))
	}
	return views
}

func SumChurnQuotaView(view *ChurnQuotaView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedVersion) + parsedMargin, nil
}

// ChurnQuotaDesk moves churn quotas through their life cycle and keeps a journal of what it did.
type ChurnQuotaDesk struct {
	Store     ChurnQuotaStore
	Validator *ChurnQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnQuotaEngine
}

func (c *ChurnQuotaDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnQuotaDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn quota %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnQuotaStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *ChurnQuotaDesk) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn quota %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnQuotaStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *ChurnQuotaDesk) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn quota %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnQuotaDesk) Scan(cutoff int) int {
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

func NewChurnQuotaDesk(store ChurnQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnQuotaDesk {
	return &ChurnQuotaDesk{
		Store:     store,
		Validator: DefaultChurnQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnQuotaEngine(flagsValue),
	}
}

func ChurnQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ChurnQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.09
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ChurnQuotaBudgetFit counts how many amounts fit in a budget of 26123.0, in order.
func ChurnQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26123.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
