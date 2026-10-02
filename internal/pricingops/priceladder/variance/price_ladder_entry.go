package variance

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderEntryStatus where a price ladder entry is in its life cycle.
type PriceLadderEntryStatus string

const (
	PriceLadderEntryStatusOpen     PriceLadderEntryStatus = "open"
	PriceLadderEntryStatusInReview PriceLadderEntryStatus = "in_review"
	PriceLadderEntryStatusResolved PriceLadderEntryStatus = "resolved"
	PriceLadderEntryStatusReopened PriceLadderEntryStatus = "reopened"
	PriceLadderEntryStatusArchived PriceLadderEntryStatus = "archived"
)

// PriceLadderEntry is one price ladder entry, with what the planners need to act on it.
type PriceLadderEntry struct {
	Code            string
	Title           string
	WindowDays      int
	BatchSize       int
	Sequence        int
	Attempts        int
	UpdatedAt       int
	DurationMinutes int
	Score           float64
	VendorID        string
	Status          PriceLadderEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderEntry) IsTerminal() bool {
	switch p.Status {
	case PriceLadderEntryStatusArchived:
		return true
	}
	return false
}

func (p *PriceLadderEntry) CanMoveTo(next PriceLadderEntryStatus) bool {
	switch p.Status {
	case PriceLadderEntryStatusOpen:
		switch next {
		case PriceLadderEntryStatusInReview, PriceLadderEntryStatusArchived:
			return true
		}
		return false
	case PriceLadderEntryStatusInReview:
		return next == PriceLadderEntryStatusResolved
	case PriceLadderEntryStatusResolved:
		switch next {
		case PriceLadderEntryStatusReopened, PriceLadderEntryStatusArchived:
			return true
		}
		return false
	case PriceLadderEntryStatusReopened:
		switch next {
		case PriceLadderEntryStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderEntry) MoveTo(next PriceLadderEntryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder entry %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderEntry) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PriceLadderEntry) WeightedValue() float64 {
	return math.Round(float64(p.DurationMinutes)*float64(p.BatchSize)*100) / 100
}

func (p *PriceLadderEntry) Copy() *PriceLadderEntry {
	return &PriceLadderEntry{
		Code:            p.Code,
		Title:           p.Title,
		WindowDays:      p.WindowDays,
		BatchSize:       p.BatchSize,
		Sequence:        p.Sequence,
		Attempts:        p.Attempts,
		UpdatedAt:       p.UpdatedAt,
		DurationMinutes: p.DurationMinutes,
		Score:           p.Score,
		VendorID:        p.VendorID,
		Status:          p.Status,
	}
}

func (p *PriceLadderEntry) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceLadderEntry starts a price ladder entry in status open.
func NewPriceLadderEntry(code string, title string) *PriceLadderEntry {
	return &PriceLadderEntry{
		Code:            code,
		Title:           title,
		WindowDays:      0,
		BatchSize:       0,
		Sequence:        0,
		Attempts:        0,
		UpdatedAt:       0,
		DurationMinutes: 0,
		Score:           0.0,
		VendorID:        "",
		Status:          PriceLadderEntryStatusOpen,
	}
}

// PriceLadderEntryRule is a rule a price ladder entry must pass. Check returns its problems, or none.
type PriceLadderEntryRule interface {
	Check(item *PriceLadderEntry) []string
}

type PriceLadderEntryRequiredVendorIDRule struct {
	Message string
}

var _ PriceLadderEntryRule = (*PriceLadderEntryRequiredVendorIDRule)(nil)

func (p *PriceLadderEntryRequiredVendorIDRule) Check(item *PriceLadderEntry) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderEntryTitleLengthRule struct {
	MaxLength int
}

var _ PriceLadderEntryRule = (*PriceLadderEntryTitleLengthRule)(nil)

func (p *PriceLadderEntryTitleLengthRule) Check(item *PriceLadderEntry) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderEntryBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderEntryRule = (*PriceLadderEntryBatchSizeRangeRule)(nil)

func (p *PriceLadderEntryBatchSizeRangeRule) Check(item *PriceLadderEntry) []string {
	value := item.BatchSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderEntryRequiredCodeRule struct {
	Message string
}

var _ PriceLadderEntryRule = (*PriceLadderEntryRequiredCodeRule)(nil)

func (p *PriceLadderEntryRequiredCodeRule) Check(item *PriceLadderEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderEntryCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderEntryRule = (*PriceLadderEntryCodePrefixRule)(nil)

func (p *PriceLadderEntryCodePrefixRule) Check(item *PriceLadderEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PriceLadderEntryValidator runs every rule of a price ladder entry.
type PriceLadderEntryValidator struct {
	Rules []PriceLadderEntryRule
}

func (p *PriceLadderEntryValidator) Validate(item *PriceLadderEntry) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceLadderEntryValidator) RequireValid(item *PriceLadderEntry) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderEntryValidator) ValidateAll(items []*PriceLadderEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderEntryValidator() *PriceLadderEntryValidator {
	return &PriceLadderEntryValidator{
		Rules: []PriceLadderEntryRule{
			&PriceLadderEntryRequiredVendorIDRule{Message: "price ladder entry needs an entry"},
			&PriceLadderEntryTitleLengthRule{MaxLength: 16},
			&PriceLadderEntryBatchSizeRangeRule{Min: 16, Max: 32},
			&PriceLadderEntryRequiredCodeRule{Message: "price ladder entry needs this field"},
			&PriceLadderEntryCodePrefixRule{Prefix: "Q"},
		},
	}
}

// PriceLadderEntryStore keeps price ladder entries by code.
type PriceLadderEntryStore interface {
	Find(code string) (*PriceLadderEntry, bool)
	Save(item *PriceLadderEntry)
	Remove(code string) bool
	List() []*PriceLadderEntry
}

// MemoryPriceLadderEntryStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderEntryStore struct {
	Items map[string]*PriceLadderEntry
	Order []string
}

var _ PriceLadderEntryStore = (*MemoryPriceLadderEntryStore)(nil)

func (m *MemoryPriceLadderEntryStore) Find(code string) (*PriceLadderEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderEntryStore) Save(item *PriceLadderEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderEntryStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderEntryStore) List() []*PriceLadderEntry {
	out := []*PriceLadderEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderEntryStore() PriceLadderEntryStore {
	return &MemoryPriceLadderEntryStore{Items: map[string]*PriceLadderEntry{}, Order: []string{}}
}

// CachedPriceLadderEntryStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderEntryStore struct {
	Inner  PriceLadderEntryStore
	Cache  *cache.TTLCache[*PriceLadderEntry]
	Hits   int
	Misses int
}

var _ PriceLadderEntryStore = (*CachedPriceLadderEntryStore)(nil)

func (c *CachedPriceLadderEntryStore) Find(code string) (*PriceLadderEntry, bool) {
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

func (c *CachedPriceLadderEntryStore) Save(item *PriceLadderEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderEntryStore) List() []*PriceLadderEntry {
	return c.Inner.List()
}

func NewCachedPriceLadderEntryStore(inner PriceLadderEntryStore, ttl int, clockValue clock.Clock) PriceLadderEntryStore {
	return &CachedPriceLadderEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderEntryQuery selects price ladder entries. Empty fields match all.
type PriceLadderEntryQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (p *PriceLadderEntryQuery) Matches(item *PriceLadderEntry) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Score < p.MinScore {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderEntryQuery) Apply(items []*PriceLadderEntry) []*PriceLadderEntry {
	matched := collections.Filter(items, func(candidate *PriceLadderEntry) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderEntries(store PriceLadderEntryStore, query *PriceLadderEntryQuery) []*PriceLadderEntry {
	return query.Apply(store.List())
}

// PriceLadderEntryView how screens and exports show a price ladder entry.
type PriceLadderEntryView struct {
	Code                string
	Title               string
	WindowDaysText      string
	BatchSize           string
	SequenceText        string
	AttemptsText        string
	UpdatedAt           string
	DurationMinutesText string
	ScoreText           string
	VendorID            string
	StatusLabel         string
}

func ToPriceLadderEntryView(item *PriceLadderEntry) *PriceLadderEntryView {
	return &PriceLadderEntryView{
		Code:                text.Truncate(item.Code, 120),
		Title:               item.Title,
		WindowDaysText:      strconv.Itoa(item.WindowDays),
		BatchSize:           strconv.Itoa(item.BatchSize),
		SequenceText:        strconv.Itoa(item.Sequence),
		AttemptsText:        strconv.Itoa(item.Attempts),
		UpdatedAt:           strconv.Itoa(item.UpdatedAt),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		ScoreText:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		VendorID:            item.VendorID,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderEntryViews(items []*PriceLadderEntry) []*PriceLadderEntryView {
	views := []*PriceLadderEntryView{}
	for _, item := range items {
		views = append(views, ToPriceLadderEntryView(item))
	}
	return views
}

func SumPriceLadderEntryView(view *PriceLadderEntryView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedBatchSize) + float64(parsedSequence), nil
}

// PriceLadderEntryReport totals of price ladder entries by title.
type PriceLadderEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderEntryReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPriceLadderEntryReport(title string, items []*PriceLadderEntry, clockValue clock.Clock) *PriceLadderEntryReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderEntry) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PriceLadderEntryManager moves price ladder entries through their life cycle and keeps a journal of what it
// did.
type PriceLadderEntryManager struct {
	Store     PriceLadderEntryStore
	Validator *PriceLadderEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PriceLadderEntryManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderEntryManager) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder entry %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderEntryStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PriceLadderEntryManager) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder entry %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderEntryStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PriceLadderEntryManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPriceLadderEntryManager(store PriceLadderEntryStore, clockValue clock.Clock) *PriceLadderEntryManager {
	return &PriceLadderEntryManager{
		Store:     store,
		Validator: DefaultPriceLadderEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizePriceLadderEntryCode puts a price ladder entry code in its canonical PLE- form.
func NormalizePriceLadderEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLE-") {
		return clean
	}
	return fmt.Sprintf("PLE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePriceLadderEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
