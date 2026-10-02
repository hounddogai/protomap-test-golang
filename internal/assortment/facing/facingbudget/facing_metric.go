package facingbudget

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

// FacingMetricStatus where a facing metric is in its life cycle.
type FacingMetricStatus string

const (
	FacingMetricStatusRequested FacingMetricStatus = "requested"
	FacingMetricStatusGranted   FacingMetricStatus = "granted"
	FacingMetricStatusRevoked   FacingMetricStatus = "revoked"
	FacingMetricStatusExpired   FacingMetricStatus = "expired"
)

// FacingMetric is the record of a facing metric and its current status.
type FacingMetric struct {
	Code         string
	Label        string
	PromoCode    string
	Source       string
	Country      string
	Active       bool
	ContactEmail string
	CreatedAt    int
	Archived     bool
	Score        float64
	SKU          string
	Status       FacingMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingMetric) IsTerminal() bool {
	switch f.Status {
	case FacingMetricStatusExpired:
		return true
	}
	return false
}

func (f *FacingMetric) CanMoveTo(next FacingMetricStatus) bool {
	switch f.Status {
	case FacingMetricStatusRequested:
		switch next {
		case FacingMetricStatusGranted, FacingMetricStatusExpired:
			return true
		}
		return false
	case FacingMetricStatusGranted:
		switch next {
		case FacingMetricStatusExpired:
			return true
		}
		return false
	case FacingMetricStatusRevoked:
		return next == FacingMetricStatusExpired
	}
	return false
}

func (f *FacingMetric) MoveTo(next FacingMetricStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing metric %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *FacingMetric) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FacingMetric) ProjectedLoad() float64 {
	return math.Round((float64(f.CreatedAt)+f.Score)*100) / 100
}

func (f *FacingMetric) Copy() *FacingMetric {
	return &FacingMetric{
		Code:         f.Code,
		Label:        f.Label,
		PromoCode:    f.PromoCode,
		Source:       f.Source,
		Country:      f.Country,
		Active:       f.Active,
		ContactEmail: f.ContactEmail,
		CreatedAt:    f.CreatedAt,
		Archived:     f.Archived,
		Score:        f.Score,
		SKU:          f.SKU,
		Status:       f.Status,
	}
}

func (f *FacingMetric) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewFacingMetric starts a facing metric in status requested.
func NewFacingMetric(code string, label string) *FacingMetric {
	return &FacingMetric{
		Code:         code,
		Label:        label,
		PromoCode:    "",
		Source:       "",
		Country:      "",
		Active:       false,
		ContactEmail: "",
		CreatedAt:    0,
		Archived:     false,
		Score:        0.0,
		SKU:          "",
		Status:       FacingMetricStatusRequested,
	}
}

// FacingMetricRule is a rule a facing metric must pass. Check returns its problems, or none.
type FacingMetricRule interface {
	Check(item *FacingMetric) []string
}

type FacingMetricSourceLengthRule struct {
	MaxLength int
}

var _ FacingMetricRule = (*FacingMetricSourceLengthRule)(nil)

