// Package bundle holds the payout hold bundle records of marketplace's payout hold work, and the rules,
// stores, and calculations around them.
package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldBundleStatus where a payout hold bundle is in its life cycle.
type PayoutHoldBundleStatus string

const (
	PayoutHoldBundleStatusProposed  PayoutHoldBundleStatus = "proposed"
	PayoutHoldBundleStatusApproved  PayoutHoldBundleStatus = "approved"
	PayoutHoldBundleStatusRejected  PayoutHoldBundleStatus = "rejected"
	PayoutHoldBundleStatusWithdrawn PayoutHoldBundleStatus = "withdrawn"
)

// PayoutHoldBundle is the record of a payout hold bundle and its current status.
type PayoutHoldBundle struct {
	Code      string
	Label     string
	ListPrice float64
	Visible   bool
	Quantity  int
	Status    PayoutHoldBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldBundle) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldBundleStatusWithdrawn:
		return true
	}
	return false
}

func (p *PayoutHoldBundle) CanMoveTo(next PayoutHoldBundleStatus) bool {
	switch p.Status {
	case PayoutHoldBundleStatusProposed:
		return next == PayoutHoldBundleStatusApproved || next == PayoutHoldBundleStatusRejected
	case PayoutHoldBundleStatusApproved:
		switch next {
		case PayoutHoldBundleStatusWithdrawn:
			return true
		}
		return false
	case PayoutHoldBundleStatusRejected:
		switch next {
		case PayoutHoldBundleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldBundle) MoveTo(next PayoutHoldBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "payout hold bundle", p.Code)
}

func (p *PayoutHoldBundle) WeightedExposure() float64 {
	return math.Round((p.ListPrice+float64(p.Quantity))*100) / 100
}

func (p *PayoutHoldBundle) Copy() *PayoutHoldBundle {
	return &PayoutHoldBundle{
		Code:      p.Code,
		Label:     p.Label,
		ListPrice: p.ListPrice,
		Visible:   p.Visible,
		Quantity:  p.Quantity,
		Status:    p.Status,
	}
}

func (p *PayoutHoldBundle) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldBundle starts a payout hold bundle in status proposed.
func NewPayoutHoldBundle(code string, label string) *PayoutHoldBundle {
	return &PayoutHoldBundle{
		Code:      code,
		Label:     label,
		ListPrice: 0.0,
		Visible:   false,
		Quantity:  0,
		Status:    PayoutHoldBundleStatusProposed,
	}
}

// PayoutHoldBundleRule is a rule a payout hold bundle must pass. Check returns its problems, or none.
type PayoutHoldBundleRule interface {
	Check(item *PayoutHoldBundle) []string
}

type PayoutHoldBundleRequiredLabelRule struct {
	Message string
}

var _ PayoutHoldBundleRule = (*PayoutHoldBundleRequiredLabelRule)(nil)

func (p *PayoutHoldBundleRequiredLabelRule) Check(item *PayoutHoldBundle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldBundleAllowedLabelRule struct {
	Allowed []string
}

var _ PayoutHoldBundleRule = (*PayoutHoldBundleAllowedLabelRule)(nil)

func (p *PayoutHoldBundleAllowedLabelRule) Check(item *PayoutHoldBundle) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is unknown", item.Label)}
	}
	return []string{}
}

type PayoutHoldBundleLabelLengthRule struct {
	MaxLength int
}

var _ PayoutHoldBundleRule = (*PayoutHoldBundleLabelLengthRule)(nil)

func (p *PayoutHoldBundleLabelLengthRule) Check(item *PayoutHoldBundle) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldBundleListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldBundleRule = (*PayoutHoldBundleListPriceRangeRule)(nil)

