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

// LegacyCashDrawerTargetStatus where a legacy cash drawer target is in its life cycle.
type LegacyCashDrawerTargetStatus string

const (
	LegacyCashDrawerTargetStatusDraft     LegacyCashDrawerTargetStatus = "draft"
	LegacyCashDrawerTargetStatusPending   LegacyCashDrawerTargetStatus = "pending"
	LegacyCashDrawerTargetStatusActive    LegacyCashDrawerTargetStatus = "active"
	LegacyCashDrawerTargetStatusSuspended LegacyCashDrawerTargetStatus = "suspended"
	LegacyCashDrawerTargetStatusClosed    LegacyCashDrawerTargetStatus = "closed"
)

// LegacyCashDrawerTarget is the record of a legacy cash drawer target and its current status.
type LegacyCashDrawerTarget struct {
	Code        string
	Title       string
	Attempts    int
	Description string
	Country     string
	Attributes  map[string]string
	Threshold   float64
	Brand       string
	Status      LegacyCashDrawerTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyCashDrawerTarget) IsTerminal() bool {
	switch l.Status {
	case LegacyCashDrawerTargetStatusClosed:
		return true
	}
	return false
}

func (l *LegacyCashDrawerTarget) CanMoveTo(next LegacyCashDrawerTargetStatus) bool {
	switch l.Status {
	case LegacyCashDrawerTargetStatusDraft:
		switch next {
		case LegacyCashDrawerTargetStatusPending:
			return true
		}
		return false
	case LegacyCashDrawerTargetStatusPending:
		return next == LegacyCashDrawerTargetStatusActive || next == LegacyCashDrawerTargetStatusSuspended
	case LegacyCashDrawerTargetStatusActive:
		switch next {
		case LegacyCashDrawerTargetStatusSuspended, LegacyCashDrawerTargetStatusClosed:
			return true
		}
		return false
	case LegacyCashDrawerTargetStatusSuspended:
		switch next {
		case LegacyCashDrawerTargetStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyCashDrawerTarget) MoveTo(next LegacyCashDrawerTargetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy cash drawer target %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyCashDrawerTarget) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LegacyCashDrawerTarget) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LegacyCashDrawerTarget) AdjustedVolume() float64 {
	return math.Round((float64(l.Attempts)-l.Threshold)*100) / 100
}

func (l *LegacyCashDrawerTarget) Copy() *LegacyCashDrawerTarget {
	return &LegacyCashDrawerTarget{
		Code:        l.Code,
		Title:       l.Title,
		Attempts:    l.Attempts,
		Description: l.Description,
		Country:     l.Country,
		Attributes:  l.Attributes,
		Threshold:   l.Threshold,
		Brand:       l.Brand,
		Status:      l.Status,
	}
}

func (l *LegacyCashDrawerTarget) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLegacyCashDrawerTarget starts a legacy cash drawer target in status draft.
func NewLegacyCashDrawerTarget(code string, title string) *LegacyCashDrawerTarget {
	return &LegacyCashDrawerTarget{
		Code:        code,
		Title:       title,
		Attempts:    0,
		Description: "",
		Country:     "",
		Attributes:  map[string]string{},
		Threshold:   0.0,
		Brand:       "",
		Status:      LegacyCashDrawerTargetStatusDraft,
	}
}

// LegacyCashDrawerTargetRule is a rule a legacy cash drawer target must pass. Check returns its problems, or
// none.
type LegacyCashDrawerTargetRule interface {
	Check(item *LegacyCashDrawerTarget) []string
}

type LegacyCashDrawerTargetTitleLengthRule struct {
	MaxLength int
}

var _ LegacyCashDrawerTargetRule = (*LegacyCashDrawerTargetTitleLengthRule)(nil)

func (l *LegacyCashDrawerTargetTitleLengthRule) Check(item *LegacyCashDrawerTarget) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyCashDrawerTargetAttemptsRangeRule struct {
	Min int
	Max int
}

var _ LegacyCashDrawerTargetRule = (*LegacyCashDrawerTargetAttemptsRangeRule)(nil)

func (l *LegacyCashDrawerTargetAttemptsRangeRule) Check(item *LegacyCashDrawerTarget) []string {
	value := item.Attempts
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyCashDrawerTargetAllowedCountryRule struct {
	Allowed []string
}

var _ LegacyCashDrawerTargetRule = (*LegacyCashDrawerTargetAllowedCountryRule)(nil)

func (l *LegacyCashDrawerTargetAllowedCountryRule) Check(item *LegacyCashDrawerTarget) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is stale", item.Country)}
	}
	return []string{}
}

type LegacyCashDrawerTargetRequiredTitleRule struct {
	Message string
}

var _ LegacyCashDrawerTargetRule = (*LegacyCashDrawerTargetRequiredTitleRule)(nil)

