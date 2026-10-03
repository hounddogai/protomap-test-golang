// Package rule holds the chargeback rule records of vendorhub's chargeback work, and the rules, stores, and
// calculations around them.
package rule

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

// ChargebackRuleStatus where a chargeback rule is in its life cycle.
type ChargebackRuleStatus string

const (
	ChargebackRuleStatusDraft     ChargebackRuleStatus = "draft"
	ChargebackRuleStatusPending   ChargebackRuleStatus = "pending"
	ChargebackRuleStatusActive    ChargebackRuleStatus = "active"
	ChargebackRuleStatusSuspended ChargebackRuleStatus = "suspended"
	ChargebackRuleStatusClosed    ChargebackRuleStatus = "closed"
)

// ChargebackRule is a chargeback rule as the chargeback team keeps it.
type ChargebackRule struct {
	Code         string
	Name         string
	Minimum      float64
	CreatedAt    int
	ListPrice    float64
	ShelfCode    string
	LeadTimeDays int
	Source       string
	Retries      int
	Attributes   map[string]string
	Status       ChargebackRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackRule) IsTerminal() bool {
	switch c.Status {
	case ChargebackRuleStatusClosed:
		return true
	}
	return false
}

func (c *ChargebackRule) CanMoveTo(next ChargebackRuleStatus) bool {
	switch c.Status {
	case ChargebackRuleStatusDraft:
		return next == ChargebackRuleStatusPending || next == ChargebackRuleStatusSuspended
	case ChargebackRuleStatusPending:
		switch next {
		case ChargebackRuleStatusActive, ChargebackRuleStatusSuspended:
			return true
		}
		return false
	case ChargebackRuleStatusActive:
		return next == ChargebackRuleStatusSuspended || next == ChargebackRuleStatusClosed
	case ChargebackRuleStatusSuspended:
		return next == ChargebackRuleStatusClosed
	}
	return false
}

func (c *ChargebackRule) MoveTo(next ChargebackRuleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback rule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackRule) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ChargebackRule) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ChargebackRule) WeightedVolume() float64 {
	return math.Round((c.Minimum+c.ListPrice)*100) / 100
}

func (c *ChargebackRule) Copy() *ChargebackRule {
	return &ChargebackRule{
		Code:         c.Code,
		Name:         c.Name,
		Minimum:      c.Minimum,
		CreatedAt:    c.CreatedAt,
		ListPrice:    c.ListPrice,
		ShelfCode:    c.ShelfCode,
		LeadTimeDays: c.LeadTimeDays,
		Source:       c.Source,
		Retries:      c.Retries,
		Attributes:   c.Attributes,
		Status:       c.Status,
	}
}

func (c *ChargebackRule) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewChargebackRule starts a chargeback rule in status draft.
func NewChargebackRule(code string, name string) *ChargebackRule {
	return &ChargebackRule{
		Code:         code,
		Name:         name,
		Minimum:      0.0,
		CreatedAt:    0,
		ListPrice:    0.0,
		ShelfCode:    "",
		LeadTimeDays: 0,
		Source:       "",
		Retries:      0,
		Attributes:   map[string]string{},
		Status:       ChargebackRuleStatusDraft,
	}
}

// ChargebackRuleRule is a rule a chargeback rule must pass. Check returns its problems, or none.
type ChargebackRuleRule interface {
	Check(item *ChargebackRule) []string
}

type ChargebackRuleNameLengthRule struct {
	MaxLength int
}

var _ ChargebackRuleRule = (*ChargebackRuleNameLengthRule)(nil)

func (c *ChargebackRuleNameLengthRule) Check(item *ChargebackRule) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackRuleCodePrefixRule struct {
	Prefix string
}

var _ ChargebackRuleRule = (*ChargebackRuleCodePrefixRule)(nil)

func (c *ChargebackRuleCodePrefixRule) Check(item *ChargebackRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackRuleRequiredSourceRule struct {
	Message string
}

var _ ChargebackRuleRule = (*ChargebackRuleRequiredSourceRule)(nil)

func (c *ChargebackRuleRequiredSourceRule) Check(item *ChargebackRule) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackRuleLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ChargebackRuleRule = (*ChargebackRuleLeadTimeDaysRangeRule)(nil)

func (c *ChargebackRuleLeadTimeDaysRangeRule) Check(item *ChargebackRule) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, c.Max))
	}
	return problems
}

// ChargebackRuleValidator runs every rule of a chargeback rule.
type ChargebackRuleValidator struct {
	Rules []ChargebackRuleRule
}

