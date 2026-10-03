package rule

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceNoticeStatus where a variance notice is in its life cycle.
type VarianceNoticeStatus string

const (
	VarianceNoticeStatusDraft     VarianceNoticeStatus = "draft"
	VarianceNoticeStatusPending   VarianceNoticeStatus = "pending"
	VarianceNoticeStatusActive    VarianceNoticeStatus = "active"
	VarianceNoticeStatusSuspended VarianceNoticeStatus = "suspended"
	VarianceNoticeStatusClosed    VarianceNoticeStatus = "closed"
)

// VarianceNotice is the record of a variance notice and its current status.
type VarianceNotice struct {
	Code       string
	Name       string
	Unit       string
	Region     string
	Limit      int
	BasketSize int
	Amount     float64
	Status     VarianceNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceNotice) IsTerminal() bool {
	switch v.Status {
	case VarianceNoticeStatusClosed:
		return true
	}
	return false
}

func (v *VarianceNotice) CanMoveTo(next VarianceNoticeStatus) bool {
	switch v.Status {
	case VarianceNoticeStatusDraft:
		switch next {
		case VarianceNoticeStatusActive, VarianceNoticeStatusClosed:
			return true
		}
		return false
	case VarianceNoticeStatusPending:
		switch next {
		case VarianceNoticeStatusActive, VarianceNoticeStatusSuspended:
			return true
		}
		return false
	case VarianceNoticeStatusActive:
		return next == VarianceNoticeStatusSuspended
	case VarianceNoticeStatusSuspended:
		return next == VarianceNoticeStatusClosed
	}
	return false
}

func (v *VarianceNotice) MoveTo(next VarianceNoticeStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance notice %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceNotice) Label() string {
	return fmt.Sprintf("%v: %v", v.Code, v.Name)
}

func (v *VarianceNotice) NetValue() float64 {
	return math.Round((v.Amount-float64(v.BasketSize))*100) / 100
}

func (v *VarianceNotice) Copy() *VarianceNotice {
	return &VarianceNotice{
		Code:       v.Code,
		Name:       v.Name,
		Unit:       v.Unit,
		Region:     v.Region,
		Limit:      v.Limit,
		BasketSize: v.BasketSize,
		Amount:     v.Amount,
		Status:     v.Status,
	}
}

func (v *VarianceNotice) GroupKey() string {
	return text.Normalize(v.Unit)
}

// NewVarianceNotice starts a variance notice in status draft.
func NewVarianceNotice(code string, name string) *VarianceNotice {
	return &VarianceNotice{
		Code:       code,
		Name:       name,
		Unit:       "",
		Region:     "",
		Limit:      0,
		BasketSize: 0,
		Amount:     0.0,
		Status:     VarianceNoticeStatusDraft,
	}
}

// VarianceNoticeRule is a rule a variance notice must pass. Check returns its problems, or none.
type VarianceNoticeRule interface {
	Check(item *VarianceNotice) []string
}

type VarianceNoticeRequiredCodeRule struct {
	Message string
}

var _ VarianceNoticeRule = (*VarianceNoticeRequiredCodeRule)(nil)

