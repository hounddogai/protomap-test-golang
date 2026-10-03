package mapping

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultCompetitorQuoteTierStatus where a default competitor quote tier is in its life cycle.
type DefaultCompetitorQuoteTierStatus string

const (
	DefaultCompetitorQuoteTierStatusIdle     DefaultCompetitorQuoteTierStatus = "idle"
	DefaultCompetitorQuoteTierStatusWarming  DefaultCompetitorQuoteTierStatus = "warming"
	DefaultCompetitorQuoteTierStatusReady    DefaultCompetitorQuoteTierStatus = "ready"
	DefaultCompetitorQuoteTierStatusDraining DefaultCompetitorQuoteTierStatus = "draining"
	DefaultCompetitorQuoteTierStatusStopped  DefaultCompetitorQuoteTierStatus = "stopped"
)

// DefaultCompetitorQuoteTier is a default competitor quote tier. Its code is unique within a tenant.
type DefaultCompetitorQuoteTier struct {
	Code      string
	Name      string
	Label     string
	PackSize  int
	Attempts  int
	ListPrice float64
	Status    DefaultCompetitorQuoteTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCompetitorQuoteTier) IsTerminal() bool {
	switch d.Status {
	case DefaultCompetitorQuoteTierStatusStopped:
		return true
	}
	return false
}

