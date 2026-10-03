package claim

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

// PriceZoneNoticeStatus where a price zone notice is in its life cycle.
type PriceZoneNoticeStatus string

const (
	PriceZoneNoticeStatusRequested PriceZoneNoticeStatus = "requested"
	PriceZoneNoticeStatusGranted   PriceZoneNoticeStatus = "granted"
	PriceZoneNoticeStatusRevoked   PriceZoneNoticeStatus = "revoked"
	PriceZoneNoticeStatusExpired   PriceZoneNoticeStatus = "expired"
)

// PriceZoneNotice is a price zone notice as the price zone team keeps it.
type PriceZoneNotice struct {
	Code      string
	Label     string
	Threshold float64
	Visible   bool
	Approved  bool
	Timezone  string
	Region    string
	Limit     int
	Rate      float64
	Status    PriceZoneNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneNotice) IsTerminal() bool {
	switch p.Status {
	case PriceZoneNoticeStatusExpired:
		return true
	}
	return false
}

func (p *PriceZoneNotice) CanMoveTo(next PriceZoneNoticeStatus) bool {
	switch p.Status {
	case PriceZoneNoticeStatusRequested:
		return next == PriceZoneNoticeStatusRevoked || next == PriceZoneNoticeStatusExpired
	case PriceZoneNoticeStatusGranted:
		switch next {
		case PriceZoneNoticeStatusRevoked:
			return true
		}
		return false
	case PriceZoneNoticeStatusRevoked:
		return next == PriceZoneNoticeStatusExpired
	}
	return false
}

func (p *PriceZoneNotice) MoveTo(next PriceZoneNoticeStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone notice %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneNotice) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PriceZoneNotice) AdjustedTotal() float64 {
	return math.Round((p.Threshold-float64(p.Limit))*100) / 100
}

func (p *PriceZoneNotice) Copy() *PriceZoneNotice {
	return &PriceZoneNotice{
		Code:      p.Code,
		Label:     p.Label,
		Threshold: p.Threshold,
		Visible:   p.Visible,
		Approved:  p.Approved,
		Timezone:  p.Timezone,
		Region:    p.Region,
		Limit:     p.Limit,
		Rate:      p.Rate,
		Status:    p.Status,
	}
}

func (p *PriceZoneNotice) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPriceZoneNotice starts a price zone notice in status requested.
func NewPriceZoneNotice(code string, label string) *PriceZoneNotice {
	return &PriceZoneNotice{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		Visible:   false,
		Approved:  false,
		Timezone:  "",
		Region:    "",
		Limit:     0,
		Rate:      0.0,
		Status:    PriceZoneNoticeStatusRequested,
	}
}

// PriceZoneNoticeRule is a rule a price zone notice must pass. Check returns its problems, or none.
type PriceZoneNoticeRule interface {
	Check(item *PriceZoneNotice) []string
}

type PriceZoneNoticeThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneNoticeRule = (*PriceZoneNoticeThresholdRangeRule)(nil)

