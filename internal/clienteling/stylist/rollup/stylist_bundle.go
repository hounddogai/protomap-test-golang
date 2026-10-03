package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistBundleStatus where a stylist bundle is in its life cycle.
type StylistBundleStatus string

const (
	StylistBundleStatusIdle     StylistBundleStatus = "idle"
	StylistBundleStatusWarming  StylistBundleStatus = "warming"
	StylistBundleStatusReady    StylistBundleStatus = "ready"
	StylistBundleStatusDraining StylistBundleStatus = "draining"
	StylistBundleStatusStopped  StylistBundleStatus = "stopped"
)

// StylistBundle is a stylist bundle. Its code is unique within a tenant.
type StylistBundle struct {
	Code       string
	Title      string
	VendorID   string
	Attributes map[string]string
	Visible    bool
	Score      float64
	Status     StylistBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistBundle) IsTerminal() bool {
	switch s.Status {
	case StylistBundleStatusStopped:
		return true
	}
	return false
}

func (s *StylistBundle) CanMoveTo(next StylistBundleStatus) bool {
	switch s.Status {
	case StylistBundleStatusIdle:
		switch next {
		case StylistBundleStatusWarming, StylistBundleStatusReady:
			return true
		}
		return false
	case StylistBundleStatusWarming:
		switch next {
		case StylistBundleStatusReady, StylistBundleStatusDraining:
			return true
		}
		return false
	case StylistBundleStatusReady:
		switch next {
		case StylistBundleStatusDraining, StylistBundleStatusStopped:
			return true
		}
		return false
	case StylistBundleStatusDraining:
		switch next {
		case StylistBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StylistBundle) MoveTo(next StylistBundleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist bundle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistBundle) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *StylistBundle) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StylistBundle) MeasuredValue() float64 {
	return s.Score
}

func (s *StylistBundle) Copy() *StylistBundle {
	return &StylistBundle{
		Code:       s.Code,
		Title:      s.Title,
		VendorID:   s.VendorID,
		Attributes: s.Attributes,
		Visible:    s.Visible,
		Score:      s.Score,
		Status:     s.Status,
	}
}

func (s *StylistBundle) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStylistBundle starts a stylist bundle in status idle.
func NewStylistBundle(code string, title string) *StylistBundle {
	return &StylistBundle{
		Code:       code,
		Title:      title,
		VendorID:   "",
		Attributes: map[string]string{},
		Visible:    false,
		Score:      0.0,
		Status:     StylistBundleStatusIdle,
	}
}

// StylistBundleRule is a rule a stylist bundle must pass. Check returns its problems, or none.
type StylistBundleRule interface {
	Check(item *StylistBundle) []string
}

type StylistBundleCodeLengthRule struct {
	MaxLength int
}

var _ StylistBundleRule = (*StylistBundleCodeLengthRule)(nil)

func (s *StylistBundleCodeLengthRule) Check(item *StylistBundle) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistBundleVendorIDLengthRule struct {
	MaxLength int
}

var _ StylistBundleRule = (*StylistBundleVendorIDLengthRule)(nil)

func (s *StylistBundleVendorIDLengthRule) Check(item *StylistBundle) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistBundleAllowedCodeRule struct {
	Allowed []string
}

var _ StylistBundleRule = (*StylistBundleAllowedCodeRule)(nil)

func (s *StylistBundleAllowedCodeRule) Check(item *StylistBundle) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type StylistBundleVisibleGuardRule struct {
	Limit float64
}

var _ StylistBundleRule = (*StylistBundleVisibleGuardRule)(nil)

func (s *StylistBundleVisibleGuardRule) Check(item *StylistBundle) []string {
	if item.Visible && item.Score > s.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while visible", item.Score, s.Limit)}
	}
	return []string{}
}

type StylistBundleRequiredVendorIDRule struct {
	Message string
}

var _ StylistBundleRule = (*StylistBundleRequiredVendorIDRule)(nil)

func (s *StylistBundleRequiredVendorIDRule) Check(item *StylistBundle) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistBundleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ StylistBundleRule = (*StylistBundleScoreRangeRule)(nil)

func (s *StylistBundleScoreRangeRule) Check(item *StylistBundle) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// StylistBundleValidator runs every rule of a stylist bundle.
type StylistBundleValidator struct {
	Rules []StylistBundleRule
}

