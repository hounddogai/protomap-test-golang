package template

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryTransferExceptionStatus where a primary transfer exception is in its life cycle.
type PrimaryTransferExceptionStatus string

const (
	PrimaryTransferExceptionStatusIdle     PrimaryTransferExceptionStatus = "idle"
	PrimaryTransferExceptionStatusWarming  PrimaryTransferExceptionStatus = "warming"
	PrimaryTransferExceptionStatusReady    PrimaryTransferExceptionStatus = "ready"
	PrimaryTransferExceptionStatusDraining PrimaryTransferExceptionStatus = "draining"
	PrimaryTransferExceptionStatusStopped  PrimaryTransferExceptionStatus = "stopped"
)

// PrimaryTransferException is a primary transfer exception. Its code is unique within a tenant.
type PrimaryTransferException struct {
	Code        string
	Name        string
	ListPrice   float64
	Title       string
	Weight      float64
	Description string
	Region      string
	StartsAt    int
	PromoCode   string
	Status      PrimaryTransferExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryTransferException) IsTerminal() bool {
	switch p.Status {
	case PrimaryTransferExceptionStatusStopped:
		return true
	}
	return false
}

func (p *PrimaryTransferException) CanMoveTo(next PrimaryTransferExceptionStatus) bool {
	switch p.Status {
	case PrimaryTransferExceptionStatusIdle:
		return next == PrimaryTransferExceptionStatusWarming || next == PrimaryTransferExceptionStatusStopped
	case PrimaryTransferExceptionStatusWarming:
		switch next {
		case PrimaryTransferExceptionStatusDraining:
			return true
		}
		return false
	case PrimaryTransferExceptionStatusReady:
		return next == PrimaryTransferExceptionStatusDraining || next == PrimaryTransferExceptionStatusStopped
	case PrimaryTransferExceptionStatusDraining:
		switch next {
		case PrimaryTransferExceptionStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryTransferException) MoveTo(next PrimaryTransferExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary transfer exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryTransferException) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PrimaryTransferException) AdjustedExposure() float64 {
	return math.Round(p.Weight*float64(p.StartsAt)*100) / 100
}

func (p *PrimaryTransferException) Copy() *PrimaryTransferException {
	return &PrimaryTransferException{
		Code:        p.Code,
		Name:        p.Name,
		ListPrice:   p.ListPrice,
		Title:       p.Title,
		Weight:      p.Weight,
		Description: p.Description,
		Region:      p.Region,
		StartsAt:    p.StartsAt,
		PromoCode:   p.PromoCode,
		Status:      p.Status,
	}
}

func (p *PrimaryTransferException) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPrimaryTransferException starts a primary transfer exception in status idle.
func NewPrimaryTransferException(code string, name string) *PrimaryTransferException {
	return &PrimaryTransferException{
		Code:        code,
		Name:        name,
		ListPrice:   0.0,
		Title:       "",
		Weight:      0.0,
		Description: "",
		Region:      "",
		StartsAt:    0,
		PromoCode:   "",
		Status:      PrimaryTransferExceptionStatusIdle,
	}
}

// PrimaryTransferExceptionRule is a rule a primary transfer exception must pass. Check returns its problems,
// or none.
type PrimaryTransferExceptionRule interface {
	Check(item *PrimaryTransferException) []string
}

type PrimaryTransferExceptionDescriptionLengthRule struct {
	MaxLength int
}

var _ PrimaryTransferExceptionRule = (*PrimaryTransferExceptionDescriptionLengthRule)(nil)

func (p *PrimaryTransferExceptionDescriptionLengthRule) Check(item *PrimaryTransferException) []string {
	size := len(item.Description)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryTransferExceptionRequiredNameRule struct {
	Message string
}

var _ PrimaryTransferExceptionRule = (*PrimaryTransferExceptionRequiredNameRule)(nil)

func (p *PrimaryTransferExceptionRequiredNameRule) Check(item *PrimaryTransferException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryTransferExceptionWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryTransferExceptionRule = (*PrimaryTransferExceptionWeightRangeRule)(nil)

func (p *PrimaryTransferExceptionWeightRangeRule) Check(item *PrimaryTransferException) []string {
	value := item.Weight
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryTransferExceptionRequiredDescriptionRule struct {
	Message string
}

var _ PrimaryTransferExceptionRule = (*PrimaryTransferExceptionRequiredDescriptionRule)(nil)

func (p *PrimaryTransferExceptionRequiredDescriptionRule) Check(item *PrimaryTransferException) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryTransferExceptionStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PrimaryTransferExceptionRule = (*PrimaryTransferExceptionStartsAtRangeRule)(nil)

func (p *PrimaryTransferExceptionStartsAtRangeRule) Check(item *PrimaryTransferException) []string {
	value := item.StartsAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, p.Max))
	}
	return problems
}

// PrimaryTransferExceptionValidator runs every rule of a primary transfer exception.
type PrimaryTransferExceptionValidator struct {
	Rules []PrimaryTransferExceptionRule
}

func (p *PrimaryTransferExceptionValidator) Validate(item *PrimaryTransferException) []string {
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

func (p *PrimaryTransferExceptionValidator) RequireValid(item *PrimaryTransferException) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryTransferExceptionValidator) ValidateAll(items []*PrimaryTransferException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryTransferExceptionValidator() *PrimaryTransferExceptionValidator {
	return &PrimaryTransferExceptionValidator{
		Rules: []PrimaryTransferExceptionRule{
			&PrimaryTransferExceptionDescriptionLengthRule{MaxLength: 32},
			&PrimaryTransferExceptionRequiredNameRule{Message: "primary transfer exception needs an entry"},
			&PrimaryTransferExceptionWeightRangeRule{Min: 2.5, Max: 3768.0},
			&PrimaryTransferExceptionRequiredDescriptionRule{
				Message: "primary transfer exception needs a value",
			},
			&PrimaryTransferExceptionStartsAtRangeRule{Min: 32, Max: 255},
		},
	}
}

// PrimaryTransferExceptionStore keeps primary transfer exceptions by code.
type PrimaryTransferExceptionStore interface {
	Find(code string) (*PrimaryTransferException, bool)
	Save(item *PrimaryTransferException)
	Remove(code string) bool
	List() []*PrimaryTransferException
}

// MemoryPrimaryTransferExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryTransferExceptionStore struct {
	Items map[string]*PrimaryTransferException
	Order []string
}

var _ PrimaryTransferExceptionStore = (*MemoryPrimaryTransferExceptionStore)(nil)

func (m *MemoryPrimaryTransferExceptionStore) Find(code string) (*PrimaryTransferException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryTransferExceptionStore) Save(item *PrimaryTransferException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryTransferExceptionStore) Remove(code string) bool {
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

func (m *MemoryPrimaryTransferExceptionStore) List() []*PrimaryTransferException {
	out := []*PrimaryTransferException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryTransferExceptionStore() PrimaryTransferExceptionStore {
	return &MemoryPrimaryTransferExceptionStore{
		Items: map[string]*PrimaryTransferException{},
		Order: []string{},
	}
}

// CachedPrimaryTransferExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryTransferExceptionStore struct {
	Inner  PrimaryTransferExceptionStore
	Cache  *cache.TTLCache[*PrimaryTransferException]
	Hits   int
	Misses int
}

var _ PrimaryTransferExceptionStore = (*CachedPrimaryTransferExceptionStore)(nil)

func (c *CachedPrimaryTransferExceptionStore) Find(code string) (*PrimaryTransferException, bool) {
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

func (c *CachedPrimaryTransferExceptionStore) Save(item *PrimaryTransferException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryTransferExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryTransferExceptionStore) List() []*PrimaryTransferException {
	return c.Inner.List()
}

func NewCachedPrimaryTransferExceptionStore(inner PrimaryTransferExceptionStore, ttl int, clockValue clock.Clock) PrimaryTransferExceptionStore {
	return &CachedPrimaryTransferExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryTransferException](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryTransferExceptionQuery selects primary transfer exceptions. Empty fields match all.
type PrimaryTransferExceptionQuery struct {
	Region    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (p *PrimaryTransferExceptionQuery) Matches(item *PrimaryTransferException) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Weight < p.MinWeight {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryTransferExceptionQuery) Apply(items []*PrimaryTransferException) []*PrimaryTransferException {
	matched := collections.Filter(items, func(candidate *PrimaryTransferException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryTransferExceptions(store PrimaryTransferExceptionStore, query *PrimaryTransferExceptionQuery) []*PrimaryTransferException {
	return query.Apply(store.List())
}

// PrimaryTransferExceptionDesk moves primary transfer exceptions through their life cycle and keeps a journal
// of what it did.
type PrimaryTransferExceptionDesk struct {
	Store     PrimaryTransferExceptionStore
	Validator *PrimaryTransferExceptionValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PrimaryTransferExceptionDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryTransferExceptionDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary transfer exception %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryTransferExceptionStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PrimaryTransferExceptionDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary transfer exception %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryTransferExceptionStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PrimaryTransferExceptionDesk) Sweep(cutoff int) int {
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

func NewPrimaryTransferExceptionDesk(store PrimaryTransferExceptionStore, clockValue clock.Clock) *PrimaryTransferExceptionDesk {
	return &PrimaryTransferExceptionDesk{
		Store:     store,
		Validator: DefaultPrimaryTransferExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergePrimaryTransferExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryTransferExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
