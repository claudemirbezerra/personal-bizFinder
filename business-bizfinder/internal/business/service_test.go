package business

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/google/go-cmp/cmp"
)

var (
	errGetBusinesses = errors.New("get businesses")
	errGetByID       = errors.New("get business by id")
	errInsert        = errors.New("insert business")
	errBeginTx       = errors.New("begin transaction")
	errRollback      = errors.New("rollback")
	errCommit        = errors.New("commit")

	sampleRequest = domain.GetBusinessesRequest{
		Term:     "restaurant",
		Category: "food",
		Location: "New York",
		Page:     1,
		Size:     10,
	}

	sampleBusiness = domain.BusinessResponse{
		ID:   "1",
		Name: "test1",
	}

	sampleDTO = domain.BusinessDTO{
		Name:        "test1",
		Description: "a place",
		Category:    "food",
		City:        "New York",
		State:       "NY",
		Country:     "US",
	}

	insertSuccessTx = &postgres.MockTransaction{}
	insertFailTx    = &postgres.MockTransaction{}
	insertRbFailTx  = &postgres.MockTransaction{RollbackErr: errRollback}
	insertCommitTx  = &postgres.MockTransaction{CommitErr: errCommit}
)

var getBusinessesTests = []struct {
	about                   string
	name                    string
	request                 domain.GetBusinessesRequest
	postgresDatabaseCommons repository.DatabaseCommons
	businessRepository      postgres.BusinessRepository
	expectedResult          []domain.BusinessResponse
	expectedError           error
}{
	{
		about:                   "Get businesses with valid request",
		name:                    "Valid request",
		request:                 sampleRequest,
		postgresDatabaseCommons: postgres.MockDatabaseCommons{},
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, queryParams postgres.BusinessQuery, tx repository.Transaction) (result []domain.BusinessResponse, err error) {
				return []domain.BusinessResponse{sampleBusiness}, nil
			},
		},
		expectedResult: []domain.BusinessResponse{sampleBusiness},
		expectedError:  nil,
	},
	{
		about:                   "Repository error is returned",
		name:                    "Repository error",
		request:                 sampleRequest,
		postgresDatabaseCommons: postgres.MockDatabaseCommons{},
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, queryParams postgres.BusinessQuery, tx repository.Transaction) (result []domain.BusinessResponse, err error) {
				return nil, errGetBusinesses
			},
		},
		expectedResult: nil,
		expectedError:  errGetBusinesses,
	},
	{
		about: "A missing page and size become the first page of 10",
		name:  "Default page size",
		request: domain.GetBusinessesRequest{
			Term:     "restaurant",
			Category: "food",
			Location: "New York",
		},
		postgresDatabaseCommons: postgres.MockDatabaseCommons{},
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, queryParams postgres.BusinessQuery, tx repository.Transaction) (result []domain.BusinessResponse, err error) {
				if tx != nil {
					return nil, errors.New("expected nil transaction")
				}
				want := postgres.BusinessQuery{
					Term:     "restaurant",
					Category: "food",
					City:     "New York",
					Page:     1,
					Size:     postgres.DefaultBusinessPageSize,
					Sort:     domain.SortByRanking,
				}
				if diff := cmp.Diff(want, queryParams); diff != "" {
					return nil, fmt.Errorf("unexpected query (-want +got):\n%s", diff)
				}
				return []domain.BusinessResponse{sampleBusiness}, nil
			},
		},
		expectedResult: []domain.BusinessResponse{sampleBusiness},
		expectedError:  nil,
	},
	{
		about: "Negative page is normalized to 1 before querying",
		name:  "Negative page",
		request: domain.GetBusinessesRequest{
			Term:     "restaurant",
			Category: "food",
			Location: "New York",
			Page:     -1,
			Size:     10,
		},
		postgresDatabaseCommons: postgres.MockDatabaseCommons{},
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, queryParams postgres.BusinessQuery, tx repository.Transaction) (result []domain.BusinessResponse, err error) {
				if tx != nil {
					return nil, errors.New("expected nil transaction")
				}
				want := postgres.BusinessQuery{
					Term:     "restaurant",
					Category: "food",
					City:     "New York",
					Page:     1,
					Size:     10,
					Sort:     domain.SortByRanking,
				}
				if diff := cmp.Diff(want, queryParams); diff != "" {
					return nil, fmt.Errorf("unexpected query (-want +got):\n%s", diff)
				}
				return []domain.BusinessResponse{sampleBusiness}, nil
			},
		},
		expectedResult: []domain.BusinessResponse{sampleBusiness},
		expectedError:  nil,
	},
	{
		about: "Explicit sort=name is forwarded to the repository",
		name:  "Sort by name",
		request: domain.GetBusinessesRequest{
			Term: "restaurant",
			Sort: domain.SortByName,
			Page: 1,
			Size: 10,
		},
		postgresDatabaseCommons: postgres.MockDatabaseCommons{},
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, queryParams postgres.BusinessQuery, tx repository.Transaction) (result []domain.BusinessResponse, err error) {
				want := postgres.BusinessQuery{
					Term: "restaurant",
					Page: 1,
					Size: 10,
					Sort: domain.SortByName,
				}
				if diff := cmp.Diff(want, queryParams); diff != "" {
					return nil, fmt.Errorf("unexpected query (-want +got):\n%s", diff)
				}
				return []domain.BusinessResponse{sampleBusiness}, nil
			},
		},
		expectedResult: []domain.BusinessResponse{sampleBusiness},
		expectedError:  nil,
	},
}

