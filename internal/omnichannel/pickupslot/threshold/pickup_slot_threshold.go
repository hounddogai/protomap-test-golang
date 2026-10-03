// Package threshold holds the pickup slot threshold records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package threshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotThresholdStatus where a pickup slot threshold is in its life cycle.
type PickupSlotThresholdStatus string

const (
	PickupSlotThresholdStatusNew     PickupSlotThresholdStatus = "new"
	PickupSlotThresholdStatusQueued  PickupSlotThresholdStatus = "queued"
	PickupSlotThresholdStatusRunning PickupSlotThresholdStatus = "running"
	PickupSlotThresholdStatusDone    PickupSlotThresholdStatus = "done"
	PickupSlotThresholdStatusFailed  PickupSlotThresholdStatus = "failed"
)

// PickupSlotThreshold is a pickup slot threshold. Its code is unique within a tenant.
type PickupSlotThreshold struct {
	Code     string
	Name     string
	Aisle    string
	Sequence int
	StartsAt int
	Status   PickupSlotThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotThreshold) IsTerminal() bool {
	switch p.Status {
	case PickupSlotThresholdStatusFailed:
		return true
	}
	return false
}

func (p *PickupSlotThreshold) CanMoveTo(next PickupSlotThresholdStatus) bool {
	switch p.Status {
	case PickupSlotThresholdStatusNew:
		switch next {
		case PickupSlotThresholdStatusRunning:
			return true
		}
		return false
	case PickupSlotThresholdStatusQueued:
		switch next {
		case PickupSlotThresholdStatusDone, PickupSlotThresholdStatusFailed:
			return true
		}
		return false
	case PickupSlotThresholdStatusRunning:
		return next == PickupSlotThresholdStatusDone
	case PickupSlotThresholdStatusDone:
		switch next {
		case PickupSlotThresholdStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotThreshold) MoveTo(next PickupSlotThresholdStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot threshold %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PickupSlotThreshold) WeightedValue() float64 {
	return math.Round((float64(p.StartsAt)+float64(p.Sequence))*100) / 100
}

func (p *PickupSlotThreshold) Copy() *PickupSlotThreshold {
	return &PickupSlotThreshold{
		Code:     p.Code,
		Name:     p.Name,
		Aisle:    p.Aisle,
		Sequence: p.Sequence,
		StartsAt: p.StartsAt,
		Status:   p.Status,
	}
}

func (p *PickupSlotThreshold) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotThreshold starts a pickup slot threshold in status new.
func NewPickupSlotThreshold(code string, name string) *PickupSlotThreshold {
	return &PickupSlotThreshold{
		Code:     code,
		Name:     name,
		Aisle:    "",
		Sequence: 0,
		StartsAt: 0,
		Status:   PickupSlotThresholdStatusNew,
	}
}

// PickupSlotThresholdRule is a rule a pickup slot threshold must pass. Check returns its problems, or none.
type PickupSlotThresholdRule interface {
	Check(item *PickupSlotThreshold) []string
}

type PickupSlotThresholdStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotThresholdRule = (*PickupSlotThresholdStartsAtRangeRule)(nil)

func (p *PickupSlotThresholdStartsAtRangeRule) Check(item *PickupSlotThreshold) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotThresholdRequiredAisleRule struct {
	Message string
}

var _ PickupSlotThresholdRule = (*PickupSlotThresholdRequiredAisleRule)(nil)

func (p *PickupSlotThresholdRequiredAisleRule) Check(item *PickupSlotThreshold) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotThresholdCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotThresholdRule = (*PickupSlotThresholdCodeLengthRule)(nil)

func (p *PickupSlotThresholdCodeLengthRule) Check(item *PickupSlotThreshold) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotThresholdSequenceRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotThresholdRule = (*PickupSlotThresholdSequenceRangeRule)(nil)

func (p *PickupSlotThresholdSequenceRangeRule) Check(item *PickupSlotThreshold) []string {
	value := item.Sequence
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotThresholdAisleLengthRule struct {
	MaxLength int
}

var _ PickupSlotThresholdRule = (*PickupSlotThresholdAisleLengthRule)(nil)

func (p *PickupSlotThresholdAisleLengthRule) Check(item *PickupSlotThreshold) []string {
	size := len(item.Aisle)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotThresholdValidator runs every rule of a pickup slot threshold.
type PickupSlotThresholdValidator struct {
	Rules []PickupSlotThresholdRule
}

func (p *PickupSlotThresholdValidator) Validate(item *PickupSlotThreshold) []string {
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

func (p *PickupSlotThresholdValidator) RequireValid(item *PickupSlotThreshold) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotThresholdValidator) ValidateAll(items []*PickupSlotThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotThresholdValidator() *PickupSlotThresholdValidator {
	return &PickupSlotThresholdValidator{
		Rules: []PickupSlotThresholdRule{
			&PickupSlotThresholdStartsAtRangeRule{Min: 16, Max: 3600},
			&PickupSlotThresholdRequiredAisleRule{Message: "pickup slot threshold needs a value"},
			&PickupSlotThresholdCodeLengthRule{MaxLength: 80},
			&PickupSlotThresholdSequenceRangeRule{Min: 255, Max: 3600},
			&PickupSlotThresholdAisleLengthRule{MaxLength: 255},
		},
	}
}

// PickupSlotThresholdStore keeps pickup slot thresholds by code.
type PickupSlotThresholdStore interface {
	Find(code string) (*PickupSlotThreshold, bool)
	Save(item *PickupSlotThreshold)
	Remove(code string) bool
	List() []*PickupSlotThreshold
}

// MemoryPickupSlotThresholdStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotThresholdStore struct {
	Items map[string]*PickupSlotThreshold
	Order []string
}

var _ PickupSlotThresholdStore = (*MemoryPickupSlotThresholdStore)(nil)

func (m *MemoryPickupSlotThresholdStore) Find(code string) (*PickupSlotThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotThresholdStore) Save(item *PickupSlotThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotThresholdStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotThresholdStore) List() []*PickupSlotThreshold {
	out := []*PickupSlotThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotThresholdStore() PickupSlotThresholdStore {
	return &MemoryPickupSlotThresholdStore{Items: map[string]*PickupSlotThreshold{}, Order: []string{}}
}

// CachedPickupSlotThresholdStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotThresholdStore struct {
	Inner  PickupSlotThresholdStore
	Cache  *cache.TTLCache[*PickupSlotThreshold]
	Hits   int
	Misses int
}

var _ PickupSlotThresholdStore = (*CachedPickupSlotThresholdStore)(nil)

func (c *CachedPickupSlotThresholdStore) Find(code string) (*PickupSlotThreshold, bool) {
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

func (c *CachedPickupSlotThresholdStore) Save(item *PickupSlotThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotThresholdStore) List() []*PickupSlotThreshold {
	return c.Inner.List()
}

func NewCachedPickupSlotThresholdStore(inner PickupSlotThresholdStore, ttl int, clockValue clock.Clock) PickupSlotThresholdStore {
	return &CachedPickupSlotThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotThreshold](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotThresholdQuery selects pickup slot thresholds. Empty fields match all.
type PickupSlotThresholdQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PickupSlotThresholdQuery) Matches(item *PickupSlotThreshold) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.StartsAt < p.MinStartsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotThresholdQuery) Apply(items []*PickupSlotThreshold) []*PickupSlotThreshold {
	matched := collections.Filter(items, func(candidate *PickupSlotThreshold) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotThresholds(store PickupSlotThresholdStore, query *PickupSlotThresholdQuery) []*PickupSlotThreshold {
	return query.Apply(store.List())
}

// PickupSlotThresholdView how screens and exports show a pickup slot threshold.
type PickupSlotThresholdView struct {
	Code        string
	Name        string
	AisleText   string
	Sequence    string
	StartsAt    string
	StatusLabel string
}

func ToPickupSlotThresholdView(item *PickupSlotThreshold) *PickupSlotThresholdView {
	return &PickupSlotThresholdView{
		Code:        item.Code,
		Name:        item.Name,
		AisleText:   item.Aisle,
		Sequence:    strconv.Itoa(item.Sequence),
		StartsAt:    strconv.Itoa(item.StartsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotThresholdViews(items []*PickupSlotThreshold) []*PickupSlotThresholdView {
	views := []*PickupSlotThresholdView{}
	for _, item := range items {
		views = append(views, ToPickupSlotThresholdView(item))
	}
	return views
}

func SumPickupSlotThresholdView(view *PickupSlotThresholdView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedSequence) + float64(parsedStartsAt), nil
}

// PickupSlotThresholdWorkflow moves pickup slot thresholds through their life cycle and keeps a journal of
// what it did.
type PickupSlotThresholdWorkflow struct {
	Store     PickupSlotThresholdStore
	Validator *PickupSlotThresholdValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotThresholdWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotThresholdWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot threshold %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotThresholdStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PickupSlotThresholdWorkflow) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot threshold %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotThresholdStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PickupSlotThresholdWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewPickupSlotThresholdWorkflow(store PickupSlotThresholdStore, clockValue clock.Clock) *PickupSlotThresholdWorkflow {
	return &PickupSlotThresholdWorkflow{
		Store:     store,
		Validator: DefaultPickupSlotThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PickupSlotThresholdBudgetFit counts how many amounts fit in a budget of 88677.0, in order.
func PickupSlotThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88677.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePickupSlotThresholdCode puts a pickup slot threshold code in its canonical PST- form.
func NormalizePickupSlotThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PST-") {
		return clean
	}
	return fmt.Sprintf("PST-%v", strings.ReplaceAll(clean, " ", "-"))
}
