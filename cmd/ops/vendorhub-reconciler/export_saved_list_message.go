package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	learningv1 "github.com/hounddogai/protomap-test-golang/gen/acme/learning/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// exportSavedListMessage reads acme.cart.v1.SavedListQueryService/LookupSavedList and hands what it keeps to acme.learning.v1.CourseQueryService.
func exportSavedListMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := cartv1.NewSavedListQueryServiceClient(conn)
	got, err := origin.LookupSavedList(ctx, &cartv1.LookupSavedListRequest{SavedListId: "nightly-export-saved-list-message"})
	if err != nil {
		return fmt.Errorf("acme.cart.v1.SavedListQueryService/LookupSavedList: %w", err)
	}
	rec := exportSavedListMessageRecord{
		Message:     text.Normalize(got.GetResult().GetMessage()),
		SavedListID: got.GetSavedList().GetSavedListId(),
		Status:      got.GetResult().GetStatus(),
		Number:      text.Normalize(got.GetSavedList().GetNumber()),
	}
	return exportSavedListMessageCourseQuery{client: learningv1.NewCourseQueryServiceClient(conn)}.Forward(ctx, rec)
}

// exportSavedListMessageRecord is what exportSavedListMessage keeps of each LookupSavedList response.
type exportSavedListMessageRecord struct {
	Message     string
	SavedListID string
	Status      string
	Number      string
}

// exportSavedListMessageCourseQuery hands records to acme.learning.v1.CourseQueryService.
type exportSavedListMessageCourseQuery struct {
	client learningv1.CourseQueryServiceClient
}

func (s exportSavedListMessageCourseQuery) Forward(ctx context.Context, rec exportSavedListMessageRecord) error {
	_, err := s.client.BrowseCourses(ctx, &learningv1.BrowseCoursesRequest{Filter: &learningv1.BrowseCoursesRequest_Filter{Region: rec.Message, OwnerId: rec.Number}, Page: &commonv1.PageRequest{PageToken: rec.SavedListID}})
	return err
}