func (d *DefaultCompetitorQuoteTier) CanMoveTo(next DefaultCompetitorQuoteTierStatus) bool {
	switch d.Status {
	case DefaultCompetitorQuoteTierStatusIdle:
		return next == DefaultCompetitorQuoteTierStatusWarming || next == DefaultCompetitorQuoteTierStatusStopped
	case DefaultCompetitorQuoteTierStatusWarming:
		switch next {
		case DefaultCompetitorQuoteTierStatusReady, DefaultCompetitorQuoteTierStatusDraining:
			return true
		}
		return false
	case DefaultCompetitorQuoteTierStatusReady:
		switch next {
		case DefaultCompetitorQuoteTierStatusDraining, DefaultCompetitorQuoteTierStatusStopped:
			return true
		}
		return false
	case DefaultCompetitorQuoteTierStatusDraining:
		switch next {
		case DefaultCompetitorQuoteTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultCompetitorQuoteTier) MoveTo(next DefaultCompetitorQuoteTierStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default competitor quote tier %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultCompetitorQuoteTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default competitor quote tier", d.Code)
}

func (d *DefaultCompetitorQuoteTier) EffectiveExposure() float64 {
	return math.Round((float64(d.Attempts)-d.ListPrice)*100) / 100
}

func (d *DefaultCompetitorQuoteTier) Copy() *DefaultCompetitorQuoteTier {
	return &DefaultCompetitorQuoteTier{
		Code:      d.Code,
		Name:      d.Name,
		Label:     d.Label,
		PackSize:  d.PackSize,
		Attempts:  d.Attempts,
		ListPrice: d.ListPrice,
		Status:    d.Status,
	}
}

func (d *DefaultCompetitorQuoteTier) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultCompetitorQuoteTier starts a default competitor quote tier in status idle.
func NewDefaultCompetitorQuoteTier(code string, name string) *DefaultCompetitorQuoteTier {
	return &DefaultCompetitorQuoteTier{
		Code:      code,
		Name:      name,
		Label:     "",
		PackSize:  0,
		Attempts:  0,
		ListPrice: 0.0,
		Status:    DefaultCompetitorQuoteTierStatusIdle,
	}
}

// DefaultCompetitorQuoteTierRule is a rule a default competitor quote tier must pass. Check returns its
// problems, or none.
type DefaultCompetitorQuoteTierRule interface {
	Check(item *DefaultCompetitorQuoteTier) []string
}

type DefaultCompetitorQuoteTierNameLengthRule struct {
	MaxLength int
}

var _ DefaultCompetitorQuoteTierRule = (*DefaultCompetitorQuoteTierNameLengthRule)(nil)

func (d *DefaultCompetitorQuoteTierNameLengthRule) Check(item *DefaultCompetitorQuoteTier) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCompetitorQuoteTierCodePrefixRule struct {
	Prefix string
}

var _ DefaultCompetitorQuoteTierRule = (*DefaultCompetitorQuoteTierCodePrefixRule)(nil)

func (d *DefaultCompetitorQuoteTierCodePrefixRule) Check(item *DefaultCompetitorQuoteTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultCompetitorQuoteTierPackSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultCompetitorQuoteTierRule = (*DefaultCompetitorQuoteTierPackSizeRangeRule)(nil)

func (d *DefaultCompetitorQuoteTierPackSizeRangeRule) Check(item *DefaultCompetitorQuoteTier) []string {
	value := item.PackSize
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultCompetitorQuoteTierRequiredLabelRule struct {
	Message string
}

var _ DefaultCompetitorQuoteTierRule = (*DefaultCompetitorQuoteTierRequiredLabelRule)(nil)

func (d *DefaultCompetitorQuoteTierRequiredLabelRule) Check(item *DefaultCompetitorQuoteTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCompetitorQuoteTierAttemptsRangeRule struct {
	Min int
	Max int
}

var _ DefaultCompetitorQuoteTierRule = (*DefaultCompetitorQuoteTierAttemptsRangeRule)(nil)

func (d *DefaultCompetitorQuoteTierAttemptsRangeRule) Check(item *DefaultCompetitorQuoteTier) []string {
	value := item.Attempts
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DefaultCompetitorQuoteTierValidator runs every rule of a default competitor quote tier.
type DefaultCompetitorQuoteTierValidator struct {
	Rules []DefaultCompetitorQuoteTierRule
}

func (d *DefaultCompetitorQuoteTierValidator) Validate(item *DefaultCompetitorQuoteTier) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultCompetitorQuoteTierValidator) RequireValid(item *DefaultCompetitorQuoteTier) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCompetitorQuoteTierValidator) ValidateAll(items []*DefaultCompetitorQuoteTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCompetitorQuoteTierValidator() *DefaultCompetitorQuoteTierValidator {
	return &DefaultCompetitorQuoteTierValidator{
		Rules: []DefaultCompetitorQuoteTierRule{
			&DefaultCompetitorQuoteTierNameLengthRule{MaxLength: 32},
			&DefaultCompetitorQuoteTierCodePrefixRule{Prefix: "ACM"},
			&DefaultCompetitorQuoteTierPackSizeRangeRule{Min: 32, Max: 32},
			&DefaultCompetitorQuoteTierRequiredLabelRule{
				Message: "default competitor quote tier needs this field",
			},
			&DefaultCompetitorQuoteTierAttemptsRangeRule{Min: 32, Max: 32},
		},
	}
}

// DefaultCompetitorQuoteTierStore keeps default competitor quote tiers by code.
type DefaultCompetitorQuoteTierStore interface {
	Find(code string) (*DefaultCompetitorQuoteTier, bool)
	Save(item *DefaultCompetitorQuoteTier)
	Remove(code string) bool
	List() []*DefaultCompetitorQuoteTier
}

// MemoryDefaultCompetitorQuoteTierStore keeps records in memory, in the order they were first saved.
type MemoryDefaultCompetitorQuoteTierStore struct {
	Items map[string]*DefaultCompetitorQuoteTier
	Order []string
}

var _ DefaultCompetitorQuoteTierStore = (*MemoryDefaultCompetitorQuoteTierStore)(nil)

func (m *MemoryDefaultCompetitorQuoteTierStore) Find(code string) (*DefaultCompetitorQuoteTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultCompetitorQuoteTierStore) Save(item *DefaultCompetitorQuoteTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultCompetitorQuoteTierStore) Remove(code string) bool {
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

func (m *MemoryDefaultCompetitorQuoteTierStore) List() []*DefaultCompetitorQuoteTier {
	out := []*DefaultCompetitorQuoteTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultCompetitorQuoteTierStore() DefaultCompetitorQuoteTierStore {
	return &MemoryDefaultCompetitorQuoteTierStore{
		Items: map[string]*DefaultCompetitorQuoteTier{},
		Order: []string{},
	}
}

// CachedDefaultCompetitorQuoteTierStore serves reads from a short-lived cache in front of another store.
type CachedDefaultCompetitorQuoteTierStore struct {
	Inner  DefaultCompetitorQuoteTierStore
	Cache  *cache.TTLCache[*DefaultCompetitorQuoteTier]
	Hits   int
	Misses int
}

var _ DefaultCompetitorQuoteTierStore = (*CachedDefaultCompetitorQuoteTierStore)(nil)

func (c *CachedDefaultCompetitorQuoteTierStore) Find(code string) (*DefaultCompetitorQuoteTier, bool) {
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

func (c *CachedDefaultCompetitorQuoteTierStore) Save(item *DefaultCompetitorQuoteTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultCompetitorQuoteTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultCompetitorQuoteTierStore) List() []*DefaultCompetitorQuoteTier {
	return c.Inner.List()
}

func NewCachedDefaultCompetitorQuoteTierStore(inner DefaultCompetitorQuoteTierStore, ttl int, clockValue clock.Clock) DefaultCompetitorQuoteTierStore {
	return &CachedDefaultCompetitorQuoteTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultCompetitorQuoteTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultCompetitorQuoteTierQuery selects default competitor quote tiers. Empty fields match all.
type DefaultCompetitorQuoteTierQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (d *DefaultCompetitorQuoteTierQuery) Matches(item *DefaultCompetitorQuoteTier) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.Attempts < d.MinAttempts {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultCompetitorQuoteTierQuery) Apply(items []*DefaultCompetitorQuoteTier) []*DefaultCompetitorQuoteTier {
	matched := collections.Filter(items, func(candidate *DefaultCompetitorQuoteTier) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultCompetitorQuoteTiers(store DefaultCompetitorQuoteTierStore, query *DefaultCompetitorQuoteTierQuery) []*DefaultCompetitorQuoteTier {
	return query.Apply(store.List())
}

// DefaultCompetitorQuoteTierWorkflow moves default competitor quote tiers through their life cycle and keeps
// a journal of what it did.
type DefaultCompetitorQuoteTierWorkflow struct {
	Store     DefaultCompetitorQuoteTierStore
	Validator *DefaultCompetitorQuoteTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultCompetitorQuoteTierWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultCompetitorQuoteTierWorkflow) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default competitor quote tier %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultCompetitorQuoteTierStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DefaultCompetitorQuoteTierWorkflow) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default competitor quote tier %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultCompetitorQuoteTierStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DefaultCompetitorQuoteTierWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultCompetitorQuoteTierWorkflow(store DefaultCompetitorQuoteTierStore, clockValue clock.Clock) *DefaultCompetitorQuoteTierWorkflow {
	return &DefaultCompetitorQuoteTierWorkflow{
		Store:     store,
		Validator: DefaultDefaultCompetitorQuoteTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyDefaultCompetitorQuoteTier names the band a default competitor quote tier score falls in.
func ClassifyDefaultCompetitorQuoteTier(score float64) string {
	if score < 7.8 {
		return "high"
	}
	if score < 26.6 {
		return "critical"
	}
	if score < 68.7 {
		return "low"
	}
	if score < 75.2 {
		return "ok"
	}
	return "watch"
}

func DefaultCompetitorQuoteTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// NormalizeDefaultCompetitorQuoteTierCode puts a default competitor quote tier code in its canonical DCQT-
// form.
func NormalizeDefaultCompetitorQuoteTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DCQT-") {
		return clean
	}
	return fmt.Sprintf("DCQT-%v", strings.ReplaceAll(clean, " ", "-"))
}
