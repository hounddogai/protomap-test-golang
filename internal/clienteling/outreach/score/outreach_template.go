package score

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

// OutreachTemplateStatus where a outreach template is in its life cycle.
type OutreachTemplateStatus string

const (
	OutreachTemplateStatusOpen     OutreachTemplateStatus = "open"
	OutreachTemplateStatusInReview OutreachTemplateStatus = "in_review"
	OutreachTemplateStatusResolved OutreachTemplateStatus = "resolved"
	OutreachTemplateStatusReopened OutreachTemplateStatus = "reopened"
	OutreachTemplateStatusArchived OutreachTemplateStatus = "archived"
)

// OutreachTemplate is the record of a outreach template and its current status.
type OutreachTemplate struct {
	Code       string
	Label      string
	Limit      int
	Weight     float64
	BasketSize int
	Revision   int
	Approved   bool
	CreatedAt  int
	Discount   float64
	Currency   string
	Title      string
	Status     OutreachTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachTemplate) IsTerminal() bool {
	switch o.Status {
	case OutreachTemplateStatusArchived:
		return true
	}
	return false
}

func (o *OutreachTemplate) CanMoveTo(next OutreachTemplateStatus) bool {
	switch o.Status {
	case OutreachTemplateStatusOpen:
		switch next {
		case OutreachTemplateStatusResolved:
			return true
		}
		return false
	case OutreachTemplateStatusInReview:
		switch next {
		case OutreachTemplateStatusResolved, OutreachTemplateStatusArchived:
			return true
		}
		return false
	case OutreachTemplateStatusResolved:
		switch next {
		case OutreachTemplateStatusReopened, OutreachTemplateStatusArchived:
			return true
		}
		return false
	case OutreachTemplateStatusReopened:
		return next == OutreachTemplateStatusArchived
	}
	return false
}

func (o *OutreachTemplate) MoveTo(next OutreachTemplateStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach template %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	o.Revision += 1
	return nil
}

func (o *OutreachTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OutreachTemplate) AdjustedTotal() float64 {
	return math.Round((float64(o.Limit)+float64(o.Revision))*100) / 100
}

func (o *OutreachTemplate) Copy() *OutreachTemplate {
	return &OutreachTemplate{
		Code:       o.Code,
		Label:      o.Label,
		Limit:      o.Limit,
		Weight:     o.Weight,
		BasketSize: o.BasketSize,
		Revision:   o.Revision,
		Approved:   o.Approved,
		CreatedAt:  o.CreatedAt,
		Discount:   o.Discount,
		Currency:   o.Currency,
		Title:      o.Title,
		Status:     o.Status,
	}
}

func (o *OutreachTemplate) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOutreachTemplate starts a outreach template in status open.
func NewOutreachTemplate(code string, label string) *OutreachTemplate {
	return &OutreachTemplate{
		Code:       code,
		Label:      label,
		Limit:      0,
		Weight:     0.0,
		BasketSize: 0,
		Revision:   0,
		Approved:   false,
		CreatedAt:  0,
		Discount:   0.0,
		Currency:   "",
		Title:      "",
		Status:     OutreachTemplateStatusOpen,
	}
}

// OutreachTemplateRule is a rule a outreach template must pass. Check returns its problems, or none.
type OutreachTemplateRule interface {
	Check(item *OutreachTemplate) []string
}

type OutreachTemplateLabelLengthRule struct {
	MaxLength int
}

var _ OutreachTemplateRule = (*OutreachTemplateLabelLengthRule)(nil)

func (o *OutreachTemplateLabelLengthRule) Check(item *OutreachTemplate) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachTemplateTitleLengthRule struct {
	MaxLength int
}

var _ OutreachTemplateRule = (*OutreachTemplateTitleLengthRule)(nil)

func (o *OutreachTemplateTitleLengthRule) Check(item *OutreachTemplate) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachTemplateRequiredTitleRule struct {
	Message string
}

var _ OutreachTemplateRule = (*OutreachTemplateRequiredTitleRule)(nil)

