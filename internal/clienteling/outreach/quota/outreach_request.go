package quota

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachRequestStatus where a outreach request is in its life cycle.
type OutreachRequestStatus string

const (
	OutreachRequestStatusNew     OutreachRequestStatus = "new"
	OutreachRequestStatusQueued  OutreachRequestStatus = "queued"
	OutreachRequestStatusRunning OutreachRequestStatus = "running"
	OutreachRequestStatusDone    OutreachRequestStatus = "done"
	OutreachRequestStatusFailed  OutreachRequestStatus = "failed"
)

// OutreachRequest is a outreach request as the outreach team keeps it.
type OutreachRequest struct {
	Code     string
	Label    string
	Segment  string
	Score    float64
	Timezone string
	Pinned   bool
	Status   OutreachRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachRequest) IsTerminal() bool {
	switch o.Status {
	case OutreachRequestStatusFailed:
		return true
	}
	return false
}

func (o *OutreachRequest) CanMoveTo(next OutreachRequestStatus) bool {
	switch o.Status {
	case OutreachRequestStatusNew:
		switch next {
		case OutreachRequestStatusQueued, OutreachRequestStatusDone:
			return true
		}
		return false
	case OutreachRequestStatusQueued:
		switch next {
		case OutreachRequestStatusRunning, OutreachRequestStatusFailed:
			return true
		}
		return false
	case OutreachRequestStatusRunning:
		return next == OutreachRequestStatusDone || next == OutreachRequestStatusFailed
	case OutreachRequestStatusDone:
		switch next {
		case OutreachRequestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachRequest) MoveTo(next OutreachRequestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach request %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachRequest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "outreach request", o.Code)
}

func (o *OutreachRequest) MeasuredValue() float64 {
	return o.Score
}

func (o *OutreachRequest) Copy() *OutreachRequest {
	return &OutreachRequest{
		Code:     o.Code,
		Label:    o.Label,
		Segment:  o.Segment,
		Score:    o.Score,
		Timezone: o.Timezone,
		Pinned:   o.Pinned,
		Status:   o.Status,
	}
}

func (o *OutreachRequest) GroupKey() string {
	return text.Normalize(o.Segment)
}

// NewOutreachRequest starts a outreach request in status new.
func NewOutreachRequest(code string, label string) *OutreachRequest {
	return &OutreachRequest{
		Code:     code,
		Label:    label,
		Segment:  "",
		Score:    0.0,
		Timezone: "",
		Pinned:   false,
		Status:   OutreachRequestStatusNew,
	}
}

// OutreachRequestView how screens and exports show a outreach request.
type OutreachRequestView struct {
	Code        string
	Label       string
	SegmentText string
	Score       string
	Timezone    string
	Pinned      string
	StatusLabel string
}

func ToOutreachRequestView(item *OutreachRequest) *OutreachRequestView {
	return &OutreachRequestView{
		Code:        item.Code,
		Label:       item.Label,
		SegmentText: item.Segment,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		Timezone:    item.Timezone,
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachRequestViews(items []*OutreachRequest) []*OutreachRequestView {
	views := []*OutreachRequestView{}
	for _, item := range items {
		views = append(views, ToOutreachRequestView(item))
	}
	return views
}

func SumOutreachRequestView(view *OutreachRequestView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func OutreachRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ClassifyOutreachRequest names the band a outreach request score falls in.
func ClassifyOutreachRequest(score float64) string {
	if score < 11.5 {
		return "low"
	}
	if score < 39.9 {
		return "high"
	}
	if score < 97.5 {
		return "ok"
	}
	return "minimal"
}

func OutreachRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OutreachRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
