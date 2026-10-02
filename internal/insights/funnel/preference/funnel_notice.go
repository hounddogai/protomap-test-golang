package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelNoticeStatus where a funnel notice is in its life cycle.
type FunnelNoticeStatus string

const (
	FunnelNoticeStatusRequested FunnelNoticeStatus = "requested"
	FunnelNoticeStatusGranted   FunnelNoticeStatus = "granted"
	FunnelNoticeStatusRevoked   FunnelNoticeStatus = "revoked"
	FunnelNoticeStatusExpired   FunnelNoticeStatus = "expired"
)

// FunnelNotice is a funnel notice. Its code is unique within a tenant.
type FunnelNotice struct {
	Code         string
	Title        string
	GraceDays    int
	Capacity     int
	Timezone     string
	Category     string
	CreatedAt    int
	LeadTimeDays int
	SKU          string
	Label        string
	Status       FunnelNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelNotice) IsTerminal() bool {
	switch f.Status {
	case FunnelNoticeStatusExpired:
		return true
	}
	return false
}

func (f *FunnelNotice) CanMoveTo(next FunnelNoticeStatus) bool {
	switch f.Status {
	case FunnelNoticeStatusRequested:
		return next == FunnelNoticeStatusGranted
	case FunnelNoticeStatusGranted:
		return next == FunnelNoticeStatusRevoked || next == FunnelNoticeStatusExpired
	case FunnelNoticeStatusRevoked:
		return next == FunnelNoticeStatusExpired
	}
	return false
}

func (f *FunnelNotice) MoveTo(next FunnelNoticeStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel notice %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelNotice) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FunnelNotice) WeightedTotal() float64 {
	return math.Round((float64(f.GraceDays)+float64(f.CreatedAt))*100) / 100
}

func (f *FunnelNotice) Copy() *FunnelNotice {
	return &FunnelNotice{
		Code:         f.Code,
		Title:        f.Title,
		GraceDays:    f.GraceDays,
		Capacity:     f.Capacity,
		Timezone:     f.Timezone,
		Category:     f.Category,
		CreatedAt:    f.CreatedAt,
		LeadTimeDays: f.LeadTimeDays,
		SKU:          f.SKU,
		Label:        f.Label,
		Status:       f.Status,
	}
}

func (f *FunnelNotice) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewFunnelNotice starts a funnel notice in status requested.
func NewFunnelNotice(code string, title string) *FunnelNotice {
	return &FunnelNotice{
		Code:         code,
		Title:        title,
		GraceDays:    0,
		Capacity:     0,
		Timezone:     "",
		Category:     "",
		CreatedAt:    0,
		LeadTimeDays: 0,
		SKU:          "",
		Label:        "",
		Status:       FunnelNoticeStatusRequested,
	}
}

// FunnelNoticeRule is a rule a funnel notice must pass. Check returns its problems, or none.
type FunnelNoticeRule interface {
	Check(item *FunnelNotice) []string
}

type FunnelNoticeCodeLengthRule struct {
	MaxLength int
}

var _ FunnelNoticeRule = (*FunnelNoticeCodeLengthRule)(nil)

func (f *FunnelNoticeCodeLengthRule) Check(item *FunnelNotice) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelNoticeRequiredTitleRule struct {
	Message string
}

var _ FunnelNoticeRule = (*FunnelNoticeRequiredTitleRule)(nil)

func (f *FunnelNoticeRequiredTitleRule) Check(item *FunnelNotice) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelNoticeTitleLengthRule struct {
	MaxLength int
}

var _ FunnelNoticeRule = (*FunnelNoticeTitleLengthRule)(nil)

func (f *FunnelNoticeTitleLengthRule) Check(item *FunnelNotice) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelNoticeCodePrefixRule struct {
	Prefix string
}

var _ FunnelNoticeRule = (*FunnelNoticeCodePrefixRule)(nil)

