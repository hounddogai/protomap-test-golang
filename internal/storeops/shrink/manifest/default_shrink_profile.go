package manifest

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

// DefaultShrinkProfileStatus where a default shrink profile is in its life cycle.
type DefaultShrinkProfileStatus string

const (
	DefaultShrinkProfileStatusDraft     DefaultShrinkProfileStatus = "draft"
	DefaultShrinkProfileStatusPending   DefaultShrinkProfileStatus = "pending"
	DefaultShrinkProfileStatusActive    DefaultShrinkProfileStatus = "active"
	DefaultShrinkProfileStatusSuspended DefaultShrinkProfileStatus = "suspended"
	DefaultShrinkProfileStatusClosed    DefaultShrinkProfileStatus = "closed"
)

// DefaultShrinkProfile is a default shrink profile. Its code is unique within a tenant.
type DefaultShrinkProfile struct {
	Code      string
	Label     string
	Ratio     float64
	Country   string
	ListPrice float64
	Source    string
	BatchSize int
	Brand     string
	Visible   bool
	Locale    string
	Status    DefaultShrinkProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultShrinkProfile) IsTerminal() bool {
	switch d.Status {
	case DefaultShrinkProfileStatusClosed:
		return true
	}
	return false
}

func (d *DefaultShrinkProfile) CanMoveTo(next DefaultShrinkProfileStatus) bool {
	switch d.Status {
	case DefaultShrinkProfileStatusDraft:
		return next == DefaultShrinkProfileStatusSuspended
	case DefaultShrinkProfileStatusPending:
		return next == DefaultShrinkProfileStatusSuspended || next == DefaultShrinkProfileStatusClosed
	case DefaultShrinkProfileStatusActive:
		switch next {
		case DefaultShrinkProfileStatusClosed:
			return true
		}
		return false
	case DefaultShrinkProfileStatusSuspended:
		switch next {
		case DefaultShrinkProfileStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultShrinkProfile) MoveTo(next DefaultShrinkProfileStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default shrink profile %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultShrinkProfile) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DefaultShrinkProfile) AdjustedValue() float64 {
	return math.Round(d.ListPrice*float64(d.BatchSize)*100) / 100
}

func (d *DefaultShrinkProfile) Copy() *DefaultShrinkProfile {
	return &DefaultShrinkProfile{
		Code:      d.Code,
		Label:     d.Label,
		Ratio:     d.Ratio,
		Country:   d.Country,
		ListPrice: d.ListPrice,
		Source:    d.Source,
		BatchSize: d.BatchSize,
		Brand:     d.Brand,
		Visible:   d.Visible,
		Locale:    d.Locale,
		Status:    d.Status,
	}
}

func (d *DefaultShrinkProfile) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDefaultShrinkProfile starts a default shrink profile in status draft.
func NewDefaultShrinkProfile(code string, label string) *DefaultShrinkProfile {
	return &DefaultShrinkProfile{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		Country:   "",
		ListPrice: 0.0,
		Source:    "",
		BatchSize: 0,
		Brand:     "",
		Visible:   false,
		Locale:    "",
		Status:    DefaultShrinkProfileStatusDraft,
	}
}

// DefaultShrinkProfileRule is a rule a default shrink profile must pass. Check returns its problems, or none.
type DefaultShrinkProfileRule interface {
	Check(item *DefaultShrinkProfile) []string
}

type DefaultShrinkProfileRatioRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultShrinkProfileRule = (*DefaultShrinkProfileRatioRangeRule)(nil)

func (d *DefaultShrinkProfileRatioRangeRule) Check(item *DefaultShrinkProfile) []string {
	value := item.Ratio
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultShrinkProfileCodeLengthRule struct {
	MaxLength int
}

var _ DefaultShrinkProfileRule = (*DefaultShrinkProfileCodeLengthRule)(nil)

func (d *DefaultShrinkProfileCodeLengthRule) Check(item *DefaultShrinkProfile) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultShrinkProfileCountryLengthRule struct {
	MaxLength int
}

var _ DefaultShrinkProfileRule = (*DefaultShrinkProfileCountryLengthRule)(nil)

func (d *DefaultShrinkProfileCountryLengthRule) Check(item *DefaultShrinkProfile) []string {
	size := len(item.Country)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultShrinkProfileSourceLengthRule struct {
	MaxLength int
}

var _ DefaultShrinkProfileRule = (*DefaultShrinkProfileSourceLengthRule)(nil)

func (d *DefaultShrinkProfileSourceLengthRule) Check(item *DefaultShrinkProfile) []string {
	size := len(item.Source)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultShrinkProfileValidator runs every rule of a default shrink profile.
type DefaultShrinkProfileValidator struct {
	Rules []DefaultShrinkProfileRule
}

func (d *DefaultShrinkProfileValidator) Validate(item *DefaultShrinkProfile) []string {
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

func (d *DefaultShrinkProfileValidator) RequireValid(item *DefaultShrinkProfile) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultShrinkProfileValidator) ValidateAll(items []*DefaultShrinkProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultShrinkProfileValidator() *DefaultShrinkProfileValidator {
	return &DefaultShrinkProfileValidator{
		Rules: []DefaultShrinkProfileRule{
			&DefaultShrinkProfileRatioRangeRule{Min: 3.2, Max: 4019.5},
			&DefaultShrinkProfileCodeLengthRule{MaxLength: 1000},
			&DefaultShrinkProfileCountryLengthRule{MaxLength: 64},
			&DefaultShrinkProfileSourceLengthRule{MaxLength: 64},
		},
	}
}

// DefaultShrinkProfileStore keeps default shrink profiles by code.
type DefaultShrinkProfileStore interface {
	Find(code string) (*DefaultShrinkProfile, bool)
	Save(item *DefaultShrinkProfile)
	Remove(code string) bool
	List() []*DefaultShrinkProfile
}

// MemoryDefaultShrinkProfileStore keeps records in memory, in the order they were first saved.
type MemoryDefaultShrinkProfileStore struct {
	Items map[string]*DefaultShrinkProfile
	Order []string
}

var _ DefaultShrinkProfileStore = (*MemoryDefaultShrinkProfileStore)(nil)

func (m *MemoryDefaultShrinkProfileStore) Find(code string) (*DefaultShrinkProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultShrinkProfileStore) Save(item *DefaultShrinkProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultShrinkProfileStore) Remove(code string) bool {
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

func (m *MemoryDefaultShrinkProfileStore) List() []*DefaultShrinkProfile {
	out := []*DefaultShrinkProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultShrinkProfileStore() DefaultShrinkProfileStore {
	return &MemoryDefaultShrinkProfileStore{Items: map[string]*DefaultShrinkProfile{}, Order: []string{}}
}

// CachedDefaultShrinkProfileStore serves reads from a short-lived cache in front of another store.
type CachedDefaultShrinkProfileStore struct {
	Inner  DefaultShrinkProfileStore
	Cache  *cache.TTLCache[*DefaultShrinkProfile]
	Hits   int
	Misses int
}

var _ DefaultShrinkProfileStore = (*CachedDefaultShrinkProfileStore)(nil)

func (c *CachedDefaultShrinkProfileStore) Find(code string) (*DefaultShrinkProfile, bool) {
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

func (c *CachedDefaultShrinkProfileStore) Save(item *DefaultShrinkProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultShrinkProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultShrinkProfileStore) List() []*DefaultShrinkProfile {
	return c.Inner.List()
}

func NewCachedDefaultShrinkProfileStore(inner DefaultShrinkProfileStore, ttl int, clockValue clock.Clock) DefaultShrinkProfileStore {
	return &CachedDefaultShrinkProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultShrinkProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultShrinkProfileQuery selects default shrink profiles. Empty fields match all.
type DefaultShrinkProfileQuery struct {
	Country  string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (d *DefaultShrinkProfileQuery) Matches(item *DefaultShrinkProfile) bool {
	if d.Country != "" && text.Normalize(item.Country) != text.Normalize(d.Country) {
		return false
	}
	if item.Ratio < d.MinRatio {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultShrinkProfileQuery) Apply(items []*DefaultShrinkProfile) []*DefaultShrinkProfile {
	matched := collections.Filter(items, func(candidate *DefaultShrinkProfile) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultShrinkProfiles(store DefaultShrinkProfileStore, query *DefaultShrinkProfileQuery) []*DefaultShrinkProfile {
	return query.Apply(store.List())
}

// DefaultShrinkProfileView how screens and exports show a default shrink profile.
type DefaultShrinkProfileView struct {
	Code        string
	Label       string
	Ratio       string
	CountryText string
	ListPrice   string
	Source      string
	BatchSize   string
	Brand       string
	Visible     string
	Locale      string
	StatusLabel string
}

func ToDefaultShrinkProfileView(item *DefaultShrinkProfile) *DefaultShrinkProfileView {
	return &DefaultShrinkProfileView{
		Code:        item.Code,
		Label:       item.Label,
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		CountryText: item.Country,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Source:      item.Source,
		BatchSize:   strconv.Itoa(item.BatchSize),
		Brand:       item.Brand,
		Visible:     fmt.Sprintf("%v", item.Visible),
		Locale:      item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultShrinkProfileViews(items []*DefaultShrinkProfile) []*DefaultShrinkProfileView {
	views := []*DefaultShrinkProfileView{}
	for _, item := range items {
		views = append(views, ToDefaultShrinkProfileView(item))
	}
	return views
}

func SumDefaultShrinkProfileView(view *DefaultShrinkProfileView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedRatio + parsedListPrice + float64(parsedBatchSize), nil
}

// DefaultShrinkProfileDesk moves default shrink profiles through their life cycle and keeps a journal of what
// it did.
type DefaultShrinkProfileDesk struct {
	Store     DefaultShrinkProfileStore
	Validator *DefaultShrinkProfileValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultShrinkProfileDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultShrinkProfileDesk) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default shrink profile %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultShrinkProfileStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DefaultShrinkProfileDesk) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default shrink profile %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultShrinkProfileStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DefaultShrinkProfileDesk) Audit(cutoff int) int {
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

func NewDefaultShrinkProfileDesk(store DefaultShrinkProfileStore, clockValue clock.Clock) *DefaultShrinkProfileDesk {
	return &DefaultShrinkProfileDesk{
		Store:     store,
		Validator: DefaultDefaultShrinkProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func DefaultShrinkProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyDefaultShrinkProfile names the band a default shrink profile score falls in.
func ClassifyDefaultShrinkProfile(score float64) string {
	if score < 1.2 {
		return "critical"
	}
	if score < 2.5 {
		return "high"
	}
	if score < 36.0 {
		return "minimal"
	}
	return "medium"
}
