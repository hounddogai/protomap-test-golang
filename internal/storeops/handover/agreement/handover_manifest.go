package agreement

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverManifestStatus where a handover manifest is in its life cycle.
type HandoverManifestStatus string

const (
	HandoverManifestStatusNew     HandoverManifestStatus = "new"
	HandoverManifestStatusQueued  HandoverManifestStatus = "queued"
	HandoverManifestStatusRunning HandoverManifestStatus = "running"
	HandoverManifestStatusDone    HandoverManifestStatus = "done"
	HandoverManifestStatusFailed  HandoverManifestStatus = "failed"
)

// HandoverManifest is the record of a handover manifest and its current status.
type HandoverManifest struct {
	Code      string
	Name      string
	Attempts  int
	PackSize  int
	Version   int
	Threshold float64
	Status    HandoverManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverManifest) IsTerminal() bool {
	switch h.Status {
	case HandoverManifestStatusFailed:
		return true
	}
	return false
}

func (h *HandoverManifest) CanMoveTo(next HandoverManifestStatus) bool {
	switch h.Status {
	case HandoverManifestStatusNew:
		switch next {
		case HandoverManifestStatusFailed:
			return true
		}
		return false
	case HandoverManifestStatusQueued:
		switch next {
		case HandoverManifestStatusRunning, HandoverManifestStatusFailed:
			return true
		}
		return false
	case HandoverManifestStatusRunning:
		switch next {
		case HandoverManifestStatusDone:
			return true
		}
		return false
	case HandoverManifestStatusDone:
		switch next {
		case HandoverManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverManifest) MoveTo(next HandoverManifestStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover manifest %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.Version += 1
	return nil
}

func (h *HandoverManifest) Label() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Name)
}

func (h *HandoverManifest) EffectiveTotal() float64 {
	return math.Round((float64(h.Version)+h.Threshold)*100) / 100
}

func (h *HandoverManifest) Copy() *HandoverManifest {
	return &HandoverManifest{
		Code:      h.Code,
		Name:      h.Name,
		Attempts:  h.Attempts,
		PackSize:  h.PackSize,
		Version:   h.Version,
		Threshold: h.Threshold,
		Status:    h.Status,
	}
}

func (h *HandoverManifest) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoverManifest starts a handover manifest in status new.
func NewHandoverManifest(code string, name string) *HandoverManifest {
	return &HandoverManifest{
		Code:      code,
		Name:      name,
		Attempts:  0,
		PackSize:  0,
		Version:   0,
		Threshold: 0.0,
		Status:    HandoverManifestStatusNew,
	}
}

// HandoverManifestRule is a rule a handover manifest must pass. Check returns its problems, or none.
type HandoverManifestRule interface {
	Check(item *HandoverManifest) []string
}

type HandoverManifestRequiredCodeRule struct {
	Message string
}

var _ HandoverManifestRule = (*HandoverManifestRequiredCodeRule)(nil)

func (h *HandoverManifestRequiredCodeRule) Check(item *HandoverManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverManifestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ HandoverManifestRule = (*HandoverManifestAttemptsRangeRule)(nil)

func (h *HandoverManifestAttemptsRangeRule) Check(item *HandoverManifest) []string {
	value := item.Attempts
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverManifestNameLengthRule struct {
	MaxLength int
}

var _ HandoverManifestRule = (*HandoverManifestNameLengthRule)(nil)

func (h *HandoverManifestNameLengthRule) Check(item *HandoverManifest) []string {
	size := len(item.Name)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverManifestVersionRangeRule struct {
	Min int
	Max int
}

var _ HandoverManifestRule = (*HandoverManifestVersionRangeRule)(nil)

func (h *HandoverManifestVersionRangeRule) Check(item *HandoverManifest) []string {
	value := item.Version
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

// HandoverManifestValidator runs every rule of a handover manifest.
type HandoverManifestValidator struct {
	Rules []HandoverManifestRule
}

func (h *HandoverManifestValidator) Validate(item *HandoverManifest) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverManifestValidator) RequireValid(item *HandoverManifest) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverManifestValidator) ValidateAll(items []*HandoverManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverManifestValidator() *HandoverManifestValidator {
	return &HandoverManifestValidator{
		Rules: []HandoverManifestRule{
			&HandoverManifestRequiredCodeRule{Message: "handover manifest needs a value"},
			&HandoverManifestAttemptsRangeRule{Min: 80, Max: 86400},
			&HandoverManifestNameLengthRule{MaxLength: 80},
			&HandoverManifestVersionRangeRule{Min: 16, Max: 1000},
		},
	}
}

// HandoverManifestView how screens and exports show a handover manifest.
type HandoverManifestView struct {
	Code         string
	NameText     string
	AttemptsText string
	PackSize     string
	Version      string
	Threshold    string
	StatusLabel  string
}

func ToHandoverManifestView(item *HandoverManifest) *HandoverManifestView {
	return &HandoverManifestView{
		Code:         item.Code,
		NameText:     item.Name,
		AttemptsText: strconv.Itoa(item.Attempts),
		PackSize:     strconv.Itoa(item.PackSize),
		Version:      strconv.Itoa(item.Version),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverManifestViews(items []*HandoverManifest) []*HandoverManifestView {
	views := []*HandoverManifestView{}
	for _, item := range items {
		views = append(views, ToHandoverManifestView(item))
	}
	return views
}

func SumHandoverManifestView(view *HandoverManifestView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedPackSize) + float64(parsedVersion), nil
}

// ClassifyHandoverManifest names the band a handover manifest score falls in.
func ClassifyHandoverManifest(score float64) string {
	if score < 9.3 {
		return "medium"
	}
	if score < 63.8 {
		return "minimal"
	}
	return "watch"
}

func HandoverManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// NormalizeHandoverManifestCode puts a handover manifest code in its canonical HM- form.
func NormalizeHandoverManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HM-") {
		return clean
	}
	return fmt.Sprintf("HM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// HandoverManifestBudgetFit counts how many amounts fit in a budget of 95581.0, in order.
func HandoverManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95581.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
