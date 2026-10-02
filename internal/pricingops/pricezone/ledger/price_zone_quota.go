package ledger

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

// PriceZoneQuotaStatus where a price zone quota is in its life cycle.
type PriceZoneQuotaStatus string

const (
	PriceZoneQuotaStatusProposed  PriceZoneQuotaStatus = "proposed"
	PriceZoneQuotaStatusApproved  PriceZoneQuotaStatus = "approved"
	PriceZoneQuotaStatusRejected  PriceZoneQuotaStatus = "rejected"
	PriceZoneQuotaStatusWithdrawn PriceZoneQuotaStatus = "withdrawn"
)

// PriceZoneQuota is a price zone quota as the price zone team keeps it.
type PriceZoneQuota struct {
	Code         string
	Title        string
	DiscountRate float64
	WindowDays   int
	Amount       float64
	PackSize     int
	Sequence     int
	Status       PriceZoneQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneQuota) IsTerminal() bool {
	switch p.Status {
	case PriceZoneQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceZoneQuota) CanMoveTo(next PriceZoneQuotaStatus) bool {
	switch p.Status {
	case PriceZoneQuotaStatusProposed:
		switch next {
		case PriceZoneQuotaStatusWithdrawn:
			return true
		}
		return false
	case PriceZoneQuotaStatusApproved:
		return next == PriceZoneQuotaStatusWithdrawn
	case PriceZoneQuotaStatusRejected:
		return next == PriceZoneQuotaStatusWithdrawn
	}
	return false
}

func (p *PriceZoneQuota) MoveTo(next PriceZoneQuotaStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone quota %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneQuota) Label() string {
	return fmt.Sprintf("%v %v", "price zone quota", p.Code)
}

func (p *PriceZoneQuota) NetVolume() float64 {
	return math.Round((p.Amount-float64(p.Sequence))*100) / 100
}

func (p *PriceZoneQuota) Copy() *PriceZoneQuota {
	return &PriceZoneQuota{
		Code:         p.Code,
		Title:        p.Title,
		DiscountRate: p.DiscountRate,
		WindowDays:   p.WindowDays,
		Amount:       p.Amount,
		PackSize:     p.PackSize,
		Sequence:     p.Sequence,
		Status:       p.Status,
	}
}

func (p *PriceZoneQuota) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceZoneQuota starts a price zone quota in status proposed.
func NewPriceZoneQuota(code string, title string) *PriceZoneQuota {
	return &PriceZoneQuota{
		Code:         code,
		Title:        title,
		DiscountRate: 0.0,
		WindowDays:   0,
		Amount:       0.0,
		PackSize:     0,
		Sequence:     0,
		Status:       PriceZoneQuotaStatusProposed,
	}
}

// PriceZoneQuotaRule is a rule a price zone quota must pass. Check returns its problems, or none.
type PriceZoneQuotaRule interface {
	Check(item *PriceZoneQuota) []string
}

type PriceZoneQuotaRequiredCodeRule struct {
	Message string
}

var _ PriceZoneQuotaRule = (*PriceZoneQuotaRequiredCodeRule)(nil)

func (p *PriceZoneQuotaRequiredCodeRule) Check(item *PriceZoneQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneQuotaCodePrefixRule struct {
	Prefix string
}

var _ PriceZoneQuotaRule = (*PriceZoneQuotaCodePrefixRule)(nil)

func (p *PriceZoneQuotaCodePrefixRule) Check(item *PriceZoneQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceZoneQuotaCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneQuotaRule = (*PriceZoneQuotaCodeLengthRule)(nil)

func (p *PriceZoneQuotaCodeLengthRule) Check(item *PriceZoneQuota) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneQuotaAllowedCodeRule struct {
	Allowed []string
}

var _ PriceZoneQuotaRule = (*PriceZoneQuotaAllowedCodeRule)(nil)

func (p *PriceZoneQuotaAllowedCodeRule) Check(item *PriceZoneQuota) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// PriceZoneQuotaValidator runs every rule of a price zone quota.
type PriceZoneQuotaValidator struct {
	Rules []PriceZoneQuotaRule
}

func (p *PriceZoneQuotaValidator) Validate(item *PriceZoneQuota) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneQuotaValidator) RequireValid(item *PriceZoneQuota) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneQuotaValidator) ValidateAll(items []*PriceZoneQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneQuotaValidator() *PriceZoneQuotaValidator {
	return &PriceZoneQuotaValidator{
		Rules: []PriceZoneQuotaRule{
			&PriceZoneQuotaRequiredCodeRule{Message: "price zone quota needs an entry"},
			&PriceZoneQuotaCodePrefixRule{Prefix: "Q"},
			&PriceZoneQuotaCodeLengthRule{MaxLength: 64},
			&PriceZoneQuotaAllowedCodeRule{Allowed: []string{"strict", "global"}},
		},
	}
}

// PriceZoneQuotaStore keeps price zone quotas by code.
type PriceZoneQuotaStore interface {
	Find(code string) (*PriceZoneQuota, bool)
	Save(item *PriceZoneQuota)
	Remove(code string) bool
	List() []*PriceZoneQuota
}

// MemoryPriceZoneQuotaStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneQuotaStore struct {
	Items map[string]*PriceZoneQuota
	Order []string
}

var _ PriceZoneQuotaStore = (*MemoryPriceZoneQuotaStore)(nil)

func (m *MemoryPriceZoneQuotaStore) Find(code string) (*PriceZoneQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneQuotaStore) Save(item *PriceZoneQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneQuotaStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneQuotaStore) List() []*PriceZoneQuota {
	out := []*PriceZoneQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneQuotaStore() PriceZoneQuotaStore {
	return &MemoryPriceZoneQuotaStore{Items: map[string]*PriceZoneQuota{}, Order: []string{}}
}

// CachedPriceZoneQuotaStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneQuotaStore struct {
	Inner  PriceZoneQuotaStore
	Cache  *cache.TTLCache[*PriceZoneQuota]
	Hits   int
	Misses int
}

var _ PriceZoneQuotaStore = (*CachedPriceZoneQuotaStore)(nil)

func (c *CachedPriceZoneQuotaStore) Find(code string) (*PriceZoneQuota, bool) {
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

func (c *CachedPriceZoneQuotaStore) Save(item *PriceZoneQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneQuotaStore) List() []*PriceZoneQuota {
	return c.Inner.List()
}

func NewCachedPriceZoneQuotaStore(inner PriceZoneQuotaStore, ttl int, clockValue clock.Clock) PriceZoneQuotaStore {
	return &CachedPriceZoneQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneQuotaQuery selects price zone quotas. Empty fields match all.
type PriceZoneQuotaQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PriceZoneQuotaQuery) Matches(item *PriceZoneQuota) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneQuotaQuery) Apply(items []*PriceZoneQuota) []*PriceZoneQuota {
	matched := collections.Filter(items, func(candidate *PriceZoneQuota) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneQuotas(store PriceZoneQuotaStore, query *PriceZoneQuotaQuery) []*PriceZoneQuota {
	return query.Apply(store.List())
}

// PriceZoneQuotaFactor is one step of the price zone quota calculation.
type PriceZoneQuotaFactor interface {
	Describe() string
	Adjust(item *PriceZoneQuota, value float64) float64
}

type RoundingPriceZoneQuotaAdjuster struct {
	Step float64
}

var _ PriceZoneQuotaFactor = (*RoundingPriceZoneQuotaAdjuster)(nil)

func (r *RoundingPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneQuotaAdjuster) Adjust(item *PriceZoneQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitlePriceZoneQuotaAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneQuotaFactor = (*TitlePriceZoneQuotaAdjuster)(nil)

func (tpzqa *TitlePriceZoneQuotaAdjuster) Describe() string {
	return "by title"
}

func (tpzqa *TitlePriceZoneQuotaAdjuster) Adjust(item *PriceZoneQuota, value float64) float64 {
	factor, ok := tpzqa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPriceZoneQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneQuotaFactor = (*FlaggedPriceZoneQuotaAdjuster)(nil)

func (f *FlaggedPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneQuotaAdjuster) Adjust(item *PriceZoneQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPriceZoneQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneQuotaFactor = (*TieredPriceZoneQuotaAdjuster)(nil)

func (tpzqa *TieredPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzqa.Bounds))
}

func (tpzqa *TieredPriceZoneQuotaAdjuster) Adjust(item *PriceZoneQuota, value float64) float64 {
	for index := range len(tpzqa.Bounds) {
		if value <= tpzqa.Bounds[index] && index < len(tpzqa.Rates) {
			return value * tpzqa.Rates[index]
		}
	}
	return value
}

type MinimumPriceZoneQuotaAdjuster struct {
	Minimum float64
}

var _ PriceZoneQuotaFactor = (*MinimumPriceZoneQuotaAdjuster)(nil)

func (m *MinimumPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneQuotaAdjuster) Adjust(item *PriceZoneQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PriceZoneQuotaEngine runs the price zone quota steps in order and keeps a trace of each.
type PriceZoneQuotaEngine struct {
	Steps   []PriceZoneQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneQuotaEngine) Run(item *PriceZoneQuota) float64 {
	current := item.NetVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneQuotaEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneQuotaEngine) EvaluateAll(items []*PriceZoneQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceZoneQuotaEngine(flagsValue *flags.Registry) *PriceZoneQuotaEngine {
	return &PriceZoneQuotaEngine{
		Steps: []PriceZoneQuotaFactor{
			&RoundingPriceZoneQuotaAdjuster{Step: 0.5},
			&TitlePriceZoneQuotaAdjuster{
				Factors: map[string]float64{"east": 0.94, "central": 0.81, "north": 1.03},
			},
			&FlaggedPriceZoneQuotaAdjuster{Flags: flagsValue, Flag: "price-zone-quota-rolling", Percent: 0.0},
			&TieredPriceZoneQuotaAdjuster{Bounds: []float64{754.0, 4824.0}, Rates: []float64{0.99, 0.98}},
			&MinimumPriceZoneQuotaAdjuster{Minimum: 8.5},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 48161.2,
	}
}

// PriceZoneQuotaView how screens and exports show a price zone quota.
type PriceZoneQuotaView struct {
	Code             string
	Title            string
	DiscountRateText string
	WindowDays       string
	Amount           string
	PackSizeText     string
	SequenceText     string
	StatusLabel      string
}

func ToPriceZoneQuotaView(item *PriceZoneQuota) *PriceZoneQuotaView {
	return &PriceZoneQuotaView{
		Code:             text.Truncate(item.Code, 64),
		Title:            item.Title,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		WindowDays:       strconv.Itoa(item.WindowDays),
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		PackSizeText:     strconv.Itoa(item.PackSize),
		SequenceText:     strconv.Itoa(item.Sequence),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneQuotaViews(items []*PriceZoneQuota) []*PriceZoneQuotaView {
	views := []*PriceZoneQuotaView{}
	for _, item := range items {
		views = append(views, ToPriceZoneQuotaView(item))
	}
	return views
}

func SumPriceZoneQuotaView(view *PriceZoneQuotaView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedDiscountRate + float64(parsedWindowDays) + parsedAmount, nil
}

// PriceZoneQuotaService moves price zone quotas through their life cycle and keeps a journal of what it did.
type PriceZoneQuotaService struct {
	Store     PriceZoneQuotaStore
	Validator *PriceZoneQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneQuotaEngine
}

func (p *PriceZoneQuotaService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneQuotaService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone quota %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneQuotaStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PriceZoneQuotaService) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone quota %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneQuotaStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PriceZoneQuotaService) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone quota %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneQuotaService) ReviewStale(cutoff int) int {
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

func NewPriceZoneQuotaService(store PriceZoneQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceZoneQuotaService {
	return &PriceZoneQuotaService{
		Store:     store,
		Validator: DefaultPriceZoneQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneQuotaEngine(flagsValue),
	}
}

// ClassifyPriceZoneQuota names the band a price zone quota score falls in.
func ClassifyPriceZoneQuota(score float64) string {
	if score < 13.1 {
		return "watch"
	}
	if score < 53.9 {
		return "low"
	}
	return "elevated"
}

// NormalizePriceZoneQuotaCode puts a price zone quota code in its canonical PZQ- form.
func NormalizePriceZoneQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZQ-") {
		return clean
	}
	return fmt.Sprintf("PZQ-%v", strings.ReplaceAll(clean, " ", "-"))
}
