// Package proposal holds the pickup slot proposal records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package proposal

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

// PickupSlotProposalStatus where a pickup slot proposal is in its life cycle.
type PickupSlotProposalStatus string

const (
	PickupSlotProposalStatusIdle     PickupSlotProposalStatus = "idle"
	PickupSlotProposalStatusWarming  PickupSlotProposalStatus = "warming"
	PickupSlotProposalStatusReady    PickupSlotProposalStatus = "ready"
	PickupSlotProposalStatusDraining PickupSlotProposalStatus = "draining"
	PickupSlotProposalStatusStopped  PickupSlotProposalStatus = "stopped"
)

// PickupSlotProposal is one pickup slot proposal, with what the planners need to act on it.
type PickupSlotProposal struct {
	Code        string
	Name        string
	VendorID    string
	Description string
	Approved    bool
	ListPrice   float64
	Quantity    int
	Attributes  map[string]string
	CreatedAt   int
	WindowDays  int
	Status      PickupSlotProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotProposal) IsTerminal() bool {
	switch p.Status {
	case PickupSlotProposalStatusStopped:
		return true
	}
	return false
}

func (p *PickupSlotProposal) CanMoveTo(next PickupSlotProposalStatus) bool {
	switch p.Status {
	case PickupSlotProposalStatusIdle:
		return next == PickupSlotProposalStatusDraining || next == PickupSlotProposalStatusStopped
	case PickupSlotProposalStatusWarming:
		switch next {
		case PickupSlotProposalStatusReady, PickupSlotProposalStatusStopped:
			return true
		}
		return false
	case PickupSlotProposalStatusReady:
		switch next {
		case PickupSlotProposalStatusStopped:
			return true
		}
		return false
	case PickupSlotProposalStatusDraining:
		return next == PickupSlotProposalStatusStopped
	}
	return false
}

func (p *PickupSlotProposal) MoveTo(next PickupSlotProposalStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot proposal %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotProposal) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PickupSlotProposal) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PickupSlotProposal) AdjustedVolume() float64 {
	return math.Round(float64(p.Quantity)*float64(p.CreatedAt)*100) / 100
}

func (p *PickupSlotProposal) Copy() *PickupSlotProposal {
	return &PickupSlotProposal{
		Code:        p.Code,
		Name:        p.Name,
		VendorID:    p.VendorID,
		Description: p.Description,
		Approved:    p.Approved,
		ListPrice:   p.ListPrice,
		Quantity:    p.Quantity,
		Attributes:  p.Attributes,
		CreatedAt:   p.CreatedAt,
		WindowDays:  p.WindowDays,
		Status:      p.Status,
	}
}

func (p *PickupSlotProposal) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotProposal starts a pickup slot proposal in status idle.
func NewPickupSlotProposal(code string, name string) *PickupSlotProposal {
	return &PickupSlotProposal{
		Code:        code,
		Name:        name,
		VendorID:    "",
		Description: "",
		Approved:    false,
		ListPrice:   0.0,
		Quantity:    0,
		Attributes:  map[string]string{},
		CreatedAt:   0,
		WindowDays:  0,
		Status:      PickupSlotProposalStatusIdle,
	}
}

// PickupSlotProposalRule is a rule a pickup slot proposal must pass. Check returns its problems, or none.
type PickupSlotProposalRule interface {
	Check(item *PickupSlotProposal) []string
}

type PickupSlotProposalRequiredVendorIDRule struct {
	Message string
}

var _ PickupSlotProposalRule = (*PickupSlotProposalRequiredVendorIDRule)(nil)

func (p *PickupSlotProposalRequiredVendorIDRule) Check(item *PickupSlotProposal) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotProposalVendorIDLengthRule struct {
	MaxLength int
}

var _ PickupSlotProposalRule = (*PickupSlotProposalVendorIDLengthRule)(nil)

