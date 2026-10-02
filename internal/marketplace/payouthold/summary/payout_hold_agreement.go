package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldAgreementStatus where a payout hold agreement is in its life cycle.
type PayoutHoldAgreementStatus string

const (
	PayoutHoldAgreementStatusNew     PayoutHoldAgreementStatus = "new"
	PayoutHoldAgreementStatusQueued  PayoutHoldAgreementStatus = "queued"
	PayoutHoldAgreementStatusRunning PayoutHoldAgreementStatus = "running"
	PayoutHoldAgreementStatusDone    PayoutHoldAgreementStatus = "done"
	PayoutHoldAgreementStatusFailed  PayoutHoldAgreementStatus = "failed"
)

// PayoutHoldAgreement is the record of a payout hold agreement and its current status.
type PayoutHoldAgreement struct {
	Code         string
	Name         string
	Attempts     int
	Checksum     string
	ContactEmail string
	Threshold    float64
	Margin       float64
	Status       PayoutHoldAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldAgreement) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldAgreementStatusFailed:
		return true
	}
	return false
}

func (p *PayoutHoldAgreement) CanMoveTo(next PayoutHoldAgreementStatus) bool {
	switch p.Status {
	case PayoutHoldAgreementStatusNew:
		return next == PayoutHoldAgreementStatusDone
	case PayoutHoldAgreementStatusQueued:
		switch next {
		case PayoutHoldAgreementStatusRunning:
			return true
		}
		return false
	case PayoutHoldAgreementStatusRunning:
		return next == PayoutHoldAgreementStatusDone
	case PayoutHoldAgreementStatusDone:
		return next == PayoutHoldAgreementStatusFailed
	}
	return false
}

func (p *PayoutHoldAgreement) MoveTo(next PayoutHoldAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldAgreement) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PayoutHoldAgreement) EffectiveValue() float64 {
	return math.Round(float64(p.Attempts)*p.Margin*100) / 100
}

func (p *PayoutHoldAgreement) Copy() *PayoutHoldAgreement {
	return &PayoutHoldAgreement{
		Code:         p.Code,
		Name:         p.Name,
		Attempts:     p.Attempts,
		Checksum:     p.Checksum,
		ContactEmail: p.ContactEmail,
		Threshold:    p.Threshold,
		Margin:       p.Margin,
		Status:       p.Status,
	}
}

func (p *PayoutHoldAgreement) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPayoutHoldAgreement starts a payout hold agreement in status new.
func NewPayoutHoldAgreement(code string, name string) *PayoutHoldAgreement {
	return &PayoutHoldAgreement{
		Code:         code,
		Name:         name,
		Attempts:     0,
		Checksum:     "",
		ContactEmail: "",
		Threshold:    0.0,
		Margin:       0.0,
		Status:       PayoutHoldAgreementStatusNew,
	}
}

// PayoutHoldAgreementRule is a rule a payout hold agreement must pass. Check returns its problems, or none.
type PayoutHoldAgreementRule interface {
	Check(item *PayoutHoldAgreement) []string
}

type PayoutHoldAgreementRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldAgreementRule = (*PayoutHoldAgreementRequiredCodeRule)(nil)

