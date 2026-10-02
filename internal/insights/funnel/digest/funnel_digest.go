// Package digest holds the funnel digest records of insights's funnel work, and the rules, stores, and
// calculations around them.
package digest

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

// FunnelDigestStatus where a funnel digest is in its life cycle.
type FunnelDigestStatus string

const (
	FunnelDigestStatusNew     FunnelDigestStatus = "new"
	FunnelDigestStatusQueued  FunnelDigestStatus = "queued"
	FunnelDigestStatusRunning FunnelDigestStatus = "running"
	FunnelDigestStatusDone    FunnelDigestStatus = "done"
	FunnelDigestStatusFailed  FunnelDigestStatus = "failed"
)

// FunnelDigest is one funnel digest, with what the planners need to act on it.
type FunnelDigest struct {
	Code         string
	Label        string
	Country      string
	ContactEmail string
	GraceDays    int
	Locale       string
	Sequence     int
	Summary      string
	Status       FunnelDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelDigest) IsTerminal() bool {
	switch f.Status {
	case FunnelDigestStatusFailed:
		return true
	}
	return false
}

func (f *FunnelDigest) CanMoveTo(next FunnelDigestStatus) bool {
	switch f.Status {
	case FunnelDigestStatusNew:
		return next == FunnelDigestStatusQueued || next == FunnelDigestStatusRunning
	case FunnelDigestStatusQueued:
		switch next {
		case FunnelDigestStatusFailed:
			return true
		}
		return false
	case FunnelDigestStatusRunning:
		return next == FunnelDigestStatusDone
	case FunnelDigestStatusDone:
		return next == FunnelDigestStatusFailed
	}
	return false
}

func (f *FunnelDigest) MoveTo(next FunnelDigestStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel digest %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelDigest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Label)
}

func (f *FunnelDigest) NetTotal() float64 {
	return math.Round(float64(f.GraceDays)*float64(f.Sequence)*100) / 100
}

func (f *FunnelDigest) Copy() *FunnelDigest {
	return &FunnelDigest{
		Code:         f.Code,
		Label:        f.Label,
		Country:      f.Country,
		ContactEmail: f.ContactEmail,
		GraceDays:    f.GraceDays,
		Locale:       f.Locale,
		Sequence:     f.Sequence,
		Summary:      f.Summary,
		Status:       f.Status,
	}
}

func (f *FunnelDigest) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFunnelDigest starts a funnel digest in status new.
func NewFunnelDigest(code string, label string) *FunnelDigest {
	return &FunnelDigest{
		Code:         code,
		Label:        label,
		Country:      "",
		ContactEmail: "",
		GraceDays:    0,
		Locale:       "",
		Sequence:     0,
		Summary:      "",
		Status:       FunnelDigestStatusNew,
	}
}

// FunnelDigestRule is a rule a funnel digest must pass. Check returns its problems, or none.
type FunnelDigestRule interface {
	Check(item *FunnelDigest) []string
}

type FunnelDigestContactEmailLengthRule struct {
	MaxLength int
}

var _ FunnelDigestRule = (*FunnelDigestContactEmailLengthRule)(nil)

func (f *FunnelDigestContactEmailLengthRule) Check(item *FunnelDigest) []string {
	size := len(item.ContactEmail)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelDigestCountryLengthRule struct {
	MaxLength int
}

var _ FunnelDigestRule = (*FunnelDigestCountryLengthRule)(nil)

func (f *FunnelDigestCountryLengthRule) Check(item *FunnelDigest) []string {
	size := len(item.Country)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelDigestSequenceRangeRule struct {
	Min int
	Max int
}

var _ FunnelDigestRule = (*FunnelDigestSequenceRangeRule)(nil)

func (f *FunnelDigestSequenceRangeRule) Check(item *FunnelDigest) []string {
	value := item.Sequence
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, f.Max))
	}
	return problems
}

// FunnelDigestValidator runs every rule of a funnel digest.
type FunnelDigestValidator struct {
	Rules []FunnelDigestRule
}

