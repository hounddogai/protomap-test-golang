package localizationplan

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictLocalizationScoreStatus where a strict localization score is in its life cycle.
type StrictLocalizationScoreStatus string

const (
	StrictLocalizationScoreStatusNew     StrictLocalizationScoreStatus = "new"
	StrictLocalizationScoreStatusQueued  StrictLocalizationScoreStatus = "queued"
	StrictLocalizationScoreStatusRunning StrictLocalizationScoreStatus = "running"
	StrictLocalizationScoreStatusDone    StrictLocalizationScoreStatus = "done"
	StrictLocalizationScoreStatusFailed  StrictLocalizationScoreStatus = "failed"
)

// StrictLocalizationScore is a strict localization score as the localization team keeps it.
type StrictLocalizationScore struct {
	Code      string
	Title     string
	Segment   string
	TaxCode   string
	Capacity  int
	Revision  int
	UpdatedAt int
	Phone     string
	Category  string
	OwnerID   string
	Threshold float64
	Status    StrictLocalizationScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictLocalizationScore) IsTerminal() bool {
	switch s.Status {
	case StrictLocalizationScoreStatusFailed:
		return true
	}
	return false
}

func (s *StrictLocalizationScore) CanMoveTo(next StrictLocalizationScoreStatus) bool {
	switch s.Status {
	case StrictLocalizationScoreStatusNew:
		switch next {
		case StrictLocalizationScoreStatusQueued:
			return true
		}
		return false
	case StrictLocalizationScoreStatusQueued:
		switch next {
		case StrictLocalizationScoreStatusDone:
			return true
		}
		return false
	case StrictLocalizationScoreStatusRunning:
		switch next {
		case StrictLocalizationScoreStatusDone, StrictLocalizationScoreStatusFailed:
			return true
		}
		return false
	case StrictLocalizationScoreStatusDone:
		return next == StrictLocalizationScoreStatusFailed
	}
	return false
}

func (s *StrictLocalizationScore) MoveTo(next StrictLocalizationScoreStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict localization score %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *StrictLocalizationScore) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *StrictLocalizationScore) NetLoad() float64 {
	return math.Round(float64(s.Capacity)*float64(s.UpdatedAt)*100) / 100
}

func (s *StrictLocalizationScore) Copy() *StrictLocalizationScore {
	return &StrictLocalizationScore{
		Code:      s.Code,
		Title:     s.Title,
		Segment:   s.Segment,
		TaxCode:   s.TaxCode,
		Capacity:  s.Capacity,
		Revision:  s.Revision,
		UpdatedAt: s.UpdatedAt,
		Phone:     s.Phone,
		Category:  s.Category,
		OwnerID:   s.OwnerID,
		Threshold: s.Threshold,
		Status:    s.Status,
	}
}

func (s *StrictLocalizationScore) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewStrictLocalizationScore starts a strict localization score in status new.
func NewStrictLocalizationScore(code string, title string) *StrictLocalizationScore {
	return &StrictLocalizationScore{
		Code:      code,
		Title:     title,
		Segment:   "",
		TaxCode:   "",
		Capacity:  0,
		Revision:  0,
		UpdatedAt: 0,
		Phone:     "",
		Category:  "",
		OwnerID:   "",
		Threshold: 0.0,
		Status:    StrictLocalizationScoreStatusNew,
	}
}

// StrictLocalizationScoreRule is a rule a strict localization score must pass. Check returns its problems, or
// none.
type StrictLocalizationScoreRule interface {
	Check(item *StrictLocalizationScore) []string
}

type StrictLocalizationScoreRevisionRangeRule struct {
	Min int
	Max int
}

var _ StrictLocalizationScoreRule = (*StrictLocalizationScoreRevisionRangeRule)(nil)

func (s *StrictLocalizationScoreRevisionRangeRule) Check(item *StrictLocalizationScore) []string {
	value := item.Revision
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, s.Max))
	}
	return problems
}

type StrictLocalizationScoreRequiredCodeRule struct {
	Message string
}

var _ StrictLocalizationScoreRule = (*StrictLocalizationScoreRequiredCodeRule)(nil)

