package budget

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

// CurbsideTierStatus where a curbside tier is in its life cycle.
type CurbsideTierStatus string

const (
	CurbsideTierStatusCreated   CurbsideTierStatus = "created"
	CurbsideTierStatusValidated CurbsideTierStatus = "validated"
	CurbsideTierStatusPublished CurbsideTierStatus = "published"
	CurbsideTierStatusRetired   CurbsideTierStatus = "retired"
)

// CurbsideTier is a curbside tier. Its code is unique within a tenant.
type CurbsideTier struct {
	Code        string
	Label       string
	UnitPrice   float64
	Quantity    int
	PromoCode   string
	Description string
	TaxCode     string
	VendorID    string
	Status      CurbsideTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideTier) IsTerminal() bool {
	switch c.Status {
	case CurbsideTierStatusRetired:
		return true
	}
	return false
}

func (c *CurbsideTier) CanMoveTo(next CurbsideTierStatus) bool {
	switch c.Status {
	case CurbsideTierStatusCreated:
		return next == CurbsideTierStatusRetired
	case CurbsideTierStatusValidated:
		return next == CurbsideTierStatusPublished
	case CurbsideTierStatusPublished:
		switch next {
		case CurbsideTierStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideTier) MoveTo(next CurbsideTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "curbside tier", c.Code)
}

func (c *CurbsideTier) NetVolume() float64 {
	return math.Round(float64(c.Quantity)*c.UnitPrice*100) / 100
}

func (c *CurbsideTier) Copy() *CurbsideTier {
	return &CurbsideTier{
		Code:        c.Code,
		Label:       c.Label,
		UnitPrice:   c.UnitPrice,
		Quantity:    c.Quantity,
		PromoCode:   c.PromoCode,
		Description: c.Description,
		TaxCode:     c.TaxCode,
		VendorID:    c.VendorID,
		Status:      c.Status,
	}
}

func (c *CurbsideTier) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCurbsideTier starts a curbside tier in status created.
func NewCurbsideTier(code string, label string) *CurbsideTier {
	return &CurbsideTier{
		Code:        code,
		Label:       label,
		UnitPrice:   0.0,
		Quantity:    0,
		PromoCode:   "",
		Description: "",
		TaxCode:     "",
		VendorID:    "",
		Status:      CurbsideTierStatusCreated,
	}
}

// CurbsideTierRule is a rule a curbside tier must pass. Check returns its problems, or none.
type CurbsideTierRule interface {
	Check(item *CurbsideTier) []string
}

type CurbsideTierAllowedVendorIDRule struct {
	Allowed []string
}

var _ CurbsideTierRule = (*CurbsideTierAllowedVendorIDRule)(nil)

func (c *CurbsideTierAllowedVendorIDRule) Check(item *CurbsideTier) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is unknown", item.VendorID)}
	}
	return []string{}
}

type CurbsideTierRequiredDescriptionRule struct {
	Message string
}

var _ CurbsideTierRule = (*CurbsideTierRequiredDescriptionRule)(nil)

func (c *CurbsideTierRequiredDescriptionRule) Check(item *CurbsideTier) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideTierRequiredLabelRule struct {
	Message string
}

var _ CurbsideTierRule = (*CurbsideTierRequiredLabelRule)(nil)

func (c *CurbsideTierRequiredLabelRule) Check(item *CurbsideTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideTierRequiredPromoCodeRule struct {
	Message string
}

var _ CurbsideTierRule = (*CurbsideTierRequiredPromoCodeRule)(nil)

func (c *CurbsideTierRequiredPromoCodeRule) Check(item *CurbsideTier) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CurbsideTierValidator runs every rule of a curbside tier.
type CurbsideTierValidator struct {
	Rules []CurbsideTierRule
}

func (c *CurbsideTierValidator) Validate(item *CurbsideTier) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideTierValidator) RequireValid(item *CurbsideTier) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideTierValidator) ValidateAll(items []*CurbsideTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideTierValidator() *CurbsideTierValidator {
	return &CurbsideTierValidator{
		Rules: []CurbsideTierRule{
			&CurbsideTierAllowedVendorIDRule{Allowed: []string{"batched", "rolling", "lenient"}},
			&CurbsideTierRequiredDescriptionRule{Message: "curbside tier needs this field"},
			&CurbsideTierRequiredLabelRule{Message: "curbside tier needs this field"},
			&CurbsideTierRequiredPromoCodeRule{Message: "curbside tier needs an entry"},
		},
	}
}

// CurbsideTierStore keeps curbside tiers by code.
type CurbsideTierStore interface {
	Find(code string) (*CurbsideTier, bool)
	Save(item *CurbsideTier)
	Remove(code string) bool
	List() []*CurbsideTier
}

// MemoryCurbsideTierStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideTierStore struct {
	Items map[string]*CurbsideTier
	Order []string
}

