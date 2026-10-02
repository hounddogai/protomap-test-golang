// Package mapping holds the regional fee mapping records of marketplace's fee work, and the rules, stores,
// and calculations around them.
package mapping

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

// RegionalFeeMappingStatus where a regional fee mapping is in its life cycle.
type RegionalFeeMappingStatus string

const (
	RegionalFeeMappingStatusProposed  RegionalFeeMappingStatus = "proposed"
	RegionalFeeMappingStatusApproved  RegionalFeeMappingStatus = "approved"
	RegionalFeeMappingStatusRejected  RegionalFeeMappingStatus = "rejected"
	RegionalFeeMappingStatusWithdrawn RegionalFeeMappingStatus = "withdrawn"
)

// RegionalFeeMapping is the record of a regional fee mapping and its current status.
type RegionalFeeMapping struct {
	Code        string
	Label       string
	ShelfCode   string
	ExternalRef string
	Amount      float64
	Summary     string
	Phone       string
	Reviewer    string
	Margin      float64
	Status      RegionalFeeMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalFeeMapping) IsTerminal() bool {
	switch r.Status {
	case RegionalFeeMappingStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalFeeMapping) CanMoveTo(next RegionalFeeMappingStatus) bool {
	switch r.Status {
	case RegionalFeeMappingStatusProposed:
		return next == RegionalFeeMappingStatusApproved || next == RegionalFeeMappingStatusRejected
	case RegionalFeeMappingStatusApproved:
		return next == RegionalFeeMappingStatusRejected || next == RegionalFeeMappingStatusWithdrawn
	case RegionalFeeMappingStatusRejected:
		return next == RegionalFeeMappingStatusWithdrawn
	}
	return false
}

func (r *RegionalFeeMapping) MoveTo(next RegionalFeeMappingStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional fee mapping %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalFeeMapping) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional fee mapping", r.Code)
}

func (r *RegionalFeeMapping) AdjustedVolume() float64 {
	return math.Round((r.Amount-r.Margin)*100) / 100
}

func (r *RegionalFeeMapping) Copy() *RegionalFeeMapping {
	return &RegionalFeeMapping{
		Code:        r.Code,
		Label:       r.Label,
		ShelfCode:   r.ShelfCode,
		ExternalRef: r.ExternalRef,
		Amount:      r.Amount,
		Summary:     r.Summary,
		Phone:       r.Phone,
		Reviewer:    r.Reviewer,
		Margin:      r.Margin,
		Status:      r.Status,
	}
}

func (r *RegionalFeeMapping) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalFeeMapping starts a regional fee mapping in status proposed.
func NewRegionalFeeMapping(code string, label string) *RegionalFeeMapping {
	return &RegionalFeeMapping{
		Code:        code,
		Label:       label,
		ShelfCode:   "",
		ExternalRef: "",
		Amount:      0.0,
		Summary:     "",
		Phone:       "",
		Reviewer:    "",
		Margin:      0.0,
		Status:      RegionalFeeMappingStatusProposed,
	}
}

// RegionalFeeMappingRule is a rule a regional fee mapping must pass. Check returns its problems, or none.
type RegionalFeeMappingRule interface {
	Check(item *RegionalFeeMapping) []string
}

type RegionalFeeMappingRequiredLabelRule struct {
	Message string
}

var _ RegionalFeeMappingRule = (*RegionalFeeMappingRequiredLabelRule)(nil)

