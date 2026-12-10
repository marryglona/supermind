package model

import (
	"errors"

	"github.com/SuperMind/supermind/common"

	"gorm.io/gorm"
)

var (
	ErrPlaygroundConversationNotFound = errors.New("playground conversation not found")
	ErrPlaygroundConversationLimit    = errors.New("playground conversation limit reached")
	// ErrPlaygroundConversationStale reports a save based on an older revision,
	// such as one made from a second tab after the first tab saved.
	ErrPlaygroundConversationStale = errors.New("playground conversation revision is stale")
)

// PlaygroundConversation is one saved chat of the web console playground. It
// belongs to one user and only that user can read or change it. Messages is
// the console's message list as a JSON array, stored as the console sent it.
type PlaygroundConversation struct {
	Id     int    `json:"id"`
	UserId int    `json:"-" gorm:"not null;index:idx_playground_conversations_user_updated,priority:1"`
	Title  string `json:"title" gorm:"type:varchar(255);not null"`
	// No column type: GORM maps an unsized string to longtext on MySQL, where
	// text stops at 64 KiB, and to text on PostgreSQL and SQLite.
	Messages  string `json:"-" gorm:"not null"`
	Revision  int64  `json:"revision" gorm:"type:bigint;not null"`
	CreatedAt int64  `json:"created_at" gorm:"type:bigint;not null"`
	UpdatedAt int64  `json:"updated_at" gorm:"type:bigint;not null;index:idx_playground_conversations_user_updated,priority:2"`
}

func (PlaygroundConversation) TableName() string {
	return "playground_conversations"
}

// ListPlaygroundConversations returns at most limit conversations of userID,
// most recently saved first, without their messages.
func ListPlaygroundConversations(userID, limit int) ([]PlaygroundConversation, error) {
	conversations := make([]PlaygroundConversation, 0)
	err := DB.Select("id", "title", "revision", "created_at", "updated_at").
		Where("user_id = ?", userID).
		Order("updated_at DESC").Order("id DESC").
		Limit(limit).
		Find(&conversations).Error
	return conversations, err
}

func GetPlaygroundConversation(userID, id int) (*PlaygroundConversation, error) {
	var conversation PlaygroundConversation
	err := DB.Where("id = ? AND user_id = ?", id, userID).First(&conversation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPlaygroundConversationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &conversation, nil
}

// CreatePlaygroundConversation inserts a conversation while holding the
// owner's users row, so concurrent creates cannot exceed limit.
func CreatePlaygroundConversation(userID int, title, messages string, limit int) (*PlaygroundConversation, error) {
	now := common.GetTimestamp()
	conversation := PlaygroundConversation{
		UserId:    userID,
		Title:     title,
		Messages:  messages,
		Revision:  1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).Select("id").First(&user, userID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&PlaygroundConversation{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
			return err
		}
		if count >= int64(limit) {
			return ErrPlaygroundConversationLimit
		}
		return tx.Create(&conversation).Error
	})
	if err != nil {
		return nil, err
	}
	return &conversation, nil
}

// UpdatePlaygroundConversation replaces the title and messages when revision
// is still the stored one, and returns the conversation without its messages.
// The row stays locked from the revision check to the write, so of two saves
// based on the same revision only the first one lands.
func UpdatePlaygroundConversation(userID, id int, revision int64, title, messages string) (*PlaygroundConversation, error) {
	var conversation PlaygroundConversation
	err := DB.Transaction(func(tx *gorm.DB) error {
		err := lockForUpdate(tx).Select("id", "revision", "created_at").
			Where("id = ? AND user_id = ?", id, userID).
			First(&conversation).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPlaygroundConversationNotFound
		}
		if err != nil {
			return err
		}
		if conversation.Revision != revision {
			return ErrPlaygroundConversationStale
		}
		conversation.Title = title
		conversation.Revision++
		conversation.UpdatedAt = common.GetTimestamp()
		return tx.Model(&PlaygroundConversation{}).Where("id = ?", id).Updates(map[string]any{
			"title":      conversation.Title,
			"messages":   messages,
			"revision":   conversation.Revision,
			"updated_at": conversation.UpdatedAt,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &conversation, nil
}

func DeletePlaygroundConversation(userID, id int) error {
	result := DB.Where("id = ? AND user_id = ?", id, userID).Delete(&PlaygroundConversation{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrPlaygroundConversationNotFound
	}
	return nil
}

// deletePlaygroundConversationsWithTx removes every conversation of a deleted
// account, so they cannot reach whoever later holds the same user id.
func deletePlaygroundConversationsWithTx(tx *gorm.DB, userID int) error {
	return tx.Where("user_id = ?", userID).Delete(&PlaygroundConversation{}).Error
}