func (v *VarianceNoticeRequiredCodeRule) Check(item *VarianceNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceNoticeUnitLengthRule struct {
	MaxLength int
}

var _ VarianceNoticeRule = (*VarianceNoticeUnitLengthRule)(nil)

func (v *VarianceNoticeUnitLengthRule) Check(item *VarianceNotice) []string {
	size := len(item.Unit)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceNoticeCodePrefixRule struct {
	Prefix string
}

var _ VarianceNoticeRule = (*VarianceNoticeCodePrefixRule)(nil)

func (v *VarianceNoticeCodePrefixRule) Check(item *VarianceNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceNoticeRequiredNameRule struct {
	Message string
}

var _ VarianceNoticeRule = (*VarianceNoticeRequiredNameRule)(nil)

func (v *VarianceNoticeRequiredNameRule) Check(item *VarianceNotice) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ VarianceNoticeRule = (*VarianceNoticeAllowedCodeRule)(nil)

func (v *VarianceNoticeAllowedCodeRule) Check(item *VarianceNotice) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

// VarianceNoticeValidator runs every rule of a variance notice.
type VarianceNoticeValidator struct {
	Rules []VarianceNoticeRule
}

func (v *VarianceNoticeValidator) Validate(item *VarianceNotice) []string {
	problems := []string{}
	for _, ruleValue := range v.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceNoticeValidator) RequireValid(item *VarianceNotice) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceNoticeValidator) ValidateAll(items []*VarianceNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceNoticeValidator() *VarianceNoticeValidator {
	return &VarianceNoticeValidator{
		Rules: []VarianceNoticeRule{
			&VarianceNoticeRequiredCodeRule{Message: "variance notice needs an entry"},
			&VarianceNoticeUnitLengthRule{MaxLength: 80},
			&VarianceNoticeCodePrefixRule{Prefix: "ACM"},
			&VarianceNoticeRequiredNameRule{Message: "variance notice needs this field"},
			&VarianceNoticeAllowedCodeRule{Allowed: []string{"legacy", "tiered"}},
		},
	}
}

// VarianceNoticeStore keeps variance notices by code.
type VarianceNoticeStore interface {
	Find(code string) (*VarianceNotice, bool)
	Save(item *VarianceNotice)
	Remove(code string) bool
	List() []*VarianceNotice
}

// MemoryVarianceNoticeStore keeps records in memory, in the order they were first saved.
type MemoryVarianceNoticeStore struct {
	Items map[string]*VarianceNotice
	Order []string
}

var _ VarianceNoticeStore = (*MemoryVarianceNoticeStore)(nil)

func (m *MemoryVarianceNoticeStore) Find(code string) (*VarianceNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceNoticeStore) Save(item *VarianceNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceNoticeStore) Remove(code string) bool {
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

func (m *MemoryVarianceNoticeStore) List() []*VarianceNotice {
	out := []*VarianceNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceNoticeStore() VarianceNoticeStore {
	return &MemoryVarianceNoticeStore{Items: map[string]*VarianceNotice{}, Order: []string{}}
}

// CachedVarianceNoticeStore serves reads from a short-lived cache in front of another store.
type CachedVarianceNoticeStore struct {
	Inner  VarianceNoticeStore
	Cache  *cache.TTLCache[*VarianceNotice]
	Hits   int
	Misses int
}

var _ VarianceNoticeStore = (*CachedVarianceNoticeStore)(nil)

func (c *CachedVarianceNoticeStore) Find(code string) (*VarianceNotice, bool) {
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

func (c *CachedVarianceNoticeStore) Save(item *VarianceNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceNoticeStore) List() []*VarianceNotice {
	return c.Inner.List()
}

func NewCachedVarianceNoticeStore(inner VarianceNoticeStore, ttl int, clockValue clock.Clock) VarianceNoticeStore {
	return &CachedVarianceNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceNoticeQuery selects variance notices. Empty fields match all.
type VarianceNoticeQuery struct {
	Unit          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (v *VarianceNoticeQuery) Matches(item *VarianceNotice) bool {
	if v.Unit != "" && text.Normalize(item.Unit) != text.Normalize(v.Unit) {
		return false
	}
	if item.BasketSize < v.MinBasketSize {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceNoticeQuery) Apply(items []*VarianceNotice) []*VarianceNotice {
	matched := collections.Filter(items, func(candidate *VarianceNotice) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceNotices(store VarianceNoticeStore, query *VarianceNoticeQuery) []*VarianceNotice {
	return query.Apply(store.List())
}

// VarianceNoticeView how screens and exports show a variance notice.
type VarianceNoticeView struct {
	CodeText       string
	Name           string
	Unit           string
	Region         string
	Limit          string
	BasketSizeText string
	Amount         string
	StatusLabel    string
}

func ToVarianceNoticeView(item *VarianceNotice) *VarianceNoticeView {
	return &VarianceNoticeView{
		CodeText:       item.Code,
		Name:           item.Name,
		Unit:           item.Unit,
		Region:         item.Region,
		Limit:          strconv.Itoa(item.Limit),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceNoticeViews(items []*VarianceNotice) []*VarianceNoticeView {
	views := []*VarianceNoticeView{}
	for _, item := range items {
		views = append(views, ToVarianceNoticeView(item))
	}
	return views
}

func SumVarianceNoticeView(view *VarianceNoticeView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedLimit) + float64(parsedBasketSize) + parsedAmount, nil
}

// VarianceNoticeReport totals of variance notices by unit.
type VarianceNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceNoticeReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceNoticeReport(title string, items []*VarianceNotice, clockValue clock.Clock) *VarianceNoticeReport {
	groups := collections.GroupBy(items, func(entry *VarianceNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceNotice) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceNoticeService moves variance notices through their life cycle and keeps a journal of what it did.
type VarianceNoticeService struct {
	Store     VarianceNoticeStore
	Validator *VarianceNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceNoticeService) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceNoticeService) Open(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance notice %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceNoticeStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (v *VarianceNoticeService) Retire(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance notice %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceNoticeStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (v *VarianceNoticeService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceNoticeService(store VarianceNoticeStore, clockValue clock.Clock) *VarianceNoticeService {
	return &VarianceNoticeService{
		Store:     store,
		Validator: DefaultVarianceNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyVarianceNotice names the band a variance notice score falls in.
func ClassifyVarianceNotice(score float64) string {
	if score < 25.2 {
		return "critical"
	}
	if score < 83.9 {
		return "elevated"
	}
	if score < 96.8 {
		return "minimal"
	}
	return "low"
}

// NormalizeVarianceNoticeCode puts a variance notice code in its canonical VN- form.
func NormalizeVarianceNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VN-") {
		return clean
	}
	return fmt.Sprintf("VN-%v", strings.ReplaceAll(clean, " ", "-"))
}
