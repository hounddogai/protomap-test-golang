// Package bundle holds the default accrual bundle records of ledgerops's accrual work, and the rules, stores,
// and calculations around them.
package bundle

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultAccrualBundleStatus where a default accrual bundle is in its life cycle.
type DefaultAccrualBundleStatus string

const (
	DefaultAccrualBundleStatusOpen     DefaultAccrualBundleStatus = "open"
	DefaultAccrualBundleStatusInReview DefaultAccrualBundleStatus = "in_review"
	DefaultAccrualBundleStatusResolved DefaultAccrualBundleStatus = "resolved"
	DefaultAccrualBundleStatusReopened DefaultAccrualBundleStatus = "reopened"
	DefaultAccrualBundleStatusArchived DefaultAccrualBundleStatus = "archived"
)

// DefaultAccrualBundle is the record of a default accrual bundle and its current status.
type DefaultAccrualBundle struct {
	Code     string
	Name     string
	SKU      string
	Checksum string
	Version  int
	Revision int
	Visible  bool
	Aisle    string
	Unit     string
	Status   DefaultAccrualBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAccrualBundle) IsTerminal() bool {
	switch d.Status {
	case DefaultAccrualBundleStatusArchived:
		return true
	}
	return false
}

func (d *DefaultAccrualBundle) CanMoveTo(next DefaultAccrualBundleStatus) bool {
	switch d.Status {
	case DefaultAccrualBundleStatusOpen:
		return next == DefaultAccrualBundleStatusReopened
	case DefaultAccrualBundleStatusInReview:
		switch next {
		case DefaultAccrualBundleStatusResolved:
			return true
		}
		return false
	case DefaultAccrualBundleStatusResolved:
		switch next {
		case DefaultAccrualBundleStatusReopened, DefaultAccrualBundleStatusArchived:
			return true
		}
		return false
	case DefaultAccrualBundleStatusReopened:
		switch next {
		case DefaultAccrualBundleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultAccrualBundle) MoveTo(next DefaultAccrualBundleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default accrual bundle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DefaultAccrualBundle) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DefaultAccrualBundle) NetTotal() float64 {
	return math.Round(float64(d.Revision)*float64(d.Version)*100) / 100
}

func (d *DefaultAccrualBundle) Copy() *DefaultAccrualBundle {
	return &DefaultAccrualBundle{
		Code:     d.Code,
		Name:     d.Name,
		SKU:      d.SKU,
		Checksum: d.Checksum,
		Version:  d.Version,
		Revision: d.Revision,
		Visible:  d.Visible,
		Aisle:    d.Aisle,
		Unit:     d.Unit,
		Status:   d.Status,
	}
}

func (d *DefaultAccrualBundle) GroupKey() string {
	return text.Normalize(d.Unit)
}

// NewDefaultAccrualBundle starts a default accrual bundle in status open.
func NewDefaultAccrualBundle(code string, name string) *DefaultAccrualBundle {
	return &DefaultAccrualBundle{
		Code:     code,
		Name:     name,
		SKU:      "",
		Checksum: "",
		Version:  0,
		Revision: 0,
		Visible:  false,
		Aisle:    "",
		Unit:     "",
		Status:   DefaultAccrualBundleStatusOpen,
	}
}

// DefaultAccrualBundleRule is a rule a default accrual bundle must pass. Check returns its problems, or none.
type DefaultAccrualBundleRule interface {
	Check(item *DefaultAccrualBundle) []string
}

type DefaultAccrualBundleRevisionRangeRule struct {
	Min int
	Max int
}

var _ DefaultAccrualBundleRule = (*DefaultAccrualBundleRevisionRangeRule)(nil)

func (d *DefaultAccrualBundleRevisionRangeRule) Check(item *DefaultAccrualBundle) []string {
	value := item.Revision
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultAccrualBundleCodeLengthRule struct {
	MaxLength int
}

var _ DefaultAccrualBundleRule = (*DefaultAccrualBundleCodeLengthRule)(nil)

func (d *DefaultAccrualBundleCodeLengthRule) Check(item *DefaultAccrualBundle) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultAccrualBundleVisibleGuardRule struct {
	Limit int
}

var _ DefaultAccrualBundleRule = (*DefaultAccrualBundleVisibleGuardRule)(nil)

func (d *DefaultAccrualBundleVisibleGuardRule) Check(item *DefaultAccrualBundle) []string {
	if item.Visible && item.Version > d.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while visible", item.Version, d.Limit)}
	}
	return []string{}
}

type DefaultAccrualBundleCodePrefixRule struct {
	Prefix string
}

var _ DefaultAccrualBundleRule = (*DefaultAccrualBundleCodePrefixRule)(nil)

func (d *DefaultAccrualBundleCodePrefixRule) Check(item *DefaultAccrualBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultAccrualBundleAllowedNameRule struct {
	Allowed []string
}

var _ DefaultAccrualBundleRule = (*DefaultAccrualBundleAllowedNameRule)(nil)

func (d *DefaultAccrualBundleAllowedNameRule) Check(item *DefaultAccrualBundle) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type DefaultAccrualBundleVersionRangeRule struct {
	Min int
	Max int
}

var _ DefaultAccrualBundleRule = (*DefaultAccrualBundleVersionRangeRule)(nil)

func (d *DefaultAccrualBundleVersionRangeRule) Check(item *DefaultAccrualBundle) []string {
	value := item.Version
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultAccrualBundleValidator runs every rule of a default accrual bundle.
type DefaultAccrualBundleValidator struct {
	Rules []DefaultAccrualBundleRule
}

func (d *DefaultAccrualBundleValidator) Validate(item *DefaultAccrualBundle) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultAccrualBundleValidator) RequireValid(item *DefaultAccrualBundle) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultAccrualBundleValidator) ValidateAll(items []*DefaultAccrualBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultAccrualBundleValidator() *DefaultAccrualBundleValidator {
	return &DefaultAccrualBundleValidator{
		Rules: []DefaultAccrualBundleRule{
			&DefaultAccrualBundleRevisionRangeRule{Min: 255, Max: 86400},
			&DefaultAccrualBundleCodeLengthRule{MaxLength: 86400},
			&DefaultAccrualBundleVisibleGuardRule{Limit: 255},
			&DefaultAccrualBundleCodePrefixRule{Prefix: "X"},
			&DefaultAccrualBundleAllowedNameRule{Allowed: []string{"global", "strict", "rolling"}},
			&DefaultAccrualBundleVersionRangeRule{Min: 32, Max: 86400},
		},
	}
}

// DefaultAccrualBundleStore keeps default accrual bundles by code.
type DefaultAccrualBundleStore interface {
	Find(code string) (*DefaultAccrualBundle, bool)
	Save(item *DefaultAccrualBundle)
	Remove(code string) bool
	List() []*DefaultAccrualBundle
}

// MemoryDefaultAccrualBundleStore keeps records in memory, in the order they were first saved.
type MemoryDefaultAccrualBundleStore struct {
	Items map[string]*DefaultAccrualBundle
	Order []string
}

var _ DefaultAccrualBundleStore = (*MemoryDefaultAccrualBundleStore)(nil)

func (m *MemoryDefaultAccrualBundleStore) Find(code string) (*DefaultAccrualBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultAccrualBundleStore) Save(item *DefaultAccrualBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultAccrualBundleStore) Remove(code string) bool {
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

func (m *MemoryDefaultAccrualBundleStore) List() []*DefaultAccrualBundle {
	out := []*DefaultAccrualBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultAccrualBundleStore() DefaultAccrualBundleStore {
	return &MemoryDefaultAccrualBundleStore{Items: map[string]*DefaultAccrualBundle{}, Order: []string{}}
}

// CachedDefaultAccrualBundleStore serves reads from a short-lived cache in front of another store.
type CachedDefaultAccrualBundleStore struct {
	Inner  DefaultAccrualBundleStore
	Cache  *cache.TTLCache[*DefaultAccrualBundle]
	Hits   int
	Misses int
}

var _ DefaultAccrualBundleStore = (*CachedDefaultAccrualBundleStore)(nil)

func (c *CachedDefaultAccrualBundleStore) Find(code string) (*DefaultAccrualBundle, bool) {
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

func (c *CachedDefaultAccrualBundleStore) Save(item *DefaultAccrualBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultAccrualBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultAccrualBundleStore) List() []*DefaultAccrualBundle {
	return c.Inner.List()
}

func NewCachedDefaultAccrualBundleStore(inner DefaultAccrualBundleStore, ttl int, clockValue clock.Clock) DefaultAccrualBundleStore {
	return &CachedDefaultAccrualBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultAccrualBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultAccrualBundleQuery selects default accrual bundles. Empty fields match all.
type DefaultAccrualBundleQuery struct {
	Unit       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (d *DefaultAccrualBundleQuery) Matches(item *DefaultAccrualBundle) bool {
	if d.Unit != "" && text.Normalize(item.Unit) != text.Normalize(d.Unit) {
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

func (d *DefaultAccrualBundleQuery) Apply(items []*DefaultAccrualBundle) []*DefaultAccrualBundle {
	matched := collections.Filter(items, func(candidate *DefaultAccrualBundle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultAccrualBundles(store DefaultAccrualBundleStore, query *DefaultAccrualBundleQuery) []*DefaultAccrualBundle {
	return query.Apply(store.List())
}

// DefaultAccrualBundleWorkflow moves default accrual bundles through their life cycle and keeps a journal of
// what it did.
type DefaultAccrualBundleWorkflow struct {
	Store     DefaultAccrualBundleStore
	Validator *DefaultAccrualBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultAccrualBundleWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultAccrualBundleWorkflow) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default accrual bundle %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultAccrualBundleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (d *DefaultAccrualBundleWorkflow) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default accrual bundle %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultAccrualBundleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (d *DefaultAccrualBundleWorkflow) Audit(cutoff int) int {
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

func NewDefaultAccrualBundleWorkflow(store DefaultAccrualBundleStore, clockValue clock.Clock) *DefaultAccrualBundleWorkflow {
	return &DefaultAccrualBundleWorkflow{
		Store:     store,
		Validator: DefaultDefaultAccrualBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyDefaultAccrualBundle names the band a default accrual bundle score falls in.
func ClassifyDefaultAccrualBundle(score float64) string {
	if score < 8.7 {
		return "elevated"
	}
	if score < 70.0 {
		return "low"
	}
	return "minimal"
}

func MergeDefaultAccrualBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultAccrualBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeDefaultAccrualBundle runs the default retry policy against a probe that succeeds late.
func ProbeDefaultAccrualBundle() int {
	policy := retry.DefaultPolicy("default-accrual-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
