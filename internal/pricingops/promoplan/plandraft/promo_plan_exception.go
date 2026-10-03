package plandraft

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanExceptionStatus where a promo plan exception is in its life cycle.
type PromoPlanExceptionStatus string

const (
	PromoPlanExceptionStatusDraft     PromoPlanExceptionStatus = "draft"
	PromoPlanExceptionStatusPending   PromoPlanExceptionStatus = "pending"
	PromoPlanExceptionStatusActive    PromoPlanExceptionStatus = "active"
	PromoPlanExceptionStatusSuspended PromoPlanExceptionStatus = "suspended"
	PromoPlanExceptionStatusClosed    PromoPlanExceptionStatus = "closed"
)

// PromoPlanException is one promo plan exception, with what the planners need to act on it.
type PromoPlanException struct {
	Code         string
	Name         string
	Sequence     int
	ExpiresAt    int
	Region       string
	Visible      bool
	Score        float64
	Phone        string
	ContactEmail string
	Status       PromoPlanExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanException) IsTerminal() bool {
	switch p.Status {
	case PromoPlanExceptionStatusClosed:
		return true
	}
	return false
}

func (p *PromoPlanException) CanMoveTo(next PromoPlanExceptionStatus) bool {
	switch p.Status {
	case PromoPlanExceptionStatusDraft:
		switch next {
		case PromoPlanExceptionStatusActive:
			return true
		}
		return false
	case PromoPlanExceptionStatusPending:
		switch next {
		case PromoPlanExceptionStatusSuspended, PromoPlanExceptionStatusClosed:
			return true
		}
		return false
	case PromoPlanExceptionStatusActive:
		return next == PromoPlanExceptionStatusSuspended
	case PromoPlanExceptionStatusSuspended:
		switch next {
		case PromoPlanExceptionStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanException) MoveTo(next PromoPlanExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanException) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PromoPlanException) EffectiveValue() float64 {
	return math.Round(float64(p.Sequence)*float64(p.ExpiresAt)*100) / 100
}

func (p *PromoPlanException) Copy() *PromoPlanException {
	return &PromoPlanException{
		Code:         p.Code,
		Name:         p.Name,
		Sequence:     p.Sequence,
		ExpiresAt:    p.ExpiresAt,
		Region:       p.Region,
		Visible:      p.Visible,
		Score:        p.Score,
		Phone:        p.Phone,
		ContactEmail: p.ContactEmail,
		Status:       p.Status,
	}
}

func (p *PromoPlanException) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPromoPlanException starts a promo plan exception in status draft.
func NewPromoPlanException(code string, name string) *PromoPlanException {
	return &PromoPlanException{
		Code:         code,
		Name:         name,
		Sequence:     0,
		ExpiresAt:    0,
		Region:       "",
		Visible:      false,
		Score:        0.0,
		Phone:        "",
		ContactEmail: "",
		Status:       PromoPlanExceptionStatusDraft,
	}
}

// PromoPlanExceptionRule is a rule a promo plan exception must pass. Check returns its problems, or none.
type PromoPlanExceptionRule interface {
	Check(item *PromoPlanException) []string
}

type PromoPlanExceptionSequenceRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanExceptionRule = (*PromoPlanExceptionSequenceRangeRule)(nil)

func (p *PromoPlanExceptionSequenceRangeRule) Check(item *PromoPlanException) []string {
	value := item.Sequence
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanExceptionRequiredRegionRule struct {
	Message string
}

var _ PromoPlanExceptionRule = (*PromoPlanExceptionRequiredRegionRule)(nil)

func (p *PromoPlanExceptionRequiredRegionRule) Check(item *PromoPlanException) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanExceptionAllowedNameRule struct {
	Allowed []string
}

var _ PromoPlanExceptionRule = (*PromoPlanExceptionAllowedNameRule)(nil)

func (p *PromoPlanExceptionAllowedNameRule) Check(item *PromoPlanException) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

type PromoPlanExceptionRequiredPhoneRule struct {
	Message string
}

var _ PromoPlanExceptionRule = (*PromoPlanExceptionRequiredPhoneRule)(nil)

func (p *PromoPlanExceptionRequiredPhoneRule) Check(item *PromoPlanException) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanExceptionNameLengthRule struct {
	MaxLength int
}

var _ PromoPlanExceptionRule = (*PromoPlanExceptionNameLengthRule)(nil)

func (p *PromoPlanExceptionNameLengthRule) Check(item *PromoPlanException) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanExceptionValidator runs every rule of a promo plan exception.
type PromoPlanExceptionValidator struct {
	Rules []PromoPlanExceptionRule
}

func (p *PromoPlanExceptionValidator) Validate(item *PromoPlanException) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanExceptionValidator) RequireValid(item *PromoPlanException) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanExceptionValidator) ValidateAll(items []*PromoPlanException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanExceptionValidator() *PromoPlanExceptionValidator {
	return &PromoPlanExceptionValidator{
		Rules: []PromoPlanExceptionRule{
			&PromoPlanExceptionSequenceRangeRule{Min: 80, Max: 86400},
			&PromoPlanExceptionRequiredRegionRule{Message: "promo plan exception needs a value"},
			&PromoPlanExceptionAllowedNameRule{Allowed: []string{"rolling"}},
			&PromoPlanExceptionRequiredPhoneRule{Message: "promo plan exception needs this field"},
			&PromoPlanExceptionNameLengthRule{MaxLength: 32},
		},
	}
}

// PromoPlanExceptionStore keeps promo plan exceptions by code.
type PromoPlanExceptionStore interface {
	Find(code string) (*PromoPlanException, bool)
	Save(item *PromoPlanException)
	Remove(code string) bool
	List() []*PromoPlanException
}

// MemoryPromoPlanExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanExceptionStore struct {
	Items map[string]*PromoPlanException
	Order []string
}

