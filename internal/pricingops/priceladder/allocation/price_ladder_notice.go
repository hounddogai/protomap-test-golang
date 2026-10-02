package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderNoticeStatus where a price ladder notice is in its life cycle.
type PriceLadderNoticeStatus string

const (
	PriceLadderNoticeStatusOpen     PriceLadderNoticeStatus = "open"
	PriceLadderNoticeStatusInReview PriceLadderNoticeStatus = "in_review"
	PriceLadderNoticeStatusResolved PriceLadderNoticeStatus = "resolved"
	PriceLadderNoticeStatusReopened PriceLadderNoticeStatus = "reopened"
	PriceLadderNoticeStatusArchived PriceLadderNoticeStatus = "archived"
)

// PriceLadderNotice is the record of a price ladder notice and its current status.
type PriceLadderNotice struct {
	Code        string
	Label       string
	CreatedAt   int
	Active      bool
	ExternalRef string
	GraceDays   int
	Budget      float64
	Pinned      bool
	Notes       string
	Status      PriceLadderNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderNotice) IsTerminal() bool {
	switch p.Status {
	case PriceLadderNoticeStatusArchived:
		return true
	}
	return false
}

func (p *PriceLadderNotice) CanMoveTo(next PriceLadderNoticeStatus) bool {
	switch p.Status {
	case PriceLadderNoticeStatusOpen:
		switch next {
		case PriceLadderNoticeStatusInReview, PriceLadderNoticeStatusReopened:
			return true
		}
		return false
	case PriceLadderNoticeStatusInReview:
		return next == PriceLadderNoticeStatusArchived
	case PriceLadderNoticeStatusResolved:
		switch next {
		case PriceLadderNoticeStatusReopened, PriceLadderNoticeStatusArchived:
			return true
		}
		return false
	case PriceLadderNoticeStatusReopened:
		return next == PriceLadderNoticeStatusArchived
	}
	return false
}

func (p *PriceLadderNotice) MoveTo(next PriceLadderNoticeStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder notice %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderNotice) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PriceLadderNotice) WeightedVolume() float64 {
	return math.Round((float64(p.GraceDays)-float64(p.CreatedAt))*100) / 100
}

func (p *PriceLadderNotice) Copy() *PriceLadderNotice {
	return &PriceLadderNotice{
		Code:        p.Code,
		Label:       p.Label,
		CreatedAt:   p.CreatedAt,
		Active:      p.Active,
		ExternalRef: p.ExternalRef,
		GraceDays:   p.GraceDays,
		Budget:      p.Budget,
		Pinned:      p.Pinned,
		Notes:       p.Notes,
		Status:      p.Status,
	}
}

func (p *PriceLadderNotice) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceLadderNotice starts a price ladder notice in status open.
func NewPriceLadderNotice(code string, label string) *PriceLadderNotice {
	return &PriceLadderNotice{
		Code:        code,
		Label:       label,
		CreatedAt:   0,
		Active:      false,
		ExternalRef: "",
		GraceDays:   0,
		Budget:      0.0,
		Pinned:      false,
		Notes:       "",
		Status:      PriceLadderNoticeStatusOpen,
	}
}

// PriceLadderNoticeRule is a rule a price ladder notice must pass. Check returns its problems, or none.
type PriceLadderNoticeRule interface {
	Check(item *PriceLadderNotice) []string
}

type PriceLadderNoticeNotesLengthRule struct {
	MaxLength int
}

var _ PriceLadderNoticeRule = (*PriceLadderNoticeNotesLengthRule)(nil)

func (p *PriceLadderNoticeNotesLengthRule) Check(item *PriceLadderNotice) []string {
	size := len(item.Notes)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderNoticeLabelLengthRule struct {
	MaxLength int
}

var _ PriceLadderNoticeRule = (*PriceLadderNoticeLabelLengthRule)(nil)

func (p *PriceLadderNoticeLabelLengthRule) Check(item *PriceLadderNotice) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderNoticeRequiredExternalRefRule struct {
	Message string
}

var _ PriceLadderNoticeRule = (*PriceLadderNoticeRequiredExternalRefRule)(nil)

func (p *PriceLadderNoticeRequiredExternalRefRule) Check(item *PriceLadderNotice) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderNoticeCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderNoticeRule = (*PriceLadderNoticeCodePrefixRule)(nil)

func (p *PriceLadderNoticeCodePrefixRule) Check(item *PriceLadderNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PriceLadderNoticeValidator runs every rule of a price ladder notice.
type PriceLadderNoticeValidator struct {
	Rules []PriceLadderNoticeRule
}

func (p *PriceLadderNoticeValidator) Validate(item *PriceLadderNotice) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderNoticeValidator) RequireValid(item *PriceLadderNotice) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderNoticeValidator) ValidateAll(items []*PriceLadderNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderNoticeValidator() *PriceLadderNoticeValidator {
	return &PriceLadderNoticeValidator{
		Rules: []PriceLadderNoticeRule{
			&PriceLadderNoticeNotesLengthRule{MaxLength: 255},
			&PriceLadderNoticeLabelLengthRule{MaxLength: 1000},
			&PriceLadderNoticeRequiredExternalRefRule{Message: "price ladder notice needs an entry"},
			&PriceLadderNoticeCodePrefixRule{Prefix: "REF"},
		},
	}
}

// PriceLadderNoticeStore keeps price ladder notices by code.
type PriceLadderNoticeStore interface {
	Find(code string) (*PriceLadderNotice, bool)
	Save(item *PriceLadderNotice)
	Remove(code string) bool
	List() []*PriceLadderNotice
}

// MemoryPriceLadderNoticeStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderNoticeStore struct {
	Items map[string]*PriceLadderNotice
	Order []string
}

