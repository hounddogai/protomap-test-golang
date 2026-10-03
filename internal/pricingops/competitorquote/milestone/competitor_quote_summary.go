package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteSummaryStatus where a competitor quote summary is in its life cycle.
type CompetitorQuoteSummaryStatus string

const (
	CompetitorQuoteSummaryStatusRequested CompetitorQuoteSummaryStatus = "requested"
	CompetitorQuoteSummaryStatusGranted   CompetitorQuoteSummaryStatus = "granted"
	CompetitorQuoteSummaryStatusRevoked   CompetitorQuoteSummaryStatus = "revoked"
	CompetitorQuoteSummaryStatusExpired   CompetitorQuoteSummaryStatus = "expired"
)

// CompetitorQuoteSummary is a competitor quote summary. Its code is unique within a tenant.
type CompetitorQuoteSummary struct {
	Code      string
	Title     string
	Currency  string
	Phone     string
	Checksum  string
	GraceDays int
	BatchSize int
	Status    CompetitorQuoteSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteSummary) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteSummaryStatusExpired:
		return true
	}
	return false
}

func (c *CompetitorQuoteSummary) CanMoveTo(next CompetitorQuoteSummaryStatus) bool {
	switch c.Status {
	case CompetitorQuoteSummaryStatusRequested:
		switch next {
		case CompetitorQuoteSummaryStatusGranted:
			return true
		}
		return false
	case CompetitorQuoteSummaryStatusGranted:
		return next == CompetitorQuoteSummaryStatusRevoked || next == CompetitorQuoteSummaryStatusExpired
	case CompetitorQuoteSummaryStatusRevoked:
		switch next {
		case CompetitorQuoteSummaryStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteSummary) MoveTo(next CompetitorQuoteSummaryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote summary %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteSummary) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CompetitorQuoteSummary) EffectiveVolume() float64 {
	return math.Round(float64(c.GraceDays)*float64(c.BatchSize)*100) / 100
}

func (c *CompetitorQuoteSummary) Copy() *CompetitorQuoteSummary {
	return &CompetitorQuoteSummary{
		Code:      c.Code,
		Title:     c.Title,
		Currency:  c.Currency,
		Phone:     c.Phone,
		Checksum:  c.Checksum,
		GraceDays: c.GraceDays,
		BatchSize: c.BatchSize,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteSummary) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCompetitorQuoteSummary starts a competitor quote summary in status requested.
func NewCompetitorQuoteSummary(code string, title string) *CompetitorQuoteSummary {
	return &CompetitorQuoteSummary{
		Code:      code,
		Title:     title,
		Currency:  "",
		Phone:     "",
		Checksum:  "",
		GraceDays: 0,
		BatchSize: 0,
		Status:    CompetitorQuoteSummaryStatusRequested,
	}
}

// CompetitorQuoteSummaryRule is a rule a competitor quote summary must pass. Check returns its problems, or
// none.
type CompetitorQuoteSummaryRule interface {
	Check(item *CompetitorQuoteSummary) []string
}

type CompetitorQuoteSummaryPhoneLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteSummaryRule = (*CompetitorQuoteSummaryPhoneLengthRule)(nil)

func (c *CompetitorQuoteSummaryPhoneLengthRule) Check(item *CompetitorQuoteSummary) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteSummaryRequiredPhoneRule struct {
	Message string
}

var _ CompetitorQuoteSummaryRule = (*CompetitorQuoteSummaryRequiredPhoneRule)(nil)

func (c *CompetitorQuoteSummaryRequiredPhoneRule) Check(item *CompetitorQuoteSummary) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteSummaryTitleLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteSummaryRule = (*CompetitorQuoteSummaryTitleLengthRule)(nil)

func (c *CompetitorQuoteSummaryTitleLengthRule) Check(item *CompetitorQuoteSummary) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteSummaryAllowedCurrencyRule struct {
	Allowed []string
}

var _ CompetitorQuoteSummaryRule = (*CompetitorQuoteSummaryAllowedCurrencyRule)(nil)

func (c *CompetitorQuoteSummaryAllowedCurrencyRule) Check(item *CompetitorQuoteSummary) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is above maximum", item.Currency)}
	}
	return []string{}
}

type CompetitorQuoteSummaryCurrencyLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteSummaryRule = (*CompetitorQuoteSummaryCurrencyLengthRule)(nil)

func (c *CompetitorQuoteSummaryCurrencyLengthRule) Check(item *CompetitorQuoteSummary) []string {
	size := len(item.Currency)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteSummaryCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteSummaryRule = (*CompetitorQuoteSummaryCodePrefixRule)(nil)

func (c *CompetitorQuoteSummaryCodePrefixRule) Check(item *CompetitorQuoteSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CompetitorQuoteSummaryValidator runs every rule of a competitor quote summary.
type CompetitorQuoteSummaryValidator struct {
	Rules []CompetitorQuoteSummaryRule
}

func (c *CompetitorQuoteSummaryValidator) Validate(item *CompetitorQuoteSummary) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteSummaryValidator) RequireValid(item *CompetitorQuoteSummary) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteSummaryValidator) ValidateAll(items []*CompetitorQuoteSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteSummaryValidator() *CompetitorQuoteSummaryValidator {
	return &CompetitorQuoteSummaryValidator{
		Rules: []CompetitorQuoteSummaryRule{
			&CompetitorQuoteSummaryPhoneLengthRule{MaxLength: 64},
			&CompetitorQuoteSummaryRequiredPhoneRule{Message: "competitor quote summary needs an entry"},
			&CompetitorQuoteSummaryTitleLengthRule{MaxLength: 16},
			&CompetitorQuoteSummaryAllowedCurrencyRule{Allowed: []string{"primary"}},
			&CompetitorQuoteSummaryCurrencyLengthRule{MaxLength: 80},
			&CompetitorQuoteSummaryCodePrefixRule{Prefix: "Q"},
		},
	}
}

// CompetitorQuoteSummaryStore keeps competitor quote summaries by code.
type CompetitorQuoteSummaryStore interface {
	Find(code string) (*CompetitorQuoteSummary, bool)
	Save(item *CompetitorQuoteSummary)
	Remove(code string) bool
	List() []*CompetitorQuoteSummary
}

// MemoryCompetitorQuoteSummaryStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteSummaryStore struct {
	Items map[string]*CompetitorQuoteSummary
	Order []string
}

var _ CompetitorQuoteSummaryStore = (*MemoryCompetitorQuoteSummaryStore)(nil)

func (m *MemoryCompetitorQuoteSummaryStore) Find(code string) (*CompetitorQuoteSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteSummaryStore) Save(item *CompetitorQuoteSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteSummaryStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteSummaryStore) List() []*CompetitorQuoteSummary {
	out := []*CompetitorQuoteSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteSummaryStore() CompetitorQuoteSummaryStore {
	return &MemoryCompetitorQuoteSummaryStore{Items: map[string]*CompetitorQuoteSummary{}, Order: []string{}}
}

// CachedCompetitorQuoteSummaryStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteSummaryStore struct {
	Inner  CompetitorQuoteSummaryStore
	Cache  *cache.TTLCache[*CompetitorQuoteSummary]
	Hits   int
	Misses int
}

var _ CompetitorQuoteSummaryStore = (*CachedCompetitorQuoteSummaryStore)(nil)

func (c *CachedCompetitorQuoteSummaryStore) Find(code string) (*CompetitorQuoteSummary, bool) {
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

func (c *CachedCompetitorQuoteSummaryStore) Save(item *CompetitorQuoteSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteSummaryStore) List() []*CompetitorQuoteSummary {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteSummaryStore(inner CompetitorQuoteSummaryStore, ttl int, clockValue clock.Clock) CompetitorQuoteSummaryStore {
	return &CachedCompetitorQuoteSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteSummaryQuery selects competitor quote summaries. Empty fields match all.
type CompetitorQuoteSummaryQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteSummaryQuery) Matches(item *CompetitorQuoteSummary) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.BatchSize < c.MinBatchSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteSummaryQuery) Apply(items []*CompetitorQuoteSummary) []*CompetitorQuoteSummary {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteSummary) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteSummaries(store CompetitorQuoteSummaryStore, query *CompetitorQuoteSummaryQuery) []*CompetitorQuoteSummary {
	return query.Apply(store.List())
}

// CompetitorQuoteSummaryStep is one step of the competitor quote summary calculation.
type CompetitorQuoteSummaryStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteSummary, value float64) float64
}

type PercentCompetitorQuoteSummaryAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteSummaryStep = (*PercentCompetitorQuoteSummaryAdjuster)(nil)

func (p *PercentCompetitorQuoteSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteSummaryAdjuster) Adjust(item *CompetitorQuoteSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCompetitorQuoteSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteSummaryStep = (*FlaggedCompetitorQuoteSummaryAdjuster)(nil)

func (f *FlaggedCompetitorQuoteSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteSummaryAdjuster) Adjust(item *CompetitorQuoteSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCompetitorQuoteSummaryAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteSummaryStep = (*CapCompetitorQuoteSummaryAdjuster)(nil)

func (c *CapCompetitorQuoteSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteSummaryAdjuster) Adjust(item *CompetitorQuoteSummary, value float64) float64 {
	return min(value, c.Cap)
}

type TitleCompetitorQuoteSummaryAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteSummaryStep = (*TitleCompetitorQuoteSummaryAdjuster)(nil)

func (tcqsa *TitleCompetitorQuoteSummaryAdjuster) Describe() string {
	return "by title"
}

func (tcqsa *TitleCompetitorQuoteSummaryAdjuster) Adjust(item *CompetitorQuoteSummary, value float64) float64 {
	factor, ok := tcqsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CompetitorQuoteSummaryEngine runs the competitor quote summary steps in order and keeps a trace of each.
type CompetitorQuoteSummaryEngine struct {
	Steps   []CompetitorQuoteSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteSummaryEngine) Run(item *CompetitorQuoteSummary) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteSummaryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteSummaryEngine) EvaluateAll(items []*CompetitorQuoteSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteSummaryEngine(flagsValue *flags.Registry) *CompetitorQuoteSummaryEngine {
	return &CompetitorQuoteSummaryEngine{
		Steps: []CompetitorQuoteSummaryStep{
			&PercentCompetitorQuoteSummaryAdjuster{Percent: -12.5},
			&FlaggedCompetitorQuoteSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-summary-strict",
				Percent: -1.6,
			},
			&CapCompetitorQuoteSummaryAdjuster{Cap: 21041.0},
			&TitleCompetitorQuoteSummaryAdjuster{
				Factors: map[string]float64{"north": 1.38, "online": 1.4, "west": 0.72},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 90654.6,
	}
}

// CompetitorQuoteSummaryView how screens and exports show a competitor quote summary.
type CompetitorQuoteSummaryView struct {
	Code        string
	TitleText   string
	Currency    string
	Phone       string
	Checksum    string
	GraceDays   string
	BatchSize   string
	StatusLabel string
}

func ToCompetitorQuoteSummaryView(item *CompetitorQuoteSummary) *CompetitorQuoteSummaryView {
	return &CompetitorQuoteSummaryView{
		Code:        item.Code,
		TitleText:   item.Title,
		Currency:    text.Truncate(item.Currency, 64),
		Phone:       text.Truncate(item.Phone, 64),
		Checksum:    item.Checksum,
		GraceDays:   strconv.Itoa(item.GraceDays),
		BatchSize:   strconv.Itoa(item.BatchSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteSummaryViews(items []*CompetitorQuoteSummary) []*CompetitorQuoteSummaryView {
	views := []*CompetitorQuoteSummaryView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteSummaryView(item))
	}
	return views
}

func SumCompetitorQuoteSummaryView(view *CompetitorQuoteSummaryView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedBatchSize), nil
}

// CompetitorQuoteSummaryBudgetFit counts how many amounts fit in a budget of 47854.0, in order.
func CompetitorQuoteSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47854.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCompetitorQuoteSummaryCode puts a competitor quote summary code in its canonical CQS- form.
func NormalizeCompetitorQuoteSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQS-") {
		return clean
	}
	return fmt.Sprintf("CQS-%v", strings.ReplaceAll(clean, " ", "-"))
}
