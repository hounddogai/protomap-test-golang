package template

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

// PriceZoneBaselineStatus where a price zone baseline is in its life cycle.
type PriceZoneBaselineStatus string

const (
	PriceZoneBaselineStatusRequested PriceZoneBaselineStatus = "requested"
	PriceZoneBaselineStatusGranted   PriceZoneBaselineStatus = "granted"
	PriceZoneBaselineStatusRevoked   PriceZoneBaselineStatus = "revoked"
	PriceZoneBaselineStatusExpired   PriceZoneBaselineStatus = "expired"
)

// PriceZoneBaseline is the record of a price zone baseline and its current status.
type PriceZoneBaseline struct {
	Code            string
	Label           string
	SKU             string
	VendorID        string
	Capacity        int
	Quantity        int
	DurationMinutes int
	UnitPrice       float64
	Category        string
	Locale          string
	Attributes      map[string]string
	Status          PriceZoneBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneBaseline) IsTerminal() bool {
	switch p.Status {
	case PriceZoneBaselineStatusExpired:
		return true
	}
	return false
}

func (p *PriceZoneBaseline) CanMoveTo(next PriceZoneBaselineStatus) bool {
	switch p.Status {
	case PriceZoneBaselineStatusRequested:
		switch next {
		case PriceZoneBaselineStatusGranted, PriceZoneBaselineStatusExpired:
			return true
		}
		return false
	case PriceZoneBaselineStatusGranted:
		return next == PriceZoneBaselineStatusRevoked || next == PriceZoneBaselineStatusExpired
	case PriceZoneBaselineStatusRevoked:
		switch next {
		case PriceZoneBaselineStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneBaseline) MoveTo(next PriceZoneBaselineStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone baseline %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "price zone baseline", p.Code)
}

func (p *PriceZoneBaseline) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PriceZoneBaseline) WeightedValue() float64 {
	return math.Round(p.UnitPrice*float64(p.DurationMinutes)*100) / 100
}

func (p *PriceZoneBaseline) Copy() *PriceZoneBaseline {
	return &PriceZoneBaseline{
		Code:            p.Code,
		Label:           p.Label,
		SKU:             p.SKU,
		VendorID:        p.VendorID,
		Capacity:        p.Capacity,
		Quantity:        p.Quantity,
		DurationMinutes: p.DurationMinutes,
		UnitPrice:       p.UnitPrice,
		Category:        p.Category,
		Locale:          p.Locale,
		Attributes:      p.Attributes,
		Status:          p.Status,
	}
}

func (p *PriceZoneBaseline) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPriceZoneBaseline starts a price zone baseline in status requested.
func NewPriceZoneBaseline(code string, label string) *PriceZoneBaseline {
	return &PriceZoneBaseline{
		Code:            code,
		Label:           label,
		SKU:             "",
		VendorID:        "",
		Capacity:        0,
		Quantity:        0,
		DurationMinutes: 0,
		UnitPrice:       0.0,
		Category:        "",
		Locale:          "",
		Attributes:      map[string]string{},
		Status:          PriceZoneBaselineStatusRequested,
	}
}

// PriceZoneBaselineRule is a rule a price zone baseline must pass. Check returns its problems, or none.
type PriceZoneBaselineRule interface {
	Check(item *PriceZoneBaseline) []string
}

type PriceZoneBaselineUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneBaselineRule = (*PriceZoneBaselineUnitPriceRangeRule)(nil)

func (p *PriceZoneBaselineUnitPriceRangeRule) Check(item *PriceZoneBaseline) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneBaselineLabelLengthRule struct {
	MaxLength int
}

var _ PriceZoneBaselineRule = (*PriceZoneBaselineLabelLengthRule)(nil)

func (p *PriceZoneBaselineLabelLengthRule) Check(item *PriceZoneBaseline) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneBaselineRequiredLabelRule struct {
	Message string
}

var _ PriceZoneBaselineRule = (*PriceZoneBaselineRequiredLabelRule)(nil)

func (p *PriceZoneBaselineRequiredLabelRule) Check(item *PriceZoneBaseline) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneBaselineRequiredSKURule struct {
	Message string
}

var _ PriceZoneBaselineRule = (*PriceZoneBaselineRequiredSKURule)(nil)

func (p *PriceZoneBaselineRequiredSKURule) Check(item *PriceZoneBaseline) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneBaselineAllowedLabelRule struct {
	Allowed []string
}

var _ PriceZoneBaselineRule = (*PriceZoneBaselineAllowedLabelRule)(nil)

func (p *PriceZoneBaselineAllowedLabelRule) Check(item *PriceZoneBaseline) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

type PriceZoneBaselineCodePrefixRule struct {
	Prefix string
}

var _ PriceZoneBaselineRule = (*PriceZoneBaselineCodePrefixRule)(nil)

