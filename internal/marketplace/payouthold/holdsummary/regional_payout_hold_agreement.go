package holdsummary

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalPayoutHoldAgreementStatus where a regional payout hold agreement is in its life cycle.
type RegionalPayoutHoldAgreementStatus string

const (
	RegionalPayoutHoldAgreementStatusNew     RegionalPayoutHoldAgreementStatus = "new"
	RegionalPayoutHoldAgreementStatusQueued  RegionalPayoutHoldAgreementStatus = "queued"
	RegionalPayoutHoldAgreementStatusRunning RegionalPayoutHoldAgreementStatus = "running"
	RegionalPayoutHoldAgreementStatusDone    RegionalPayoutHoldAgreementStatus = "done"
	RegionalPayoutHoldAgreementStatusFailed  RegionalPayoutHoldAgreementStatus = "failed"
)

// RegionalPayoutHoldAgreement is a regional payout hold agreement as the payout hold team keeps it.
type RegionalPayoutHoldAgreement struct {
	Code         string
	Title        string
	Limit        int
	ContactEmail string
	Tags         []string
	Unit         string
	Threshold    float64
	Retries      int
	Status       RegionalPayoutHoldAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalPayoutHoldAgreement) IsTerminal() bool {
	switch r.Status {
	case RegionalPayoutHoldAgreementStatusFailed:
		return true
	}
	return false
}

func (r *RegionalPayoutHoldAgreement) CanMoveTo(next RegionalPayoutHoldAgreementStatus) bool {
	switch r.Status {
	case RegionalPayoutHoldAgreementStatusNew:
		switch next {
		case RegionalPayoutHoldAgreementStatusFailed:
			return true
		}
		return false
	case RegionalPayoutHoldAgreementStatusQueued:
		switch next {
		case RegionalPayoutHoldAgreementStatusRunning, RegionalPayoutHoldAgreementStatusFailed:
			return true
		}
		return false
	case RegionalPayoutHoldAgreementStatusRunning:
		switch next {
		case RegionalPayoutHoldAgreementStatusDone:
			return true
		}
		return false
	case RegionalPayoutHoldAgreementStatusDone:
		return next == RegionalPayoutHoldAgreementStatusFailed
	}
	return false
}

func (r *RegionalPayoutHoldAgreement) MoveTo(next RegionalPayoutHoldAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional payout hold agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalPayoutHoldAgreement) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RegionalPayoutHoldAgreement) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RegionalPayoutHoldAgreement) AdjustedLoad() float64 {
	return math.Round(float64(r.Retries)*float64(r.Limit)*100) / 100
}

func (r *RegionalPayoutHoldAgreement) Copy() *RegionalPayoutHoldAgreement {
	return &RegionalPayoutHoldAgreement{
		Code:         r.Code,
		Title:        r.Title,
		Limit:        r.Limit,
		ContactEmail: r.ContactEmail,
		Tags:         r.Tags,
		Unit:         r.Unit,
		Threshold:    r.Threshold,
		Retries:      r.Retries,
		Status:       r.Status,
	}
}

func (r *RegionalPayoutHoldAgreement) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRegionalPayoutHoldAgreement starts a regional payout hold agreement in status new.
func NewRegionalPayoutHoldAgreement(code string, title string) *RegionalPayoutHoldAgreement {
	return &RegionalPayoutHoldAgreement{
		Code:         code,
		Title:        title,
		Limit:        0,
		ContactEmail: "",
		Tags:         []string{},
		Unit:         "",
		Threshold:    0.0,
		Retries:      0,
		Status:       RegionalPayoutHoldAgreementStatusNew,
	}
}

// RegionalPayoutHoldAgreementRule is a rule a regional payout hold agreement must pass. Check returns its
// problems, or none.
type RegionalPayoutHoldAgreementRule interface {
	Check(item *RegionalPayoutHoldAgreement) []string
}

type RegionalPayoutHoldAgreementRequiredContactEmailRule struct {
	Message string
}

var _ RegionalPayoutHoldAgreementRule = (*RegionalPayoutHoldAgreementRequiredContactEmailRule)(nil)

func (r *RegionalPayoutHoldAgreementRequiredContactEmailRule) Check(item *RegionalPayoutHoldAgreement) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalPayoutHoldAgreementRequiredTitleRule struct {
	Message string
}

var _ RegionalPayoutHoldAgreementRule = (*RegionalPayoutHoldAgreementRequiredTitleRule)(nil)

