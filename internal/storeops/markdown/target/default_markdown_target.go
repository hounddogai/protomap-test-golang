// Package target holds the default markdown target records of storeops's markdown work, and the rules,
// stores, and calculations around them.
package target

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

// DefaultMarkdownTargetStatus where a default markdown target is in its life cycle.
type DefaultMarkdownTargetStatus string

const (
	DefaultMarkdownTargetStatusIdle     DefaultMarkdownTargetStatus = "idle"
	DefaultMarkdownTargetStatusWarming  DefaultMarkdownTargetStatus = "warming"
	DefaultMarkdownTargetStatusReady    DefaultMarkdownTargetStatus = "ready"
	DefaultMarkdownTargetStatusDraining DefaultMarkdownTargetStatus = "draining"
	DefaultMarkdownTargetStatusStopped  DefaultMarkdownTargetStatus = "stopped"
)

// DefaultMarkdownTarget is the record of a default markdown target and its current status.
type DefaultMarkdownTarget struct {
	Code     string
	Label    string
	Version  int
	Source   string
	Discount float64
	Status   DefaultMarkdownTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultMarkdownTarget) IsTerminal() bool {
	switch d.Status {
	case DefaultMarkdownTargetStatusStopped:
		return true
	}
	return false
}

func (d *DefaultMarkdownTarget) CanMoveTo(next DefaultMarkdownTargetStatus) bool {
	switch d.Status {
	case DefaultMarkdownTargetStatusIdle:
		switch next {
		case DefaultMarkdownTargetStatusReady, DefaultMarkdownTargetStatusStopped:
			return true
		}
		return false
	case DefaultMarkdownTargetStatusWarming:
		return next == DefaultMarkdownTargetStatusDraining
	case DefaultMarkdownTargetStatusReady:
		switch next {
		case DefaultMarkdownTargetStatusDraining:
			return true
		}
		return false
	case DefaultMarkdownTargetStatusDraining:
		switch next {
		case DefaultMarkdownTargetStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultMarkdownTarget) MoveTo(next DefaultMarkdownTargetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default markdown target %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DefaultMarkdownTarget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DefaultMarkdownTarget) EffectiveVolume() float64 {
	return math.Round((float64(d.Version)+d.Discount)*100) / 100
}

func (d *DefaultMarkdownTarget) Copy() *DefaultMarkdownTarget {
	return &DefaultMarkdownTarget{
		Code:     d.Code,
		Label:    d.Label,
		Version:  d.Version,
		Source:   d.Source,
		Discount: d.Discount,
		Status:   d.Status,
	}
}

func (d *DefaultMarkdownTarget) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDefaultMarkdownTarget starts a default markdown target in status idle.
func NewDefaultMarkdownTarget(code string, label string) *DefaultMarkdownTarget {
	return &DefaultMarkdownTarget{
		Code:     code,
		Label:    label,
		Version:  0,
		Source:   "",
		Discount: 0.0,
		Status:   DefaultMarkdownTargetStatusIdle,
	}
}

// DefaultMarkdownTargetRule is a rule a default markdown target must pass. Check returns its problems, or
// none.
type DefaultMarkdownTargetRule interface {
	Check(item *DefaultMarkdownTarget) []string
}

type DefaultMarkdownTargetRequiredCodeRule struct {
	Message string
}

var _ DefaultMarkdownTargetRule = (*DefaultMarkdownTargetRequiredCodeRule)(nil)

func (d *DefaultMarkdownTargetRequiredCodeRule) Check(item *DefaultMarkdownTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultMarkdownTargetCodePrefixRule struct {
	Prefix string
}

var _ DefaultMarkdownTargetRule = (*DefaultMarkdownTargetCodePrefixRule)(nil)

func (d *DefaultMarkdownTargetCodePrefixRule) Check(item *DefaultMarkdownTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultMarkdownTargetSourceLengthRule struct {
	MaxLength int
}

var _ DefaultMarkdownTargetRule = (*DefaultMarkdownTargetSourceLengthRule)(nil)

func (d *DefaultMarkdownTargetSourceLengthRule) Check(item *DefaultMarkdownTarget) []string {
	size := len(item.Source)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultMarkdownTargetValidator runs every rule of a default markdown target.
type DefaultMarkdownTargetValidator struct {
	Rules []DefaultMarkdownTargetRule
}

func (d *DefaultMarkdownTargetValidator) Validate(item *DefaultMarkdownTarget) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultMarkdownTargetValidator) RequireValid(item *DefaultMarkdownTarget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultMarkdownTargetValidator) ValidateAll(items []*DefaultMarkdownTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultMarkdownTargetValidator() *DefaultMarkdownTargetValidator {
	return &DefaultMarkdownTargetValidator{
		Rules: []DefaultMarkdownTargetRule{
			&DefaultMarkdownTargetRequiredCodeRule{Message: "default markdown target needs an entry"},
			&DefaultMarkdownTargetCodePrefixRule{Prefix: "OPS"},
			&DefaultMarkdownTargetSourceLengthRule{MaxLength: 32},
		},
	}
}

// DefaultMarkdownTargetStore keeps default markdown targets by code.
type DefaultMarkdownTargetStore interface {
	Find(code string) (*DefaultMarkdownTarget, bool)
	Save(item *DefaultMarkdownTarget)
	Remove(code string) bool
	List() []*DefaultMarkdownTarget
}

// MemoryDefaultMarkdownTargetStore keeps records in memory, in the order they were first saved.
type MemoryDefaultMarkdownTargetStore struct {
	Items map[string]*DefaultMarkdownTarget
	Order []string
}

var _ DefaultMarkdownTargetStore = (*MemoryDefaultMarkdownTargetStore)(nil)

func (m *MemoryDefaultMarkdownTargetStore) Find(code string) (*DefaultMarkdownTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultMarkdownTargetStore) Save(item *DefaultMarkdownTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultMarkdownTargetStore) Remove(code string) bool {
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

func (m *MemoryDefaultMarkdownTargetStore) List() []*DefaultMarkdownTarget {
	out := []*DefaultMarkdownTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultMarkdownTargetStore() DefaultMarkdownTargetStore {
	return &MemoryDefaultMarkdownTargetStore{Items: map[string]*DefaultMarkdownTarget{}, Order: []string{}}
}

// CachedDefaultMarkdownTargetStore serves reads from a short-lived cache in front of another store.
type CachedDefaultMarkdownTargetStore struct {
	Inner  DefaultMarkdownTargetStore
	Cache  *cache.TTLCache[*DefaultMarkdownTarget]
	Hits   int
	Misses int
}

var _ DefaultMarkdownTargetStore = (*CachedDefaultMarkdownTargetStore)(nil)

func (c *CachedDefaultMarkdownTargetStore) Find(code string) (*DefaultMarkdownTarget, bool) {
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

func (c *CachedDefaultMarkdownTargetStore) Save(item *DefaultMarkdownTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultMarkdownTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultMarkdownTargetStore) List() []*DefaultMarkdownTarget {
	return c.Inner.List()
}

func NewCachedDefaultMarkdownTargetStore(inner DefaultMarkdownTargetStore, ttl int, clockValue clock.Clock) DefaultMarkdownTargetStore {
	return &CachedDefaultMarkdownTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultMarkdownTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultMarkdownTargetQuery selects default markdown targets. Empty fields match all.
type DefaultMarkdownTargetQuery struct {
	Source     string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (d *DefaultMarkdownTargetQuery) Matches(item *DefaultMarkdownTarget) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
		return false
	}
	if item.Version < d.MinVersion {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultMarkdownTargetQuery) Apply(items []*DefaultMarkdownTarget) []*DefaultMarkdownTarget {
	matched := collections.Filter(items, func(candidate *DefaultMarkdownTarget) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultMarkdownTargets(store DefaultMarkdownTargetStore, query *DefaultMarkdownTargetQuery) []*DefaultMarkdownTarget {
	return query.Apply(store.List())
}

// DefaultMarkdownTargetView how screens and exports show a default markdown target.
type DefaultMarkdownTargetView struct {
	Code        string
	Label       string
	Version     string
	SourceText  string
	Discount    string
	StatusLabel string
}

func ToDefaultMarkdownTargetView(item *DefaultMarkdownTarget) *DefaultMarkdownTargetView {
	return &DefaultMarkdownTargetView{
		Code:        item.Code,
		Label:       item.Label,
		Version:     strconv.Itoa(item.Version),
		SourceText:  item.Source,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultMarkdownTargetViews(items []*DefaultMarkdownTarget) []*DefaultMarkdownTargetView {
	views := []*DefaultMarkdownTargetView{}
	for _, item := range items {
		views = append(views, ToDefaultMarkdownTargetView(item))
	}
	return views
}

func SumDefaultMarkdownTargetView(view *DefaultMarkdownTargetView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedVersion) + parsedDiscount, nil
}

// DefaultMarkdownTargetDesk moves default markdown targets through their life cycle and keeps a journal of
// what it did.
type DefaultMarkdownTargetDesk struct {
	Store     DefaultMarkdownTargetStore
	Validator *DefaultMarkdownTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultMarkdownTargetDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultMarkdownTargetDesk) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default markdown target %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultMarkdownTargetStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DefaultMarkdownTargetDesk) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default markdown target %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultMarkdownTargetStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DefaultMarkdownTargetDesk) ReviewStale(cutoff int) int {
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

func NewDefaultMarkdownTargetDesk(store DefaultMarkdownTargetStore, clockValue clock.Clock) *DefaultMarkdownTargetDesk {
	return &DefaultMarkdownTargetDesk{
		Store:     store,
		Validator: DefaultDefaultMarkdownTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// DefaultMarkdownTargetBudgetFit counts how many amounts fit in a budget of 34057.0, in order.
func DefaultMarkdownTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34057.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DefaultMarkdownTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func DefaultMarkdownTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyDefaultMarkdownTarget names the band a default markdown target score falls in.
func ClassifyDefaultMarkdownTarget(score float64) string {
	if score < 2.1 {
		return "minimal"
	}
	if score < 5.8 {
		return "ok"
	}
	return "critical"
}
