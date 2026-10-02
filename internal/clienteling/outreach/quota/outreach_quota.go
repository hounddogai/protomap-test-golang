// Package quota holds the outreach quota records of clienteling's outreach work, and the rules, stores, and
// calculations around them.
package quota

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachQuotaStatus where a outreach quota is in its life cycle.
type OutreachQuotaStatus string

const (
	OutreachQuotaStatusRequested OutreachQuotaStatus = "requested"
	OutreachQuotaStatusGranted   OutreachQuotaStatus = "granted"
	OutreachQuotaStatusRevoked   OutreachQuotaStatus = "revoked"
	OutreachQuotaStatusExpired   OutreachQuotaStatus = "expired"
)

// OutreachQuota is one outreach quota, with what the planners need to act on it.
type OutreachQuota struct {
	Code        string
	Label       string
	Country     string
	MarginRate  float64
	ExternalRef string
	Title       string
	Category    string
	Active      bool
	Status      OutreachQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachQuota) IsTerminal() bool {
	switch o.Status {
	case OutreachQuotaStatusExpired:
		return true
	}
	return false
}

func (o *OutreachQuota) CanMoveTo(next OutreachQuotaStatus) bool {
	switch o.Status {
	case OutreachQuotaStatusRequested:
		switch next {
		case OutreachQuotaStatusGranted, OutreachQuotaStatusExpired:
			return true
		}
		return false
	case OutreachQuotaStatusGranted:
		return next == OutreachQuotaStatusExpired
	case OutreachQuotaStatusRevoked:
		return next == OutreachQuotaStatusExpired
	}
	return false
}

func (o *OutreachQuota) MoveTo(next OutreachQuotaStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach quota %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachQuota) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OutreachQuota) MeasuredValue() float64 {
	return o.MarginRate
}

func (o *OutreachQuota) Copy() *OutreachQuota {
	return &OutreachQuota{
		Code:        o.Code,
		Label:       o.Label,
		Country:     o.Country,
		MarginRate:  o.MarginRate,
		ExternalRef: o.ExternalRef,
		Title:       o.Title,
		Category:    o.Category,
		Active:      o.Active,
		Status:      o.Status,
	}
}

func (o *OutreachQuota) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOutreachQuota starts a outreach quota in status requested.
func NewOutreachQuota(code string, label string) *OutreachQuota {
	return &OutreachQuota{
		Code:        code,
		Label:       label,
		Country:     "",
		MarginRate:  0.0,
		ExternalRef: "",
		Title:       "",
		Category:    "",
		Active:      false,
		Status:      OutreachQuotaStatusRequested,
	}
}

// OutreachQuotaRule is a rule a outreach quota must pass. Check returns its problems, or none.
type OutreachQuotaRule interface {
	Check(item *OutreachQuota) []string
}

type OutreachQuotaAllowedLabelRule struct {
	Allowed []string
}

var _ OutreachQuotaRule = (*OutreachQuotaAllowedLabelRule)(nil)

func (o *OutreachQuotaAllowedLabelRule) Check(item *OutreachQuota) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is inconsistent", item.Label)}
	}
	return []string{}
}

type OutreachQuotaRequiredCodeRule struct {
	Message string
}

var _ OutreachQuotaRule = (*OutreachQuotaRequiredCodeRule)(nil)