func (c *ChargebackRuleValidator) Validate(item *ChargebackRule) []string {
	problems := []string{}
	for _, ruleValue := range c.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (c *ChargebackRuleValidator) RequireValid(item *ChargebackRule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackRuleValidator) ValidateAll(items []*ChargebackRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackRuleValidator() *ChargebackRuleValidator {
	return &ChargebackRuleValidator{
		Rules: []ChargebackRuleRule{
			&ChargebackRuleNameLengthRule{MaxLength: 16},
			&ChargebackRuleCodePrefixRule{Prefix: "X"},
			&ChargebackRuleRequiredSourceRule{Message: "chargeback rule needs this field"},
			&ChargebackRuleLeadTimeDaysRangeRule{Min: 16, Max: 255},
		},
	}
}

// ChargebackRuleStore keeps chargeback rules by code.
type ChargebackRuleStore interface {
	Find(code string) (*ChargebackRule, bool)
	Save(item *ChargebackRule)
	Remove(code string) bool
	List() []*ChargebackRule
}

// MemoryChargebackRuleStore keeps records in memory, in the order they were first saved.
type MemoryChargebackRuleStore struct {
	Items map[string]*ChargebackRule
	Order []string
}

var _ ChargebackRuleStore = (*MemoryChargebackRuleStore)(nil)

func (m *MemoryChargebackRuleStore) Find(code string) (*ChargebackRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackRuleStore) Save(item *ChargebackRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackRuleStore) Remove(code string) bool {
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

func (m *MemoryChargebackRuleStore) List() []*ChargebackRule {
	out := []*ChargebackRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackRuleStore() ChargebackRuleStore {
	return &MemoryChargebackRuleStore{Items: map[string]*ChargebackRule{}, Order: []string{}}
}

// CachedChargebackRuleStore serves reads from a short-lived cache in front of another store.
type CachedChargebackRuleStore struct {
	Inner  ChargebackRuleStore
	Cache  *cache.TTLCache[*ChargebackRule]
	Hits   int
	Misses int
}

var _ ChargebackRuleStore = (*CachedChargebackRuleStore)(nil)

func (c *CachedChargebackRuleStore) Find(code string) (*ChargebackRule, bool) {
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

func (c *CachedChargebackRuleStore) Save(item *ChargebackRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackRuleStore) List() []*ChargebackRule {
	return c.Inner.List()
}

func NewCachedChargebackRuleStore(inner ChargebackRuleStore, ttl int, clockValue clock.Clock) ChargebackRuleStore {
	return &CachedChargebackRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackRule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackRuleQuery selects chargeback rules. Empty fields match all.
type ChargebackRuleQuery struct {
	Source     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (c *ChargebackRuleQuery) Matches(item *ChargebackRule) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.Retries < c.MinRetries {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackRuleQuery) Apply(items []*ChargebackRule) []*ChargebackRule {
	matched := collections.Filter(items, func(candidate *ChargebackRule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackRules(store ChargebackRuleStore, query *ChargebackRuleQuery) []*ChargebackRule {
	return query.Apply(store.List())
}

// ChargebackRuleView how screens and exports show a chargeback rule.
type ChargebackRuleView struct {
	Code          string
	NameText      string
	Minimum       string
	CreatedAt     string
	ListPriceText string
	ShelfCodeText string
	LeadTimeDays  string
	Source        string
	RetriesText   string
	StatusLabel   string
}

func ToChargebackRuleView(item *ChargebackRule) *ChargebackRuleView {
	return &ChargebackRuleView{
		Code:          text.Truncate(item.Code, 64),
		NameText:      item.Name,
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ShelfCodeText: text.Truncate(item.ShelfCode, 80),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		Source:        item.Source,
		RetriesText:   strconv.Itoa(item.Retries),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackRuleViews(items []*ChargebackRule) []*ChargebackRuleView {
	views := []*ChargebackRuleView{}
	for _, item := range items {
		views = append(views, ToChargebackRuleView(item))
	}
	return views
}

func SumChargebackRuleView(view *ChargebackRuleView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedMinimum + float64(parsedCreatedAt) + parsedListPrice, nil
}

// ChargebackRuleService moves chargeback rules through their life cycle and keeps a journal of what it did.
type ChargebackRuleService struct {
	Store     ChargebackRuleStore
	Validator *ChargebackRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ChargebackRuleService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackRuleService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback rule %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackRuleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *ChargebackRuleService) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback rule %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackRuleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *ChargebackRuleService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewChargebackRuleService(store ChargebackRuleStore, clockValue clock.Clock) *ChargebackRuleService {
	return &ChargebackRuleService{
		Store:     store,
		Validator: DefaultChargebackRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeChargebackRuleCode puts a chargeback rule code in its canonical CR- form.
func NormalizeChargebackRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeChargebackRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyChargebackRule names the band a chargeback rule score falls in.
func ClassifyChargebackRule(score float64) string {
	if score < 7.9 {
		return "low"
	}
	if score < 49.0 {
		return "elevated"
	}
	if score < 58.1 {
		return "medium"
	}
	if score < 71.0 {
		return "ok"
	}
	return "high"
}
