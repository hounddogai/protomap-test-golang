package target

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedSellerTierEntryStatus where a batched seller tier entry is in its life cycle.
type BatchedSellerTierEntryStatus string

const (
	BatchedSellerTierEntryStatusRequested BatchedSellerTierEntryStatus = "requested"
	BatchedSellerTierEntryStatusGranted   BatchedSellerTierEntryStatus = "granted"
	BatchedSellerTierEntryStatusRevoked   BatchedSellerTierEntryStatus = "revoked"
	BatchedSellerTierEntryStatusExpired   BatchedSellerTierEntryStatus = "expired"
)

// BatchedSellerTierEntry is a batched seller tier entry as the seller tier team keeps it.
type BatchedSellerTierEntry struct {
	Code         string
	Title        string
	DiscountRate float64
	Source       string
	Active       bool
	Status       BatchedSellerTierEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedSellerTierEntry) IsTerminal() bool {
	switch b.Status {
	case BatchedSellerTierEntryStatusExpired:
		return true
	}
	return false
}

func (b *BatchedSellerTierEntry) CanMoveTo(next BatchedSellerTierEntryStatus) bool {
	switch b.Status {
	case BatchedSellerTierEntryStatusRequested:
		return next == BatchedSellerTierEntryStatusGranted || next == BatchedSellerTierEntryStatusExpired
	case BatchedSellerTierEntryStatusGranted:
		return next == BatchedSellerTierEntryStatusRevoked
	case BatchedSellerTierEntryStatusRevoked:
		switch next {
		case BatchedSellerTierEntryStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedSellerTierEntry) MoveTo(next BatchedSellerTierEntryStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched seller tier entry %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedSellerTierEntry) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Title)
}

func (b *BatchedSellerTierEntry) MeasuredValue() float64 {
	return b.DiscountRate
}

func (b *BatchedSellerTierEntry) Copy() *BatchedSellerTierEntry {
	return &BatchedSellerTierEntry{
		Code:         b.Code,
		Title:        b.Title,
		DiscountRate: b.DiscountRate,
		Source:       b.Source,
		Active:       b.Active,
		Status:       b.Status,
	}
}

func (b *BatchedSellerTierEntry) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBatchedSellerTierEntry starts a batched seller tier entry in status requested.
func NewBatchedSellerTierEntry(code string, title string) *BatchedSellerTierEntry {
	return &BatchedSellerTierEntry{
		Code:         code,
		Title:        title,
		DiscountRate: 0.0,
		Source:       "",
		Active:       false,
		Status:       BatchedSellerTierEntryStatusRequested,
	}
}

// BatchedSellerTierEntryRule is a rule a batched seller tier entry must pass. Check returns its problems, or
// none.
type BatchedSellerTierEntryRule interface {
	Check(item *BatchedSellerTierEntry) []string
}

type BatchedSellerTierEntryCodePrefixRule struct {
	Prefix string
}

var _ BatchedSellerTierEntryRule = (*BatchedSellerTierEntryCodePrefixRule)(nil)

func (b *BatchedSellerTierEntryCodePrefixRule) Check(item *BatchedSellerTierEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedSellerTierEntryCodeLengthRule struct {
	MaxLength int
}

var _ BatchedSellerTierEntryRule = (*BatchedSellerTierEntryCodeLengthRule)(nil)

func (b *BatchedSellerTierEntryCodeLengthRule) Check(item *BatchedSellerTierEntry) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedSellerTierEntryRequiredSourceRule struct {
	Message string
}

var _ BatchedSellerTierEntryRule = (*BatchedSellerTierEntryRequiredSourceRule)(nil)

func (b *BatchedSellerTierEntryRequiredSourceRule) Check(item *BatchedSellerTierEntry) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedSellerTierEntryRequiredCodeRule struct {
	Message string
}

var _ BatchedSellerTierEntryRule = (*BatchedSellerTierEntryRequiredCodeRule)(nil)

func (b *BatchedSellerTierEntryRequiredCodeRule) Check(item *BatchedSellerTierEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedSellerTierEntryTitleLengthRule struct {
	MaxLength int
}

var _ BatchedSellerTierEntryRule = (*BatchedSellerTierEntryTitleLengthRule)(nil)

func (b *BatchedSellerTierEntryTitleLengthRule) Check(item *BatchedSellerTierEntry) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedSellerTierEntryAllowedSourceRule struct {
	Allowed []string
}

var _ BatchedSellerTierEntryRule = (*BatchedSellerTierEntryAllowedSourceRule)(nil)

func (b *BatchedSellerTierEntryAllowedSourceRule) Check(item *BatchedSellerTierEntry) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is out of range", item.Source)}
	}
	return []string{}
}