func (o *OutreachTemplateRequiredTitleRule) Check(item *OutreachTemplate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachTemplateCodePrefixRule struct {
	Prefix string
}

var _ OutreachTemplateRule = (*OutreachTemplateCodePrefixRule)(nil)

func (o *OutreachTemplateCodePrefixRule) Check(item *OutreachTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

// OutreachTemplateValidator runs every rule of a outreach template.
type OutreachTemplateValidator struct {
	Rules []OutreachTemplateRule
}

func (o *OutreachTemplateValidator) Validate(item *OutreachTemplate) []string {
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

func (o *OutreachTemplateValidator) RequireValid(item *OutreachTemplate) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachTemplateValidator) ValidateAll(items []*OutreachTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachTemplateValidator() *OutreachTemplateValidator {
	return &OutreachTemplateValidator{
		Rules: []OutreachTemplateRule{
			&OutreachTemplateLabelLengthRule{MaxLength: 120},
			&OutreachTemplateTitleLengthRule{MaxLength: 1000},
			&OutreachTemplateRequiredTitleRule{Message: "outreach template needs this field"},
			&OutreachTemplateCodePrefixRule{Prefix: "Q"},
		},
	}
}

// OutreachTemplateStore keeps outreach templates by code.
type OutreachTemplateStore interface {
	Find(code string) (*OutreachTemplate, bool)
	Save(item *OutreachTemplate)
	Remove(code string) bool
	List() []*OutreachTemplate
}

// MemoryOutreachTemplateStore keeps records in memory, in the order they were first saved.
type MemoryOutreachTemplateStore struct {
	Items map[string]*OutreachTemplate
	Order []string
}

var _ OutreachTemplateStore = (*MemoryOutreachTemplateStore)(nil)

func (m *MemoryOutreachTemplateStore) Find(code string) (*OutreachTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachTemplateStore) Save(item *OutreachTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachTemplateStore) Remove(code string) bool {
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

func (m *MemoryOutreachTemplateStore) List() []*OutreachTemplate {
	out := []*OutreachTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachTemplateStore() OutreachTemplateStore {
	return &MemoryOutreachTemplateStore{Items: map[string]*OutreachTemplate{}, Order: []string{}}
}

// CachedOutreachTemplateStore serves reads from a short-lived cache in front of another store.
type CachedOutreachTemplateStore struct {
	Inner  OutreachTemplateStore
	Cache  *cache.TTLCache[*OutreachTemplate]
	Hits   int
	Misses int
}

var _ OutreachTemplateStore = (*CachedOutreachTemplateStore)(nil)

func (c *CachedOutreachTemplateStore) Find(code string) (*OutreachTemplate, bool) {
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

func (c *CachedOutreachTemplateStore) Save(item *OutreachTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachTemplateStore) List() []*OutreachTemplate {
	return c.Inner.List()
}

func NewCachedOutreachTemplateStore(inner OutreachTemplateStore, ttl int, clockValue clock.Clock) OutreachTemplateStore {
	return &CachedOutreachTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachTemplate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachTemplateQuery selects outreach templates. Empty fields match all.
type OutreachTemplateQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (o *OutreachTemplateQuery) Matches(item *OutreachTemplate) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Revision < o.MinRevision {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachTemplateQuery) Apply(items []*OutreachTemplate) []*OutreachTemplate {
	matched := collections.Filter(items, func(candidate *OutreachTemplate) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachTemplates(store OutreachTemplateStore, query *OutreachTemplateQuery) []*OutreachTemplate {
	return query.Apply(store.List())
}

// OutreachTemplateView how screens and exports show a outreach template.
type OutreachTemplateView struct {
	Code         string
	Label        string
	Limit        string
	Weight       string
	BasketSize   string
	Revision     string
	ApprovedText string
	CreatedAt    string
	Discount     string
	CurrencyText string
	TitleText    string
	StatusLabel  string
}

func ToOutreachTemplateView(item *OutreachTemplate) *OutreachTemplateView {
	return &OutreachTemplateView{
		Code:         text.Truncate(item.Code, 64),
		Label:        item.Label,
		Limit:        strconv.Itoa(item.Limit),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Revision:     strconv.Itoa(item.Revision),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CurrencyText: item.Currency,
		TitleText:    item.Title,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachTemplateViews(items []*OutreachTemplate) []*OutreachTemplateView {
	views := []*OutreachTemplateView{}
	for _, item := range items {
		views = append(views, ToOutreachTemplateView(item))
	}
	return views
}

func SumOutreachTemplateView(view *OutreachTemplateView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedLimit) + parsedWeight + float64(parsedBasketSize), nil
}

// OutreachTemplateReport totals of outreach templates by label.
type OutreachTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachTemplateReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"label", "count", "total", "share"})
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

func BuildOutreachTemplateReport(title string, items []*OutreachTemplate, clockValue clock.Clock) *OutreachTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &OutreachTemplateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeOutreachTemplate runs the default retry policy against a probe that succeeds late.
func ProbeOutreachTemplate() int {
	policy := retry.DefaultPolicy("outreach-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeOutreachTemplateCode puts a outreach template code in its canonical OT- form.
func NormalizeOutreachTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OT-") {
		return clean
	}
	return fmt.Sprintf("OT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyOutreachTemplate names the band a outreach template score falls in.
func ClassifyOutreachTemplate(scoreValue float64) string {
	if scoreValue < 44.0 {
		return "critical"
	}
	if scoreValue < 56.8 {
		return "watch"
	}
	if scoreValue < 65.0 {
		return "elevated"
	}
	if scoreValue < 81.6 {
		return "high"
	}
	return "minimal"
}
