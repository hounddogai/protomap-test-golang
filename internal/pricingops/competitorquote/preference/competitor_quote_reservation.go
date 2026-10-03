package preference

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteReservationStatus where a competitor quote reservation is in its life cycle.
type CompetitorQuoteReservationStatus string

const (
	CompetitorQuoteReservationStatusProposed  CompetitorQuoteReservationStatus = "proposed"
	CompetitorQuoteReservationStatusApproved  CompetitorQuoteReservationStatus = "approved"
	CompetitorQuoteReservationStatusRejected  CompetitorQuoteReservationStatus = "rejected"
	CompetitorQuoteReservationStatusWithdrawn CompetitorQuoteReservationStatus = "withdrawn"
)

// CompetitorQuoteReservation is one competitor quote reservation, with what the planners need to act on it.
type CompetitorQuoteReservation struct {
	Code       string
	Title      string
	Channel    string
	Attributes map[string]string
	Active     bool
	Approved   bool
	Score      float64
	Status     CompetitorQuoteReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteReservation) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteReservationStatusWithdrawn:
		return true
	}
	return false
}

func (c *CompetitorQuoteReservation) CanMoveTo(next CompetitorQuoteReservationStatus) bool {
	switch c.Status {
	case CompetitorQuoteReservationStatusProposed:
		return next == CompetitorQuoteReservationStatusApproved || next == CompetitorQuoteReservationStatusWithdrawn
	case CompetitorQuoteReservationStatusApproved:
		switch next {
		case CompetitorQuoteReservationStatusRejected, CompetitorQuoteReservationStatusWithdrawn:
			return true
		}
		return false
	case CompetitorQuoteReservationStatusRejected:
		return next == CompetitorQuoteReservationStatusWithdrawn
	}
	return false
}

func (c *CompetitorQuoteReservation) MoveTo(next CompetitorQuoteReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteReservation) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote reservation", c.Code)
}

func (c *CompetitorQuoteReservation) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CompetitorQuoteReservation) MeasuredValue() float64 {
	return c.Score
}

func (c *CompetitorQuoteReservation) Copy() *CompetitorQuoteReservation {
	return &CompetitorQuoteReservation{
		Code:       c.Code,
		Title:      c.Title,
		Channel:    c.Channel,
		Attributes: c.Attributes,
		Active:     c.Active,
		Approved:   c.Approved,
		Score:      c.Score,
		Status:     c.Status,
	}
}

func (c *CompetitorQuoteReservation) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCompetitorQuoteReservation starts a competitor quote reservation in status proposed.
func NewCompetitorQuoteReservation(code string, title string) *CompetitorQuoteReservation {
	return &CompetitorQuoteReservation{
		Code:       code,
		Title:      title,
		Channel:    "",
		Attributes: map[string]string{},
		Active:     false,
		Approved:   false,
		Score:      0.0,
		Status:     CompetitorQuoteReservationStatusProposed,
	}
}

// CompetitorQuoteReservationRule is a rule a competitor quote reservation must pass. Check returns its
// problems, or none.
type CompetitorQuoteReservationRule interface {
	Check(item *CompetitorQuoteReservation) []string
}

type CompetitorQuoteReservationRequiredTitleRule struct {
	Message string
}

var _ CompetitorQuoteReservationRule = (*CompetitorQuoteReservationRequiredTitleRule)(nil)