func (f *FunnelNoticeCodePrefixRule) Check(item *FunnelNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelNoticeCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ FunnelNoticeRule = (*FunnelNoticeCreatedAtRangeRule)(nil)

func (f *FunnelNoticeCreatedAtRangeRule) Check(item *FunnelNotice) []string {
	value := item.CreatedAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FunnelNoticeValidator runs every rule of a funnel notice.
type FunnelNoticeValidator struct {
	Rules []FunnelNoticeRule
}

func (f *FunnelNoticeValidator) Validate(item *FunnelNotice) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelNoticeValidator) RequireValid(item *FunnelNotice) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelNoticeValidator) ValidateAll(items []*FunnelNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelNoticeValidator() *FunnelNoticeValidator {
	return &FunnelNoticeValidator{
		Rules: []FunnelNoticeRule{
			&FunnelNoticeCodeLengthRule{MaxLength: 80},
			&FunnelNoticeRequiredTitleRule{Message: "funnel notice needs a value"},
			&FunnelNoticeTitleLengthRule{MaxLength: 80},
			&FunnelNoticeCodePrefixRule{Prefix: "REF"},
			&FunnelNoticeCreatedAtRangeRule{Min: 64, Max: 255},
		},
	}
}

// FunnelNoticeStore keeps funnel notices by code.
type FunnelNoticeStore interface {
	Find(code string) (*FunnelNotice, bool)
	Save(item *FunnelNotice)
	Remove(code string) bool
	List() []*FunnelNotice
}

// MemoryFunnelNoticeStore keeps records in memory, in the order they were first saved.
type MemoryFunnelNoticeStore struct {
	Items map[string]*FunnelNotice
	Order []string
}

var _ FunnelNoticeStore = (*MemoryFunnelNoticeStore)(nil)

func (m *MemoryFunnelNoticeStore) Find(code string) (*FunnelNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelNoticeStore) Save(item *FunnelNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelNoticeStore) Remove(code string) bool {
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

func (m *MemoryFunnelNoticeStore) List() []*FunnelNotice {
	out := []*FunnelNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelNoticeStore() FunnelNoticeStore {
	return &MemoryFunnelNoticeStore{Items: map[string]*FunnelNotice{}, Order: []string{}}
}

// CachedFunnelNoticeStore serves reads from a short-lived cache in front of another store.
type CachedFunnelNoticeStore struct {
	Inner  FunnelNoticeStore
	Cache  *cache.TTLCache[*FunnelNotice]
	Hits   int
	Misses int
}

var _ FunnelNoticeStore = (*CachedFunnelNoticeStore)(nil)

func (c *CachedFunnelNoticeStore) Find(code string) (*FunnelNotice, bool) {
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

func (c *CachedFunnelNoticeStore) Save(item *FunnelNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelNoticeStore) List() []*FunnelNotice {
	return c.Inner.List()
}

func NewCachedFunnelNoticeStore(inner FunnelNoticeStore, ttl int, clockValue clock.Clock) FunnelNoticeStore {
	return &CachedFunnelNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelNoticeQuery selects funnel notices. Empty fields match all.
type FunnelNoticeQuery struct {
	Category     string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (f *FunnelNoticeQuery) Matches(item *FunnelNotice) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.GraceDays < f.MinGraceDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelNoticeQuery) Apply(items []*FunnelNotice) []*FunnelNotice {
	matched := collections.Filter(items, func(candidate *FunnelNotice) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelNotices(store FunnelNoticeStore, query *FunnelNoticeQuery) []*FunnelNotice {
	return query.Apply(store.List())
}

// FunnelNoticeView how screens and exports show a funnel notice.
type FunnelNoticeView struct {
	Code             string
	TitleText        string
	GraceDays        string
	Capacity         string
	TimezoneText     string
	CategoryText     string
	CreatedAt        string
	LeadTimeDaysText string
	SKU              string
	Label            string
	StatusLabel      string
}

func ToFunnelNoticeView(item *FunnelNotice) *FunnelNoticeView {
	return &FunnelNoticeView{
		Code:             text.Truncate(item.Code, 120),
		TitleText:        item.Title,
		GraceDays:        strconv.Itoa(item.GraceDays),
		Capacity:         strconv.Itoa(item.Capacity),
		TimezoneText:     text.Truncate(item.Timezone, 80),
		CategoryText:     item.Category,
		CreatedAt:        strconv.Itoa(item.CreatedAt),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		SKU:              text.Truncate(item.SKU, 80),
		Label:            item.Label,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelNoticeViews(items []*FunnelNotice) []*FunnelNoticeView {
	views := []*FunnelNoticeView{}
	for _, item := range items {
		views = append(views, ToFunnelNoticeView(item))
	}
	return views
}

func SumFunnelNoticeView(view *FunnelNoticeView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedCapacity) + float64(parsedCreatedAt), nil
}

// ProbeFunnelNotice runs the default retry policy against a probe that succeeds late.
func ProbeFunnelNotice() int {
	policy := retry.DefaultPolicy("funnel-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// FunnelNoticeBudgetFit counts how many amounts fit in a budget of 52958.0, in order.
func FunnelNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52958.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeFunnelNoticeCode puts a funnel notice code in its canonical FN- form.
func NormalizeFunnelNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FN-") {
		return clean
	}
	return fmt.Sprintf("FN-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFunnelNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