// BatchedSellerTierEntryValidator runs every rule of a batched seller tier entry.
type BatchedSellerTierEntryValidator struct {
	Rules []BatchedSellerTierEntryRule
}

func (b *BatchedSellerTierEntryValidator) Validate(item *BatchedSellerTierEntry) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedSellerTierEntryValidator) RequireValid(item *BatchedSellerTierEntry) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedSellerTierEntryValidator) ValidateAll(items []*BatchedSellerTierEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedSellerTierEntryValidator() *BatchedSellerTierEntryValidator {
	return &BatchedSellerTierEntryValidator{
		Rules: []BatchedSellerTierEntryRule{
			&BatchedSellerTierEntryCodePrefixRule{Prefix: "Q"},
			&BatchedSellerTierEntryCodeLengthRule{MaxLength: 64},
			&BatchedSellerTierEntryRequiredSourceRule{Message: "batched seller tier entry needs an entry"},
			&BatchedSellerTierEntryRequiredCodeRule{Message: "batched seller tier entry needs this field"},
			&BatchedSellerTierEntryTitleLengthRule{MaxLength: 3600},
			&BatchedSellerTierEntryAllowedSourceRule{Allowed: []string{"lenient", "regional", "regional"}},
		},
	}
}

// BatchedSellerTierEntryView how screens and exports show a batched seller tier entry.
type BatchedSellerTierEntryView struct {
	Code         string
	Title        string
	DiscountRate string
	Source       string
	Active       string
	StatusLabel  string
}

func ToBatchedSellerTierEntryView(item *BatchedSellerTierEntry) *BatchedSellerTierEntryView {
	return &BatchedSellerTierEntryView{
		Code:         text.Truncate(item.Code, 64),
		Title:        text.Truncate(item.Title, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Source:       item.Source,
		Active:       fmt.Sprintf("%v", item.Active),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedSellerTierEntryViews(items []*BatchedSellerTierEntry) []*BatchedSellerTierEntryView {
	views := []*BatchedSellerTierEntryView{}
	for _, item := range items {
		views = append(views, ToBatchedSellerTierEntryView(item))
	}
	return views
}

func SumBatchedSellerTierEntryView(view *BatchedSellerTierEntryView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedDiscountRate, nil
}

// BatchedSellerTierEntryReport totals of batched seller tier entries by source.
type BatchedSellerTierEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedSellerTierEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedSellerTierEntryReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedSellerTierEntryReport(title string, items []*BatchedSellerTierEntry, clockValue clock.Clock) *BatchedSellerTierEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &BatchedSellerTierEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func BatchedSellerTierEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func MergeBatchedSellerTierEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeBatchedSellerTierEntry runs the default retry policy against a probe that succeeds late.
func ProbeBatchedSellerTierEntry() int {
	policy := retry.DefaultPolicy("batched-seller-tier-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeBatchedSellerTierEntryCode puts a batched seller tier entry code in its canonical BSTE- form.
func NormalizeBatchedSellerTierEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BSTE-") {
		return clean
	}
	return fmt.Sprintf("BSTE-%v", strings.ReplaceAll(clean, " ", "-"))
}