func (p *PriceZoneNoticeThresholdRangeRule) Check(item *PriceZoneNotice) []string {
	value := item.Threshold
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneNoticeRequiredCodeRule struct {
	Message string
}

var _ PriceZoneNoticeRule = (*PriceZoneNoticeRequiredCodeRule)(nil)

func (p *PriceZoneNoticeRequiredCodeRule) Check(item *PriceZoneNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneNoticeRegionLengthRule struct {
	MaxLength int
}

var _ PriceZoneNoticeRule = (*PriceZoneNoticeRegionLengthRule)(nil)

func (p *PriceZoneNoticeRegionLengthRule) Check(item *PriceZoneNotice) []string {
	size := len(item.Region)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneNoticeValidator runs every rule of a price zone notice.
type PriceZoneNoticeValidator struct {
	Rules []PriceZoneNoticeRule
}

func (p *PriceZoneNoticeValidator) Validate(item *PriceZoneNotice) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceZoneNoticeValidator) RequireValid(item *PriceZoneNotice) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneNoticeValidator) ValidateAll(items []*PriceZoneNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneNoticeValidator() *PriceZoneNoticeValidator {
	return &PriceZoneNoticeValidator{
		Rules: []PriceZoneNoticeRule{
			&PriceZoneNoticeThresholdRangeRule{Min: 2.9, Max: 1278.2},
			&PriceZoneNoticeRequiredCodeRule{Message: "price zone notice needs a value"},
			&PriceZoneNoticeRegionLengthRule{MaxLength: 1000},
		},
	}
}

// PriceZoneNoticeStore keeps price zone notices by code.
type PriceZoneNoticeStore interface {
	Find(code string) (*PriceZoneNotice, bool)
	Save(item *PriceZoneNotice)
	Remove(code string) bool
	List() []*PriceZoneNotice
}

// MemoryPriceZoneNoticeStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneNoticeStore struct {
	Items map[string]*PriceZoneNotice
	Order []string
}

var _ PriceZoneNoticeStore = (*MemoryPriceZoneNoticeStore)(nil)

func (m *MemoryPriceZoneNoticeStore) Find(code string) (*PriceZoneNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneNoticeStore) Save(item *PriceZoneNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneNoticeStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneNoticeStore) List() []*PriceZoneNotice {
	out := []*PriceZoneNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneNoticeStore() PriceZoneNoticeStore {
	return &MemoryPriceZoneNoticeStore{Items: map[string]*PriceZoneNotice{}, Order: []string{}}
}

// CachedPriceZoneNoticeStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneNoticeStore struct {
	Inner  PriceZoneNoticeStore
	Cache  *cache.TTLCache[*PriceZoneNotice]
	Hits   int
	Misses int
}

var _ PriceZoneNoticeStore = (*CachedPriceZoneNoticeStore)(nil)

func (c *CachedPriceZoneNoticeStore) Find(code string) (*PriceZoneNotice, bool) {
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

func (c *CachedPriceZoneNoticeStore) Save(item *PriceZoneNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneNoticeStore) List() []*PriceZoneNotice {
	return c.Inner.List()
}

func NewCachedPriceZoneNoticeStore(inner PriceZoneNoticeStore, ttl int, clockValue clock.Clock) PriceZoneNoticeStore {
	return &CachedPriceZoneNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneNoticeQuery selects price zone notices. Empty fields match all.
type PriceZoneNoticeQuery struct {
	Region   string
	MinLimit int
	Statuses []string
	Limit    int
}

func (p *PriceZoneNoticeQuery) Matches(item *PriceZoneNotice) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Limit < p.MinLimit {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneNoticeQuery) Apply(items []*PriceZoneNotice) []*PriceZoneNotice {
	matched := collections.Filter(items, func(candidate *PriceZoneNotice) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneNotices(store PriceZoneNoticeStore, query *PriceZoneNoticeQuery) []*PriceZoneNotice {
	return query.Apply(store.List())
}

// PriceZoneNoticeStep is one step of the price zone notice calculation.
type PriceZoneNoticeStep interface {
	Describe() string
	Adjust(item *PriceZoneNotice, value float64) float64
}

type TieredPriceZoneNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneNoticeStep = (*TieredPriceZoneNoticeAdjuster)(nil)

func (tpzna *TieredPriceZoneNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzna.Bounds))
}

func (tpzna *TieredPriceZoneNoticeAdjuster) Adjust(item *PriceZoneNotice, value float64) float64 {
	for index := range len(tpzna.Bounds) {
		if value <= tpzna.Bounds[index] && index < len(tpzna.Rates) {
			return value * tpzna.Rates[index]
		}
	}
	return value
}

type RegionPriceZoneNoticeAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneNoticeStep = (*RegionPriceZoneNoticeAdjuster)(nil)

func (r *RegionPriceZoneNoticeAdjuster) Describe() string {
	return "by region"
}

func (r *RegionPriceZoneNoticeAdjuster) Adjust(item *PriceZoneNotice, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPriceZoneNoticeAdjuster struct {
	Step float64
}

var _ PriceZoneNoticeStep = (*RoundingPriceZoneNoticeAdjuster)(nil)

func (r *RoundingPriceZoneNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneNoticeAdjuster) Adjust(item *PriceZoneNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPriceZoneNoticeAdjuster struct {
	Minimum float64
}

var _ PriceZoneNoticeStep = (*MinimumPriceZoneNoticeAdjuster)(nil)

func (m *MinimumPriceZoneNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneNoticeAdjuster) Adjust(item *PriceZoneNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PriceZoneNoticeEngine runs the price zone notice steps in order and keeps a trace of each.
type PriceZoneNoticeEngine struct {
	Steps   []PriceZoneNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneNoticeEngine) Price(item *PriceZoneNotice) float64 {
	current := item.AdjustedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneNoticeEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneNoticeEngine) EvaluateAll(items []*PriceZoneNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneNoticeEngine() *PriceZoneNoticeEngine {
	return &PriceZoneNoticeEngine{
		Steps: []PriceZoneNoticeStep{
			&TieredPriceZoneNoticeAdjuster{
				Bounds: []float64{609.0, 1647.0, 4374.0},
				Rates:  []float64{0.84, 1.17, 1.14},
			},
			&RegionPriceZoneNoticeAdjuster{
				Factors: map[string]float64{"north": 0.74, "retail": 1.35, "south": 1.01},
			},
			&RoundingPriceZoneNoticeAdjuster{Step: 1.0},
			&MinimumPriceZoneNoticeAdjuster{Minimum: 18.9},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 20008.2,
	}
}

// PriceZoneNoticeView how screens and exports show a price zone notice.
type PriceZoneNoticeView struct {
	CodeText      string
	Label         string
	ThresholdText string
	Visible       string
	ApprovedText  string
	Timezone      string
	Region        string
	Limit         string
	Rate          string
	StatusLabel   string
}

func ToPriceZoneNoticeView(item *PriceZoneNotice) *PriceZoneNoticeView {
	return &PriceZoneNoticeView{
		CodeText:      text.Truncate(item.Code, 80),
		Label:         item.Label,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Visible:       fmt.Sprintf("%v", item.Visible),
		ApprovedText:  fmt.Sprintf("%v", item.Approved),
		Timezone:      text.Truncate(item.Timezone, 40),
		Region:        item.Region,
		Limit:         strconv.Itoa(item.Limit),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneNoticeViews(items []*PriceZoneNotice) []*PriceZoneNoticeView {
	views := []*PriceZoneNoticeView{}
	for _, item := range items {
		views = append(views, ToPriceZoneNoticeView(item))
	}
	return views
}

func SumPriceZoneNoticeView(view *PriceZoneNoticeView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedThreshold + float64(parsedLimit) + parsedRate, nil
}

// PriceZoneNoticeCoordinator moves price zone notices through their life cycle and keeps a journal of what it
// did.
type PriceZoneNoticeCoordinator struct {
	Store     PriceZoneNoticeStore
	Validator *PriceZoneNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneNoticeEngine
}

func (p *PriceZoneNoticeCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneNoticeCoordinator) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone notice %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneNoticeStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PriceZoneNoticeCoordinator) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone notice %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneNoticeStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PriceZoneNoticeCoordinator) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone notice %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneNoticeCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPriceZoneNoticeCoordinator(store PriceZoneNoticeStore, clockValue clock.Clock) *PriceZoneNoticeCoordinator {
	return &PriceZoneNoticeCoordinator{
		Store:     store,
		Validator: DefaultPriceZoneNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneNoticeEngine(),
	}
}

// PriceZoneNoticeBudgetFit counts how many amounts fit in a budget of 27245.0, in order.
func PriceZoneNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 27245.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePriceZoneNoticeCode puts a price zone notice code in its canonical PZN- form.
func NormalizePriceZoneNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZN-") {
		return clean
	}
	return fmt.Sprintf("PZN-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePriceZoneNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceZoneNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