func (r *RegionalPayoutHoldAgreementRequiredTitleRule) Check(item *RegionalPayoutHoldAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalPayoutHoldAgreementRetriesRangeRule struct {
	Min int
	Max int
}

var _ RegionalPayoutHoldAgreementRule = (*RegionalPayoutHoldAgreementRetriesRangeRule)(nil)

func (r *RegionalPayoutHoldAgreementRetriesRangeRule) Check(item *RegionalPayoutHoldAgreement) []string {
	value := item.Retries
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalPayoutHoldAgreementUnitLengthRule struct {
	MaxLength int
}

var _ RegionalPayoutHoldAgreementRule = (*RegionalPayoutHoldAgreementUnitLengthRule)(nil)

func (r *RegionalPayoutHoldAgreementUnitLengthRule) Check(item *RegionalPayoutHoldAgreement) []string {
	size := len(item.Unit)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalPayoutHoldAgreementAllowedUnitRule struct {
	Allowed []string
}

var _ RegionalPayoutHoldAgreementRule = (*RegionalPayoutHoldAgreementAllowedUnitRule)(nil)

func (r *RegionalPayoutHoldAgreementAllowedUnitRule) Check(item *RegionalPayoutHoldAgreement) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is out of range", item.Unit)}
	}
	return []string{}
}

type RegionalPayoutHoldAgreementTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ RegionalPayoutHoldAgreementRule = (*RegionalPayoutHoldAgreementTagsLimitRule)(nil)

func (r *RegionalPayoutHoldAgreementTagsLimitRule) Check(item *RegionalPayoutHoldAgreement) []string {
	problems := []string{}
	if len(item.Tags) > r.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), r.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(r.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// RegionalPayoutHoldAgreementValidator runs every rule of a regional payout hold agreement.
type RegionalPayoutHoldAgreementValidator struct {
	Rules []RegionalPayoutHoldAgreementRule
}

func (r *RegionalPayoutHoldAgreementValidator) Validate(item *RegionalPayoutHoldAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalPayoutHoldAgreementValidator) RequireValid(item *RegionalPayoutHoldAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalPayoutHoldAgreementValidator) ValidateAll(items []*RegionalPayoutHoldAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalPayoutHoldAgreementValidator() *RegionalPayoutHoldAgreementValidator {
	return &RegionalPayoutHoldAgreementValidator{
		Rules: []RegionalPayoutHoldAgreementRule{
			&RegionalPayoutHoldAgreementRequiredContactEmailRule{
				Message: "regional payout hold agreement needs this field",
			},
			&RegionalPayoutHoldAgreementRequiredTitleRule{
				Message: "regional payout hold agreement needs this field",
			},
			&RegionalPayoutHoldAgreementRetriesRangeRule{Min: 120, Max: 1000},
			&RegionalPayoutHoldAgreementUnitLengthRule{MaxLength: 64},
			&RegionalPayoutHoldAgreementAllowedUnitRule{Allowed: []string{"seasonal", "weighted"}},
			&RegionalPayoutHoldAgreementTagsLimitRule{
				MaxCount: 64,
				Banned:   []string{"adaptive", "scheduled", "primary"},
			},
		},
	}
}

// RegionalPayoutHoldAgreementView how screens and exports show a regional payout hold agreement.
type RegionalPayoutHoldAgreementView struct {
	Code         string
	TitleText    string
	LimitText    string
	ContactEmail string
	Unit         string
	Threshold    string
	RetriesText  string
	StatusLabel  string
}

func ToRegionalPayoutHoldAgreementView(item *RegionalPayoutHoldAgreement) *RegionalPayoutHoldAgreementView {
	return &RegionalPayoutHoldAgreementView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 40),
		LimitText:    strconv.Itoa(item.Limit),
		ContactEmail: item.ContactEmail,
		Unit:         item.Unit,
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		RetriesText:  strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalPayoutHoldAgreementViews(items []*RegionalPayoutHoldAgreement) []*RegionalPayoutHoldAgreementView {
	views := []*RegionalPayoutHoldAgreementView{}
	for _, item := range items {
		views = append(views, ToRegionalPayoutHoldAgreementView(item))
	}
	return views
}

func SumRegionalPayoutHoldAgreementView(view *RegionalPayoutHoldAgreementView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedLimit) + parsedThreshold + float64(parsedRetries), nil
}

// RegionalPayoutHoldAgreementReport totals of regional payout hold agreements by unit.
type RegionalPayoutHoldAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalPayoutHoldAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalPayoutHoldAgreementReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalPayoutHoldAgreementReport(title string, items []*RegionalPayoutHoldAgreement, clockValue clock.Clock) *RegionalPayoutHoldAgreementReport {
	groups := collections.GroupBy(items, func(entry *RegionalPayoutHoldAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalPayoutHoldAgreement) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalPayoutHoldAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RegionalPayoutHoldAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RegionalPayoutHoldAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeRegionalPayoutHoldAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRegionalPayoutHoldAgreementCode puts a regional payout hold agreement code in its canonical RPHA-
// form.
func NormalizeRegionalPayoutHoldAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RPHA-") {
		return clean
	}
	return fmt.Sprintf("RPHA-%v", strings.ReplaceAll(clean, " ", "-"))
}