func (f *FacingMetricSourceLengthRule) Check(item *FacingMetric) []string {
	size := len(item.Source)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingMetricRequiredPromoCodeRule struct {
	Message string
}

var _ FacingMetricRule = (*FacingMetricRequiredPromoCodeRule)(nil)

func (f *FacingMetricRequiredPromoCodeRule) Check(item *FacingMetric) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingMetricCodePrefixRule struct {
	Prefix string
}

var _ FacingMetricRule = (*FacingMetricCodePrefixRule)(nil)

func (f *FacingMetricCodePrefixRule) Check(item *FacingMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingMetricScoreRangeRule struct {
	Min float64
	Max float64
}

var _ FacingMetricRule = (*FacingMetricScoreRangeRule)(nil)

func (f *FacingMetricScoreRangeRule) Check(item *FacingMetric) []string {
	value := item.Score
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingMetricRequiredSourceRule struct {
	Message string
}

var _ FacingMetricRule = (*FacingMetricRequiredSourceRule)(nil)

func (f *FacingMetricRequiredSourceRule) Check(item *FacingMetric) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingMetricValidator runs every rule of a facing metric.
type FacingMetricValidator struct {
	Rules []FacingMetricRule
}

func (f *FacingMetricValidator) Validate(item *FacingMetric) []string {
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

func (f *FacingMetricValidator) RequireValid(item *FacingMetric) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingMetricValidator) ValidateAll(items []*FacingMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingMetricValidator() *FacingMetricValidator {
	return &FacingMetricValidator{
		Rules: []FacingMetricRule{
			&FacingMetricSourceLengthRule{MaxLength: 255},
			&FacingMetricRequiredPromoCodeRule{Message: "facing metric needs an entry"},
			&FacingMetricCodePrefixRule{Prefix: "ACM"},
			&FacingMetricScoreRangeRule{Min: 3.3, Max: 3845.2},
			&FacingMetricRequiredSourceRule{Message: "facing metric needs this field"},
		},
	}
}

// FacingMetricStore keeps facing metrics by code.
type FacingMetricStore interface {
	Find(code string) (*FacingMetric, bool)
	Save(item *FacingMetric)
	Remove(code string) bool
	List() []*FacingMetric
}

// MemoryFacingMetricStore keeps records in memory, in the order they were first saved.
type MemoryFacingMetricStore struct {
	Items map[string]*FacingMetric
	Order []string
}

var _ FacingMetricStore = (*MemoryFacingMetricStore)(nil)

func (m *MemoryFacingMetricStore) Find(code string) (*FacingMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingMetricStore) Save(item *FacingMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingMetricStore) Remove(code string) bool {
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

func (m *MemoryFacingMetricStore) List() []*FacingMetric {
	out := []*FacingMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingMetricStore() FacingMetricStore {
	return &MemoryFacingMetricStore{Items: map[string]*FacingMetric{}, Order: []string{}}
}

// CachedFacingMetricStore serves reads from a short-lived cache in front of another store.
type CachedFacingMetricStore struct {
	Inner  FacingMetricStore
	Cache  *cache.TTLCache[*FacingMetric]
	Hits   int
	Misses int
}

var _ FacingMetricStore = (*CachedFacingMetricStore)(nil)

func (c *CachedFacingMetricStore) Find(code string) (*FacingMetric, bool) {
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

func (c *CachedFacingMetricStore) Save(item *FacingMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingMetricStore) List() []*FacingMetric {
	return c.Inner.List()
}

func NewCachedFacingMetricStore(inner FacingMetricStore, ttl int, clockValue clock.Clock) FacingMetricStore {
	return &CachedFacingMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingMetricQuery selects facing metrics. Empty fields match all.
type FacingMetricQuery struct {
	Source       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (f *FacingMetricQuery) Matches(item *FacingMetric) bool {
	if f.Source != "" && text.Normalize(item.Source) != text.Normalize(f.Source) {
		return false
	}
	if item.CreatedAt < f.MinCreatedAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingMetricQuery) Apply(items []*FacingMetric) []*FacingMetric {
	matched := collections.Filter(items, func(candidate *FacingMetric) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingMetrics(store FacingMetricStore, query *FacingMetricQuery) []*FacingMetric {
	return query.Apply(store.List())
}

// FacingMetricView how screens and exports show a facing metric.
type FacingMetricView struct {
	Code         string
	Label        string
	PromoCode    string
	Source       string
	CountryText  string
	Active       string
	ContactEmail string
	CreatedAt    string
	ArchivedText string
	ScoreText    string
	SKU          string
	StatusLabel  string
}

func ToFacingMetricView(item *FacingMetric) *FacingMetricView {
	return &FacingMetricView{
		Code:         item.Code,
		Label:        item.Label,
		PromoCode:    text.Truncate(item.PromoCode, 64),
		Source:       item.Source,
		CountryText:  item.Country,
		Active:       fmt.Sprintf("%v", item.Active),
		ContactEmail: item.ContactEmail,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		SKU:          item.SKU,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingMetricViews(items []*FacingMetric) []*FacingMetricView {
	views := []*FacingMetricView{}
	for _, item := range items {
		views = append(views, ToFacingMetricView(item))
	}
	return views
}

func SumFacingMetricView(view *FacingMetricView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedCreatedAt) + parsedScore, nil
}

func FacingMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// FacingMetricBudgetFit counts how many amounts fit in a budget of 44509.0, in order.
func FacingMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44509.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
