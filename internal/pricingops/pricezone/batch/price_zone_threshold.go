package batch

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

// PriceZoneThresholdStatus where a price zone threshold is in its life cycle.
type PriceZoneThresholdStatus string

const (
	PriceZoneThresholdStatusRequested PriceZoneThresholdStatus = "requested"
	PriceZoneThresholdStatusGranted   PriceZoneThresholdStatus = "granted"
	PriceZoneThresholdStatusRevoked   PriceZoneThresholdStatus = "revoked"
	PriceZoneThresholdStatusExpired   PriceZoneThresholdStatus = "expired"
)

// PriceZoneThreshold is the record of a price zone threshold and its current status.
type PriceZoneThreshold struct {
	Code         string
	Title        string
	Currency     string
	VendorID     string
	ReorderPoint int
	UnitPrice    float64
	BatchSize    int
	Segment      string
	Weight       float64
	Status       PriceZoneThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneThreshold) IsTerminal() bool {
	switch p.Status {
	case PriceZoneThresholdStatusExpired:
		return true
	}
	return false
}

func (p *PriceZoneThreshold) CanMoveTo(next PriceZoneThresholdStatus) bool {
	switch p.Status {
	case PriceZoneThresholdStatusRequested:
		switch next {
		case PriceZoneThresholdStatusRevoked:
			return true
		}
		return false
	case PriceZoneThresholdStatusGranted:
		return next == PriceZoneThresholdStatusRevoked || next == PriceZoneThresholdStatusExpired
	case PriceZoneThresholdStatusRevoked:
		return next == PriceZoneThresholdStatusExpired
	}
	return false
}

func (p *PriceZoneThreshold) MoveTo(next PriceZoneThresholdStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone threshold %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PriceZoneThreshold) NetExposure() float64 {
	return math.Round((float64(p.ReorderPoint)-p.UnitPrice)*100) / 100
}

func (p *PriceZoneThreshold) Copy() *PriceZoneThreshold {
	return &PriceZoneThreshold{
		Code:         p.Code,
		Title:        p.Title,
		Currency:     p.Currency,
		VendorID:     p.VendorID,
		ReorderPoint: p.ReorderPoint,
		UnitPrice:    p.UnitPrice,
		BatchSize:    p.BatchSize,
		Segment:      p.Segment,
		Weight:       p.Weight,
		Status:       p.Status,
	}
}

func (p *PriceZoneThreshold) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPriceZoneThreshold starts a price zone threshold in status requested.
func NewPriceZoneThreshold(code string, title string) *PriceZoneThreshold {
	return &PriceZoneThreshold{
		Code:         code,
		Title:        title,
		Currency:     "",
		VendorID:     "",
		ReorderPoint: 0,
		UnitPrice:    0.0,
		BatchSize:    0,
		Segment:      "",
		Weight:       0.0,
		Status:       PriceZoneThresholdStatusRequested,
	}
}

// PriceZoneThresholdRule is a rule a price zone threshold must pass. Check returns its problems, or none.
type PriceZoneThresholdRule interface {
	Check(item *PriceZoneThreshold) []string
}

type PriceZoneThresholdCodePrefixRule struct {
	Prefix string
}

var _ PriceZoneThresholdRule = (*PriceZoneThresholdCodePrefixRule)(nil)

