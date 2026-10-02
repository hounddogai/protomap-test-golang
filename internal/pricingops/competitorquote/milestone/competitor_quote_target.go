package milestone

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

// CompetitorQuoteTargetStatus where a competitor quote target is in its life cycle.
type CompetitorQuoteTargetStatus string

const (
	CompetitorQuoteTargetStatusDraft     CompetitorQuoteTargetStatus = "draft"
	CompetitorQuoteTargetStatusPending   CompetitorQuoteTargetStatus = "pending"
	CompetitorQuoteTargetStatusActive    CompetitorQuoteTargetStatus = "active"
	CompetitorQuoteTargetStatusSuspended CompetitorQuoteTargetStatus = "suspended"
	CompetitorQuoteTargetStatusClosed    CompetitorQuoteTargetStatus = "closed"
)

// CompetitorQuoteTarget is one competitor quote target, with what the planners need to act on it.
type CompetitorQuoteTarget struct {
	Code      string
	Label     string
	Margin    float64
	Brand     string
	Amount    float64
	PromoCode string
	Source    string
	EndsAt    int
	Rate      float64
	VendorID  string
	Checksum  string
	Status    CompetitorQuoteTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteTarget) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteTargetStatusClosed:
		return true
	}
	return false
}

func (c *CompetitorQuoteTarget) CanMoveTo(next CompetitorQuoteTargetStatus) bool {
	switch c.Status {
	case CompetitorQuoteTargetStatusDraft:
		return next == CompetitorQuoteTargetStatusSuspended || next == CompetitorQuoteTargetStatusClosed
	case CompetitorQuoteTargetStatusPending:
		switch next {
		case CompetitorQuoteTargetStatusActive, CompetitorQuoteTargetStatusClosed:
			return true
		}
		return false
	case CompetitorQuoteTargetStatusActive:
		switch next {
		case CompetitorQuoteTargetStatusSuspended:
			return true
		}
		return false
	case CompetitorQuoteTargetStatusSuspended:
		return next == CompetitorQuoteTargetStatusClosed
	}
	return false
}

func (c *CompetitorQuoteTarget) MoveTo(next CompetitorQuoteTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteTarget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CompetitorQuoteTarget) AdjustedVolume() float64 {
	return math.Round(float64(c.EndsAt)*c.Amount*100) / 100
}

