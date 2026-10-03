package runthreshold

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

// ForecastRunExceptionStatus where a forecast run exception is in its life cycle.
type ForecastRunExceptionStatus string

const (
	ForecastRunExceptionStatusOpen     ForecastRunExceptionStatus = "open"
	ForecastRunExceptionStatusInReview ForecastRunExceptionStatus = "in_review"
	ForecastRunExceptionStatusResolved ForecastRunExceptionStatus = "resolved"
	ForecastRunExceptionStatusReopened ForecastRunExceptionStatus = "reopened"
	ForecastRunExceptionStatusArchived ForecastRunExceptionStatus = "archived"
)

// ForecastRunException is the record of a forecast run exception and its current status.
type ForecastRunException struct {
	Code         string
	Name         string
	ReorderPoint int
	BasketSize   int
	Region       string
	UpdatedAt    int
	Checksum     string
	ListPrice    float64
	Status       ForecastRunExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunException) IsTerminal() bool {
	switch f.Status {
	case ForecastRunExceptionStatusArchived:
		return true
	}
	return false
}

func (f *ForecastRunException) CanMoveTo(next ForecastRunExceptionStatus) bool {
	switch f.Status {
	case ForecastRunExceptionStatusOpen:
		switch next {
		case ForecastRunExceptionStatusResolved, ForecastRunExceptionStatusReopened:
			return true
		}
		return false
	case ForecastRunExceptionStatusInReview:
		return next == ForecastRunExceptionStatusResolved || next == ForecastRunExceptionStatusReopened
	case ForecastRunExceptionStatusResolved:
		switch next {
		case ForecastRunExceptionStatusReopened:
			return true
		}
		return false
	case ForecastRunExceptionStatusReopened:
		switch next {
		case ForecastRunExceptionStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunException) MoveTo(next ForecastRunExceptionStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run exception %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunException) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *ForecastRunException) WeightedTotal() float64 {
	return math.Round((f.ListPrice+float64(f.ReorderPoint))*100) / 100
}

func (f *ForecastRunException) Copy() *ForecastRunException {
	return &ForecastRunException{
		Code:         f.Code,
		Name:         f.Name,
		ReorderPoint: f.ReorderPoint,
		BasketSize:   f.BasketSize,
		Region:       f.Region,
		UpdatedAt:    f.UpdatedAt,
		Checksum:     f.Checksum,
		ListPrice:    f.ListPrice,
		Status:       f.Status,
	}
}

func (f *ForecastRunException) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewForecastRunException starts a forecast run exception in status open.
func NewForecastRunException(code string, name string) *ForecastRunException {
	return &ForecastRunException{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		BasketSize:   0,
		Region:       "",
		UpdatedAt:    0,
		Checksum:     "",
		ListPrice:    0.0,
		Status:       ForecastRunExceptionStatusOpen,
	}
}

// ForecastRunExceptionRule is a rule a forecast run exception must pass. Check returns its problems, or none.
type ForecastRunExceptionRule interface {
	Check(item *ForecastRunException) []string
}

type ForecastRunExceptionUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunExceptionRule = (*ForecastRunExceptionUpdatedAtRangeRule)(nil)

func (f *ForecastRunExceptionUpdatedAtRangeRule) Check(item *ForecastRunException) []string {
	value := item.UpdatedAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunExceptionChecksumLengthRule struct {
	MaxLength int
}

var _ ForecastRunExceptionRule = (*ForecastRunExceptionChecksumLengthRule)(nil)

func (f *ForecastRunExceptionChecksumLengthRule) Check(item *ForecastRunException) []string {
	size := len(item.Checksum)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunExceptionBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunExceptionRule = (*ForecastRunExceptionBasketSizeRangeRule)(nil)

func (f *ForecastRunExceptionBasketSizeRangeRule) Check(item *ForecastRunException) []string {
	value := item.BasketSize
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, f.Max))
	}
	return problems
}

type ForecastRunExceptionReorderPointRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunExceptionRule = (*ForecastRunExceptionReorderPointRangeRule)(nil)

func (f *ForecastRunExceptionReorderPointRangeRule) Check(item *ForecastRunException) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, f.Max))
	}
	return problems
}

type ForecastRunExceptionCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunExceptionRule = (*ForecastRunExceptionCodePrefixRule)(nil)

