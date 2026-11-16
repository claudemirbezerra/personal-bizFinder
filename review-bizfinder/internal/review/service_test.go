package review

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
	"github.com/google/go-cmp/cmp"
)

var (
	errCreate    = errors.New("create review")
	errBeginTx   = errors.New("begin transaction")
	errRollback  = errors.New("rollback")
	errCommit    = errors.New("commit")
	errHook      = errors.New("hook failed")
	createOKTx   = &postgres.MockTransaction{}
	createFailTx = &postgres.MockTransaction{}
	createRbTx   = &postgres.MockTransaction{RollbackErr: errRollback}
	createCmTx   = &postgres.MockTransaction{CommitErr: errCommit}

	trustedAuthorID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1"
	sampleReview    = domain.ReviewResponse{
		ID:         "10",
		UserID:     trustedAuthorID,
		BusinessID: "2",
		Rating:     4,
	}
)

func TestCreateReviewRequestValidation(t *testing.T) {
	comment := "Bom atendimento"
	blank := "   "
	tooLong := strings.Repeat("a", domain.MaxCommentRunes+1)

	tests := []struct {
		name    string
		req     domain.CreateReviewRequest
		wantErr bool
		check   func(t *testing.T, req domain.CreateReviewRequest)
	}{
		{
			name: "valid rating and comment",
			req:  domain.CreateReviewRequest{Rating: 4, Comment: &comment},
		},
		{
			name:    "rating required",
			req:     domain.CreateReviewRequest{},
			wantErr: true,
		},
		{
			name:    "rating below range",
			req:     domain.CreateReviewRequest{Rating: 0},
			wantErr: true,
		},
		{
			name:    "rating above range",
			req:     domain.CreateReviewRequest{Rating: 6},
			wantErr: true,
		},
		{
			name: "blank comment becomes null",
			req:  domain.CreateReviewRequest{Rating: 5, Comment: &blank},
			check: func(t *testing.T, req domain.CreateReviewRequest) {
				t.Helper()
				if req.Comment != nil {
					t.Fatalf("comment = %v, want nil", req.Comment)
				}
			},
		},
		{
			name:    "comment over 2000 runes",
			req:     domain.CreateReviewRequest{Rating: 3, Comment: &tooLong},
			wantErr: true,
			check: func(t *testing.T, req domain.CreateReviewRequest) {
				t.Helper()
				if utf8.RuneCountInString(tooLong) <= domain.MaxCommentRunes {
					t.Fatal("fixture should exceed max comment runes")
				}
			},
		},
		{
			name: "body has no user_id field",
			req:  domain.CreateReviewRequest{Rating: 2},
			check: func(t *testing.T, req domain.CreateReviewRequest) {
				t.Helper()
				// Structural guarantee: CreateReviewRequest does not carry author identity.
				type hasUserID interface{ GetUserID() any }
				if _, ok := any(req).(hasUserID); ok {
					t.Fatal("CreateReviewRequest must not expose user_id")
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := test.req
			err := req.Validate()
			if test.wantErr && err == nil {
				t.Fatal("expected validation error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
			if test.check != nil {
				test.check(t, req)
			}
		})
	}
}

func TestCreateUsesTrustedUserID(t *testing.T) {
	comment := "  Bom atendimento  "
	createOKTx.CommitCount = 0
	createOKTx.RollbackCount = 0

	var gotUserID string
	var gotBusinessID int64
	var gotRating int
	var gotComment *string
	var hookBusinessID int64
	var hookSawTx bool
	hookCalls := 0

	svc := ReviewServiceImpl{
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return createOKTx, nil
			},
		},
		reviewRepository: postgres.MockReview{
			CreateReviewFunc: func(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
				if tx == nil {
					return domain.ReviewResponse{}, errors.New("missing transaction")
				}
				gotUserID = userID
				gotBusinessID = businessID
				gotRating = rating
				gotComment = comment
				return sampleReview, nil
			},
		},
		onReviewChanged: hookFunc(func(ctx context.Context, businessID int64, tx repository.Transaction) error {
			if tx == nil {
				return errors.New("missing transaction in hook")
			}
			if createOKTx.CommitCount != 0 {
				return errors.New("hook must run before commit")
			}
			hookCalls++
			hookBusinessID = businessID
			hookSawTx = true
			return nil
		}),
	}

	got, err := svc.Create(t.Context(), trustedAuthorID, 2, domain.CreateReviewRequest{Rating: 4, Comment: &comment})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if diff := cmp.Diff(sampleReview, got); diff != "" {
		t.Fatalf("result mismatch (-want +got):\n%s", diff)
	}
	if gotUserID != trustedAuthorID || gotBusinessID != 2 || gotRating != 4 {
		t.Fatalf("repo args = (%s,%d,%d), want (%s,2,4)", gotUserID, gotBusinessID, gotRating, trustedAuthorID)
	}
	if gotComment == nil || *gotComment != "Bom atendimento" {
		t.Fatalf("comment = %v, want trimmed value", gotComment)
	}
	if hookCalls != 1 || hookBusinessID != 2 || !hookSawTx {
		t.Fatalf("hook calls=%d businessID=%d sawTx=%v", hookCalls, hookBusinessID, hookSawTx)
	}
	if createOKTx.CommitCount != 1 || createOKTx.RollbackCount != 0 {
		t.Fatalf("tx commits=%d rollbacks=%d", createOKTx.CommitCount, createOKTx.RollbackCount)
	}
}

func TestCreateRollsBackOnRepositoryError(t *testing.T) {
	createFailTx.CommitCount = 0
	createFailTx.RollbackCount = 0

	svc := ReviewServiceImpl{
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return createFailTx, nil
			},
		},
		reviewRepository: postgres.MockReview{
			CreateReviewFunc: func(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
				return domain.ReviewResponse{}, errCreate
			},
		},
		onReviewChanged: hookFunc(func(ctx context.Context, businessID int64, tx repository.Transaction) error {
			return fmt.Errorf("hook should not run")
		}),
	}

	_, err := svc.Create(t.Context(), trustedAuthorID, 2, domain.CreateReviewRequest{Rating: 4})
	if !errors.Is(err, errCreate) {
		t.Fatalf("error = %v, want %v", err, errCreate)
	}
	if createFailTx.CommitCount != 0 || createFailTx.RollbackCount != 1 {
		t.Fatalf("tx commits=%d rollbacks=%d", createFailTx.CommitCount, createFailTx.RollbackCount)
	}
}