func (p *PriceZoneThresholdCodePrefixRule) Check(item *PriceZoneThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceZoneThresholdBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneThresholdRule = (*PriceZoneThresholdBatchSizeRangeRule)(nil)

func (p *PriceZoneThresholdBatchSizeRangeRule) Check(item *PriceZoneThreshold) []string {
	value := item.BatchSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneThresholdWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneThresholdRule = (*PriceZoneThresholdWeightRangeRule)(nil)

func (p *PriceZoneThresholdWeightRangeRule) Check(item *PriceZoneThreshold) []string {
	value := item.Weight
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PriceZoneThresholdValidator runs every rule of a price zone threshold.
type PriceZoneThresholdValidator struct {
	Rules []PriceZoneThresholdRule
}

func (p *PriceZoneThresholdValidator) Validate(item *PriceZoneThreshold) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneThresholdValidator) RequireValid(item *PriceZoneThreshold) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneThresholdValidator) ValidateAll(items []*PriceZoneThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneThresholdValidator() *PriceZoneThresholdValidator {
	return &PriceZoneThresholdValidator{
		Rules: []PriceZoneThresholdRule{
			&PriceZoneThresholdCodePrefixRule{Prefix: "Q"},
			&PriceZoneThresholdBatchSizeRangeRule{Min: 16, Max: 86400},
			&PriceZoneThresholdWeightRangeRule{Min: 8.7, Max: 1484.9},
		},
	}
}

// PriceZoneThresholdStore keeps price zone thresholds by code.
type PriceZoneThresholdStore interface {
	Find(code string) (*PriceZoneThreshold, bool)
	Save(item *PriceZoneThreshold)
	Remove(code string) bool
	List() []*PriceZoneThreshold
}

// MemoryPriceZoneThresholdStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneThresholdStore struct {
	Items map[string]*PriceZoneThreshold
	Order []string
}

var _ PriceZoneThresholdStore = (*MemoryPriceZoneThresholdStore)(nil)

func (m *MemoryPriceZoneThresholdStore) Find(code string) (*PriceZoneThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneThresholdStore) Save(item *PriceZoneThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneThresholdStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneThresholdStore) List() []*PriceZoneThreshold {
	out := []*PriceZoneThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneThresholdStore() PriceZoneThresholdStore {
	return &MemoryPriceZoneThresholdStore{Items: map[string]*PriceZoneThreshold{}, Order: []string{}}
}

// CachedPriceZoneThresholdStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneThresholdStore struct {
	Inner  PriceZoneThresholdStore
	Cache  *cache.TTLCache[*PriceZoneThreshold]
	Hits   int
	Misses int
}

var _ PriceZoneThresholdStore = (*CachedPriceZoneThresholdStore)(nil)

func (c *CachedPriceZoneThresholdStore) Find(code string) (*PriceZoneThreshold, bool) {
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

func (c *CachedPriceZoneThresholdStore) Save(item *PriceZoneThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneThresholdStore) List() []*PriceZoneThreshold {
	return c.Inner.List()
}

func NewCachedPriceZoneThresholdStore(inner PriceZoneThresholdStore, ttl int, clockValue clock.Clock) PriceZoneThresholdStore {
	return &CachedPriceZoneThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneThresholdQuery selects price zone thresholds. Empty fields match all.
type PriceZoneThresholdQuery struct {
	Segment      string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (p *PriceZoneThresholdQuery) Matches(item *PriceZoneThreshold) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.BatchSize < p.MinBatchSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneThresholdQuery) Apply(items []*PriceZoneThreshold) []*PriceZoneThreshold {
	matched := collections.Filter(items, func(candidate *PriceZoneThreshold) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneThresholds(store PriceZoneThresholdStore, query *PriceZoneThresholdQuery) []*PriceZoneThreshold {
	return query.Apply(store.List())
}

// PriceZoneThresholdFactor is one step of the price zone threshold calculation.
type PriceZoneThresholdFactor interface {
	Describe() string
	Adjust(item *PriceZoneThreshold, value float64) float64
}

type PercentPriceZoneThresholdAdjuster struct {
	Percent float64
}

var _ PriceZoneThresholdFactor = (*PercentPriceZoneThresholdAdjuster)(nil)

func (p *PercentPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneThresholdAdjuster) Adjust(item *PriceZoneThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPriceZoneThresholdAdjuster struct {
	Cap float64
}

var _ PriceZoneThresholdFactor = (*CapPriceZoneThresholdAdjuster)(nil)

func (c *CapPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneThresholdAdjuster) Adjust(item *PriceZoneThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPriceZoneThresholdAdjuster struct {
	Step float64
}

var _ PriceZoneThresholdFactor = (*RoundingPriceZoneThresholdAdjuster)(nil)

func (r *RoundingPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneThresholdAdjuster) Adjust(item *PriceZoneThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPriceZoneThresholdAdjuster struct {
	Minimum float64
}

var _ PriceZoneThresholdFactor = (*MinimumPriceZoneThresholdAdjuster)(nil)

func (m *MinimumPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneThresholdAdjuster) Adjust(item *PriceZoneThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PriceZoneThresholdEngine runs the price zone threshold steps in order and keeps a trace of each.
type PriceZoneThresholdEngine struct {
	Steps   []PriceZoneThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneThresholdEngine) Price(item *PriceZoneThreshold) float64 {
	current := item.NetExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneThresholdEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneThresholdEngine) EvaluateAll(items []*PriceZoneThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneThresholdEngine() *PriceZoneThresholdEngine {
	return &PriceZoneThresholdEngine{
		Steps: []PriceZoneThresholdFactor{
			&PercentPriceZoneThresholdAdjuster{Percent: 13.1},
			&CapPriceZoneThresholdAdjuster{Cap: 29748.0},
			&RoundingPriceZoneThresholdAdjuster{Step: 1.0},
			&MinimumPriceZoneThresholdAdjuster{Minimum: 39.4},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 10444.9,
	}
}

// PriceZoneThresholdView how screens and exports show a price zone threshold.
type PriceZoneThresholdView struct {
	Code          string
	Title         string
	CurrencyText  string
	VendorID      string
	ReorderPoint  string
	UnitPrice     string
	BatchSizeText string
	Segment       string
	Weight        string
	StatusLabel   string
}

func ToPriceZoneThresholdView(item *PriceZoneThreshold) *PriceZoneThresholdView {
	return &PriceZoneThresholdView{
		Code:          item.Code,
		Title:         item.Title,
		CurrencyText:  item.Currency,
		VendorID:      item.VendorID,
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Segment:       item.Segment,
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneThresholdViews(items []*PriceZoneThreshold) []*PriceZoneThresholdView {
	views := []*PriceZoneThresholdView{}
	for _, item := range items {
		views = append(views, ToPriceZoneThresholdView(item))
	}
	return views
}

func SumPriceZoneThresholdView(view *PriceZoneThresholdView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedReorderPoint) + parsedUnitPrice + float64(parsedBatchSize), nil
}

// PriceZoneThresholdDesk moves price zone thresholds through their life cycle and keeps a journal of what it
// did.
type PriceZoneThresholdDesk struct {
	Store     PriceZoneThresholdStore
	Validator *PriceZoneThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneThresholdEngine
}

func (p *PriceZoneThresholdDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneThresholdDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone threshold %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneThresholdStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PriceZoneThresholdDesk) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone threshold %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneThresholdStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PriceZoneThresholdDesk) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone threshold %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneThresholdDesk) Sweep(cutoff int) int {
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

func NewPriceZoneThresholdDesk(store PriceZoneThresholdStore, clockValue clock.Clock) *PriceZoneThresholdDesk {
	return &PriceZoneThresholdDesk{
		Store:     store,
		Validator: DefaultPriceZoneThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneThresholdEngine(),
	}
}

// ProbePriceZoneThreshold runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneThreshold() int {
	policy := retry.DefaultPolicy("price-zone-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PriceZoneThresholdBudgetFit counts how many amounts fit in a budget of 63829.0, in order.
func PriceZoneThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63829.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePriceZoneThresholdCode puts a price zone threshold code in its canonical PZT- form.
func NormalizePriceZoneThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZT-") {
		return clean
	}
	return fmt.Sprintf("PZT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePriceZoneThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
