// Package exception holds the outreach exception records of clienteling's outreach work, and the rules,
// stores, and calculations around them.
package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachExceptionStatus where a outreach exception is in its life cycle.
type OutreachExceptionStatus string

const (
	OutreachExceptionStatusDraft     OutreachExceptionStatus = "draft"
	OutreachExceptionStatusPending   OutreachExceptionStatus = "pending"
	OutreachExceptionStatusActive    OutreachExceptionStatus = "active"
	OutreachExceptionStatusSuspended OutreachExceptionStatus = "suspended"
	OutreachExceptionStatusClosed    OutreachExceptionStatus = "closed"
)

// OutreachException is a outreach exception as the outreach team keeps it.
type OutreachException struct {
	Code       string
	Name       string
	Visible    bool
	Notes      string
	GraceDays  int
	Checksum   string
	Weight     float64
	PackSize   int
	WindowDays int
	Summary    string
	Status     OutreachExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachException) IsTerminal() bool {
	switch o.Status {
	case OutreachExceptionStatusClosed:
		return true
	}
	return false
}

func (o *OutreachException) CanMoveTo(next OutreachExceptionStatus) bool {
	switch o.Status {
	case OutreachExceptionStatusDraft:
		switch next {
		case OutreachExceptionStatusActive:
			return true
		}
		return false
	case OutreachExceptionStatusPending:
		return next == OutreachExceptionStatusClosed
	case OutreachExceptionStatusActive:
		return next == OutreachExceptionStatusSuspended || next == OutreachExceptionStatusClosed
	case OutreachExceptionStatusSuspended:
		return next == OutreachExceptionStatusClosed
	}
	return false
}

func (o *OutreachException) MoveTo(next OutreachExceptionStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach exception %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachException) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Name)
}

func (o *OutreachException) EffectiveValue() float64 {
	return math.Round(float64(o.GraceDays)*o.Weight*100) / 100
}

func (o *OutreachException) Copy() *OutreachException {
	return &OutreachException{
		Code:       o.Code,
		Name:       o.Name,
		Visible:    o.Visible,
		Notes:      o.Notes,
		GraceDays:  o.GraceDays,
		Checksum:   o.Checksum,
		Weight:     o.Weight,
		PackSize:   o.PackSize,
		WindowDays: o.WindowDays,
		Summary:    o.Summary,
		Status:     o.Status,
	}
}

func (o *OutreachException) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOutreachException starts a outreach exception in status draft.
func NewOutreachException(code string, name string) *OutreachException {
	return &OutreachException{
		Code:       code,
		Name:       name,
		Visible:    false,
		Notes:      "",
		GraceDays:  0,
		Checksum:   "",
		Weight:     0.0,
		PackSize:   0,
		WindowDays: 0,
		Summary:    "",
		Status:     OutreachExceptionStatusDraft,
	}
}

// OutreachExceptionRule is a rule a outreach exception must pass. Check returns its problems, or none.
type OutreachExceptionRule interface {
	Check(item *OutreachException) []string
}

type OutreachExceptionPackSizeRangeRule struct {
	Min int
	Max int
}

var _ OutreachExceptionRule = (*OutreachExceptionPackSizeRangeRule)(nil)

