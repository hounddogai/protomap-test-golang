package batch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandNoticeStatus where a demand notice is in its life cycle.
type DemandNoticeStatus string

const (
	DemandNoticeStatusProposed  DemandNoticeStatus = "proposed"
	DemandNoticeStatusApproved  DemandNoticeStatus = "approved"
	DemandNoticeStatusRejected  DemandNoticeStatus = "rejected"
	DemandNoticeStatusWithdrawn DemandNoticeStatus = "withdrawn"
)

// DemandNotice is the record of a demand notice and its current status.
type DemandNotice struct {
	Code         string
	Title        string
	UpdatedAt    int
	Approved     bool
	LeadTimeDays int
	Score        float64
	Tags         []string
	Country      string
	Visible      bool
	Status       DemandNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandNotice) IsTerminal() bool {
	switch d.Status {
	case DemandNoticeStatusWithdrawn:
		return true
	}
	return false
}

func (d *DemandNotice) CanMoveTo(next DemandNoticeStatus) bool {
	switch d.Status {
	case DemandNoticeStatusProposed:
		switch next {
		case DemandNoticeStatusApproved, DemandNoticeStatusRejected:
			return true
		}
		return false
	case DemandNoticeStatusApproved:
		return next == DemandNoticeStatusRejected || next == DemandNoticeStatusWithdrawn
	case DemandNoticeStatusRejected:
		return next == DemandNoticeStatusWithdrawn
	}
	return false
}

func (d *DemandNotice) MoveTo(next DemandNoticeStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand notice %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DemandNotice) Label() string {
	return fmt.Sprintf("%v %v", "demand notice", d.Code)
}

func (d *DemandNotice) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DemandNotice) WeightedVolume() float64 {
	return math.Round((float64(d.UpdatedAt)-d.Score)*100) / 100
}

func (d *DemandNotice) Copy() *DemandNotice {
	return &DemandNotice{
		Code:         d.Code,
		Title:        d.Title,
		UpdatedAt:    d.UpdatedAt,
		Approved:     d.Approved,
		LeadTimeDays: d.LeadTimeDays,
		Score:        d.Score,
		Tags:         d.Tags,
		Country:      d.Country,
		Visible:      d.Visible,
		Status:       d.Status,
	}
}

func (d *DemandNotice) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDemandNotice starts a demand notice in status proposed.
func NewDemandNotice(code string, title string) *DemandNotice {
	return &DemandNotice{
		Code:         code,
		Title:        title,
		UpdatedAt:    0,
		Approved:     false,
		LeadTimeDays: 0,
		Score:        0.0,
		Tags:         []string{},
		Country:      "",
		Visible:      false,
		Status:       DemandNoticeStatusProposed,
	}
}

// DemandNoticeRule is a rule a demand notice must pass. Check returns its problems, or none.
type DemandNoticeRule interface {
	Check(item *DemandNotice) []string
}

type DemandNoticeTitleLengthRule struct {
	MaxLength int
}

var _ DemandNoticeRule = (*DemandNoticeTitleLengthRule)(nil)

func (d *DemandNoticeTitleLengthRule) Check(item *DemandNotice) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandNoticeRequiredCodeRule struct {
	Message string
}

var _ DemandNoticeRule = (*DemandNoticeRequiredCodeRule)(nil)

func (d *DemandNoticeRequiredCodeRule) Check(item *DemandNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandNoticeCodeLengthRule struct {
	MaxLength int
}

var _ DemandNoticeRule = (*DemandNoticeCodeLengthRule)(nil)

func (d *DemandNoticeCodeLengthRule) Check(item *DemandNotice) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandNoticeAllowedCountryRule struct {
	Allowed []string
}

var _ DemandNoticeRule = (*DemandNoticeAllowedCountryRule)(nil)

func (d *DemandNoticeAllowedCountryRule) Check(item *DemandNotice) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is blocked", item.Country)}
	}
	return []string{}
}

type DemandNoticeRequiredCountryRule struct {
	Message string
}

var _ DemandNoticeRule = (*DemandNoticeRequiredCountryRule)(nil)

func (d *DemandNoticeRequiredCountryRule) Check(item *DemandNotice) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandNoticeCodePrefixRule struct {
	Prefix string
}