func (s *StrictLocalizationScoreRequiredCodeRule) Check(item *StrictLocalizationScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictLocalizationScoreRequiredTitleRule struct {
	Message string
}

var _ StrictLocalizationScoreRule = (*StrictLocalizationScoreRequiredTitleRule)(nil)

func (s *StrictLocalizationScoreRequiredTitleRule) Check(item *StrictLocalizationScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictLocalizationScoreRequiredSegmentRule struct {
	Message string
}

var _ StrictLocalizationScoreRule = (*StrictLocalizationScoreRequiredSegmentRule)(nil)

func (s *StrictLocalizationScoreRequiredSegmentRule) Check(item *StrictLocalizationScore) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictLocalizationScoreCodeLengthRule struct {
	MaxLength int
}

var _ StrictLocalizationScoreRule = (*StrictLocalizationScoreCodeLengthRule)(nil)

func (s *StrictLocalizationScoreCodeLengthRule) Check(item *StrictLocalizationScore) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictLocalizationScoreSegmentLengthRule struct {
	MaxLength int
}

var _ StrictLocalizationScoreRule = (*StrictLocalizationScoreSegmentLengthRule)(nil)

func (s *StrictLocalizationScoreSegmentLengthRule) Check(item *StrictLocalizationScore) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictLocalizationScoreValidator runs every rule of a strict localization score.
type StrictLocalizationScoreValidator struct {
	Rules []StrictLocalizationScoreRule
}

func (s *StrictLocalizationScoreValidator) Validate(item *StrictLocalizationScore) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StrictLocalizationScoreValidator) RequireValid(item *StrictLocalizationScore) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictLocalizationScoreValidator) ValidateAll(items []*StrictLocalizationScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictLocalizationScoreValidator() *StrictLocalizationScoreValidator {
	return &StrictLocalizationScoreValidator{
		Rules: []StrictLocalizationScoreRule{
			&StrictLocalizationScoreRevisionRangeRule{Min: 32, Max: 3600},
			&StrictLocalizationScoreRequiredCodeRule{Message: "strict localization score needs a value"},
			&StrictLocalizationScoreRequiredTitleRule{Message: "strict localization score needs this field"},
			&StrictLocalizationScoreRequiredSegmentRule{Message: "strict localization score needs an entry"},
			&StrictLocalizationScoreCodeLengthRule{MaxLength: 80},
			&StrictLocalizationScoreSegmentLengthRule{MaxLength: 16},
		},
	}
}

// StrictLocalizationScoreView how screens and exports show a strict localization score.
type StrictLocalizationScoreView struct {
	Code         string
	Title        string
	Segment      string
	TaxCode      string
	CapacityText string
	Revision     string
	UpdatedAt    string
	Phone        string
	CategoryText string
	OwnerIDText  string
	Threshold    string
	StatusLabel  string
}

func ToStrictLocalizationScoreView(item *StrictLocalizationScore) *StrictLocalizationScoreView {
	return &StrictLocalizationScoreView{
		Code:         item.Code,
		Title:        item.Title,
		Segment:      text.Truncate(item.Segment, 64),
		TaxCode:      text.Truncate(item.TaxCode, 80),
		CapacityText: strconv.Itoa(item.Capacity),
		Revision:     strconv.Itoa(item.Revision),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Phone:        text.Truncate(item.Phone, 64),
		CategoryText: text.Truncate(item.Category, 80),
		OwnerIDText:  text.Truncate(item.OwnerID, 120),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictLocalizationScoreViews(items []*StrictLocalizationScore) []*StrictLocalizationScoreView {
	views := []*StrictLocalizationScoreView{}
	for _, item := range items {
		views = append(views, ToStrictLocalizationScoreView(item))
	}
	return views
}

func SumStrictLocalizationScoreView(view *StrictLocalizationScoreView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedRevision) + float64(parsedUpdatedAt), nil
}

// NormalizeStrictLocalizationScoreCode puts a strict localization score code in its canonical SLS- form.
func NormalizeStrictLocalizationScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SLS-") {
		return clean
	}
	return fmt.Sprintf("SLS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeStrictLocalizationScore runs the default retry policy against a probe that succeeds late.
func ProbeStrictLocalizationScore() int {
	policy := retry.DefaultPolicy("strict-localization-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StrictLocalizationScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MergeStrictLocalizationScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