func TestGetBusinesses(t *testing.T) {
	for _, test := range getBusinessesTests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.about)

			svc := BusinessServiceImpl{
				postgresDatabaseCommons: test.postgresDatabaseCommons,
				businessRepository:      test.businessRepository,
			}

			result, err := svc.GetBusinesses(t.Context(), test.request)
			assertResult(t, result, err, test.expectedResult, test.expectedError)
		})
	}
}

var getBusinessByIDTests = []struct {
	about                   string
	name                    string
	id                      string
	postgresDatabaseCommons repository.DatabaseCommons
	businessRepository      postgres.BusinessRepository
	expectedResult          domain.BusinessResponse
	expectedError           error
}{
	{
		about:                   "Get business by id with valid id",
		name:                    "Valid id",
		id:                      "1",
		postgresDatabaseCommons: postgres.MockDatabaseCommons{},
		businessRepository: postgres.MockBusiness{
			GetBusinessByIdFunc: func(ctx context.Context, id string, tx repository.Transaction) (domain.BusinessResponse, error) {
				if id != "1" {
					return domain.BusinessResponse{}, fmt.Errorf("unexpected id %s", id)
				}
				if tx != nil {
					return domain.BusinessResponse{}, errors.New("expected nil transaction")
				}
				return sampleBusiness, nil
			},
		},
		expectedResult: sampleBusiness,
		expectedError:  nil,
	},
	{
		about:                   "Repository error is returned",
		name:                    "Repository error",
		id:                      "missing",
		postgresDatabaseCommons: postgres.MockDatabaseCommons{},
		businessRepository: postgres.MockBusiness{
			GetBusinessByIdFunc: func(ctx context.Context, id string, tx repository.Transaction) (domain.BusinessResponse, error) {
				return domain.BusinessResponse{}, errGetByID
			},
		},
		expectedResult: domain.BusinessResponse{},
		expectedError:  errGetByID,
	},
}

func TestGetBusinessById(t *testing.T) {
	for _, test := range getBusinessByIDTests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.about)

			svc := BusinessServiceImpl{
				postgresDatabaseCommons: test.postgresDatabaseCommons,
				businessRepository:      test.businessRepository,
			}

			result, err := svc.GetBusinessById(t.Context(), test.id)
			assertResult(t, result, err, test.expectedResult, test.expectedError)
		})
	}
}