var _ DemandNoticeRule = (*DemandNoticeCodePrefixRule)(nil)

func (d *DemandNoticeCodePrefixRule) Check(item *DemandNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DemandNoticeValidator runs every rule of a demand notice.
type DemandNoticeValidator struct {
	Rules []DemandNoticeRule
}

func (d *DemandNoticeValidator) Validate(item *DemandNotice) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandNoticeValidator) RequireValid(item *DemandNotice) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandNoticeValidator) ValidateAll(items []*DemandNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandNoticeValidator() *DemandNoticeValidator {
	return &DemandNoticeValidator{
		Rules: []DemandNoticeRule{
			&DemandNoticeTitleLengthRule{MaxLength: 16},
			&DemandNoticeRequiredCodeRule{Message: "demand notice needs a value"},
			&DemandNoticeCodeLengthRule{MaxLength: 16},
			&DemandNoticeAllowedCountryRule{Allowed: []string{"fallback"}},
			&DemandNoticeRequiredCountryRule{Message: "demand notice needs this field"},
			&DemandNoticeCodePrefixRule{Prefix: "REF"},
		},
	}
}

// DemandNoticeStore keeps demand notices by code.
type DemandNoticeStore interface {
	Find(code string) (*DemandNotice, bool)
	Save(item *DemandNotice)
	Remove(code string) bool
	List() []*DemandNotice
}

// MemoryDemandNoticeStore keeps records in memory, in the order they were first saved.
type MemoryDemandNoticeStore struct {
	Items map[string]*DemandNotice
	Order []string
}

var _ DemandNoticeStore = (*MemoryDemandNoticeStore)(nil)

func (m *MemoryDemandNoticeStore) Find(code string) (*DemandNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandNoticeStore) Save(item *DemandNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandNoticeStore) Remove(code string) bool {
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

func (m *MemoryDemandNoticeStore) List() []*DemandNotice {
	out := []*DemandNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandNoticeStore() DemandNoticeStore {
	return &MemoryDemandNoticeStore{Items: map[string]*DemandNotice{}, Order: []string{}}
}

// CachedDemandNoticeStore serves reads from a short-lived cache in front of another store.
type CachedDemandNoticeStore struct {
	Inner  DemandNoticeStore
	Cache  *cache.TTLCache[*DemandNotice]
	Hits   int
	Misses int
}

var _ DemandNoticeStore = (*CachedDemandNoticeStore)(nil)

func (c *CachedDemandNoticeStore) Find(code string) (*DemandNotice, bool) {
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

func (c *CachedDemandNoticeStore) Save(item *DemandNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandNoticeStore) List() []*DemandNotice {
	return c.Inner.List()
}

func NewCachedDemandNoticeStore(inner DemandNoticeStore, ttl int, clockValue clock.Clock) DemandNoticeStore {
	return &CachedDemandNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandNoticeQuery selects demand notices. Empty fields match all.
type DemandNoticeQuery struct {
	Country  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (d *DemandNoticeQuery) Matches(item *DemandNotice) bool {
	if d.Country != "" && text.Normalize(item.Country) != text.Normalize(d.Country) {
		return false
	}
	if item.Score < d.MinScore {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandNoticeQuery) Apply(items []*DemandNotice) []*DemandNotice {
	matched := collections.Filter(items, func(candidate *DemandNotice) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandNotices(store DemandNoticeStore, query *DemandNoticeQuery) []*DemandNotice {
	return query.Apply(store.List())
}

// DemandNoticeAdjuster is one step of the demand notice calculation.
type DemandNoticeAdjuster interface {
	Describe() string
	Adjust(item *DemandNotice, value float64) float64
}

type CapDemandNoticeAdjuster struct {
	Cap float64
}

var _ DemandNoticeAdjuster = (*CapDemandNoticeAdjuster)(nil)

func (c *CapDemandNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandNoticeAdjuster) Adjust(item *DemandNotice, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDemandNoticeAdjuster struct {
	Minimum float64
}

var _ DemandNoticeAdjuster = (*MinimumDemandNoticeAdjuster)(nil)

func (m *MinimumDemandNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandNoticeAdjuster) Adjust(item *DemandNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDemandNoticeAdjuster struct {
	Percent float64
}

var _ DemandNoticeAdjuster = (*PercentDemandNoticeAdjuster)(nil)

func (p *PercentDemandNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandNoticeAdjuster) Adjust(item *DemandNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDemandNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandNoticeAdjuster = (*FlaggedDemandNoticeAdjuster)(nil)

func (f *FlaggedDemandNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandNoticeAdjuster) Adjust(item *DemandNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDemandNoticeAdjuster struct {
	Step float64
}

var _ DemandNoticeAdjuster = (*RoundingDemandNoticeAdjuster)(nil)

func (r *RoundingDemandNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandNoticeAdjuster) Adjust(item *DemandNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryDemandNoticeAdjuster struct {
	Factors map[string]float64
}

var _ DemandNoticeAdjuster = (*CountryDemandNoticeAdjuster)(nil)

func (c *CountryDemandNoticeAdjuster) Describe() string {
	return "by country"
}

func (c *CountryDemandNoticeAdjuster) Adjust(item *DemandNotice, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DemandNoticeEngine runs the demand notice steps in order and keeps a trace of each.
type DemandNoticeEngine struct {
	Steps   []DemandNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandNoticeEngine) Evaluate(item *DemandNotice) float64 {
	current := item.WeightedVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DemandNoticeEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandNoticeEngine) EvaluateAll(items []*DemandNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandNoticeEngine(flagsValue *flags.Registry) *DemandNoticeEngine {
	return &DemandNoticeEngine{
		Steps: []DemandNoticeAdjuster{
			&CapDemandNoticeAdjuster{Cap: 36193.0},
			&MinimumDemandNoticeAdjuster{Minimum: 4.1},
			&PercentDemandNoticeAdjuster{Percent: 7.4},
			&FlaggedDemandNoticeAdjuster{Flags: flagsValue, Flag: "demand-notice-legacy", Percent: 7.5},
			&RoundingDemandNoticeAdjuster{Step: 0.25},
			&CountryDemandNoticeAdjuster{Factors: map[string]float64{"south": 0.79, "west": 0.91}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 37211.5,
	}
}

// DemandNoticeView how screens and exports show a demand notice.
type DemandNoticeView struct {
	Code         string
	Title        string
	UpdatedAt    string
	ApprovedText string
	LeadTimeDays string
	ScoreText    string
	Country      string
	Visible      string
	StatusLabel  string
}

func ToDemandNoticeView(item *DemandNotice) *DemandNoticeView {
	return &DemandNoticeView{
		Code:         item.Code,
		Title:        item.Title,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		Country:      item.Country,
		Visible:      fmt.Sprintf("%v", item.Visible),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDemandNoticeViews(items []*DemandNotice) []*DemandNoticeView {
	views := []*DemandNoticeView{}
	for _, item := range items {
		views = append(views, ToDemandNoticeView(item))
	}
	return views
}

func SumDemandNoticeView(view *DemandNoticeView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedLeadTimeDays) + parsedScore, nil
}

// DemandNoticeCoordinator moves demand notices through their life cycle and keeps a journal of what it did.
type DemandNoticeCoordinator struct {
	Store     DemandNoticeStore
	Validator *DemandNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandNoticeEngine
}

func (d *DemandNoticeCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandNoticeCoordinator) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand notice %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandNoticeStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DemandNoticeCoordinator) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand notice %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandNoticeStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DemandNoticeCoordinator) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand notice %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandNoticeCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDemandNoticeCoordinator(store DemandNoticeStore, clockValue clock.Clock, flagsValue *flags.Registry) *DemandNoticeCoordinator {
	return &DemandNoticeCoordinator{
		Store:     store,
		Validator: DefaultDemandNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandNoticeEngine(flagsValue),
	}
}

// ClassifyDemandNotice names the band a demand notice score falls in.
func ClassifyDemandNotice(score float64) string {
	if score < 57.9 {
		return "low"
	}
	if score < 82.3 {
		return "high"
	}
	if score < 86.4 {
		return "minimal"
	}
	return "medium"
}

// DemandNoticeBudgetFit counts how many amounts fit in a budget of 64987.0, in order.
func DemandNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64987.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeDemandNotice runs the default retry policy against a probe that succeeds late.
func ProbeDemandNotice() int {
	policy := retry.DefaultPolicy("demand-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