var _ CurbsideTierStore = (*MemoryCurbsideTierStore)(nil)

func (m *MemoryCurbsideTierStore) Find(code string) (*CurbsideTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideTierStore) Save(item *CurbsideTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideTierStore) Remove(code string) bool {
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

func (m *MemoryCurbsideTierStore) List() []*CurbsideTier {
	out := []*CurbsideTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideTierStore() CurbsideTierStore {
	return &MemoryCurbsideTierStore{Items: map[string]*CurbsideTier{}, Order: []string{}}
}

// CachedCurbsideTierStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideTierStore struct {
	Inner  CurbsideTierStore
	Cache  *cache.TTLCache[*CurbsideTier]
	Hits   int
	Misses int
}

var _ CurbsideTierStore = (*CachedCurbsideTierStore)(nil)

func (c *CachedCurbsideTierStore) Find(code string) (*CurbsideTier, bool) {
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

func (c *CachedCurbsideTierStore) Save(item *CurbsideTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideTierStore) List() []*CurbsideTier {
	return c.Inner.List()
}

func NewCachedCurbsideTierStore(inner CurbsideTierStore, ttl int, clockValue clock.Clock) CurbsideTierStore {
	return &CachedCurbsideTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideTierQuery selects curbside tiers. Empty fields match all.
type CurbsideTierQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *CurbsideTierQuery) Matches(item *CurbsideTier) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideTierQuery) Apply(items []*CurbsideTier) []*CurbsideTier {
	matched := collections.Filter(items, func(candidate *CurbsideTier) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideTiers(store CurbsideTierStore, query *CurbsideTierQuery) []*CurbsideTier {
	return query.Apply(store.List())
}

// CurbsideTierView how screens and exports show a curbside tier.
type CurbsideTierView struct {
	Code          string
	LabelText     string
	UnitPriceText string
	Quantity      string
	PromoCode     string
	Description   string
	TaxCode       string
	VendorID      string
	StatusLabel   string
}

func ToCurbsideTierView(item *CurbsideTier) *CurbsideTierView {
	return &CurbsideTierView{
		Code:          item.Code,
		LabelText:     text.Truncate(item.Label, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Quantity:      strconv.Itoa(item.Quantity),
		PromoCode:     text.Truncate(item.PromoCode, 64),
		Description:   item.Description,
		TaxCode:       item.TaxCode,
		VendorID:      item.VendorID,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideTierViews(items []*CurbsideTier) []*CurbsideTierView {
	views := []*CurbsideTierView{}
	for _, item := range items {
		views = append(views, ToCurbsideTierView(item))
	}
	return views
}

func SumCurbsideTierView(view *CurbsideTierView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedUnitPrice + float64(parsedQuantity), nil
}

// CurbsideTierWorkflow moves curbside tiers through their life cycle and keeps a journal of what it did.
type CurbsideTierWorkflow struct {
	Store     CurbsideTierStore
	Validator *CurbsideTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CurbsideTierWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideTierWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside tier %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideTierStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CurbsideTierWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside tier %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideTierStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CurbsideTierWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCurbsideTierWorkflow(store CurbsideTierStore, clockValue clock.Clock) *CurbsideTierWorkflow {
	return &CurbsideTierWorkflow{
		Store:     store,
		Validator: DefaultCurbsideTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeCurbsideTierCode puts a curbside tier code in its canonical CT- form.
func NormalizeCurbsideTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CT-") {
		return clean
	}
	return fmt.Sprintf("CT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CurbsideTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CurbsideTierBudgetFit counts how many amounts fit in a budget of 18124.0, in order.
func CurbsideTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18124.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CurbsideTierBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