func (o *OutreachExceptionPackSizeRangeRule) Check(item *OutreachException) []string {
	value := item.PackSize
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachExceptionWeightRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachExceptionRule = (*OutreachExceptionWeightRangeRule)(nil)

func (o *OutreachExceptionWeightRangeRule) Check(item *OutreachException) []string {
	value := item.Weight
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachExceptionRequiredCodeRule struct {
	Message string
}

var _ OutreachExceptionRule = (*OutreachExceptionRequiredCodeRule)(nil)

func (o *OutreachExceptionRequiredCodeRule) Check(item *OutreachException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachExceptionRequiredNotesRule struct {
	Message string
}

var _ OutreachExceptionRule = (*OutreachExceptionRequiredNotesRule)(nil)

func (o *OutreachExceptionRequiredNotesRule) Check(item *OutreachException) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachExceptionCodePrefixRule struct {
	Prefix string
}

var _ OutreachExceptionRule = (*OutreachExceptionCodePrefixRule)(nil)

func (o *OutreachExceptionCodePrefixRule) Check(item *OutreachException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

// OutreachExceptionValidator runs every rule of a outreach exception.
type OutreachExceptionValidator struct {
	Rules []OutreachExceptionRule
}

func (o *OutreachExceptionValidator) Validate(item *OutreachException) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachExceptionValidator) RequireValid(item *OutreachException) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachExceptionValidator) ValidateAll(items []*OutreachException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachExceptionValidator() *OutreachExceptionValidator {
	return &OutreachExceptionValidator{
		Rules: []OutreachExceptionRule{
			&OutreachExceptionPackSizeRangeRule{Min: 32, Max: 3600},
			&OutreachExceptionWeightRangeRule{Min: 7.0, Max: 1652.3},
			&OutreachExceptionRequiredCodeRule{Message: "outreach exception needs a value"},
			&OutreachExceptionRequiredNotesRule{Message: "outreach exception needs this field"},
			&OutreachExceptionCodePrefixRule{Prefix: "Q"},
		},
	}
}

// OutreachExceptionStore keeps outreach exceptions by code.
type OutreachExceptionStore interface {
	Find(code string) (*OutreachException, bool)
	Save(item *OutreachException)
	Remove(code string) bool
	List() []*OutreachException
}

// MemoryOutreachExceptionStore keeps records in memory, in the order they were first saved.
type MemoryOutreachExceptionStore struct {
	Items map[string]*OutreachException
	Order []string
}

var _ OutreachExceptionStore = (*MemoryOutreachExceptionStore)(nil)

func (m *MemoryOutreachExceptionStore) Find(code string) (*OutreachException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachExceptionStore) Save(item *OutreachException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachExceptionStore) Remove(code string) bool {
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

func (m *MemoryOutreachExceptionStore) List() []*OutreachException {
	out := []*OutreachException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachExceptionStore() OutreachExceptionStore {
	return &MemoryOutreachExceptionStore{Items: map[string]*OutreachException{}, Order: []string{}}
}

// CachedOutreachExceptionStore serves reads from a short-lived cache in front of another store.
type CachedOutreachExceptionStore struct {
	Inner  OutreachExceptionStore
	Cache  *cache.TTLCache[*OutreachException]
	Hits   int
	Misses int
}

var _ OutreachExceptionStore = (*CachedOutreachExceptionStore)(nil)

func (c *CachedOutreachExceptionStore) Find(code string) (*OutreachException, bool) {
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

func (c *CachedOutreachExceptionStore) Save(item *OutreachException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachExceptionStore) List() []*OutreachException {
	return c.Inner.List()
}

func NewCachedOutreachExceptionStore(inner OutreachExceptionStore, ttl int, clockValue clock.Clock) OutreachExceptionStore {
	return &CachedOutreachExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachExceptionQuery selects outreach exceptions. Empty fields match all.
type OutreachExceptionQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (o *OutreachExceptionQuery) Matches(item *OutreachException) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.WindowDays < o.MinWindowDays {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachExceptionQuery) Apply(items []*OutreachException) []*OutreachException {
	matched := collections.Filter(items, func(candidate *OutreachException) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachExceptions(store OutreachExceptionStore, query *OutreachExceptionQuery) []*OutreachException {
	return query.Apply(store.List())
}

// OutreachExceptionFactor is one step of the outreach exception calculation.
type OutreachExceptionFactor interface {
	Describe() string
	Adjust(item *OutreachException, value float64) float64
}

type PercentOutreachExceptionAdjuster struct {
	Percent float64
}

var _ OutreachExceptionFactor = (*PercentOutreachExceptionAdjuster)(nil)

func (p *PercentOutreachExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachExceptionAdjuster) Adjust(item *OutreachException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingOutreachExceptionAdjuster struct {
	Step float64
}

var _ OutreachExceptionFactor = (*RoundingOutreachExceptionAdjuster)(nil)

func (r *RoundingOutreachExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachExceptionAdjuster) Adjust(item *OutreachException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOutreachExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachExceptionFactor = (*FlaggedOutreachExceptionAdjuster)(nil)

func (f *FlaggedOutreachExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachExceptionAdjuster) Adjust(item *OutreachException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OutreachExceptionEngine runs the outreach exception steps in order and keeps a trace of each.
type OutreachExceptionEngine struct {
	Steps   []OutreachExceptionFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachExceptionEngine) Evaluate(item *OutreachException) float64 {
	current := item.EffectiveValue()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OutreachExceptionEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachExceptionEngine) EvaluateAll(items []*OutreachException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOutreachExceptionEngine(flagsValue *flags.Registry) *OutreachExceptionEngine {
	return &OutreachExceptionEngine{
		Steps: []OutreachExceptionFactor{
			&PercentOutreachExceptionAdjuster{Percent: -16.2},
			&RoundingOutreachExceptionAdjuster{Step: 0.25},
			&FlaggedOutreachExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "outreach-exception-rolling",
				Percent: -5.6,
			},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 81562.9,
	}
}

// OutreachExceptionView how screens and exports show a outreach exception.
type OutreachExceptionView struct {
	Code           string
	Name           string
	VisibleText    string
	NotesText      string
	GraceDaysText  string
	Checksum       string
	Weight         string
	PackSizeText   string
	WindowDaysText string
	Summary        string
	StatusLabel    string
}

func ToOutreachExceptionView(item *OutreachException) *OutreachExceptionView {
	return &OutreachExceptionView{
		Code:           item.Code,
		Name:           item.Name,
		VisibleText:    fmt.Sprintf("%v", item.Visible),
		NotesText:      item.Notes,
		GraceDaysText:  strconv.Itoa(item.GraceDays),
		Checksum:       text.Truncate(item.Checksum, 40),
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		PackSizeText:   strconv.Itoa(item.PackSize),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Summary:        text.Truncate(item.Summary, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachExceptionViews(items []*OutreachException) []*OutreachExceptionView {
	views := []*OutreachExceptionView{}
	for _, item := range items {
		views = append(views, ToOutreachExceptionView(item))
	}
	return views
}

func SumOutreachExceptionView(view *OutreachExceptionView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedGraceDays) + parsedWeight + float64(parsedPackSize), nil
}

// OutreachExceptionReport totals of outreach exceptions by name.
type OutreachExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachExceptionReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachExceptionReport(title string, items []*OutreachException, clockValue clock.Clock) *OutreachExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &OutreachExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeOutreachExceptionCode puts a outreach exception code in its canonical OE- form.
func NormalizeOutreachExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OE-") {
		return clean
	}
	return fmt.Sprintf("OE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyOutreachException names the band a outreach exception score falls in.
func ClassifyOutreachException(score float64) string {
	if score < 41.3 {
		return "low"
	}
	if score < 61.6 {
		return "high"
	}
	if score < 99.0 {
		return "watch"
	}
	return "elevated"
}

func MergeOutreachExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