func (l *LegacyCashDrawerTargetRequiredTitleRule) Check(item *LegacyCashDrawerTarget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyCashDrawerTargetValidator runs every rule of a legacy cash drawer target.
type LegacyCashDrawerTargetValidator struct {
	Rules []LegacyCashDrawerTargetRule
}

func (l *LegacyCashDrawerTargetValidator) Validate(item *LegacyCashDrawerTarget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LegacyCashDrawerTargetValidator) RequireValid(item *LegacyCashDrawerTarget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyCashDrawerTargetValidator) ValidateAll(items []*LegacyCashDrawerTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyCashDrawerTargetValidator() *LegacyCashDrawerTargetValidator {
	return &LegacyCashDrawerTargetValidator{
		Rules: []LegacyCashDrawerTargetRule{
			&LegacyCashDrawerTargetTitleLengthRule{MaxLength: 255},
			&LegacyCashDrawerTargetAttemptsRangeRule{Min: 16, Max: 64},
			&LegacyCashDrawerTargetAllowedCountryRule{Allowed: []string{"regional", "pending"}},
			&LegacyCashDrawerTargetRequiredTitleRule{Message: "legacy cash drawer target needs an entry"},
		},
	}
}

// LegacyCashDrawerTargetStore keeps legacy cash drawer targets by code.
type LegacyCashDrawerTargetStore interface {
	Find(code string) (*LegacyCashDrawerTarget, bool)
	Save(item *LegacyCashDrawerTarget)
	Remove(code string) bool
	List() []*LegacyCashDrawerTarget
}

// MemoryLegacyCashDrawerTargetStore keeps records in memory, in the order they were first saved.
type MemoryLegacyCashDrawerTargetStore struct {
	Items map[string]*LegacyCashDrawerTarget
	Order []string
}

var _ LegacyCashDrawerTargetStore = (*MemoryLegacyCashDrawerTargetStore)(nil)

func (m *MemoryLegacyCashDrawerTargetStore) Find(code string) (*LegacyCashDrawerTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyCashDrawerTargetStore) Save(item *LegacyCashDrawerTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyCashDrawerTargetStore) Remove(code string) bool {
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

func (m *MemoryLegacyCashDrawerTargetStore) List() []*LegacyCashDrawerTarget {
	out := []*LegacyCashDrawerTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyCashDrawerTargetStore() LegacyCashDrawerTargetStore {
	return &MemoryLegacyCashDrawerTargetStore{Items: map[string]*LegacyCashDrawerTarget{}, Order: []string{}}
}

// CachedLegacyCashDrawerTargetStore serves reads from a short-lived cache in front of another store.
type CachedLegacyCashDrawerTargetStore struct {
	Inner  LegacyCashDrawerTargetStore
	Cache  *cache.TTLCache[*LegacyCashDrawerTarget]
	Hits   int
	Misses int
}

var _ LegacyCashDrawerTargetStore = (*CachedLegacyCashDrawerTargetStore)(nil)

func (c *CachedLegacyCashDrawerTargetStore) Find(code string) (*LegacyCashDrawerTarget, bool) {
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

func (c *CachedLegacyCashDrawerTargetStore) Save(item *LegacyCashDrawerTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyCashDrawerTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyCashDrawerTargetStore) List() []*LegacyCashDrawerTarget {
	return c.Inner.List()
}

func NewCachedLegacyCashDrawerTargetStore(inner LegacyCashDrawerTargetStore, ttl int, clockValue clock.Clock) LegacyCashDrawerTargetStore {
	return &CachedLegacyCashDrawerTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyCashDrawerTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyCashDrawerTargetQuery selects legacy cash drawer targets. Empty fields match all.
type LegacyCashDrawerTargetQuery struct {
	Country      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (l *LegacyCashDrawerTargetQuery) Matches(item *LegacyCashDrawerTarget) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Threshold < l.MinThreshold {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyCashDrawerTargetQuery) Apply(items []*LegacyCashDrawerTarget) []*LegacyCashDrawerTarget {
	matched := collections.Filter(items, func(candidate *LegacyCashDrawerTarget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyCashDrawerTargets(store LegacyCashDrawerTargetStore, query *LegacyCashDrawerTargetQuery) []*LegacyCashDrawerTarget {
	return query.Apply(store.List())
}

// LegacyCashDrawerTargetView how screens and exports show a legacy cash drawer target.
type LegacyCashDrawerTargetView struct {
	Code        string
	TitleText   string
	Attempts    string
	Description string
	CountryText string
	Threshold   string
	Brand       string
	StatusLabel string
}

func ToLegacyCashDrawerTargetView(item *LegacyCashDrawerTarget) *LegacyCashDrawerTargetView {
	return &LegacyCashDrawerTargetView{
		Code:        text.Truncate(item.Code, 64),
		TitleText:   item.Title,
		Attempts:    strconv.Itoa(item.Attempts),
		Description: item.Description,
		CountryText: item.Country,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Brand:       text.Truncate(item.Brand, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyCashDrawerTargetViews(items []*LegacyCashDrawerTarget) []*LegacyCashDrawerTargetView {
	views := []*LegacyCashDrawerTargetView{}
	for _, item := range items {
		views = append(views, ToLegacyCashDrawerTargetView(item))
	}
	return views
}

func SumLegacyCashDrawerTargetView(view *LegacyCashDrawerTargetView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedAttempts) + parsedThreshold, nil
}

func LegacyCashDrawerTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeLegacyCashDrawerTarget runs the default retry policy against a probe that succeeds late.
func ProbeLegacyCashDrawerTarget() int {
	policy := retry.DefaultPolicy("legacy-cash-drawer-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeLegacyCashDrawerTargetCode puts a legacy cash drawer target code in its canonical LCDT- form.
func NormalizeLegacyCashDrawerTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LCDT-") {
		return clean
	}
	return fmt.Sprintf("LCDT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyLegacyCashDrawerTarget names the band a legacy cash drawer target score falls in.
func ClassifyLegacyCashDrawerTarget(score float64) string {
	if score < 7.5 {
		return "critical"
	}
	if score < 39.6 {
		return "medium"
	}
	if score < 98.5 {
		return "watch"
	}
	return "minimal"
}
