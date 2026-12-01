package usecase

import (
	"context"
	"testing"

	"github.com/trallerdsI/beer-evaluation-api/internal/beer/model"
	"github.com/trallerdsI/beer-evaluation-api/internal/beer/repository"
	"github.com/trallerdsI/beer-evaluation-api/pkg/moderation"

	"github.com/stretchr/testify/mock"
)

func BenchmarkSearchBeers_ByQuery(b *testing.B) {
	mockRepo := new(repository.MockBeerRepository)
	mockRepo.On("SearchBeers", mock.Anything, mock.Anything).Return([]model.Beer{}, 0, false, nil)
	uc := NewBeerUsecase(mockRepo, moderation.NewNoopModerator(), nil)
	filters := model.BeerFilters{Query: "IPA", Page: 1, PageSize: 20}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = uc.SearchBeers(context.Background(), filters)
	}
}

func BenchmarkSearchBeers_ByStyle(b *testing.B) {
	mockRepo := new(repository.MockBeerRepository)
	mockRepo.On("SearchBeers", mock.Anything, mock.Anything).Return([]model.Beer{}, 0, false, nil)
	uc := NewBeerUsecase(mockRepo, moderation.NewNoopModerator(), nil)
	filters := model.BeerFilters{Style: "Ale", Page: 1, PageSize: 20}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = uc.SearchBeers(context.Background(), filters)
	}
}

func BenchmarkSearchBeers_FuzzyMatch(b *testing.B) {
	mockRepo := new(repository.MockBeerRepository)
	mockRepo.On("SearchBeers", mock.Anything, mock.Anything).Return([]model.Beer{}, 0, true, nil)
	uc := NewBeerUsecase(mockRepo, moderation.NewNoopModerator(), nil)
	fuzzy := true
	filters := model.BeerFilters{Query: "ip", Fuzzy: &fuzzy, Page: 1, PageSize: 20}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = uc.SearchBeers(context.Background(), filters)
	}
}