func (p *PickupSlotProposalVendorIDLengthRule) Check(item *PickupSlotProposal) []string {
	size := len(item.VendorID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotProposalCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotProposalRule = (*PickupSlotProposalCreatedAtRangeRule)(nil)

func (p *PickupSlotProposalCreatedAtRangeRule) Check(item *PickupSlotProposal) []string {
	value := item.CreatedAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotProposalRequiredNameRule struct {
	Message string
}

var _ PickupSlotProposalRule = (*PickupSlotProposalRequiredNameRule)(nil)

func (p *PickupSlotProposalRequiredNameRule) Check(item *PickupSlotProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PickupSlotProposalValidator runs every rule of a pickup slot proposal.
type PickupSlotProposalValidator struct {
	Rules []PickupSlotProposalRule
}

func (p *PickupSlotProposalValidator) Validate(item *PickupSlotProposal) []string {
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

func (p *PickupSlotProposalValidator) RequireValid(item *PickupSlotProposal) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotProposalValidator) ValidateAll(items []*PickupSlotProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotProposalValidator() *PickupSlotProposalValidator {
	return &PickupSlotProposalValidator{
		Rules: []PickupSlotProposalRule{
			&PickupSlotProposalRequiredVendorIDRule{Message: "pickup slot proposal needs a value"},
			&PickupSlotProposalVendorIDLengthRule{MaxLength: 86400},
			&PickupSlotProposalCreatedAtRangeRule{Min: 255, Max: 3600},
			&PickupSlotProposalRequiredNameRule{Message: "pickup slot proposal needs an entry"},
		},
	}
}

// PickupSlotProposalStore keeps pickup slot proposals by code.
type PickupSlotProposalStore interface {
	Find(code string) (*PickupSlotProposal, bool)
	Save(item *PickupSlotProposal)
	Remove(code string) bool
	List() []*PickupSlotProposal
}

// MemoryPickupSlotProposalStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotProposalStore struct {
	Items map[string]*PickupSlotProposal
	Order []string
}

var _ PickupSlotProposalStore = (*MemoryPickupSlotProposalStore)(nil)

func (m *MemoryPickupSlotProposalStore) Find(code string) (*PickupSlotProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotProposalStore) Save(item *PickupSlotProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotProposalStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotProposalStore) List() []*PickupSlotProposal {
	out := []*PickupSlotProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotProposalStore() PickupSlotProposalStore {
	return &MemoryPickupSlotProposalStore{Items: map[string]*PickupSlotProposal{}, Order: []string{}}
}

// CachedPickupSlotProposalStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotProposalStore struct {
	Inner  PickupSlotProposalStore
	Cache  *cache.TTLCache[*PickupSlotProposal]
	Hits   int
	Misses int
}

var _ PickupSlotProposalStore = (*CachedPickupSlotProposalStore)(nil)

func (c *CachedPickupSlotProposalStore) Find(code string) (*PickupSlotProposal, bool) {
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

func (c *CachedPickupSlotProposalStore) Save(item *PickupSlotProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotProposalStore) List() []*PickupSlotProposal {
	return c.Inner.List()
}

func NewCachedPickupSlotProposalStore(inner PickupSlotProposalStore, ttl int, clockValue clock.Clock) PickupSlotProposalStore {
	return &CachedPickupSlotProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotProposalQuery selects pickup slot proposals. Empty fields match all.
type PickupSlotProposalQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (p *PickupSlotProposalQuery) Matches(item *PickupSlotProposal) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.WindowDays < p.MinWindowDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotProposalQuery) Apply(items []*PickupSlotProposal) []*PickupSlotProposal {
	matched := collections.Filter(items, func(candidate *PickupSlotProposal) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotProposals(store PickupSlotProposalStore, query *PickupSlotProposalQuery) []*PickupSlotProposal {
	return query.Apply(store.List())
}

// PickupSlotProposalModifier is one step of the pickup slot proposal calculation.
type PickupSlotProposalModifier interface {
	Describe() string
	Adjust(item *PickupSlotProposal, value float64) float64
}

type MinimumPickupSlotProposalAdjuster struct {
	Minimum float64
}

var _ PickupSlotProposalModifier = (*MinimumPickupSlotProposalAdjuster)(nil)

func (m *MinimumPickupSlotProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotProposalAdjuster) Adjust(item *PickupSlotProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PickupSlotProposalCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotProposalModifier = (*PickupSlotProposalCreatedAtOffsetAdjuster)(nil)

func (p *PickupSlotProposalCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", p.Weight)
}

func (p *PickupSlotProposalCreatedAtOffsetAdjuster) Adjust(item *PickupSlotProposal, value float64) float64 {
	return value + float64(item.CreatedAt)*p.Weight
}

type NamePickupSlotProposalAdjuster struct {
	Factors map[string]float64
}

var _ PickupSlotProposalModifier = (*NamePickupSlotProposalAdjuster)(nil)

func (n *NamePickupSlotProposalAdjuster) Describe() string {
	return "by name"
}

func (n *NamePickupSlotProposalAdjuster) Adjust(item *PickupSlotProposal, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPickupSlotProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotProposalModifier = (*TieredPickupSlotProposalAdjuster)(nil)

func (tpspa *TieredPickupSlotProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpspa.Bounds))
}

func (tpspa *TieredPickupSlotProposalAdjuster) Adjust(item *PickupSlotProposal, value float64) float64 {
	for index := range len(tpspa.Bounds) {
		if value <= tpspa.Bounds[index] && index < len(tpspa.Rates) {
			return value * tpspa.Rates[index]
		}
	}
	return value
}

type CapPickupSlotProposalAdjuster struct {
	Cap float64
}

var _ PickupSlotProposalModifier = (*CapPickupSlotProposalAdjuster)(nil)

func (c *CapPickupSlotProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotProposalAdjuster) Adjust(item *PickupSlotProposal, value float64) float64 {
	return min(value, c.Cap)
}

// PickupSlotProposalEngine runs the pickup slot proposal steps in order and keeps a trace of each.
type PickupSlotProposalEngine struct {
	Steps   []PickupSlotProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotProposalEngine) Compute(item *PickupSlotProposal) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PickupSlotProposalEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotProposalEngine) EvaluateAll(items []*PickupSlotProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPickupSlotProposalEngine() *PickupSlotProposalEngine {
	return &PickupSlotProposalEngine{
		Steps: []PickupSlotProposalModifier{
			&MinimumPickupSlotProposalAdjuster{Minimum: 46.7},
			&PickupSlotProposalCreatedAtOffsetAdjuster{Weight: 1.09},
			&NamePickupSlotProposalAdjuster{Factors: map[string]float64{"west": 0.71, "north": 1.1}},
			&TieredPickupSlotProposalAdjuster{Bounds: []float64{2850.0, 6499.0}, Rates: []float64{0.96, 0.96}},
			&CapPickupSlotProposalAdjuster{Cap: 44578.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 31027.1,
	}
}

// PickupSlotProposalView how screens and exports show a pickup slot proposal.
type PickupSlotProposalView struct {
	Code            string
	Name            string
	VendorIDText    string
	DescriptionText string
	ApprovedText    string
	ListPrice       string
	Quantity        string
	CreatedAtText   string
	WindowDays      string
	StatusLabel     string
}

func ToPickupSlotProposalView(item *PickupSlotProposal) *PickupSlotProposalView {
	return &PickupSlotProposalView{
		Code:            text.Truncate(item.Code, 80),
		Name:            item.Name,
		VendorIDText:    text.Truncate(item.VendorID, 120),
		DescriptionText: item.Description,
		ApprovedText:    fmt.Sprintf("%v", item.Approved),
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Quantity:        strconv.Itoa(item.Quantity),
		CreatedAtText:   strconv.Itoa(item.CreatedAt),
		WindowDays:      strconv.Itoa(item.WindowDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotProposalViews(items []*PickupSlotProposal) []*PickupSlotProposalView {
	views := []*PickupSlotProposalView{}
	for _, item := range items {
		views = append(views, ToPickupSlotProposalView(item))
	}
	return views
}

func SumPickupSlotProposalView(view *PickupSlotProposalView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedListPrice + float64(parsedQuantity) + float64(parsedCreatedAt), nil
}

// PickupSlotProposalDesk moves pickup slot proposals through their life cycle and keeps a journal of what it
// did.
type PickupSlotProposalDesk struct {
	Store     PickupSlotProposalStore
	Validator *PickupSlotProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotProposalEngine
}

func (p *PickupSlotProposalDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotProposalDesk) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot proposal %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotProposalStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PickupSlotProposalDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot proposal %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotProposalStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PickupSlotProposalDesk) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot proposal %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotProposalDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPickupSlotProposalDesk(store PickupSlotProposalStore, clockValue clock.Clock) *PickupSlotProposalDesk {
	return &PickupSlotProposalDesk{
		Store:     store,
		Validator: DefaultPickupSlotProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotProposalEngine(),
	}
}

func PickupSlotProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergePickupSlotProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPickupSlotProposal names the band a pickup slot proposal score falls in.
func ClassifyPickupSlotProposal(score float64) string {
	if score < 43.1 {
		return "minimal"
	}
	if score < 89.5 {
		return "critical"
	}
	return "high"
}