func (c *CompetitorQuoteReservationRequiredTitleRule) Check(item *CompetitorQuoteReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteReservationRequiredCodeRule struct {
	Message string
}

var _ CompetitorQuoteReservationRule = (*CompetitorQuoteReservationRequiredCodeRule)(nil)

func (c *CompetitorQuoteReservationRequiredCodeRule) Check(item *CompetitorQuoteReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteReservationChannelLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteReservationRule = (*CompetitorQuoteReservationChannelLengthRule)(nil)

func (c *CompetitorQuoteReservationChannelLengthRule) Check(item *CompetitorQuoteReservation) []string {
	size := len(item.Channel)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteReservationTitleLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteReservationRule = (*CompetitorQuoteReservationTitleLengthRule)(nil)

func (c *CompetitorQuoteReservationTitleLengthRule) Check(item *CompetitorQuoteReservation) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteReservationRequiredChannelRule struct {
	Message string
}

var _ CompetitorQuoteReservationRule = (*CompetitorQuoteReservationRequiredChannelRule)(nil)

func (c *CompetitorQuoteReservationRequiredChannelRule) Check(item *CompetitorQuoteReservation) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteReservationAllowedChannelRule struct {
	Allowed []string
}

var _ CompetitorQuoteReservationRule = (*CompetitorQuoteReservationAllowedChannelRule)(nil)

func (c *CompetitorQuoteReservationAllowedChannelRule) Check(item *CompetitorQuoteReservation) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is duplicated", item.Channel)}
	}
	return []string{}
}

// CompetitorQuoteReservationValidator runs every rule of a competitor quote reservation.
type CompetitorQuoteReservationValidator struct {
	Rules []CompetitorQuoteReservationRule
}

func (c *CompetitorQuoteReservationValidator) Validate(item *CompetitorQuoteReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteReservationValidator) RequireValid(item *CompetitorQuoteReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteReservationValidator) ValidateAll(items []*CompetitorQuoteReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteReservationValidator() *CompetitorQuoteReservationValidator {
	return &CompetitorQuoteReservationValidator{
		Rules: []CompetitorQuoteReservationRule{
			&CompetitorQuoteReservationRequiredTitleRule{Message: "competitor quote reservation needs a value"},
			&CompetitorQuoteReservationRequiredCodeRule{Message: "competitor quote reservation needs a value"},
			&CompetitorQuoteReservationChannelLengthRule{MaxLength: 32},
			&CompetitorQuoteReservationTitleLengthRule{MaxLength: 16},
			&CompetitorQuoteReservationRequiredChannelRule{
				Message: "competitor quote reservation needs a value",
			},
			&CompetitorQuoteReservationAllowedChannelRule{Allowed: []string{"seasonal"}},
		},
	}
}

// CompetitorQuoteReservationStore keeps competitor quote reservations by code.
type CompetitorQuoteReservationStore interface {
	Find(code string) (*CompetitorQuoteReservation, bool)
	Save(item *CompetitorQuoteReservation)
	Remove(code string) bool
	List() []*CompetitorQuoteReservation
}

// MemoryCompetitorQuoteReservationStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteReservationStore struct {
	Items map[string]*CompetitorQuoteReservation
	Order []string
}

var _ CompetitorQuoteReservationStore = (*MemoryCompetitorQuoteReservationStore)(nil)

func (m *MemoryCompetitorQuoteReservationStore) Find(code string) (*CompetitorQuoteReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteReservationStore) Save(item *CompetitorQuoteReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteReservationStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteReservationStore) List() []*CompetitorQuoteReservation {
	out := []*CompetitorQuoteReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteReservationStore() CompetitorQuoteReservationStore {
	return &MemoryCompetitorQuoteReservationStore{
		Items: map[string]*CompetitorQuoteReservation{},
		Order: []string{},
	}
}

// CachedCompetitorQuoteReservationStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteReservationStore struct {
	Inner  CompetitorQuoteReservationStore
	Cache  *cache.TTLCache[*CompetitorQuoteReservation]
	Hits   int
	Misses int
}

var _ CompetitorQuoteReservationStore = (*CachedCompetitorQuoteReservationStore)(nil)

func (c *CachedCompetitorQuoteReservationStore) Find(code string) (*CompetitorQuoteReservation, bool) {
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

func (c *CachedCompetitorQuoteReservationStore) Save(item *CompetitorQuoteReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteReservationStore) List() []*CompetitorQuoteReservation {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteReservationStore(inner CompetitorQuoteReservationStore, ttl int, clockValue clock.Clock) CompetitorQuoteReservationStore {
	return &CachedCompetitorQuoteReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteReservationQuery selects competitor quote reservations. Empty fields match all.
type CompetitorQuoteReservationQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *CompetitorQuoteReservationQuery) Matches(item *CompetitorQuoteReservation) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteReservationQuery) Apply(items []*CompetitorQuoteReservation) []*CompetitorQuoteReservation {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteReservation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteReservations(store CompetitorQuoteReservationStore, query *CompetitorQuoteReservationQuery) []*CompetitorQuoteReservation {
	return query.Apply(store.List())
}

// CompetitorQuoteReservationStep is one step of the competitor quote reservation calculation.
type CompetitorQuoteReservationStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteReservation, value float64) float64
}

type RoundingCompetitorQuoteReservationAdjuster struct {
	Step float64
}

var _ CompetitorQuoteReservationStep = (*RoundingCompetitorQuoteReservationAdjuster)(nil)

func (r *RoundingCompetitorQuoteReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteReservationAdjuster) Adjust(item *CompetitorQuoteReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCompetitorQuoteReservationAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteReservationStep = (*MinimumCompetitorQuoteReservationAdjuster)(nil)

func (m *MinimumCompetitorQuoteReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteReservationAdjuster) Adjust(item *CompetitorQuoteReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapCompetitorQuoteReservationAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteReservationStep = (*CapCompetitorQuoteReservationAdjuster)(nil)

func (c *CapCompetitorQuoteReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteReservationAdjuster) Adjust(item *CompetitorQuoteReservation, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCompetitorQuoteReservationAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteReservationStep = (*PercentCompetitorQuoteReservationAdjuster)(nil)

func (p *PercentCompetitorQuoteReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteReservationAdjuster) Adjust(item *CompetitorQuoteReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CompetitorQuoteReservationEngine runs the competitor quote reservation steps in order and keeps a trace of
// each.
type CompetitorQuoteReservationEngine struct {
	Steps   []CompetitorQuoteReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteReservationEngine) Compute(item *CompetitorQuoteReservation) float64 {
	current := item.MeasuredValue()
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

func (c *CompetitorQuoteReservationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteReservationEngine) EvaluateAll(items []*CompetitorQuoteReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCompetitorQuoteReservationEngine() *CompetitorQuoteReservationEngine {
	return &CompetitorQuoteReservationEngine{
		Steps: []CompetitorQuoteReservationStep{
			&RoundingCompetitorQuoteReservationAdjuster{Step: 0.1},
			&MinimumCompetitorQuoteReservationAdjuster{Minimum: 5.8},
			&CapCompetitorQuoteReservationAdjuster{Cap: 2748.0},
			&PercentCompetitorQuoteReservationAdjuster{Percent: -10.6},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 87058.7,
	}
}

// CompetitorQuoteReservationView how screens and exports show a competitor quote reservation.
type CompetitorQuoteReservationView struct {
	Code         string
	Title        string
	ChannelText  string
	Active       string
	ApprovedText string
	Score        string
	StatusLabel  string
}

func ToCompetitorQuoteReservationView(item *CompetitorQuoteReservation) *CompetitorQuoteReservationView {
	return &CompetitorQuoteReservationView{
		Code:         text.Truncate(item.Code, 80),
		Title:        text.Truncate(item.Title, 80),
		ChannelText:  item.Channel,
		Active:       fmt.Sprintf("%v", item.Active),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteReservationViews(items []*CompetitorQuoteReservation) []*CompetitorQuoteReservationView {
	views := []*CompetitorQuoteReservationView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteReservationView(item))
	}
	return views
}

func SumCompetitorQuoteReservationView(view *CompetitorQuoteReservationView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// ClassifyCompetitorQuoteReservation names the band a competitor quote reservation score falls in.
func ClassifyCompetitorQuoteReservation(score float64) string {
	if score < 13.4 {
		return "minimal"
	}
	if score < 19.9 {
		return "ok"
	}
	if score < 94.4 {
		return "watch"
	}
	return "critical"
}

func CompetitorQuoteReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
