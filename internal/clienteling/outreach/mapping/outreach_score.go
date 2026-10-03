package mapping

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

// OutreachScoreStatus where a outreach score is in its life cycle.
type OutreachScoreStatus string

const (
	OutreachScoreStatusNew     OutreachScoreStatus = "new"
	OutreachScoreStatusQueued  OutreachScoreStatus = "queued"
	OutreachScoreStatusRunning OutreachScoreStatus = "running"
	OutreachScoreStatusDone    OutreachScoreStatus = "done"
	OutreachScoreStatusFailed  OutreachScoreStatus = "failed"
)

// OutreachScore is a outreach score as the outreach team keeps it.
type OutreachScore struct {
	Code     string
	Label    string
	OwnerID  string
	Rate     float64
	Revision int
	Status   OutreachScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachScore) IsTerminal() bool {
	switch o.Status {
	case OutreachScoreStatusFailed:
		return true
	}
	return false
}

func (o *OutreachScore) CanMoveTo(next OutreachScoreStatus) bool {
	switch o.Status {
	case OutreachScoreStatusNew:
		switch next {
		case OutreachScoreStatusQueued, OutreachScoreStatusDone:
			return true
		}
		return false
	case OutreachScoreStatusQueued:
		switch next {
		case OutreachScoreStatusDone:
			return true
		}
		return false
	case OutreachScoreStatusRunning:
		return next == OutreachScoreStatusDone
	case OutreachScoreStatusDone:
		return next == OutreachScoreStatusFailed
	}
	return false
}

func (o *OutreachScore) MoveTo(next OutreachScoreStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach score %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Revision += 1
	return nil
}

func (o *OutreachScore) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OutreachScore) ProjectedVolume() float64 {
	return math.Round((float64(o.Revision)+o.Rate)*100) / 100
}

func (o *OutreachScore) Copy() *OutreachScore {
	return &OutreachScore{
		Code:     o.Code,
		Label:    o.Label,
		OwnerID:  o.OwnerID,
		Rate:     o.Rate,
		Revision: o.Revision,
		Status:   o.Status,
	}
}

func (o *OutreachScore) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOutreachScore starts a outreach score in status new.
func NewOutreachScore(code string, label string) *OutreachScore {
	return &OutreachScore{
		Code:     code,
		Label:    label,
		OwnerID:  "",
		Rate:     0.0,
		Revision: 0,
		Status:   OutreachScoreStatusNew,
	}
}

// OutreachScoreRule is a rule a outreach score must pass. Check returns its problems, or none.
type OutreachScoreRule interface {
	Check(item *OutreachScore) []string
}

type OutreachScoreCodePrefixRule struct {
	Prefix string
}

var _ OutreachScoreRule = (*OutreachScoreCodePrefixRule)(nil)

func (o *OutreachScoreCodePrefixRule) Check(item *OutreachScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OutreachScoreRequiredCodeRule struct {
	Message string
}

var _ OutreachScoreRule = (*OutreachScoreRequiredCodeRule)(nil)

func (o *OutreachScoreRequiredCodeRule) Check(item *OutreachScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachScoreAllowedLabelRule struct {
	Allowed []string
}

var _ OutreachScoreRule = (*OutreachScoreAllowedLabelRule)(nil)

func (o *OutreachScoreAllowedLabelRule) Check(item *OutreachScore) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type OutreachScoreCodeLengthRule struct {
	MaxLength int
}

var _ OutreachScoreRule = (*OutreachScoreCodeLengthRule)(nil)

func (o *OutreachScoreCodeLengthRule) Check(item *OutreachScore) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachScoreRevisionRangeRule struct {
	Min int
	Max int
}

var _ OutreachScoreRule = (*OutreachScoreRevisionRangeRule)(nil)

func (o *OutreachScoreRevisionRangeRule) Check(item *OutreachScore) []string {
	value := item.Revision
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachScoreRateRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachScoreRule = (*OutreachScoreRateRangeRule)(nil)

func (o *OutreachScoreRateRangeRule) Check(item *OutreachScore) []string {
	value := item.Rate
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, o.Max))
	}
	return problems
}

// OutreachScoreValidator runs every rule of a outreach score.
type OutreachScoreValidator struct {
	Rules []OutreachScoreRule
}

func (o *OutreachScoreValidator) Validate(item *OutreachScore) []string {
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

func (o *OutreachScoreValidator) RequireValid(item *OutreachScore) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachScoreValidator) ValidateAll(items []*OutreachScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachScoreValidator() *OutreachScoreValidator {
	return &OutreachScoreValidator{
		Rules: []OutreachScoreRule{
			&OutreachScoreCodePrefixRule{Prefix: "X"},
			&OutreachScoreRequiredCodeRule{Message: "outreach score needs this field"},
			&OutreachScoreAllowedLabelRule{Allowed: []string{"adaptive", "global"}},
			&OutreachScoreCodeLengthRule{MaxLength: 86400},
			&OutreachScoreRevisionRangeRule{Min: 64, Max: 80},
			&OutreachScoreRateRangeRule{Min: 9.1, Max: 2135.1},
		},
	}
}

// OutreachScoreView how screens and exports show a outreach score.
type OutreachScoreView struct {
	Code         string
	LabelText    string
	OwnerID      string
	Rate         string
	RevisionText string
	StatusLabel  string
}

func ToOutreachScoreView(item *OutreachScore) *OutreachScoreView {
	return &OutreachScoreView{
		Code:         item.Code,
		LabelText:    item.Label,
		OwnerID:      text.Truncate(item.OwnerID, 40),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		RevisionText: strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachScoreViews(items []*OutreachScore) []*OutreachScoreView {
	views := []*OutreachScoreView{}
	for _, item := range items {
		views = append(views, ToOutreachScoreView(item))
	}
	return views
}

func SumOutreachScoreView(view *OutreachScoreView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedRate + float64(parsedRevision), nil
}

// OutreachScoreReport totals of outreach scores by label.
type OutreachScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachScoreReport) Render() string {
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

func BuildOutreachScoreReport(title string, items []*OutreachScore, clockValue clock.Clock) *OutreachScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &OutreachScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OutreachScoreBudgetFit counts how many amounts fit in a budget of 82261.0, in order.
func OutreachScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82261.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOutreachScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OutreachScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
