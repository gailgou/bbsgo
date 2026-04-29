package handlers

import (
	"bbsgo/database"
	"bbsgo/errors"
	"bbsgo/middleware"
	"bbsgo/models"
	"bbsgo/services"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
)

// GetLifecycleLogs 获取用户的生命周期操作日志
func GetLifecycleLogs(w http.ResponseWriter, r *http.Request) {
	// 验证用户登录
	userID, ok := middleware.GetUserIDFromContext(r.Context())
	if !ok {
		log.Printf("get lifecycle logs: user not authenticated")
		errors.ErrorWithStatus(w, 401, errors.CodeUnauthorized, "")
		return
	}

	// 解析分页参数
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 获取生命周期服务
	lifecycleService := services.GetTopicLifecycleService()

	// 获取日志
	logs, total, err := lifecycleService.GetUserLifecycleLogs(userID, page, pageSize)
	if err != nil {
		log.Printf("get lifecycle logs: failed to get logs, userID: %d, error: %v", userID, err)
		errors.Error(w, errors.CodeServerInternal, "")
		return
	}

	// 返回结果
	errors.Success(w, map[string]interface{}{
		"list":      logs,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetRecycleTopics 获取用户回收站中的帖子
func GetRecycleTopics(w http.ResponseWriter, r *http.Request) {
	// 验证用户登录
	userID, ok := middleware.GetUserIDFromContext(r.Context())
	if !ok {
		log.Printf("get recycle topics: user not authenticated")
		errors.ErrorWithStatus(w, 401, errors.CodeUnauthorized, "")
		return
	}

	// 解析分页参数
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 获取生命周期服务
	lifecycleService := services.GetTopicLifecycleService()

	// 获取回收站帖子
	topics, total, err := lifecycleService.GetRecycleTopics(userID, page, pageSize)
	if err != nil {
		log.Printf("get recycle topics: failed to get topics, userID: %d, error: %v", userID, err)
		errors.Error(w, errors.CodeServerInternal, "")
		return
	}

	// 返回结果
	errors.Success(w, map[string]interface{}{
		"list":      topics,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// RestoreTopic 从回收站恢复帖子
func RestoreTopic(w http.ResponseWriter, r *http.Request) {
	// 验证用户登录
	userID, ok := middleware.GetUserIDFromContext(r.Context())
	if !ok {
		log.Printf("restore topic: user not authenticated")
		errors.ErrorWithStatus(w, 401, errors.CodeUnauthorized, "")
		return
	}

	// 获取帖子ID
	vars := mux.Vars(r)
	topicID, err := strconv.ParseUint(vars["id"], 10, 64)
	if err != nil {
		log.Printf("restore topic: invalid topic id, error: %v", err)
		errors.Error(w, errors.CodeInvalidParams, "")
		return
	}

	// 获取生命周期服务
	lifecycleService := services.GetTopicLifecycleService()

	// 恢复帖子
	if err := lifecycleService.RestoreTopic(uint(topicID), userID); err != nil {
		log.Printf("restore topic: failed to restore topic, topicID: %d, userID: %d, error: %v", topicID, userID, err)
		errors.Error(w, errors.CodeTopicNotFound, "")
		return
	}

	// 返回成功
	errors.Success(w, map[string]interface{}{
		"id":      topicID,
		"restored": true,
	})
}

// UpdateTopicLifecycle 更新帖子生命周期设置
func UpdateTopicLifecycle(w http.ResponseWriter, r *http.Request) {
	// 验证用户登录
	userID, ok := middleware.GetUserIDFromContext(r.Context())
	if !ok {
		log.Printf("update topic lifecycle: user not authenticated")
		errors.ErrorWithStatus(w, 401, errors.CodeUnauthorized, "")
		return
	}

	// 获取帖子ID
	vars := mux.Vars(r)
	topicID, err := strconv.ParseUint(vars["id"], 10, 64)
	if err != nil {
		log.Printf("update topic lifecycle: invalid topic id, error: %v", err)
		errors.Error(w, errors.CodeInvalidParams, "")
		return
	}

	// 解析请求体
	var req struct {
		ExpireRule  string `json:"expire_rule"`  // 到期规则：hide/recycle/delete/permanent
		ExpireValue int    `json:"expire_value"` // 到期时间值
		ExpireUnit  string `json:"expire_unit"`  // 时间单位：second/minute/hour/day/week/month/year
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("update topic lifecycle: failed to decode request body, error: %v", err)
		errors.Error(w, errors.CodeInvalidParams, "")
		return
	}

	// 查询帖子
	var topic models.Topic
	if err := database.DB.First(&topic, topicID).Error; err != nil {
		log.Printf("update topic lifecycle: topic not found, id: %d, error: %v", topicID, err)
		errors.Error(w, errors.CodeTopicNotFound, "")
		return
	}

	// 验证权限：仅作者可以更新
	if topic.UserID != userID {
		log.Printf("update topic lifecycle: permission denied, topicID: %d, userID: %d", topicID, userID)
		errors.Error(w, errors.CodeNoPermission, "")
		return
	}

	// 如果帖子已经被处理过生命周期，不允许修改
	if topic.LifecycleProcessed {
		log.Printf("update topic lifecycle: topic already processed, topicID: %d", topicID)
		errors.Error(w, errors.CodeInvalidParams, "帖子已执行到期处理，无法修改生命周期设置")
		return
	}

	// 验证生命周期参数
	if req.ExpireRule == "" {
		req.ExpireRule = models.ExpireRulePermanent
	}
	if req.ExpireUnit == "" {
		req.ExpireUnit = models.ExpireUnitDay
	}

	// 验证到期规则有效性
	validRules := map[string]bool{
		models.ExpireRuleHide:      true,
		models.ExpireRuleRecycle:   true,
		models.ExpireRuleDelete:    true,
		models.ExpireRulePermanent: true,
	}
	if !validRules[req.ExpireRule] {
		log.Printf("update topic lifecycle: invalid expire rule: %s", req.ExpireRule)
		errors.Error(w, errors.CodeInvalidParams, "无效的到期规则")
		return
	}

	// 验证时间单位有效性
	validUnits := map[string]bool{
		models.ExpireUnitSecond: true,
		models.ExpireUnitMinute: true,
		models.ExpireUnitHour:   true,
		models.ExpireUnitDay:    true,
		models.ExpireUnitWeek:   true,
		models.ExpireUnitMonth:  true,
		models.ExpireUnitYear:   true,
	}
	if !validUnits[req.ExpireUnit] {
		log.Printf("update topic lifecycle: invalid expire unit: %s", req.ExpireUnit)
		errors.Error(w, errors.CodeInvalidParams, "无效的时间单位")
		return
	}

	// 验证到期值（如果不是永久有效）
	if req.ExpireRule != models.ExpireRulePermanent && req.ExpireValue <= 0 {
		log.Printf("update topic lifecycle: invalid expire value: %d", req.ExpireValue)
		errors.Error(w, errors.CodeInvalidParams, "到期时间值必须大于0")
		return
	}

	// 计算到期时间
	expireAt := models.CalculateExpireAt(req.ExpireValue, req.ExpireUnit, req.ExpireRule)

	// 更新帖子生命周期设置
	topic.ExpireRule = req.ExpireRule
	topic.ExpireValue = req.ExpireValue
	topic.ExpireUnit = req.ExpireUnit
	topic.ExpireAt = expireAt
	topic.LifecycleProcessed = false

	if err := database.DB.Save(&topic).Error; err != nil {
		log.Printf("update topic lifecycle: failed to update topic, id: %d, error: %v", topicID, err)
		errors.Error(w, errors.CodeServerInternal, "")
		return
	}

	log.Printf("update topic lifecycle: topic lifecycle updated, id: %d, userID: %d", topicID, userID)

	// 重新加载帖子数据
	if err := database.DB.Preload("User").Preload("Forum").Preload("Tags").First(&topic, topicID).Error; err != nil {
		log.Printf("update topic lifecycle: failed to reload topic, id: %d, error: %v", topicID, err)
	}

	errors.Success(w, topic)
}
