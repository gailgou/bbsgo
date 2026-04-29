package services

import (
	"bbsgo/database"
	"bbsgo/models"
	"log"
	"sync"
	"time"
)

const (
	// LifecycleActionCreate 创建帖子
	LifecycleActionCreate = "create"
	// LifecycleActionHide 自动隐藏
	LifecycleActionHide = "hide"
	// LifecycleActionRecycle 移入回收站
	LifecycleActionRecycle = "recycle"
	// LifecycleActionDelete 定时删除
	LifecycleActionDelete = "delete"
	// LifecycleActionRestore 从回收站恢复
	LifecycleActionRestore = "restore"
)

// TopicLifecycleService 帖子生命周期服务
type TopicLifecycleService struct {
	mu         sync.Mutex
	isRunning  bool
	stopChan   chan struct{}
	checkInterval time.Duration
}

var lifecycleService *TopicLifecycleService
var lifecycleOnce sync.Once

// GetTopicLifecycleService 获取帖子生命周期服务单例
func GetTopicLifecycleService() *TopicLifecycleService {
	lifecycleOnce.Do(func() {
		lifecycleService = &TopicLifecycleService{
			stopChan:      make(chan struct{}),
			checkInterval: 5 * time.Second, // 每5秒检查一次，便于测试
		}
	})
	return lifecycleService
}

// Start 启动定时任务
func (s *TopicLifecycleService) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.isRunning {
		log.Println("[Lifecycle] Service is already running")
		return
	}

	s.isRunning = true
	s.stopChan = make(chan struct{})

	go s.run()
	log.Println("[Lifecycle] Service started, checking every", s.checkInterval)
}

// Stop 停止定时任务
func (s *TopicLifecycleService) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.isRunning {
		return
	}

	close(s.stopChan)
	s.isRunning = false
	log.Println("[Lifecycle] Service stopped")
}

// run 运行定时任务循环
func (s *TopicLifecycleService) run() {
	ticker := time.NewTicker(s.checkInterval)
	defer ticker.Stop()

	// 启动时立即执行一次
	s.checkAndProcessExpiredTopics()

	for {
		select {
		case <-ticker.C:
			s.checkAndProcessExpiredTopics()
		case <-s.stopChan:
			return
		}
	}
}

// checkAndProcessExpiredTopics 检查并处理到期的帖子
func (s *TopicLifecycleService) checkAndProcessExpiredTopics() {
	now := time.Now()

	// 查询所有到期但未处理的帖子
	var topics []models.Topic
	if err := database.DB.Where(
		"expire_at <= ? AND lifecycle_processed = ? AND expire_rule != ?",
		now, false, models.ExpireRulePermanent,
	).Find(&topics).Error; err != nil {
		log.Printf("[Lifecycle] Failed to query expired topics: %v", err)
		return
	}

	if len(topics) == 0 {
		return
	}

	log.Printf("[Lifecycle] Found %d expired topics to process", len(topics))

	for _, topic := range topics {
		s.processExpiredTopic(&topic)
	}
}

// processExpiredTopic 处理单个到期帖子
func (s *TopicLifecycleService) processExpiredTopic(topic *models.Topic) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 双重检查，确保帖子还未被处理
	var t models.Topic
	if err := database.DB.First(&t, topic.ID).Error; err != nil {
		log.Printf("[Lifecycle] Topic %d not found, skipping", topic.ID)
		return
	}

	if t.LifecycleProcessed {
		return
	}

	// 根据到期规则执行不同操作
	switch t.ExpireRule {
	case models.ExpireRuleHide:
		s.hideTopic(&t)
	case models.ExpireRuleRecycle:
		s.moveToRecycle(&t)
	case models.ExpireRuleDelete:
		s.deleteTopic(&t)
	default:
		log.Printf("[Lifecycle] Unknown expire rule: %s for topic %d", t.ExpireRule, t.ID)
	}
}

// hideTopic 隐藏帖子
func (s *TopicLifecycleService) hideTopic(topic *models.Topic) {
	// 更新帖子状态
	topic.IsHidden = true
	topic.LifecycleProcessed = true

	if err := database.DB.Save(topic).Error; err != nil {
		log.Printf("[Lifecycle] Failed to hide topic %d: %v", topic.ID, err)
		return
	}

	// 记录操作日志
	s.createLifecycleLog(topic, LifecycleActionHide)
	log.Printf("[Lifecycle] Topic %d has been hidden", topic.ID)
}