var _ PriceLadderNoticeStore = (*MemoryPriceLadderNoticeStore)(nil)

func (m *MemoryPriceLadderNoticeStore) Find(code string) (*PriceLadderNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderNoticeStore) Save(item *PriceLadderNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderNoticeStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderNoticeStore) List() []*PriceLadderNotice {
	out := []*PriceLadderNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderNoticeStore() PriceLadderNoticeStore {
	return &MemoryPriceLadderNoticeStore{Items: map[string]*PriceLadderNotice{}, Order: []string{}}
}

// CachedPriceLadderNoticeStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderNoticeStore struct {
	Inner  PriceLadderNoticeStore
	Cache  *cache.TTLCache[*PriceLadderNotice]
	Hits   int
	Misses int
}

var _ PriceLadderNoticeStore = (*CachedPriceLadderNoticeStore)(nil)

func (c *CachedPriceLadderNoticeStore) Find(code string) (*PriceLadderNotice, bool) {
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

func (c *CachedPriceLadderNoticeStore) Save(item *PriceLadderNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderNoticeStore) List() []*PriceLadderNotice {
	return c.Inner.List()
}

func NewCachedPriceLadderNoticeStore(inner PriceLadderNoticeStore, ttl int, clockValue clock.Clock) PriceLadderNoticeStore {
	return &CachedPriceLadderNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderNoticeQuery selects price ladder notices. Empty fields match all.
type PriceLadderNoticeQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PriceLadderNoticeQuery) Matches(item *PriceLadderNotice) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderNoticeQuery) Apply(items []*PriceLadderNotice) []*PriceLadderNotice {
	matched := collections.Filter(items, func(candidate *PriceLadderNotice) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderNotices(store PriceLadderNoticeStore, query *PriceLadderNoticeQuery) []*PriceLadderNotice {
	return query.Apply(store.List())
}

// PriceLadderNoticeAdjuster is one step of the price ladder notice calculation.
type PriceLadderNoticeAdjuster interface {
	Describe() string
	Adjust(item *PriceLadderNotice, value float64) float64
}

type LabelPriceLadderNoticeAdjuster struct {
	Factors map[string]float64
}

var _ PriceLadderNoticeAdjuster = (*LabelPriceLadderNoticeAdjuster)(nil)

func (l *LabelPriceLadderNoticeAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPriceLadderNoticeAdjuster) Adjust(item *PriceLadderNotice, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPriceLadderNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderNoticeAdjuster = (*FlaggedPriceLadderNoticeAdjuster)(nil)

func (f *FlaggedPriceLadderNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderNoticeAdjuster) Adjust(item *PriceLadderNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPriceLadderNoticeAdjuster struct {
	Cap float64
}

var _ PriceLadderNoticeAdjuster = (*CapPriceLadderNoticeAdjuster)(nil)

func (c *CapPriceLadderNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderNoticeAdjuster) Adjust(item *PriceLadderNotice, value float64) float64 {
	return min(value, c.Cap)
}

// PriceLadderNoticeEngine runs the price ladder notice steps in order and keeps a trace of each.
type PriceLadderNoticeEngine struct {
	Steps   []PriceLadderNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderNoticeEngine) Price(item *PriceLadderNotice) float64 {
	current := item.WeightedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceLadderNoticeEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderNoticeEngine) EvaluateAll(items []*PriceLadderNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceLadderNoticeEngine(flagsValue *flags.Registry) *PriceLadderNoticeEngine {
	return &PriceLadderNoticeEngine{
		Steps: []PriceLadderNoticeAdjuster{
			&LabelPriceLadderNoticeAdjuster{Factors: map[string]float64{"west": 1.24, "online": 0.99}},
			&FlaggedPriceLadderNoticeAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-notice-default",
				Percent: 9.2,
			},
			&CapPriceLadderNoticeAdjuster{Cap: 6653.0},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 68490.9,
	}
}

// PriceLadderNoticeReport totals of price ladder notices by label.
type PriceLadderNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderNoticeReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPriceLadderNoticeReport(title string, items []*PriceLadderNotice, clockValue clock.Clock) *PriceLadderNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &PriceLadderNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceLadderNoticeService moves price ladder notices through their life cycle and keeps a journal of what it
// did.
type PriceLadderNoticeService struct {
	Store     PriceLadderNoticeStore
	Validator *PriceLadderNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceLadderNoticeEngine
}

func (p *PriceLadderNoticeService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderNoticeService) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder notice %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderNoticeStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PriceLadderNoticeService) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder notice %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderNoticeStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PriceLadderNoticeService) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price ladder notice %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceLadderNoticeService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPriceLadderNoticeService(store PriceLadderNoticeStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceLadderNoticeService {
	return &PriceLadderNoticeService{
		Store:     store,
		Validator: DefaultPriceLadderNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceLadderNoticeEngine(flagsValue),
	}
}

func PriceLadderNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyPriceLadderNotice names the band a price ladder notice score falls in.
func ClassifyPriceLadderNotice(score float64) string {
	if score < 29.0 {
		return "medium"
	}
	if score < 31.3 {
		return "low"
	}
	if score < 84.0 {
		return "elevated"
	}
	return "minimal"
}

func MergePriceLadderNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
