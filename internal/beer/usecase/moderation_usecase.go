package usecase

import (
	"context"
	"net/http"
	"time"

	"github.com/trallerdsI/beer-evaluation-api/internal/beer/model"
	"github.com/trallerdsI/beer-evaluation-api/internal/beer/repository"
	"github.com/trallerdsI/beer-evaluation-api/pkg/errors"
	"github.com/trallerdsI/beer-evaluation-api/pkg/middleware"
	"github.com/trallerdsI/beer-evaluation-api/pkg/uuid"
)

type ModerationUsecase interface {
	ReportBeer(ctx context.Context, beerID, userID string, input model.BeerReportInput) error
	GetReportsByBeerID(ctx context.Context, beerID string, limit, offset int) ([]model.BeerReport, int, error)
	GetReports(ctx context.Context, filter model.ReportFilter) ([]model.BeerReport, int, error)
	ResolveReport(ctx context.Context, reportID, status, adminID string) error
	RequestDeletion(ctx context.Context, beerID, userID string, input model.BeerDeletionRequestInput) error
	GetDeletionRequests(ctx context.Context, filter model.DeletionRequestFilter) ([]model.BeerDeletionRequest, int, error)
	ResolveDeletionRequest(ctx context.Context, reqID, status, adminID string) error
}

type moderationUsecase struct {
	moderationRepo repository.ModerationRepository
	beerRepo       repository.BeerRepository
}

func NewModerationUsecase(moderationRepo repository.ModerationRepository, beerRepo repository.BeerRepository) ModerationUsecase {
	return &moderationUsecase{
		moderationRepo: moderationRepo,
		beerRepo:       beerRepo,
	}
}

func (u *moderationUsecase) ReportBeer(ctx context.Context, beerID, userID string, input model.BeerReportInput) error {
	if err := requireActor(ctx, userID); err != nil {
		return err
	}
	report := &model.BeerReport{
		ID:          uuid.MustNewV7(),
		BeerID:      beerID,
		UserID:      userID,
		Reason:      input.Reason,
		Description: input.Description,
		Status:      model.ReportStatusOpen,
		CreatedAt:   time.Now().UTC(),
	}
	return u.moderationRepo.CreateReport(ctx, report)
}

func (u *moderationUsecase) GetReportsByBeerID(ctx context.Context, beerID string, limit, offset int) ([]model.BeerReport, int, error) {
	if err := requireAdmin(ctx, "view reports"); err != nil {
		return nil, 0, err
	}
	return u.moderationRepo.GetReportsByBeerID(ctx, beerID, limit, offset)
}

func (u *moderationUsecase) GetReports(ctx context.Context, filter model.ReportFilter) ([]model.BeerReport, int, error) {
	if err := requireAdmin(ctx, "view reports"); err != nil {
		return nil, 0, err
	}
	return u.moderationRepo.GetReports(ctx, filter)
}

func (u *moderationUsecase) ResolveReport(ctx context.Context, reportID, status, adminID string) error {
	if err := requireAdmin(ctx, "resolve reports"); err != nil {
		return err
	}
	if err := requireActor(ctx, adminID); err != nil {
		return err
	}
	now := time.Now().UTC()
	return u.moderationRepo.ResolveReport(ctx, reportID, status, &adminID, now)
}

func (u *moderationUsecase) RequestDeletion(ctx context.Context, beerID, userID string, input model.BeerDeletionRequestInput) error {
	if err := requireActor(ctx, userID); err != nil {
		return err
	}
	req := &model.BeerDeletionRequest{
		ID:        uuid.MustNewV7(),
		BeerID:    beerID,
		UserID:    userID,
		Reason:    input.Reason,
		Details:   input.Details,
		Status:    model.DeletionStatusPending,
		CreatedAt: time.Now().UTC(),
	}
	return u.moderationRepo.CreateDeletionRequest(ctx, req)
}

func (u *moderationUsecase) GetDeletionRequests(ctx context.Context, filter model.DeletionRequestFilter) ([]model.BeerDeletionRequest, int, error) {
	if err := requireAdmin(ctx, "view deletion requests"); err != nil {
		return nil, 0, err
	}
	return u.moderationRepo.GetDeletionRequests(ctx, filter)
}

func (u *moderationUsecase) ResolveDeletionRequest(ctx context.Context, reqID, status, adminID string) error {
	if err := requireAdmin(ctx, "resolve deletion requests"); err != nil {
		return err
	}
	if err := requireActor(ctx, adminID); err != nil {
		return err
	}

	return u.moderationRepo.ExecInTx(ctx, func(ctx context.Context, txRepo repository.ModerationRepository, txBeerRepo repository.BeerRepository) error {
		now := time.Now().UTC()
		if err := txRepo.ResolveDeletionRequest(ctx, reqID, status, &adminID, now); err != nil {
			return err
		}
		if status == string(model.DeletionStatusApproved) {
			// Find the beerID for this deletion request to delete the beer.
			reqs, _, err := txRepo.GetDeletionRequests(ctx, model.DeletionRequestFilter{
				Limit:  1,
				Offset: 0,
			})
			if err != nil {
				return errors.NewAppError(500, "failed to get deletion request", err)
			}
			var target *model.BeerDeletionRequest
			for i := range reqs {
				if reqs[i].ID == reqID {
					target = &reqs[i]
					break
				}
			}
			if target == nil {
				return errors.NewAppError(404, "deletion request not found", nil)
			}
			if err := txBeerRepo.Delete(ctx, target.BeerID); err != nil {
				return errors.NewAppError(500, "failed to delete beer after approving request", err)
			}
		}
		return nil
	})
}

func requireAdmin(ctx context.Context, action string) error {
	if !middleware.IsAdmin(ctx) {
		return errors.NewAppError(http.StatusForbidden, "only admins can "+action, nil)
	}
	return nil
}

func requireActor(ctx context.Context, actorID string) error {
	userID, ok := middleware.UserIDFromContext(ctx)
	if !ok || userID == "" || actorID != userID {
		return errors.NewAppError(http.StatusForbidden, "actor does not match authenticated user", nil)
	}
	return nil
}