var _ PromoPlanExceptionStore = (*MemoryPromoPlanExceptionStore)(nil)

func (m *MemoryPromoPlanExceptionStore) Find(code string) (*PromoPlanException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanExceptionStore) Save(item *PromoPlanException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanExceptionStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanExceptionStore) List() []*PromoPlanException {
	out := []*PromoPlanException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanExceptionStore() PromoPlanExceptionStore {
	return &MemoryPromoPlanExceptionStore{Items: map[string]*PromoPlanException{}, Order: []string{}}
}

// CachedPromoPlanExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanExceptionStore struct {
	Inner  PromoPlanExceptionStore
	Cache  *cache.TTLCache[*PromoPlanException]
	Hits   int
	Misses int
}

var _ PromoPlanExceptionStore = (*CachedPromoPlanExceptionStore)(nil)

func (c *CachedPromoPlanExceptionStore) Find(code string) (*PromoPlanException, bool) {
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

func (c *CachedPromoPlanExceptionStore) Save(item *PromoPlanException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanExceptionStore) List() []*PromoPlanException {
	return c.Inner.List()
}

func NewCachedPromoPlanExceptionStore(inner PromoPlanExceptionStore, ttl int, clockValue clock.Clock) PromoPlanExceptionStore {
	return &CachedPromoPlanExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanException](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanExceptionQuery selects promo plan exceptions. Empty fields match all.
type PromoPlanExceptionQuery struct {
	Region       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (p *PromoPlanExceptionQuery) Matches(item *PromoPlanException) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.ExpiresAt < p.MinExpiresAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanExceptionQuery) Apply(items []*PromoPlanException) []*PromoPlanException {
	matched := collections.Filter(items, func(candidate *PromoPlanException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanExceptions(store PromoPlanExceptionStore, query *PromoPlanExceptionQuery) []*PromoPlanException {
	return query.Apply(store.List())
}

// PromoPlanExceptionView how screens and exports show a promo plan exception.
type PromoPlanExceptionView struct {
	Code             string
	Name             string
	Sequence         string
	ExpiresAtText    string
	Region           string
	Visible          string
	Score            string
	Phone            string
	ContactEmailText string
	StatusLabel      string
}

func ToPromoPlanExceptionView(item *PromoPlanException) *PromoPlanExceptionView {
	return &PromoPlanExceptionView{
		Code:             text.Truncate(item.Code, 40),
		Name:             item.Name,
		Sequence:         strconv.Itoa(item.Sequence),
		ExpiresAtText:    strconv.Itoa(item.ExpiresAt),
		Region:           text.Truncate(item.Region, 120),
		Visible:          fmt.Sprintf("%v", item.Visible),
		Score:            strconv.FormatFloat(item.Score, 'f', 2, 64),
		Phone:            item.Phone,
		ContactEmailText: item.ContactEmail,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanExceptionViews(items []*PromoPlanException) []*PromoPlanExceptionView {
	views := []*PromoPlanExceptionView{}
	for _, item := range items {
		views = append(views, ToPromoPlanExceptionView(item))
	}
	return views
}

func SumPromoPlanExceptionView(view *PromoPlanExceptionView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedSequence) + float64(parsedExpiresAt) + parsedScore, nil
}

// PromoPlanExceptionReport totals of promo plan exceptions by region.
type PromoPlanExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanExceptionReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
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

func BuildPromoPlanExceptionReport(title string, items []*PromoPlanException, clockValue clock.Clock) *PromoPlanExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &PromoPlanExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PromoPlanExceptionDesk moves promo plan exceptions through their life cycle and keeps a journal of what it
// did.
type PromoPlanExceptionDesk struct {
	Store     PromoPlanExceptionStore
	Validator *PromoPlanExceptionValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PromoPlanExceptionDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanExceptionDesk) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan exception %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanExceptionStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PromoPlanExceptionDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan exception %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanExceptionStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PromoPlanExceptionDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewPromoPlanExceptionDesk(store PromoPlanExceptionStore, clockValue clock.Clock) *PromoPlanExceptionDesk {
	return &PromoPlanExceptionDesk{
		Store:     store,
		Validator: DefaultPromoPlanExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPromoPlanException names the band a promo plan exception score falls in.
func ClassifyPromoPlanException(score float64) string {
	if score < 41.4 {
		return "watch"
	}
	if score < 67.0 {
		return "high"
	}
	if score < 98.6 {
		return "low"
	}
	return "medium"
}

func PromoPlanExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PromoPlanExceptionBudgetFit counts how many amounts fit in a budget of 1663.0, in order.
func PromoPlanExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1663.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePromoPlanException runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanException() int {
	policy := retry.DefaultPolicy("promo-plan-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