func (p *PriceZoneBaselineCodePrefixRule) Check(item *PriceZoneBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PriceZoneBaselineValidator runs every rule of a price zone baseline.
type PriceZoneBaselineValidator struct {
	Rules []PriceZoneBaselineRule
}

func (p *PriceZoneBaselineValidator) Validate(item *PriceZoneBaseline) []string {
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

func (p *PriceZoneBaselineValidator) RequireValid(item *PriceZoneBaseline) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneBaselineValidator) ValidateAll(items []*PriceZoneBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneBaselineValidator() *PriceZoneBaselineValidator {
	return &PriceZoneBaselineValidator{
		Rules: []PriceZoneBaselineRule{
			&PriceZoneBaselineUnitPriceRangeRule{Min: 1.7, Max: 687.6},
			&PriceZoneBaselineLabelLengthRule{MaxLength: 80},
			&PriceZoneBaselineRequiredLabelRule{Message: "price zone baseline needs an entry"},
			&PriceZoneBaselineRequiredSKURule{Message: "price zone baseline needs this field"},
			&PriceZoneBaselineAllowedLabelRule{Allowed: []string{"batched"}},
			&PriceZoneBaselineCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// PriceZoneBaselineStore keeps price zone baselines by code.
type PriceZoneBaselineStore interface {
	Find(code string) (*PriceZoneBaseline, bool)
	Save(item *PriceZoneBaseline)
	Remove(code string) bool
	List() []*PriceZoneBaseline
}

// MemoryPriceZoneBaselineStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneBaselineStore struct {
	Items map[string]*PriceZoneBaseline
	Order []string
}

var _ PriceZoneBaselineStore = (*MemoryPriceZoneBaselineStore)(nil)

func (m *MemoryPriceZoneBaselineStore) Find(code string) (*PriceZoneBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneBaselineStore) Save(item *PriceZoneBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneBaselineStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneBaselineStore) List() []*PriceZoneBaseline {
	out := []*PriceZoneBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneBaselineStore() PriceZoneBaselineStore {
	return &MemoryPriceZoneBaselineStore{Items: map[string]*PriceZoneBaseline{}, Order: []string{}}
}

// CachedPriceZoneBaselineStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneBaselineStore struct {
	Inner  PriceZoneBaselineStore
	Cache  *cache.TTLCache[*PriceZoneBaseline]
	Hits   int
	Misses int
}

var _ PriceZoneBaselineStore = (*CachedPriceZoneBaselineStore)(nil)

func (c *CachedPriceZoneBaselineStore) Find(code string) (*PriceZoneBaseline, bool) {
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

func (c *CachedPriceZoneBaselineStore) Save(item *PriceZoneBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneBaselineStore) List() []*PriceZoneBaseline {
	return c.Inner.List()
}

func NewCachedPriceZoneBaselineStore(inner PriceZoneBaselineStore, ttl int, clockValue clock.Clock) PriceZoneBaselineStore {
	return &CachedPriceZoneBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneBaseline](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneBaselineQuery selects price zone baselines. Empty fields match all.
type PriceZoneBaselineQuery struct {
	Category     string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (p *PriceZoneBaselineQuery) Matches(item *PriceZoneBaseline) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.UnitPrice < p.MinUnitPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneBaselineQuery) Apply(items []*PriceZoneBaseline) []*PriceZoneBaseline {
	matched := collections.Filter(items, func(candidate *PriceZoneBaseline) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneBaselines(store PriceZoneBaselineStore, query *PriceZoneBaselineQuery) []*PriceZoneBaseline {
	return query.Apply(store.List())
}

// PriceZoneBaselineView how screens and exports show a price zone baseline.
type PriceZoneBaselineView struct {
	Code            string
	Label           string
	SKU             string
	VendorID        string
	CapacityText    string
	QuantityText    string
	DurationMinutes string
	UnitPrice       string
	Category        string
	LocaleText      string
	StatusLabel     string
}

func ToPriceZoneBaselineView(item *PriceZoneBaseline) *PriceZoneBaselineView {
	return &PriceZoneBaselineView{
		Code:            item.Code,
		Label:           text.Truncate(item.Label, 120),
		SKU:             item.SKU,
		VendorID:        text.Truncate(item.VendorID, 120),
		CapacityText:    strconv.Itoa(item.Capacity),
		QuantityText:    strconv.Itoa(item.Quantity),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		UnitPrice:       strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Category:        item.Category,
		LocaleText:      item.Locale,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneBaselineViews(items []*PriceZoneBaseline) []*PriceZoneBaselineView {
	views := []*PriceZoneBaselineView{}
	for _, item := range items {
		views = append(views, ToPriceZoneBaselineView(item))
	}
	return views
}

func SumPriceZoneBaselineView(view *PriceZoneBaselineView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedQuantity) + float64(parsedDurationMinutes), nil
}

// PriceZoneBaselineCoordinator moves price zone baselines through their life cycle and keeps a journal of
// what it did.
type PriceZoneBaselineCoordinator struct {
	Store     PriceZoneBaselineStore
	Validator *PriceZoneBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PriceZoneBaselineCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneBaselineCoordinator) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone baseline %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneBaselineStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PriceZoneBaselineCoordinator) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone baseline %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneBaselineStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PriceZoneBaselineCoordinator) Sweep(cutoff int) int {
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

func NewPriceZoneBaselineCoordinator(store PriceZoneBaselineStore, clockValue clock.Clock) *PriceZoneBaselineCoordinator {
	return &PriceZoneBaselineCoordinator{
		Store:     store,
		Validator: DefaultPriceZoneBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PriceZoneBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbePriceZoneBaseline runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneBaseline() int {
	policy := retry.DefaultPolicy("price-zone-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
