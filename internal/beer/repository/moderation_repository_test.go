package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/trallerdsI/beer-evaluation-api/internal/beer/model"
)

func TestModerationListsHandleAnonymizedSubmitters(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresModerationRepository{db: db}
	createdAt := time.Now().UTC()

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM beer_reports WHERE beer_id = \\$1").
		WithArgs("beer-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT id, beer_id, user_id, reason, description, status, created_at, resolved_by, resolved_at").
		WithArgs("beer-1", 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "beer_id", "user_id", "reason", "description", "status", "created_at", "resolved_by", "resolved_at",
		}).AddRow("report-1", "beer-1", nil, model.ReportReasonOther, "", model.ReportStatusOpen, createdAt, nil, nil))

	reports, total, err := repo.GetReportsByBeerID(context.Background(), "beer-1", 20, 0)
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, reports, 1)
	require.Empty(t, reports[0].UserID)
	require.Empty(t, reports[0].Description)
	reportJSON, err := json.Marshal(reports[0])
	require.NoError(t, err)
	require.NotContains(t, string(reportJSON), `"userId"`)

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM beer_deletion_requests WHERE 1=1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT id, beer_id, user_id, reason, details, status, created_at, reviewed_by, reviewed_at").
		WithArgs(20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "beer_id", "user_id", "reason", "details", "status", "created_at", "reviewed_by", "reviewed_at",
		}).AddRow("request-1", "beer-1", nil, model.DeletionReasonOther, "", model.DeletionStatusPending, createdAt, nil, nil))

	requests, total, err := repo.GetDeletionRequests(context.Background(), model.DeletionRequestFilter{})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, requests, 1)
	require.Empty(t, requests[0].UserID)
	require.Empty(t, requests[0].Details)
	requestJSON, err := json.Marshal(requests[0])
	require.NoError(t, err)
	require.NotContains(t, string(requestJSON), `"userId"`)
	require.NoError(t, mock.ExpectationsWereMet())
}