func (s *StylistBundleValidator) Validate(item *StylistBundle) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StylistBundleValidator) RequireValid(item *StylistBundle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistBundleValidator) ValidateAll(items []*StylistBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistBundleValidator() *StylistBundleValidator {
	return &StylistBundleValidator{
		Rules: []StylistBundleRule{
			&StylistBundleCodeLengthRule{MaxLength: 32},
			&StylistBundleVendorIDLengthRule{MaxLength: 16},
			&StylistBundleAllowedCodeRule{Allowed: []string{"adaptive", "strict", "capped"}},
			&StylistBundleVisibleGuardRule{Limit: 6.7},
			&StylistBundleRequiredVendorIDRule{Message: "stylist bundle needs a value"},
			&StylistBundleScoreRangeRule{Min: 0.8, Max: 185.2},
		},
	}
}

// StylistBundleStore keeps stylist bundles by code.
type StylistBundleStore interface {
	Find(code string) (*StylistBundle, bool)
	Save(item *StylistBundle)
	Remove(code string) bool
	List() []*StylistBundle
}

// MemoryStylistBundleStore keeps records in memory, in the order they were first saved.
type MemoryStylistBundleStore struct {
	Items map[string]*StylistBundle
	Order []string
}

var _ StylistBundleStore = (*MemoryStylistBundleStore)(nil)

func (m *MemoryStylistBundleStore) Find(code string) (*StylistBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistBundleStore) Save(item *StylistBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistBundleStore) Remove(code string) bool {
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

func (m *MemoryStylistBundleStore) List() []*StylistBundle {
	out := []*StylistBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistBundleStore() StylistBundleStore {
	return &MemoryStylistBundleStore{Items: map[string]*StylistBundle{}, Order: []string{}}
}

// CachedStylistBundleStore serves reads from a short-lived cache in front of another store.
type CachedStylistBundleStore struct {
	Inner  StylistBundleStore
	Cache  *cache.TTLCache[*StylistBundle]
	Hits   int
	Misses int
}

var _ StylistBundleStore = (*CachedStylistBundleStore)(nil)

func (c *CachedStylistBundleStore) Find(code string) (*StylistBundle, bool) {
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

func (c *CachedStylistBundleStore) Save(item *StylistBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistBundleStore) List() []*StylistBundle {
	return c.Inner.List()
}

func NewCachedStylistBundleStore(inner StylistBundleStore, ttl int, clockValue clock.Clock) StylistBundleStore {
	return &CachedStylistBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistBundleQuery selects stylist bundles. Empty fields match all.
type StylistBundleQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *StylistBundleQuery) Matches(item *StylistBundle) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistBundleQuery) Apply(items []*StylistBundle) []*StylistBundle {
	matched := collections.Filter(items, func(candidate *StylistBundle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistBundles(store StylistBundleStore, query *StylistBundleQuery) []*StylistBundle {
	return query.Apply(store.List())
}

// StylistBundleAdjuster is one step of the stylist bundle calculation.
type StylistBundleAdjuster interface {
	Describe() string
	Adjust(item *StylistBundle, value float64) float64
}

type RoundingStylistBundleAdjuster struct {
	Step float64
}

var _ StylistBundleAdjuster = (*RoundingStylistBundleAdjuster)(nil)

func (r *RoundingStylistBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistBundleAdjuster) Adjust(item *StylistBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentStylistBundleAdjuster struct {
	Percent float64
}

var _ StylistBundleAdjuster = (*PercentStylistBundleAdjuster)(nil)

func (p *PercentStylistBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistBundleAdjuster) Adjust(item *StylistBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedStylistBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistBundleAdjuster = (*FlaggedStylistBundleAdjuster)(nil)

func (f *FlaggedStylistBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistBundleAdjuster) Adjust(item *StylistBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StylistBundleEngine runs the stylist bundle steps in order and keeps a trace of each.
type StylistBundleEngine struct {
	Steps   []StylistBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistBundleEngine) Evaluate(item *StylistBundle) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StylistBundleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistBundleEngine) EvaluateAll(items []*StylistBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistBundleEngine(flagsValue *flags.Registry) *StylistBundleEngine {
	return &StylistBundleEngine{
		Steps: []StylistBundleAdjuster{
			&RoundingStylistBundleAdjuster{Step: 0.25},
			&PercentStylistBundleAdjuster{Percent: -4.9},
			&FlaggedStylistBundleAdjuster{Flags: flagsValue, Flag: "stylist-bundle-fallback", Percent: -1.9},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 7847.0,
	}
}

// StylistBundleView how screens and exports show a stylist bundle.
type StylistBundleView struct {
	Code        string
	Title       string
	VendorID    string
	VisibleText string
	ScoreText   string
	StatusLabel string
}

func ToStylistBundleView(item *StylistBundle) *StylistBundleView {
	return &StylistBundleView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 40),
		VendorID:    item.VendorID,
		VisibleText: fmt.Sprintf("%v", item.Visible),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToStylistBundleViews(items []*StylistBundle) []*StylistBundleView {
	views := []*StylistBundleView{}
	for _, item := range items {
		views = append(views, ToStylistBundleView(item))
	}
	return views
}

func SumStylistBundleView(view *StylistBundleView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// StylistBundleReport totals of stylist bundles by title.
type StylistBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistBundleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStylistBundleReport(title string, items []*StylistBundle, clockValue clock.Clock) *StylistBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &StylistBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func StylistBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// NormalizeStylistBundleCode puts a stylist bundle code in its canonical SB- form.
func NormalizeStylistBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SB-") {
		return clean
	}
	return fmt.Sprintf("SB-%v", strings.ReplaceAll(clean, " ", "-"))
}
