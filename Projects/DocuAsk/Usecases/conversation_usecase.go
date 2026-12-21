package usecases

import (
	"context"
	"fmt"
	"strings"
	"time"

	domain "docuask/Domain"
)

// ConversationUsecase lists and reads user-owned conversations (FR-50).
type ConversationUsecase interface {
	List(ctx context.Context, userID string, filter domain.ConversationFilter) ([]domain.Conversation, int64, error)
	Get(ctx context.Context, userID, conversationID string) (domain.ConversationDetail, error)
}

type conversationUsecase struct {
	repo      domain.ConversationRepository
	dbTimeout time.Duration
}

// NewConversationUsecase creates a ConversationUsecase.
func NewConversationUsecase(repo domain.ConversationRepository, dbTimeout time.Duration) ConversationUsecase {
	if dbTimeout <= 0 {
		dbTimeout = 5 * time.Second
	}
	return &conversationUsecase{repo: repo, dbTimeout: dbTimeout}
}

func (u *conversationUsecase) List(ctx context.Context, userID string, filter domain.ConversationFilter) ([]domain.Conversation, int64, error) {
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.Limit == 0 {
		filter.Limit = 10
	}
	if filter.Page < 1 || filter.Limit < 1 || filter.Limit > 100 {
		return nil, 0, fmt.Errorf("%w: invalid pagination parameters", domain.ErrInvalidAskInput)
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	convs, total, err := u.repo.ListConversations(dbCtx, userID, filter)
	if err != nil {
		return nil, 0, err
	}
	if convs == nil {
		convs = []domain.Conversation{}
	}
	return convs, total, nil
}

func (u *conversationUsecase) Get(ctx context.Context, userID, conversationID string) (domain.ConversationDetail, error) {
	conversationID = strings.TrimSpace(conversationID)
	if conversationID == "" {
		return domain.ConversationDetail{}, domain.ErrConversationNotFound
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	return u.repo.GetConversation(dbCtx, userID, conversationID)
}