// moveToRecycle 移入回收站
func (s *TopicLifecycleService) moveToRecycle(topic *models.Topic) {
	now := time.Now()
	topic.IsInRecycle = true
	topic.RecycleAt = &now
	topic.LifecycleProcessed = true

	if err := database.DB.Save(topic).Error; err != nil {
		log.Printf("[Lifecycle] Failed to move topic %d to recycle: %v", topic.ID, err)
		return
	}

	// 记录操作日志
	s.createLifecycleLog(topic, LifecycleActionRecycle)
	log.Printf("[Lifecycle] Topic %d has been moved to recycle bin", topic.ID)
}

// deleteTopic 删除帖子（物理删除）
func (s *TopicLifecycleService) deleteTopic(topic *models.Topic) {
	// 先记录操作日志，因为删除后就没有数据了
	s.createLifecycleLog(topic, LifecycleActionDelete)

	// 物理删除帖子
	if err := database.DB.Unscoped().Delete(topic).Error; err != nil {
		log.Printf("[Lifecycle] Failed to delete topic %d: %v", topic.ID, err)
		return
	}

	log.Printf("[Lifecycle] Topic %d has been deleted", topic.ID)
}

// createLifecycleLog 创建生命周期操作日志
func (s *TopicLifecycleService) createLifecycleLog(topic *models.Topic, action string) {
	logEntry := models.TopicLifecycleLog{
		UserID:     topic.UserID,
		TopicID:    topic.ID,
		TopicTitle: topic.Title,
		Action:     action,
		ActionTime: time.Now(),
		ExpireRule: topic.ExpireRule,
		ExpireAt:   topic.ExpireAt,
	}

	if err := database.DB.Create(&logEntry).Error; err != nil {
		log.Printf("[Lifecycle] Failed to create lifecycle log for topic %d: %v", topic.ID, err)
	}
}

// CreateTopicLifecycleLog 手动创建生命周期日志（发帖时调用）
func (s *TopicLifecycleService) CreateTopicLifecycleLog(topic *models.Topic) {
	if topic.ExpireRule == models.ExpireRulePermanent {
		return
	}

	s.createLifecycleLog(topic, LifecycleActionCreate)
}

// RestoreTopicFromRecycle 从回收站恢复帖子
func (s *TopicLifecycleService) RestoreTopic(topicID uint, userID uint) error {
	var topic models.Topic
	if err := database.DB.First(&topic, topicID).Error; err != nil {
		return err
	}

	// 验证权限
	if topic.UserID != userID {
		return nil // 不返回错误，只是不处理
	}

	// 恢复帖子
	topic.IsInRecycle = false
	topic.RecycleAt = nil
	topic.LifecycleProcessed = true // 已经处理过生命周期

	if err := database.DB.Save(&topic).Error; err != nil {
		return err
	}

	// 记录操作日志
	s.createLifecycleLog(&topic, LifecycleActionRestore)
	log.Printf("[Lifecycle] Topic %d has been restored from recycle bin", topicID)

	return nil
}

// GetUserLifecycleLogs 获取用户的生命周期操作日志
func (s *TopicLifecycleService) GetUserLifecycleLogs(userID uint, page, pageSize int) ([]models.TopicLifecycleLog, int64, error) {
	var logs []models.TopicLifecycleLog
	var total int64

	// 统计总数
	if err := database.DB.Model(&models.TopicLifecycleLog{}).
		Where("user_id = ?", userID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 计算偏移量
	offset := (page - 1) * pageSize

	// 查询日志
	if err := database.DB.Where("user_id = ?", userID).
		Order("action_time DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

// GetRecycleTopics 获取用户回收站中的帖子
func (s *TopicLifecycleService) GetRecycleTopics(userID uint, page, pageSize int) ([]models.Topic, int64, error) {
	var topics []models.Topic
	var total int64

	// 统计总数
	if err := database.DB.Model(&models.Topic{}).
		Where("user_id = ? AND is_in_recycle = ?", userID, true).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 计算偏移量
	offset := (page - 1) * pageSize

	// 查询回收站帖子
	if err := database.DB.Where("user_id = ? AND is_in_recycle = ?", userID, true).
		Preload("Forum").
		Preload("Tags").
		Order("recycle_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&topics).Error; err != nil {
		return nil, 0, err
	}

	return topics, total, nil
}
