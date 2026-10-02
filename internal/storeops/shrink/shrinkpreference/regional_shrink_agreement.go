package shrinkpreference

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalShrinkAgreementStatus where a regional shrink agreement is in its life cycle.
type RegionalShrinkAgreementStatus string

const (
	RegionalShrinkAgreementStatusOpen     RegionalShrinkAgreementStatus = "open"
	RegionalShrinkAgreementStatusInReview RegionalShrinkAgreementStatus = "in_review"
	RegionalShrinkAgreementStatusResolved RegionalShrinkAgreementStatus = "resolved"
	RegionalShrinkAgreementStatusReopened RegionalShrinkAgreementStatus = "reopened"
	RegionalShrinkAgreementStatusArchived RegionalShrinkAgreementStatus = "archived"
)

// RegionalShrinkAgreement is one regional shrink agreement, with what the planners need to act on it.
type RegionalShrinkAgreement struct {
	Code      string
	Label     string
	Locale    string
	Score     float64
	Sequence  int
	UnitPrice float64
	Archived  bool
	Status    RegionalShrinkAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalShrinkAgreement) IsTerminal() bool {
	switch r.Status {
	case RegionalShrinkAgreementStatusArchived:
		return true
	}
	return false
}

func (r *RegionalShrinkAgreement) CanMoveTo(next RegionalShrinkAgreementStatus) bool {
	switch r.Status {
	case RegionalShrinkAgreementStatusOpen:
		return next == RegionalShrinkAgreementStatusReopened
	case RegionalShrinkAgreementStatusInReview:
		return next == RegionalShrinkAgreementStatusResolved
	case RegionalShrinkAgreementStatusResolved:
		return next == RegionalShrinkAgreementStatusReopened || next == RegionalShrinkAgreementStatusArchived
	case RegionalShrinkAgreementStatusReopened:
		switch next {
		case RegionalShrinkAgreementStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalShrinkAgreement) MoveTo(next RegionalShrinkAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional shrink agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalShrinkAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional shrink agreement", r.Code)
}

func (r *RegionalShrinkAgreement) ProjectedVolume() float64 {
	return math.Round((r.UnitPrice+r.Score)*100) / 100
}

func (r *RegionalShrinkAgreement) Copy() *RegionalShrinkAgreement {
	return &RegionalShrinkAgreement{
		Code:      r.Code,
		Label:     r.Label,
		Locale:    r.Locale,
		Score:     r.Score,
		Sequence:  r.Sequence,
		UnitPrice: r.UnitPrice,
		Archived:  r.Archived,
		Status:    r.Status,
	}
}

func (r *RegionalShrinkAgreement) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRegionalShrinkAgreement starts a regional shrink agreement in status open.
func NewRegionalShrinkAgreement(code string, label string) *RegionalShrinkAgreement {
	return &RegionalShrinkAgreement{
		Code:      code,
		Label:     label,
		Locale:    "",
		Score:     0.0,
		Sequence:  0,
		UnitPrice: 0.0,
		Archived:  false,
		Status:    RegionalShrinkAgreementStatusOpen,
	}
}

// RegionalShrinkAgreementStore keeps regional shrink agreements by code.
type RegionalShrinkAgreementStore interface {
	Find(code string) (*RegionalShrinkAgreement, bool)
	Save(item *RegionalShrinkAgreement)
	Remove(code string) bool
	List() []*RegionalShrinkAgreement
}

// MemoryRegionalShrinkAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRegionalShrinkAgreementStore struct {
	Items map[string]*RegionalShrinkAgreement
	Order []string
}

var _ RegionalShrinkAgreementStore = (*MemoryRegionalShrinkAgreementStore)(nil)

func (m *MemoryRegionalShrinkAgreementStore) Find(code string) (*RegionalShrinkAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalShrinkAgreementStore) Save(item *RegionalShrinkAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalShrinkAgreementStore) Remove(code string) bool {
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

func (m *MemoryRegionalShrinkAgreementStore) List() []*RegionalShrinkAgreement {
	out := []*RegionalShrinkAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalShrinkAgreementStore() RegionalShrinkAgreementStore {
	return &MemoryRegionalShrinkAgreementStore{Items: map[string]*RegionalShrinkAgreement{}, Order: []string{}}
}

// CachedRegionalShrinkAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRegionalShrinkAgreementStore struct {
	Inner  RegionalShrinkAgreementStore
	Cache  *cache.TTLCache[*RegionalShrinkAgreement]
	Hits   int
	Misses int
}

var _ RegionalShrinkAgreementStore = (*CachedRegionalShrinkAgreementStore)(nil)

func (c *CachedRegionalShrinkAgreementStore) Find(code string) (*RegionalShrinkAgreement, bool) {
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

func (c *CachedRegionalShrinkAgreementStore) Save(item *RegionalShrinkAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalShrinkAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalShrinkAgreementStore) List() []*RegionalShrinkAgreement {
	return c.Inner.List()
}

func NewCachedRegionalShrinkAgreementStore(inner RegionalShrinkAgreementStore, ttl int, clockValue clock.Clock) RegionalShrinkAgreementStore {
	return &CachedRegionalShrinkAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalShrinkAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalShrinkAgreementQuery selects regional shrink agreements. Empty fields match all.
type RegionalShrinkAgreementQuery struct {
	Locale       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (r *RegionalShrinkAgreementQuery) Matches(item *RegionalShrinkAgreement) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.UnitPrice < r.MinUnitPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalShrinkAgreementQuery) Apply(items []*RegionalShrinkAgreement) []*RegionalShrinkAgreement {
	matched := collections.Filter(items, func(candidate *RegionalShrinkAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalShrinkAgreements(store RegionalShrinkAgreementStore, query *RegionalShrinkAgreementQuery) []*RegionalShrinkAgreement {
	return query.Apply(store.List())
}

// RegionalShrinkAgreementModifier is one step of the regional shrink agreement calculation.
type RegionalShrinkAgreementModifier interface {
	Describe() string
	Adjust(item *RegionalShrinkAgreement, value float64) float64
}

type LocaleRegionalShrinkAgreementAdjuster struct {
	Factors map[string]float64
}

var _ RegionalShrinkAgreementModifier = (*LocaleRegionalShrinkAgreementAdjuster)(nil)

func (l *LocaleRegionalShrinkAgreementAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleRegionalShrinkAgreementAdjuster) Adjust(item *RegionalShrinkAgreement, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRegionalShrinkAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalShrinkAgreementModifier = (*FlaggedRegionalShrinkAgreementAdjuster)(nil)

func (f *FlaggedRegionalShrinkAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalShrinkAgreementAdjuster) Adjust(item *RegionalShrinkAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredRegionalShrinkAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalShrinkAgreementModifier = (*TieredRegionalShrinkAgreementAdjuster)(nil)

func (trsaa *TieredRegionalShrinkAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trsaa.Bounds))
}

func (trsaa *TieredRegionalShrinkAgreementAdjuster) Adjust(item *RegionalShrinkAgreement, value float64) float64 {
	for index := range len(trsaa.Bounds) {
		if value <= trsaa.Bounds[index] && index < len(trsaa.Rates) {
			return value * trsaa.Rates[index]
		}
	}
	return value
}

type CapRegionalShrinkAgreementAdjuster struct {
	Cap float64
}

var _ RegionalShrinkAgreementModifier = (*CapRegionalShrinkAgreementAdjuster)(nil)

func (c *CapRegionalShrinkAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalShrinkAgreementAdjuster) Adjust(item *RegionalShrinkAgreement, value float64) float64 {
	return min(value, c.Cap)
}

// RegionalShrinkAgreementEngine runs the regional shrink agreement steps in order and keeps a trace of each.
type RegionalShrinkAgreementEngine struct {
	Steps   []RegionalShrinkAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalShrinkAgreementEngine) Compute(item *RegionalShrinkAgreement) float64 {
	current := item.ProjectedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalShrinkAgreementEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalShrinkAgreementEngine) EvaluateAll(items []*RegionalShrinkAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalShrinkAgreementEngine(flagsValue *flags.Registry) *RegionalShrinkAgreementEngine {
	return &RegionalShrinkAgreementEngine{
		Steps: []RegionalShrinkAgreementModifier{
			&LocaleRegionalShrinkAgreementAdjuster{Factors: map[string]float64{"north": 1.07, "online": 0.74}},
			&FlaggedRegionalShrinkAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-shrink-agreement-seasonal",
				Percent: -6.4,
			},
			&TieredRegionalShrinkAgreementAdjuster{
				Bounds: []float64{911.0, 6493.0},
				Rates:  []float64{1.0, 0.86},
			},
			&CapRegionalShrinkAgreementAdjuster{Cap: 34171.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 56232.7,
	}
}

// RegionalShrinkAgreementView how screens and exports show a regional shrink agreement.
type RegionalShrinkAgreementView struct {
	Code         string
	LabelText    string
	LocaleText   string
	Score        string
	Sequence     string
	UnitPrice    string
	ArchivedText string
	StatusLabel  string
}

func ToRegionalShrinkAgreementView(item *RegionalShrinkAgreement) *RegionalShrinkAgreementView {
	return &RegionalShrinkAgreementView{
		Code:         text.Truncate(item.Code, 80),
		LabelText:    item.Label,
		LocaleText:   item.Locale,
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		Sequence:     strconv.Itoa(item.Sequence),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalShrinkAgreementViews(items []*RegionalShrinkAgreement) []*RegionalShrinkAgreementView {
	views := []*RegionalShrinkAgreementView{}
	for _, item := range items {
		views = append(views, ToRegionalShrinkAgreementView(item))
	}
	return views
}

func SumRegionalShrinkAgreementView(view *RegionalShrinkAgreementView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedScore + float64(parsedSequence) + parsedUnitPrice, nil
}

func RegionalShrinkAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func RegionalShrinkAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRegionalShrinkAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