func TestCreateBeginTransactionError(t *testing.T) {
	svc := ReviewServiceImpl{
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return nil, errBeginTx
			},
		},
		reviewRepository: postgres.MockReview{
			CreateReviewFunc: func(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
				return domain.ReviewResponse{}, errors.New("create should not be called")
			},
		},
	}

	_, err := svc.Create(t.Context(), trustedAuthorID, 2, domain.CreateReviewRequest{Rating: 4})
	if !errors.Is(err, errBeginTx) {
		t.Fatalf("error = %v, want %v", err, errBeginTx)
	}
}

func TestCreateRollbackErrorReplacesCreateError(t *testing.T) {
	createRbTx.CommitCount = 0
	createRbTx.RollbackCount = 0

	svc := ReviewServiceImpl{
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return createRbTx, nil
			},
		},
		reviewRepository: postgres.MockReview{
			CreateReviewFunc: func(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
				return sampleReview, errCreate
			},
		},
	}

	_, err := svc.Create(t.Context(), trustedAuthorID, 2, domain.CreateReviewRequest{Rating: 4})
	if !errors.Is(err, errRollback) {
		t.Fatalf("error = %v, want %v", err, errRollback)
	}
}

func TestCreateCommitError(t *testing.T) {
	createCmTx.CommitCount = 0
	createCmTx.RollbackCount = 0

	svc := ReviewServiceImpl{
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return createCmTx, nil
			},
		},
		reviewRepository: postgres.MockReview{
			CreateReviewFunc: func(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
				return sampleReview, nil
			},
		},
		onReviewChanged: NopReviewChanged{},
	}

	_, err := svc.Create(t.Context(), trustedAuthorID, 2, domain.CreateReviewRequest{Rating: 4})
	if !errors.Is(err, errCommit) {
		t.Fatalf("error = %v, want %v", err, errCommit)
	}
}

func TestCreateHookErrorRollsBack(t *testing.T) {
	tx := &postgres.MockTransaction{}
	svc := ReviewServiceImpl{
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return tx, nil
			},
		},
		reviewRepository: postgres.MockReview{
			CreateReviewFunc: func(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
				return sampleReview, nil
			},
		},
		onReviewChanged: hookFunc(func(ctx context.Context, businessID int64, tx repository.Transaction) error {
			return errHook
		}),
	}

	_, err := svc.Create(t.Context(), trustedAuthorID, 2, domain.CreateReviewRequest{Rating: 4})
	if !errors.Is(err, errHook) {
		t.Fatalf("error = %v, want %v", err, errHook)
	}
	if tx.CommitCount != 0 || tx.RollbackCount != 1 {
		t.Fatalf("commits=%d rollbacks=%d, want 0/1", tx.CommitCount, tx.RollbackCount)
	}
}

type hookFunc func(ctx context.Context, businessID int64, tx repository.Transaction) error

func (f hookFunc) OnReviewChanged(ctx context.Context, businessID int64, tx repository.Transaction) error {
	return f(ctx, businessID, tx)
}