func (c *CompetitorQuoteTarget) Copy() *CompetitorQuoteTarget {
	return &CompetitorQuoteTarget{
		Code:      c.Code,
		Label:     c.Label,
		Margin:    c.Margin,
		Brand:     c.Brand,
		Amount:    c.Amount,
		PromoCode: c.PromoCode,
		Source:    c.Source,
		EndsAt:    c.EndsAt,
		Rate:      c.Rate,
		VendorID:  c.VendorID,
		Checksum:  c.Checksum,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteTarget) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCompetitorQuoteTarget starts a competitor quote target in status draft.
func NewCompetitorQuoteTarget(code string, label string) *CompetitorQuoteTarget {
	return &CompetitorQuoteTarget{
		Code:      code,
		Label:     label,
		Margin:    0.0,
		Brand:     "",
		Amount:    0.0,
		PromoCode: "",
		Source:    "",
		EndsAt:    0,
		Rate:      0.0,
		VendorID:  "",
		Checksum:  "",
		Status:    CompetitorQuoteTargetStatusDraft,
	}
}

// CompetitorQuoteTargetRule is a rule a competitor quote target must pass. Check returns its problems, or
// none.
type CompetitorQuoteTargetRule interface {
	Check(item *CompetitorQuoteTarget) []string
}

type CompetitorQuoteTargetEndsAtRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteTargetRule = (*CompetitorQuoteTargetEndsAtRangeRule)(nil)

func (c *CompetitorQuoteTargetEndsAtRangeRule) Check(item *CompetitorQuoteTarget) []string {
	value := item.EndsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteTargetCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteTargetRule = (*CompetitorQuoteTargetCodePrefixRule)(nil)

func (c *CompetitorQuoteTargetCodePrefixRule) Check(item *CompetitorQuoteTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteTargetLabelLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteTargetRule = (*CompetitorQuoteTargetLabelLengthRule)(nil)

func (c *CompetitorQuoteTargetLabelLengthRule) Check(item *CompetitorQuoteTarget) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteTargetRequiredBrandRule struct {
	Message string
}

var _ CompetitorQuoteTargetRule = (*CompetitorQuoteTargetRequiredBrandRule)(nil)

func (c *CompetitorQuoteTargetRequiredBrandRule) Check(item *CompetitorQuoteTarget) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CompetitorQuoteTargetValidator runs every rule of a competitor quote target.
type CompetitorQuoteTargetValidator struct {
	Rules []CompetitorQuoteTargetRule
}

func (c *CompetitorQuoteTargetValidator) Validate(item *CompetitorQuoteTarget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteTargetValidator) RequireValid(item *CompetitorQuoteTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteTargetValidator) ValidateAll(items []*CompetitorQuoteTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteTargetValidator() *CompetitorQuoteTargetValidator {
	return &CompetitorQuoteTargetValidator{
		Rules: []CompetitorQuoteTargetRule{
			&CompetitorQuoteTargetEndsAtRangeRule{Min: 16, Max: 64},
			&CompetitorQuoteTargetCodePrefixRule{Prefix: "OPS"},
			&CompetitorQuoteTargetLabelLengthRule{MaxLength: 32},
			&CompetitorQuoteTargetRequiredBrandRule{Message: "competitor quote target needs an entry"},
		},
	}
}

// CompetitorQuoteTargetStore keeps competitor quote targets by code.
type CompetitorQuoteTargetStore interface {
	Find(code string) (*CompetitorQuoteTarget, bool)
	Save(item *CompetitorQuoteTarget)
	Remove(code string) bool
	List() []*CompetitorQuoteTarget
}

// MemoryCompetitorQuoteTargetStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteTargetStore struct {
	Items map[string]*CompetitorQuoteTarget
	Order []string
}

var _ CompetitorQuoteTargetStore = (*MemoryCompetitorQuoteTargetStore)(nil)

func (m *MemoryCompetitorQuoteTargetStore) Find(code string) (*CompetitorQuoteTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteTargetStore) Save(item *CompetitorQuoteTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteTargetStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteTargetStore) List() []*CompetitorQuoteTarget {
	out := []*CompetitorQuoteTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteTargetStore() CompetitorQuoteTargetStore {
	return &MemoryCompetitorQuoteTargetStore{Items: map[string]*CompetitorQuoteTarget{}, Order: []string{}}
}

// CachedCompetitorQuoteTargetStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteTargetStore struct {
	Inner  CompetitorQuoteTargetStore
	Cache  *cache.TTLCache[*CompetitorQuoteTarget]
	Hits   int
	Misses int
}

var _ CompetitorQuoteTargetStore = (*CachedCompetitorQuoteTargetStore)(nil)

func (c *CachedCompetitorQuoteTargetStore) Find(code string) (*CompetitorQuoteTarget, bool) {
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

func (c *CachedCompetitorQuoteTargetStore) Save(item *CompetitorQuoteTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteTargetStore) List() []*CompetitorQuoteTarget {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteTargetStore(inner CompetitorQuoteTargetStore, ttl int, clockValue clock.Clock) CompetitorQuoteTargetStore {
	return &CachedCompetitorQuoteTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteTargetQuery selects competitor quote targets. Empty fields match all.
type CompetitorQuoteTargetQuery struct {
	Source    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *CompetitorQuoteTargetQuery) Matches(item *CompetitorQuoteTarget) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteTargetQuery) Apply(items []*CompetitorQuoteTarget) []*CompetitorQuoteTarget {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteTarget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteTargets(store CompetitorQuoteTargetStore, query *CompetitorQuoteTargetQuery) []*CompetitorQuoteTarget {
	return query.Apply(store.List())
}

// CompetitorQuoteTargetView how screens and exports show a competitor quote target.
type CompetitorQuoteTargetView struct {
	Code        string
	LabelText   string
	MarginText  string
	BrandText   string
	Amount      string
	PromoCode   string
	Source      string
	EndsAt      string
	Rate        string
	VendorID    string
	Checksum    string
	StatusLabel string
}

func ToCompetitorQuoteTargetView(item *CompetitorQuoteTarget) *CompetitorQuoteTargetView {
	return &CompetitorQuoteTargetView{
		Code:        text.Truncate(item.Code, 120),
		LabelText:   item.Label,
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		BrandText:   item.Brand,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		PromoCode:   item.PromoCode,
		Source:      text.Truncate(item.Source, 80),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		VendorID:    item.VendorID,
		Checksum:    text.Truncate(item.Checksum, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteTargetViews(items []*CompetitorQuoteTarget) []*CompetitorQuoteTargetView {
	views := []*CompetitorQuoteTargetView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteTargetView(item))
	}
	return views
}

func SumCompetitorQuoteTargetView(view *CompetitorQuoteTargetView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedMargin + parsedAmount + float64(parsedEndsAt), nil
}

// CompetitorQuoteTargetCoordinator moves competitor quote targets through their life cycle and keeps a
// journal of what it did.
type CompetitorQuoteTargetCoordinator struct {
	Store     CompetitorQuoteTargetStore
	Validator *CompetitorQuoteTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CompetitorQuoteTargetCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteTargetCoordinator) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote target %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteTargetStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CompetitorQuoteTargetCoordinator) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote target %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteTargetStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteTargetCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCompetitorQuoteTargetCoordinator(store CompetitorQuoteTargetStore, clockValue clock.Clock) *CompetitorQuoteTargetCoordinator {
	return &CompetitorQuoteTargetCoordinator{
		Store:     store,
		Validator: DefaultCompetitorQuoteTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CompetitorQuoteTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyCompetitorQuoteTarget names the band a competitor quote target score falls in.
func ClassifyCompetitorQuoteTarget(score float64) string {
	if score < 57.0 {
		return "elevated"
	}
	if score < 66.5 {
		return "medium"
	}
	if score < 83.7 {
		return "ok"
	}
	if score < 99.4 {
		return "critical"
	}
	return "watch"
}

// NormalizeCompetitorQuoteTargetCode puts a competitor quote target code in its canonical CQT- form.
func NormalizeCompetitorQuoteTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQT-") {
		return clean
	}
	return fmt.Sprintf("CQT-%v", strings.ReplaceAll(clean, " ", "-"))
}