func (p *PayoutHoldAgreementRequiredCodeRule) Check(item *PayoutHoldAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldAgreementNameLengthRule struct {
	MaxLength int
}

var _ PayoutHoldAgreementRule = (*PayoutHoldAgreementNameLengthRule)(nil)

func (p *PayoutHoldAgreementNameLengthRule) Check(item *PayoutHoldAgreement) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldAgreementRequiredChecksumRule struct {
	Message string
}

var _ PayoutHoldAgreementRule = (*PayoutHoldAgreementRequiredChecksumRule)(nil)

func (p *PayoutHoldAgreementRequiredChecksumRule) Check(item *PayoutHoldAgreement) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldAgreementCodePrefixRule struct {
	Prefix string
}

var _ PayoutHoldAgreementRule = (*PayoutHoldAgreementCodePrefixRule)(nil)

func (p *PayoutHoldAgreementCodePrefixRule) Check(item *PayoutHoldAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PayoutHoldAgreementValidator runs every rule of a payout hold agreement.
type PayoutHoldAgreementValidator struct {
	Rules []PayoutHoldAgreementRule
}

func (p *PayoutHoldAgreementValidator) Validate(item *PayoutHoldAgreement) []string {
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

func (p *PayoutHoldAgreementValidator) RequireValid(item *PayoutHoldAgreement) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldAgreementValidator) ValidateAll(items []*PayoutHoldAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldAgreementValidator() *PayoutHoldAgreementValidator {
	return &PayoutHoldAgreementValidator{
		Rules: []PayoutHoldAgreementRule{
			&PayoutHoldAgreementRequiredCodeRule{Message: "payout hold agreement needs an entry"},
			&PayoutHoldAgreementNameLengthRule{MaxLength: 1000},
			&PayoutHoldAgreementRequiredChecksumRule{Message: "payout hold agreement needs a value"},
			&PayoutHoldAgreementCodePrefixRule{Prefix: "REF"},
		},
	}
}

// PayoutHoldAgreementStore keeps payout hold agreements by code.
type PayoutHoldAgreementStore interface {
	Find(code string) (*PayoutHoldAgreement, bool)
	Save(item *PayoutHoldAgreement)
	Remove(code string) bool
	List() []*PayoutHoldAgreement
}

// MemoryPayoutHoldAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldAgreementStore struct {
	Items map[string]*PayoutHoldAgreement
	Order []string
}

var _ PayoutHoldAgreementStore = (*MemoryPayoutHoldAgreementStore)(nil)

func (m *MemoryPayoutHoldAgreementStore) Find(code string) (*PayoutHoldAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldAgreementStore) Save(item *PayoutHoldAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldAgreementStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldAgreementStore) List() []*PayoutHoldAgreement {
	out := []*PayoutHoldAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldAgreementStore() PayoutHoldAgreementStore {
	return &MemoryPayoutHoldAgreementStore{Items: map[string]*PayoutHoldAgreement{}, Order: []string{}}
}

// CachedPayoutHoldAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldAgreementStore struct {
	Inner  PayoutHoldAgreementStore
	Cache  *cache.TTLCache[*PayoutHoldAgreement]
	Hits   int
	Misses int
}

var _ PayoutHoldAgreementStore = (*CachedPayoutHoldAgreementStore)(nil)

func (c *CachedPayoutHoldAgreementStore) Find(code string) (*PayoutHoldAgreement, bool) {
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

func (c *CachedPayoutHoldAgreementStore) Save(item *PayoutHoldAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldAgreementStore) List() []*PayoutHoldAgreement {
	return c.Inner.List()
}

func NewCachedPayoutHoldAgreementStore(inner PayoutHoldAgreementStore, ttl int, clockValue clock.Clock) PayoutHoldAgreementStore {
	return &CachedPayoutHoldAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldAgreementQuery selects payout hold agreements. Empty fields match all.
type PayoutHoldAgreementQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PayoutHoldAgreementQuery) Matches(item *PayoutHoldAgreement) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Margin < p.MinMargin {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldAgreementQuery) Apply(items []*PayoutHoldAgreement) []*PayoutHoldAgreement {
	matched := collections.Filter(items, func(candidate *PayoutHoldAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldAgreements(store PayoutHoldAgreementStore, query *PayoutHoldAgreementQuery) []*PayoutHoldAgreement {
	return query.Apply(store.List())
}

// PayoutHoldAgreementView how screens and exports show a payout hold agreement.
type PayoutHoldAgreementView struct {
	Code             string
	Name             string
	Attempts         string
	ChecksumText     string
	ContactEmailText string
	ThresholdText    string
	Margin           string
	StatusLabel      string
}

func ToPayoutHoldAgreementView(item *PayoutHoldAgreement) *PayoutHoldAgreementView {
	return &PayoutHoldAgreementView{
		Code:             item.Code,
		Name:             item.Name,
		Attempts:         strconv.Itoa(item.Attempts),
		ChecksumText:     item.Checksum,
		ContactEmailText: item.ContactEmail,
		ThresholdText:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldAgreementViews(items []*PayoutHoldAgreement) []*PayoutHoldAgreementView {
	views := []*PayoutHoldAgreementView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldAgreementView(item))
	}
	return views
}

func SumPayoutHoldAgreementView(view *PayoutHoldAgreementView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedAttempts) + parsedThreshold + parsedMargin, nil
}

// PayoutHoldAgreementReport totals of payout hold agreements by name.
type PayoutHoldAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldAgreementReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPayoutHoldAgreementReport(title string, items []*PayoutHoldAgreement, clockValue clock.Clock) *PayoutHoldAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &PayoutHoldAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PayoutHoldAgreementWorkflow moves payout hold agreements through their life cycle and keeps a journal of
// what it did.
type PayoutHoldAgreementWorkflow struct {
	Store     PayoutHoldAgreementStore
	Validator *PayoutHoldAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldAgreementWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldAgreementWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold agreement %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldAgreementStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PayoutHoldAgreementWorkflow) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold agreement %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldAgreementStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PayoutHoldAgreementWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPayoutHoldAgreementWorkflow(store PayoutHoldAgreementStore, clockValue clock.Clock) *PayoutHoldAgreementWorkflow {
	return &PayoutHoldAgreementWorkflow{
		Store:     store,
		Validator: DefaultPayoutHoldAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergePayoutHoldAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPayoutHoldAgreement names the band a payout hold agreement score falls in.
func ClassifyPayoutHoldAgreement(score float64) string {
	if score < 2.0 {
		return "ok"
	}
	if score < 10.5 {
		return "low"
	}
	if score < 23.7 {
		return "critical"
	}
	if score < 94.0 {
		return "medium"
	}
	return "minimal"
}