func (f *FunnelDigestValidator) Validate(item *FunnelDigest) []string {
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

func (f *FunnelDigestValidator) RequireValid(item *FunnelDigest) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelDigestValidator) ValidateAll(items []*FunnelDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelDigestValidator() *FunnelDigestValidator {
	return &FunnelDigestValidator{
		Rules: []FunnelDigestRule{
			&FunnelDigestContactEmailLengthRule{MaxLength: 16},
			&FunnelDigestCountryLengthRule{MaxLength: 64},
			&FunnelDigestSequenceRangeRule{Min: 16, Max: 64},
		},
	}
}

// FunnelDigestStore keeps funnel digests by code.
type FunnelDigestStore interface {
	Find(code string) (*FunnelDigest, bool)
	Save(item *FunnelDigest)
	Remove(code string) bool
	List() []*FunnelDigest
}

// MemoryFunnelDigestStore keeps records in memory, in the order they were first saved.
type MemoryFunnelDigestStore struct {
	Items map[string]*FunnelDigest
	Order []string
}

var _ FunnelDigestStore = (*MemoryFunnelDigestStore)(nil)

func (m *MemoryFunnelDigestStore) Find(code string) (*FunnelDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelDigestStore) Save(item *FunnelDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelDigestStore) Remove(code string) bool {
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

func (m *MemoryFunnelDigestStore) List() []*FunnelDigest {
	out := []*FunnelDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelDigestStore() FunnelDigestStore {
	return &MemoryFunnelDigestStore{Items: map[string]*FunnelDigest{}, Order: []string{}}
}

// CachedFunnelDigestStore serves reads from a short-lived cache in front of another store.
type CachedFunnelDigestStore struct {
	Inner  FunnelDigestStore
	Cache  *cache.TTLCache[*FunnelDigest]
	Hits   int
	Misses int
}

var _ FunnelDigestStore = (*CachedFunnelDigestStore)(nil)

func (c *CachedFunnelDigestStore) Find(code string) (*FunnelDigest, bool) {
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

func (c *CachedFunnelDigestStore) Save(item *FunnelDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelDigestStore) List() []*FunnelDigest {
	return c.Inner.List()
}

func NewCachedFunnelDigestStore(inner FunnelDigestStore, ttl int, clockValue clock.Clock) FunnelDigestStore {
	return &CachedFunnelDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelDigestQuery selects funnel digests. Empty fields match all.
type FunnelDigestQuery struct {
	Country      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (f *FunnelDigestQuery) Matches(item *FunnelDigest) bool {
	if f.Country != "" && text.Normalize(item.Country) != text.Normalize(f.Country) {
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

func (f *FunnelDigestQuery) Apply(items []*FunnelDigest) []*FunnelDigest {
	matched := collections.Filter(items, func(candidate *FunnelDigest) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelDigests(store FunnelDigestStore, query *FunnelDigestQuery) []*FunnelDigest {
	return query.Apply(store.List())
}

// FunnelDigestView how screens and exports show a funnel digest.
type FunnelDigestView struct {
	CodeText     string
	Label        string
	CountryText  string
	ContactEmail string
	GraceDays    string
	Locale       string
	Sequence     string
	Summary      string
	StatusLabel  string
}

func ToFunnelDigestView(item *FunnelDigest) *FunnelDigestView {
	return &FunnelDigestView{
		CodeText:     item.Code,
		Label:        item.Label,
		CountryText:  item.Country,
		ContactEmail: item.ContactEmail,
		GraceDays:    strconv.Itoa(item.GraceDays),
		Locale:       item.Locale,
		Sequence:     strconv.Itoa(item.Sequence),
		Summary:      item.Summary,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelDigestViews(items []*FunnelDigest) []*FunnelDigestView {
	views := []*FunnelDigestView{}
	for _, item := range items {
		views = append(views, ToFunnelDigestView(item))
	}
	return views
}

func SumFunnelDigestView(view *FunnelDigestView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedSequence), nil
}

func MergeFunnelDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyFunnelDigest names the band a funnel digest score falls in.
func ClassifyFunnelDigest(score float64) string {
	if score < 9.5 {
		return "watch"
	}
	if score < 24.8 {
		return "elevated"
	}
	if score < 67.3 {
		return "minimal"
	}
	return "medium"
}

func FunnelDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.29
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FunnelDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