func (p *PayoutHoldBundleListPriceRangeRule) Check(item *PayoutHoldBundle) []string {
	value := item.ListPrice
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldBundleCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldBundleRule = (*PayoutHoldBundleCodeLengthRule)(nil)

func (p *PayoutHoldBundleCodeLengthRule) Check(item *PayoutHoldBundle) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldBundleRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldBundleRule = (*PayoutHoldBundleRequiredCodeRule)(nil)

func (p *PayoutHoldBundleRequiredCodeRule) Check(item *PayoutHoldBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldBundleValidator runs every rule of a payout hold bundle.
type PayoutHoldBundleValidator struct {
	Rules []PayoutHoldBundleRule
}

func (p *PayoutHoldBundleValidator) Validate(item *PayoutHoldBundle) []string {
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

func (p *PayoutHoldBundleValidator) RequireValid(item *PayoutHoldBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldBundleValidator) ValidateAll(items []*PayoutHoldBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldBundleValidator() *PayoutHoldBundleValidator {
	return &PayoutHoldBundleValidator{
		Rules: []PayoutHoldBundleRule{
			&PayoutHoldBundleRequiredLabelRule{Message: "payout hold bundle needs this field"},
			&PayoutHoldBundleAllowedLabelRule{Allowed: []string{"lenient"}},
			&PayoutHoldBundleLabelLengthRule{MaxLength: 255},
			&PayoutHoldBundleListPriceRangeRule{Min: 3.0, Max: 2656.7},
			&PayoutHoldBundleCodeLengthRule{MaxLength: 120},
			&PayoutHoldBundleRequiredCodeRule{Message: "payout hold bundle needs a value"},
		},
	}
}

// PayoutHoldBundleStore keeps payout hold bundles by code.
type PayoutHoldBundleStore interface {
	Find(code string) (*PayoutHoldBundle, bool)
	Save(item *PayoutHoldBundle)
	Remove(code string) bool
	List() []*PayoutHoldBundle
}

// MemoryPayoutHoldBundleStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldBundleStore struct {
	Items map[string]*PayoutHoldBundle
	Order []string
}

var _ PayoutHoldBundleStore = (*MemoryPayoutHoldBundleStore)(nil)

func (m *MemoryPayoutHoldBundleStore) Find(code string) (*PayoutHoldBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldBundleStore) Save(item *PayoutHoldBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldBundleStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldBundleStore) List() []*PayoutHoldBundle {
	out := []*PayoutHoldBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldBundleStore() PayoutHoldBundleStore {
	return &MemoryPayoutHoldBundleStore{Items: map[string]*PayoutHoldBundle{}, Order: []string{}}
}

// CachedPayoutHoldBundleStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldBundleStore struct {
	Inner  PayoutHoldBundleStore
	Cache  *cache.TTLCache[*PayoutHoldBundle]
	Hits   int
	Misses int
}

var _ PayoutHoldBundleStore = (*CachedPayoutHoldBundleStore)(nil)

func (c *CachedPayoutHoldBundleStore) Find(code string) (*PayoutHoldBundle, bool) {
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

func (c *CachedPayoutHoldBundleStore) Save(item *PayoutHoldBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldBundleStore) List() []*PayoutHoldBundle {
	return c.Inner.List()
}

func NewCachedPayoutHoldBundleStore(inner PayoutHoldBundleStore, ttl int, clockValue clock.Clock) PayoutHoldBundleStore {
	return &CachedPayoutHoldBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldBundleQuery selects payout hold bundles. Empty fields match all.
type PayoutHoldBundleQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PayoutHoldBundleQuery) Matches(item *PayoutHoldBundle) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldBundleQuery) Apply(items []*PayoutHoldBundle) []*PayoutHoldBundle {
	matched := collections.Filter(items, func(candidate *PayoutHoldBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldBundles(store PayoutHoldBundleStore, query *PayoutHoldBundleQuery) []*PayoutHoldBundle {
	return query.Apply(store.List())
}

// PayoutHoldBundleView how screens and exports show a payout hold bundle.
type PayoutHoldBundleView struct {
	CodeText      string
	Label         string
	ListPriceText string
	Visible       string
	Quantity      string
	StatusLabel   string
}

func ToPayoutHoldBundleView(item *PayoutHoldBundle) *PayoutHoldBundleView {
	return &PayoutHoldBundleView{
		CodeText:      text.Truncate(item.Code, 120),
		Label:         item.Label,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Visible:       fmt.Sprintf("%v", item.Visible),
		Quantity:      strconv.Itoa(item.Quantity),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldBundleViews(items []*PayoutHoldBundle) []*PayoutHoldBundleView {
	views := []*PayoutHoldBundleView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldBundleView(item))
	}
	return views
}

func SumPayoutHoldBundleView(view *PayoutHoldBundleView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedListPrice + float64(parsedQuantity), nil
}

// PayoutHoldBundleDesk moves payout hold bundles through their life cycle and keeps a journal of what it did.
type PayoutHoldBundleDesk struct {
	Store     PayoutHoldBundleStore
	Validator *PayoutHoldBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldBundleDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldBundleDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold bundle %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldBundleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PayoutHoldBundleDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold bundle %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldBundleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PayoutHoldBundleDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPayoutHoldBundleDesk(store PayoutHoldBundleStore, clockValue clock.Clock) *PayoutHoldBundleDesk {
	return &PayoutHoldBundleDesk{
		Store:     store,
		Validator: DefaultPayoutHoldBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPayoutHoldBundle names the band a payout hold bundle score falls in.
func ClassifyPayoutHoldBundle(score float64) string {
	if score < 1.2 {
		return "watch"
	}
	if score < 14.0 {
		return "elevated"
	}
	if score < 49.4 {
		return "ok"
	}
	return "critical"
}

// ProbePayoutHoldBundle runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldBundle() int {
	policy := retry.DefaultPolicy("payout-hold-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PayoutHoldBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