func (o *OutreachQuotaRequiredCodeRule) Check(item *OutreachQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachQuotaCodePrefixRule struct {
	Prefix string
}

var _ OutreachQuotaRule = (*OutreachQuotaCodePrefixRule)(nil)

func (o *OutreachQuotaCodePrefixRule) Check(item *OutreachQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OutreachQuotaRequiredCountryRule struct {
	Message string
}

var _ OutreachQuotaRule = (*OutreachQuotaRequiredCountryRule)(nil)

func (o *OutreachQuotaRequiredCountryRule) Check(item *OutreachQuota) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachQuotaValidator runs every rule of a outreach quota.
type OutreachQuotaValidator struct {
	Rules []OutreachQuotaRule
}

func (o *OutreachQuotaValidator) Validate(item *OutreachQuota) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachQuotaValidator) RequireValid(item *OutreachQuota) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachQuotaValidator) ValidateAll(items []*OutreachQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachQuotaValidator() *OutreachQuotaValidator {
	return &OutreachQuotaValidator{
		Rules: []OutreachQuotaRule{
			&OutreachQuotaAllowedLabelRule{Allowed: []string{"weighted", "default", "seasonal"}},
			&OutreachQuotaRequiredCodeRule{Message: "outreach quota needs this field"},
			&OutreachQuotaCodePrefixRule{Prefix: "ACM"},
			&OutreachQuotaRequiredCountryRule{Message: "outreach quota needs an entry"},
		},
	}
}

// OutreachQuotaStore keeps outreach quotas by code.
type OutreachQuotaStore interface {
	Find(code string) (*OutreachQuota, bool)
	Save(item *OutreachQuota)
	Remove(code string) bool
	List() []*OutreachQuota
}

// MemoryOutreachQuotaStore keeps records in memory, in the order they were first saved.
type MemoryOutreachQuotaStore struct {
	Items map[string]*OutreachQuota
	Order []string
}

var _ OutreachQuotaStore = (*MemoryOutreachQuotaStore)(nil)

func (m *MemoryOutreachQuotaStore) Find(code string) (*OutreachQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachQuotaStore) Save(item *OutreachQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachQuotaStore) Remove(code string) bool {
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

func (m *MemoryOutreachQuotaStore) List() []*OutreachQuota {
	out := []*OutreachQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachQuotaStore() OutreachQuotaStore {
	return &MemoryOutreachQuotaStore{Items: map[string]*OutreachQuota{}, Order: []string{}}
}

// CachedOutreachQuotaStore serves reads from a short-lived cache in front of another store.
type CachedOutreachQuotaStore struct {
	Inner  OutreachQuotaStore
	Cache  *cache.TTLCache[*OutreachQuota]
	Hits   int
	Misses int
}

var _ OutreachQuotaStore = (*CachedOutreachQuotaStore)(nil)

func (c *CachedOutreachQuotaStore) Find(code string) (*OutreachQuota, bool) {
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

func (c *CachedOutreachQuotaStore) Save(item *OutreachQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachQuotaStore) List() []*OutreachQuota {
	return c.Inner.List()
}

func NewCachedOutreachQuotaStore(inner OutreachQuotaStore, ttl int, clockValue clock.Clock) OutreachQuotaStore {
	return &CachedOutreachQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachQuota](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachQuotaQuery selects outreach quotas. Empty fields match all.
type OutreachQuotaQuery struct {
	Country       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (o *OutreachQuotaQuery) Matches(item *OutreachQuota) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.MarginRate < o.MinMarginRate {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachQuotaQuery) Apply(items []*OutreachQuota) []*OutreachQuota {
	matched := collections.Filter(items, func(candidate *OutreachQuota) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachQuotas(store OutreachQuotaStore, query *OutreachQuotaQuery) []*OutreachQuota {
	return query.Apply(store.List())
}

// OutreachQuotaAdjuster is one step of the outreach quota calculation.
type OutreachQuotaAdjuster interface {
	Describe() string
	Adjust(item *OutreachQuota, value float64) float64
}

type RoundingOutreachQuotaAdjuster struct {
	Step float64
}

var _ OutreachQuotaAdjuster = (*RoundingOutreachQuotaAdjuster)(nil)

func (r *RoundingOutreachQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachQuotaAdjuster) Adjust(item *OutreachQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOutreachQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachQuotaAdjuster = (*FlaggedOutreachQuotaAdjuster)(nil)

func (f *FlaggedOutreachQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachQuotaAdjuster) Adjust(item *OutreachQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapOutreachQuotaAdjuster struct {
	Cap float64
}

var _ OutreachQuotaAdjuster = (*CapOutreachQuotaAdjuster)(nil)

func (c *CapOutreachQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachQuotaAdjuster) Adjust(item *OutreachQuota, value float64) float64 {
	return min(value, c.Cap)
}

type CountryOutreachQuotaAdjuster struct {
	Factors map[string]float64
}

var _ OutreachQuotaAdjuster = (*CountryOutreachQuotaAdjuster)(nil)

func (c *CountryOutreachQuotaAdjuster) Describe() string {
	return "by country"
}

func (c *CountryOutreachQuotaAdjuster) Adjust(item *OutreachQuota, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type OutreachQuotaMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ OutreachQuotaAdjuster = (*OutreachQuotaMarginRateOffsetAdjuster)(nil)

func (o *OutreachQuotaMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", o.Weight)
}

func (o *OutreachQuotaMarginRateOffsetAdjuster) Adjust(item *OutreachQuota, value float64) float64 {
	return value + item.MarginRate*o.Weight
}

// OutreachQuotaEngine runs the outreach quota steps in order and keeps a trace of each.
type OutreachQuotaEngine struct {
	Steps   []OutreachQuotaAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachQuotaEngine) Price(item *OutreachQuota) float64 {
	current := item.MeasuredValue()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachQuotaEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachQuotaEngine) EvaluateAll(items []*OutreachQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOutreachQuotaEngine(flagsValue *flags.Registry) *OutreachQuotaEngine {
	return &OutreachQuotaEngine{
		Steps: []OutreachQuotaAdjuster{
			&RoundingOutreachQuotaAdjuster{Step: 5.0},
			&FlaggedOutreachQuotaAdjuster{Flags: flagsValue, Flag: "outreach-quota-manual", Percent: -6.4},
			&CapOutreachQuotaAdjuster{Cap: 47994.0},
			&CountryOutreachQuotaAdjuster{
				Factors: map[string]float64{"south": 1.4, "central": 1.04, "retail": 0.73},
			},
			&OutreachQuotaMarginRateOffsetAdjuster{Weight: 1.1},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 48602.0,
	}
}

// OutreachQuotaManager moves outreach quotas through their life cycle and keeps a journal of what it did.
type OutreachQuotaManager struct {
	Store     OutreachQuotaStore
	Validator *OutreachQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachQuotaEngine
}

func (o *OutreachQuotaManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachQuotaManager) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach quota %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachQuotaStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OutreachQuotaManager) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach quota %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachQuotaStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OutreachQuotaManager) Evaluate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach quota %v not found", code)
	}
	result := o.Engine.Price(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachQuotaManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachQuotaManager(store OutreachQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *OutreachQuotaManager {
	return &OutreachQuotaManager{
		Store:     store,
		Validator: DefaultOutreachQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachQuotaEngine(flagsValue),
	}
}

func OutreachQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeOutreachQuotaCode puts a outreach quota code in its canonical OQ- form.
func NormalizeOutreachQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OQ-") {
		return clean
	}
	return fmt.Sprintf("OQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyOutreachQuota names the band a outreach quota score falls in.
func ClassifyOutreachQuota(score float64) string {
	if score < 4.2 {
		return "watch"
	}
	if score < 17.0 {
		return "minimal"
	}
	if score < 63.3 {
		return "ok"
	}
	if score < 90.9 {
		return "high"
	}
	return "medium"
}

func OutreachQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
