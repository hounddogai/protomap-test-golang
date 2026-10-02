package tier

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateClaimStatus where a rebate claim is in its life cycle.
type RebateClaimStatus string

const (
	RebateClaimStatusRequested RebateClaimStatus = "requested"
	RebateClaimStatusGranted   RebateClaimStatus = "granted"
	RebateClaimStatusRevoked   RebateClaimStatus = "revoked"
	RebateClaimStatusExpired   RebateClaimStatus = "expired"
)

// RebateClaim is one rebate claim, with what the planners need to act on it.
type RebateClaim struct {
	Code      string
	Title     string
	Archived  bool
	Channel   string
	Notes     string
	UpdatedAt int
	Summary   string
	Tags      []string
	Status    RebateClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateClaim) IsTerminal() bool {
	switch r.Status {
	case RebateClaimStatusExpired:
		return true
	}
	return false
}

func (r *RebateClaim) CanMoveTo(next RebateClaimStatus) bool {
	switch r.Status {
	case RebateClaimStatusRequested:
		return next == RebateClaimStatusRevoked || next == RebateClaimStatusExpired
	case RebateClaimStatusGranted:
		switch next {
		case RebateClaimStatusRevoked, RebateClaimStatusExpired:
			return true
		}
		return false
	case RebateClaimStatusRevoked:
		switch next {
		case RebateClaimStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RebateClaim) MoveTo(next RebateClaimStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate claim %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RebateClaim) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RebateClaim) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RebateClaim) MeasuredValue() float64 {
	return float64(r.UpdatedAt)
}

func (r *RebateClaim) Copy() *RebateClaim {
	return &RebateClaim{
		Code:      r.Code,
		Title:     r.Title,
		Archived:  r.Archived,
		Channel:   r.Channel,
		Notes:     r.Notes,
		UpdatedAt: r.UpdatedAt,
		Summary:   r.Summary,
		Tags:      r.Tags,
		Status:    r.Status,
	}
}

func (r *RebateClaim) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRebateClaim starts a rebate claim in status requested.
func NewRebateClaim(code string, title string) *RebateClaim {
	return &RebateClaim{
		Code:      code,
		Title:     title,
		Archived:  false,
		Channel:   "",
		Notes:     "",
		UpdatedAt: 0,
		Summary:   "",
		Tags:      []string{},
		Status:    RebateClaimStatusRequested,
	}
}

// RebateClaimRule is a rule a rebate claim must pass. Check returns its problems, or none.
type RebateClaimRule interface {
	Check(item *RebateClaim) []string
}

type RebateClaimCodeLengthRule struct {
	MaxLength int
}

var _ RebateClaimRule = (*RebateClaimCodeLengthRule)(nil)

func (r *RebateClaimCodeLengthRule) Check(item *RebateClaim) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateClaimRequiredCodeRule struct {
	Message string
}

var _ RebateClaimRule = (*RebateClaimRequiredCodeRule)(nil)

func (r *RebateClaimRequiredCodeRule) Check(item *RebateClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateClaimChannelLengthRule struct {
	MaxLength int
}

var _ RebateClaimRule = (*RebateClaimChannelLengthRule)(nil)

func (r *RebateClaimChannelLengthRule) Check(item *RebateClaim) []string {
	size := len(item.Channel)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateClaimTitleLengthRule struct {
	MaxLength int
}

var _ RebateClaimRule = (*RebateClaimTitleLengthRule)(nil)

func (r *RebateClaimTitleLengthRule) Check(item *RebateClaim) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateClaimTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ RebateClaimRule = (*RebateClaimTagsLimitRule)(nil)

func (r *RebateClaimTagsLimitRule) Check(item *RebateClaim) []string {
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

type RebateClaimCodePrefixRule struct {
	Prefix string
}

var _ RebateClaimRule = (*RebateClaimCodePrefixRule)(nil)

func (r *RebateClaimCodePrefixRule) Check(item *RebateClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RebateClaimValidator runs every rule of a rebate claim.
type RebateClaimValidator struct {
	Rules []RebateClaimRule
}

func (r *RebateClaimValidator) Validate(item *RebateClaim) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateClaimValidator) RequireValid(item *RebateClaim) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateClaimValidator) ValidateAll(items []*RebateClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateClaimValidator() *RebateClaimValidator {
	return &RebateClaimValidator{
		Rules: []RebateClaimRule{
			&RebateClaimCodeLengthRule{MaxLength: 32},
			&RebateClaimRequiredCodeRule{Message: "rebate claim needs this field"},
			&RebateClaimChannelLengthRule{MaxLength: 64},
			&RebateClaimTitleLengthRule{MaxLength: 255},
			&RebateClaimTagsLimitRule{MaxCount: 64, Banned: []string{"batched"}},
			&RebateClaimCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// RebateClaimView how screens and exports show a rebate claim.
type RebateClaimView struct {
	Code        string
	TitleText   string
	Archived    string
	Channel     string
	Notes       string
	UpdatedAt   string
	SummaryText string
	StatusLabel string
}

func ToRebateClaimView(item *RebateClaim) *RebateClaimView {
	return &RebateClaimView{
		Code:        item.Code,
		TitleText:   item.Title,
		Archived:    fmt.Sprintf("%v", item.Archived),
		Channel:     item.Channel,
		Notes:       item.Notes,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		SummaryText: item.Summary,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRebateClaimViews(items []*RebateClaim) []*RebateClaimView {
	views := []*RebateClaimView{}
	for _, item := range items {
		views = append(views, ToRebateClaimView(item))
	}
	return views
}

func SumRebateClaimView(view *RebateClaimView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedUpdatedAt), nil
}

// RebateClaimReport totals of rebate claims by channel.
type RebateClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateClaimReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"channel", "count", "total", "share"})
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

func BuildRebateClaimReport(title string, items []*RebateClaim, clockValue clock.Clock) *RebateClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &RebateClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func RebateClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RebateClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
