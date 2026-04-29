package handlers

import (
	"bbsgo/database"
	"bbsgo/models"
	"log"
)

// checkAndCreateUnlockRecord 检查并创建解锁记录
// 当用户完成指定互动（点赞或评论）后，检查是否满足解锁条件
// 如果满足条件且用户尚未解锁，则创建解锁记录
// 解锁逻辑：用户只要完成了对应的互动（点赞或评论）就解锁
// - 如果解锁类型是 "like"：用户点赞后解锁
// - 如果解锁类型是 "comment"：用户评论后解锁
// - 如果解锁类型是 "both"：用户需要同时点赞和评论才能解锁
func checkAndCreateUnlockRecord(userID uint, topicID uint, actionType string) {
	// 查询话题信息
	var topic models.Topic
	if err := database.DB.First(&topic, topicID).Error; err != nil {
		log.Printf("check unlock: topic not found, topicID: %d, error: %v", topicID, err)
		return
	}

	// 检查是否启用了解锁功能
	if !topic.IsUnlockEnabled {
		return
	}

	// 检查是否是作者本人（作者不需要解锁）
	if userID == topic.UserID {
		return
	}

	// 检查用户是否已经解锁
	var existingUnlock models.UnlockRecord
	if err := database.DB.Where("user_id = ? AND topic_id = ?", userID, topicID).First(&existingUnlock).Error; err == nil {
		// 已经解锁，直接返回
		return
	}

	// 检查是否满足解锁条件
	var isUnlocked bool
	var unlockType string

	switch topic.UnlockType {
	case "like":
		// 只需要点赞：用户只要点赞了就解锁
		if actionType == "like" {
			isUnlocked = true
			unlockType = "like"
		}
	case "comment":
		// 只需要评论：用户只要评论了就解锁
		if actionType == "comment" {
			isUnlocked = true
			unlockType = "comment"
		}
	case "both":
		// 需要两者都满足：用户需要同时点赞和评论
		// 检查用户是否已经完成了另一个互动
		var hasLiked bool
		var hasCommented bool

		// 检查用户是否已经点赞
		if actionType == "comment" {
			// 如果当前是评论操作，检查用户是否已经点赞
			var like models.Like
			if err := database.DB.Where("user_id = ? AND target_type = ? AND target_id = ?", userID, "topic", topicID).First(&like).Error; err == nil {
				hasLiked = true
			}
		}

		// 检查用户是否已经评论
		if actionType == "like" {
			// 如果当前是点赞操作，检查用户是否已经评论
			var comment models.Comment
			if err := database.DB.Where("user_id = ? AND topic_id = ?", userID, topicID).First(&comment).Error; err == nil {
				hasCommented = true
			}
		}

		// 判断是否满足解锁条件
		if actionType == "like" && hasCommented {
			// 当前是点赞，且已经评论过
			isUnlocked = true
			unlockType = "both"
		} else if actionType == "comment" && hasLiked {
			// 当前是评论，且已经点赞过
			isUnlocked = true
			unlockType = "both"
		}
	}

	// 如果满足解锁条件，创建解锁记录
	if isUnlocked {
		unlockRecord := models.UnlockRecord{
			UserID:     userID,
			TopicID:    topicID,
			UnlockType: unlockType,
		}

		if err := database.DB.Create(&unlockRecord).Error; err != nil {
			log.Printf("check unlock: failed to create unlock record, userID: %d, topicID: %d, error: %v", userID, topicID, err)
			return
		}

		log.Printf("check unlock: unlock record created successfully, userID: %d, topicID: %d, unlockType: %s", userID, topicID, unlockType)
	} else {
		log.Printf("check unlock: not unlocked yet, userID: %d, topicID: %d, actionType: %s, unlockType: %s", userID, topicID, actionType, topic.UnlockType)
	}
}