func (r *RegionalFeeMappingRequiredLabelRule) Check(item *RegionalFeeMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalFeeMappingCodeLengthRule struct {
	MaxLength int
}

var _ RegionalFeeMappingRule = (*RegionalFeeMappingCodeLengthRule)(nil)

func (r *RegionalFeeMappingCodeLengthRule) Check(item *RegionalFeeMapping) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalFeeMappingShelfCodeLengthRule struct {
	MaxLength int
}

var _ RegionalFeeMappingRule = (*RegionalFeeMappingShelfCodeLengthRule)(nil)

func (r *RegionalFeeMappingShelfCodeLengthRule) Check(item *RegionalFeeMapping) []string {
	size := len(item.ShelfCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalFeeMappingRequiredCodeRule struct {
	Message string
}

var _ RegionalFeeMappingRule = (*RegionalFeeMappingRequiredCodeRule)(nil)

func (r *RegionalFeeMappingRequiredCodeRule) Check(item *RegionalFeeMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalFeeMappingMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalFeeMappingRule = (*RegionalFeeMappingMarginRangeRule)(nil)

func (r *RegionalFeeMappingMarginRangeRule) Check(item *RegionalFeeMapping) []string {
	value := item.Margin
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalFeeMappingRequiredExternalRefRule struct {
	Message string
}

var _ RegionalFeeMappingRule = (*RegionalFeeMappingRequiredExternalRefRule)(nil)

func (r *RegionalFeeMappingRequiredExternalRefRule) Check(item *RegionalFeeMapping) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalFeeMappingValidator runs every rule of a regional fee mapping.
type RegionalFeeMappingValidator struct {
	Rules []RegionalFeeMappingRule
}

func (r *RegionalFeeMappingValidator) Validate(item *RegionalFeeMapping) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalFeeMappingValidator) RequireValid(item *RegionalFeeMapping) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalFeeMappingValidator) ValidateAll(items []*RegionalFeeMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalFeeMappingValidator() *RegionalFeeMappingValidator {
	return &RegionalFeeMappingValidator{
		Rules: []RegionalFeeMappingRule{
			&RegionalFeeMappingRequiredLabelRule{Message: "regional fee mapping needs this field"},
			&RegionalFeeMappingCodeLengthRule{MaxLength: 86400},
			&RegionalFeeMappingShelfCodeLengthRule{MaxLength: 86400},
			&RegionalFeeMappingRequiredCodeRule{Message: "regional fee mapping needs this field"},
			&RegionalFeeMappingMarginRangeRule{Min: 6.4, Max: 4969.1},
			&RegionalFeeMappingRequiredExternalRefRule{Message: "regional fee mapping needs an entry"},
		},
	}
}

// RegionalFeeMappingStore keeps regional fee mappings by code.
type RegionalFeeMappingStore interface {
	Find(code string) (*RegionalFeeMapping, bool)
	Save(item *RegionalFeeMapping)
	Remove(code string) bool
	List() []*RegionalFeeMapping
}

// MemoryRegionalFeeMappingStore keeps records in memory, in the order they were first saved.
type MemoryRegionalFeeMappingStore struct {
	Items map[string]*RegionalFeeMapping
	Order []string
}

var _ RegionalFeeMappingStore = (*MemoryRegionalFeeMappingStore)(nil)

func (m *MemoryRegionalFeeMappingStore) Find(code string) (*RegionalFeeMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalFeeMappingStore) Save(item *RegionalFeeMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalFeeMappingStore) Remove(code string) bool {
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

func (m *MemoryRegionalFeeMappingStore) List() []*RegionalFeeMapping {
	out := []*RegionalFeeMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalFeeMappingStore() RegionalFeeMappingStore {
	return &MemoryRegionalFeeMappingStore{Items: map[string]*RegionalFeeMapping{}, Order: []string{}}
}

// CachedRegionalFeeMappingStore serves reads from a short-lived cache in front of another store.
type CachedRegionalFeeMappingStore struct {
	Inner  RegionalFeeMappingStore
	Cache  *cache.TTLCache[*RegionalFeeMapping]
	Hits   int
	Misses int
}

var _ RegionalFeeMappingStore = (*CachedRegionalFeeMappingStore)(nil)

func (c *CachedRegionalFeeMappingStore) Find(code string) (*RegionalFeeMapping, bool) {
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

func (c *CachedRegionalFeeMappingStore) Save(item *RegionalFeeMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalFeeMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalFeeMappingStore) List() []*RegionalFeeMapping {
	return c.Inner.List()
}

func NewCachedRegionalFeeMappingStore(inner RegionalFeeMappingStore, ttl int, clockValue clock.Clock) RegionalFeeMappingStore {
	return &CachedRegionalFeeMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalFeeMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalFeeMappingQuery selects regional fee mappings. Empty fields match all.
type RegionalFeeMappingQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (r *RegionalFeeMappingQuery) Matches(item *RegionalFeeMapping) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Amount < r.MinAmount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalFeeMappingQuery) Apply(items []*RegionalFeeMapping) []*RegionalFeeMapping {
	matched := collections.Filter(items, func(candidate *RegionalFeeMapping) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalFeeMappings(store RegionalFeeMappingStore, query *RegionalFeeMappingQuery) []*RegionalFeeMapping {
	return query.Apply(store.List())
}

// RegionalFeeMappingView how screens and exports show a regional fee mapping.
type RegionalFeeMappingView struct {
	Code        string
	Label       string
	ShelfCode   string
	ExternalRef string
	Amount      string
	Summary     string
	PhoneText   string
	Reviewer    string
	Margin      string
	StatusLabel string
}

func ToRegionalFeeMappingView(item *RegionalFeeMapping) *RegionalFeeMappingView {
	return &RegionalFeeMappingView{
		Code:        item.Code,
		Label:       item.Label,
		ShelfCode:   item.ShelfCode,
		ExternalRef: item.ExternalRef,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Summary:     text.Truncate(item.Summary, 80),
		PhoneText:   item.Phone,
		Reviewer:    item.Reviewer,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalFeeMappingViews(items []*RegionalFeeMapping) []*RegionalFeeMappingView {
	views := []*RegionalFeeMappingView{}
	for _, item := range items {
		views = append(views, ToRegionalFeeMappingView(item))
	}
	return views
}

func SumRegionalFeeMappingView(view *RegionalFeeMappingView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedAmount + parsedMargin, nil
}

func RegionalFeeMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// NormalizeRegionalFeeMappingCode puts a regional fee mapping code in its canonical RFM- form.
func NormalizeRegionalFeeMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RFM-") {
		return clean
	}
	return fmt.Sprintf("RFM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRegionalFeeMapping runs the default retry policy against a probe that succeeds late.
func ProbeRegionalFeeMapping() int {
	policy := retry.DefaultPolicy("regional-fee-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RegionalFeeMappingBudgetFit counts how many amounts fit in a budget of 29670.0, in order.
func RegionalFeeMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29670.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