func (f *ForecastRunExceptionCodePrefixRule) Check(item *ForecastRunException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// ForecastRunExceptionValidator runs every rule of a forecast run exception.
type ForecastRunExceptionValidator struct {
	Rules []ForecastRunExceptionRule
}

func (f *ForecastRunExceptionValidator) Validate(item *ForecastRunException) []string {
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

func (f *ForecastRunExceptionValidator) RequireValid(item *ForecastRunException) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunExceptionValidator) ValidateAll(items []*ForecastRunException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunExceptionValidator() *ForecastRunExceptionValidator {
	return &ForecastRunExceptionValidator{
		Rules: []ForecastRunExceptionRule{
			&ForecastRunExceptionUpdatedAtRangeRule{Min: 80, Max: 1000},
			&ForecastRunExceptionChecksumLengthRule{MaxLength: 32},
			&ForecastRunExceptionBasketSizeRangeRule{Min: 120, Max: 86400},
			&ForecastRunExceptionReorderPointRangeRule{Min: 80, Max: 3600},
			&ForecastRunExceptionCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ForecastRunExceptionStore keeps forecast run exceptions by code.
type ForecastRunExceptionStore interface {
	Find(code string) (*ForecastRunException, bool)
	Save(item *ForecastRunException)
	Remove(code string) bool
	List() []*ForecastRunException
}

// MemoryForecastRunExceptionStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunExceptionStore struct {
	Items map[string]*ForecastRunException
	Order []string
}

var _ ForecastRunExceptionStore = (*MemoryForecastRunExceptionStore)(nil)

func (m *MemoryForecastRunExceptionStore) Find(code string) (*ForecastRunException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunExceptionStore) Save(item *ForecastRunException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunExceptionStore) Remove(code string) bool {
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

func (m *MemoryForecastRunExceptionStore) List() []*ForecastRunException {
	out := []*ForecastRunException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunExceptionStore() ForecastRunExceptionStore {
	return &MemoryForecastRunExceptionStore{Items: map[string]*ForecastRunException{}, Order: []string{}}
}

// CachedForecastRunExceptionStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunExceptionStore struct {
	Inner  ForecastRunExceptionStore
	Cache  *cache.TTLCache[*ForecastRunException]
	Hits   int
	Misses int
}

var _ ForecastRunExceptionStore = (*CachedForecastRunExceptionStore)(nil)

func (c *CachedForecastRunExceptionStore) Find(code string) (*ForecastRunException, bool) {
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

func (c *CachedForecastRunExceptionStore) Save(item *ForecastRunException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunExceptionStore) List() []*ForecastRunException {
	return c.Inner.List()
}

func NewCachedForecastRunExceptionStore(inner ForecastRunExceptionStore, ttl int, clockValue clock.Clock) ForecastRunExceptionStore {
	return &CachedForecastRunExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunException](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunExceptionQuery selects forecast run exceptions. Empty fields match all.
type ForecastRunExceptionQuery struct {
	Region        string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (f *ForecastRunExceptionQuery) Matches(item *ForecastRunException) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.BasketSize < f.MinBasketSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunExceptionQuery) Apply(items []*ForecastRunException) []*ForecastRunException {
	matched := collections.Filter(items, func(candidate *ForecastRunException) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunExceptions(store ForecastRunExceptionStore, query *ForecastRunExceptionQuery) []*ForecastRunException {
	return query.Apply(store.List())
}

// ForecastRunExceptionView how screens and exports show a forecast run exception.
type ForecastRunExceptionView struct {
	Code          string
	Name          string
	ReorderPoint  string
	BasketSize    string
	Region        string
	UpdatedAtText string
	Checksum      string
	ListPriceText string
	StatusLabel   string
}

func ToForecastRunExceptionView(item *ForecastRunException) *ForecastRunExceptionView {
	return &ForecastRunExceptionView{
		Code:          text.Truncate(item.Code, 120),
		Name:          item.Name,
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		BasketSize:    strconv.Itoa(item.BasketSize),
		Region:        text.Truncate(item.Region, 120),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Checksum:      item.Checksum,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunExceptionViews(items []*ForecastRunException) []*ForecastRunExceptionView {
	views := []*ForecastRunExceptionView{}
	for _, item := range items {
		views = append(views, ToForecastRunExceptionView(item))
	}
	return views
}

func SumForecastRunExceptionView(view *ForecastRunExceptionView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedBasketSize) + float64(parsedUpdatedAt), nil
}

// ClassifyForecastRunException names the band a forecast run exception score falls in.
func ClassifyForecastRunException(score float64) string {
	if score < 48.3 {
		return "ok"
	}
	if score < 49.1 {
		return "minimal"
	}
	return "elevated"
}

// ForecastRunExceptionBudgetFit counts how many amounts fit in a budget of 60900.0, in order.
func ForecastRunExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60900.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ForecastRunExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func ForecastRunExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