var insertBusinessTests = []struct {
	about                   string
	name                    string
	business                domain.BusinessDTO
	postgresDatabaseCommons repository.DatabaseCommons
	businessRepository      postgres.BusinessRepository
	tx                      *postgres.MockTransaction
	expectedCommits         int
	expectedRollbacks       int
	expectedResult          domain.BusinessResponse
	expectedError           error
}{
	{
		about:    "Insert business commits the transaction",
		name:     "Valid insert",
		business: sampleDTO,
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return insertSuccessTx, nil
			},
		},
		businessRepository: postgres.MockBusiness{
			InsertBusinessFunc: func(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error) {
				if tx == nil {
					return domain.BusinessResponse{}, errors.New("missing transaction")
				}
				if diff := cmp.Diff(sampleDTO, business); diff != "" {
					return domain.BusinessResponse{}, fmt.Errorf("unexpected business (-want +got):\n%s", diff)
				}
				return sampleBusiness, nil
			},
		},
		tx:                insertSuccessTx,
		expectedCommits:   1,
		expectedRollbacks: 0,
		expectedResult:    sampleBusiness,
		expectedError:     nil,
	},
	{
		about:    "Begin transaction error is returned",
		name:     "Begin transaction error",
		business: sampleDTO,
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return nil, errBeginTx
			},
		},
		businessRepository: postgres.MockBusiness{
			InsertBusinessFunc: func(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error) {
				return domain.BusinessResponse{}, errors.New("insert should not be called")
			},
		},
		expectedResult: domain.BusinessResponse{},
		expectedError:  errBeginTx,
	},
	{
		about:    "Insert error rolls back and returns the insert error",
		name:     "Insert error",
		business: sampleDTO,
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return insertFailTx, nil
			},
		},
		businessRepository: postgres.MockBusiness{
			InsertBusinessFunc: func(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error) {
				return sampleBusiness, errInsert
			},
		},
		tx:                insertFailTx,
		expectedCommits:   0,
		expectedRollbacks: 1,
		expectedResult:    sampleBusiness,
		expectedError:     errInsert,
	},
	{
		about:    "Rollback error replaces the insert error",
		name:     "Rollback error",
		business: sampleDTO,
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return insertRbFailTx, nil
			},
		},
		businessRepository: postgres.MockBusiness{
			InsertBusinessFunc: func(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error) {
				return sampleBusiness, errInsert
			},
		},
		tx:                insertRbFailTx,
		expectedCommits:   0,
		expectedRollbacks: 1,
		expectedResult:    sampleBusiness,
		expectedError:     errRollback,
	},
	{
		about:    "Commit error is returned with the inserted business",
		name:     "Commit error",
		business: sampleDTO,
		postgresDatabaseCommons: postgres.MockDatabaseCommons{
			BeginTransactionContextFunc: func(ctx context.Context) (repository.Transaction, error) {
				return insertCommitTx, nil
			},
		},
		businessRepository: postgres.MockBusiness{
			InsertBusinessFunc: func(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error) {
				return sampleBusiness, nil
			},
		},
		tx:                insertCommitTx,
		expectedCommits:   1,
		expectedRollbacks: 0,
		expectedResult:    sampleBusiness,
		expectedError:     errCommit,
	},
}

func TestInsertBusiness(t *testing.T) {
	for _, test := range insertBusinessTests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.about)

			if test.tx != nil {
				test.tx.CommitCount = 0
				test.tx.RollbackCount = 0
			}

			svc := BusinessServiceImpl{
				postgresDatabaseCommons: test.postgresDatabaseCommons,
				businessRepository:      test.businessRepository,
			}

			result, err := svc.InsertBusiness(t.Context(), test.business)
			assertResult(t, result, err, test.expectedResult, test.expectedError)

			if test.tx == nil {
				return
			}
			if test.tx.CommitCount != test.expectedCommits {
				t.Errorf("unexpected commits, want %d, got %d", test.expectedCommits, test.tx.CommitCount)
			}
			if test.tx.RollbackCount != test.expectedRollbacks {
				t.Errorf("unexpected rollbacks, want %d, got %d", test.expectedRollbacks, test.tx.RollbackCount)
			}
		})
	}
}

func assertResult[T any](t *testing.T, got T, gotErr error, want T, wantErr error) {
	t.Helper()

	if gotErr != nil {
		if wantErr == nil || gotErr.Error() != wantErr.Error() {
			t.Errorf("unexpected error, want %v, got %v", wantErr, gotErr)
		}
	} else if wantErr != nil {
		t.Errorf("expected error %v, got nil", wantErr)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("result mismatch (-want +got):\n%s", diff)
	}
}
