package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	// ExpireRuleHide 自动隐藏
	ExpireRuleHide = "hide"
	// ExpireRuleRecycle 移入回收站
	ExpireRuleRecycle = "recycle"
	// ExpireRuleDelete 定时删除
	ExpireRuleDelete = "delete"
	// ExpireRulePermanent 永久有效
	ExpireRulePermanent = "permanent"

	// ExpireUnitSecond 秒
	ExpireUnitSecond = "second"
	// ExpireUnitMinute 分钟
	ExpireUnitMinute = "minute"
	// ExpireUnitHour 小时
	ExpireUnitHour = "hour"
	// ExpireUnitDay 天
	ExpireUnitDay = "day"
	// ExpireUnitWeek 周
	ExpireUnitWeek = "week"
	// ExpireUnitMonth 月
	ExpireUnitMonth = "month"
	// ExpireUnitYear 年
	ExpireUnitYear = "year"
)

// Topic 话题/帖子模型
// 论坛中的主帖子，每个话题可以有多个回复帖子
type Topic struct {
	ID           uint           `gorm:"primarykey" json:"id"`                 // 话题唯一标识
	Title        string         `gorm:"size:200;not null" json:"title"`       // 话题标题
	Content      string         `gorm:"type:text;not null" json:"content"`    // 话题正文内容
	UserID       uint           `gorm:"not null;index" json:"user_id"`        // 发布者用户ID
	User         User           `gorm:"foreignKey:UserID" json:"user"`        // 发布者用户信息
	ForumID      uint           `gorm:"not null;index" json:"forum_id"`       // 所属版块ID
	Forum        Forum          `gorm:"foreignKey:ForumID" json:"forum"`      // 所属版块信息
	IsPinned     bool           `gorm:"default:false;index" json:"is_pinned"` // 是否置顶（管理员）
	IsUserPinned bool           `gorm:"default:false;index" json:"is_user_pinned"` // 作者是否置顶
	IsLocked     bool           `gorm:"default:false" json:"is_locked"`       // 是否锁定（禁止回复）
	IsEssence    bool           `gorm:"default:false" json:"is_essence"`      // 是否加精
	IsHidden     bool           `gorm:"default:false;index" json:"is_hidden"` // 是否隐藏（被举报）
	HotScore     float64        `gorm:"default:0;index" json:"hot_score"`     // 热度分数
	LikeCount    int            `gorm:"default:0" json:"like_count"`          // 点赞数
	ViewCount    int            `gorm:"default:0" json:"view_count"`          // 浏览数
	ReplyCount   int            `gorm:"default:0" json:"reply_count"`         // 回复数
	LastReplyAt  *time.Time     `json:"last_reply_at"`                        // 最后回复时间
	AllowComment bool           `gorm:"default:true" json:"allow_comment"`    // 是否允许评论
	CreatedAt    time.Time      `json:"created_at"`                           // 创建时间
	UpdatedAt    time.Time      `json:"updated_at"`                           // 更新时间
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`                       // 软删除时间

	// 生命周期相关字段
	ExpireRule       string     `gorm:"size:20;default:'permanent';index" json:"expire_rule"`       // 到期规则：hide/recycle/delete/permanent
	ExpireValue      int        `gorm:"default:0" json:"expire_value"`                                // 到期时间值
	ExpireUnit       string     `gorm:"size:10;default:'day'" json:"expire_unit"`                    // 时间单位：second/minute/hour/day/week/month/year
	ExpireAt         *time.Time `gorm:"index" json:"expire_at"`                                       // 实际到期时间
	IsInRecycle      bool       `gorm:"default:false;index" json:"is_in_recycle"`                     // 是否在回收站
	RecycleAt        *time.Time `json:"recycle_at"`                                                    // 移入回收站时间
	LifecycleProcessed bool      `gorm:"default:false;index" json:"lifecycle_processed"`              // 是否已执行生命周期处理

	// 关联关系
	Comments  []Comment  `gorm:"foreignKey:TopicID" json:"-"`      // 话题下的所有评论
	Likes     []Like     `gorm:"foreignKey:TargetID" json:"-"`      // 话题的点赞记录
	Favorites []Favorite `gorm:"foreignKey:TopicID" json:"-"`       // 话题的收藏记录
	Tags      []Tag      `gorm:"many2many:topic_tags;" json:"tags"` // 话题关联的标签
}

// TopicLifecycleLog 帖子生命周期操作日志
// 记录帖子生命周期的所有操作，用于个人中心展示
type TopicLifecycleLog struct {
	ID           uint       `gorm:"primarykey" json:"id"`                    // 日志唯一标识
	UserID       uint       `gorm:"not null;index" json:"user_id"`           // 用户ID
	TopicID      uint       `gorm:"not null;index" json:"topic_id"`          // 帖子ID
	TopicTitle   string     `gorm:"size:200;not null" json:"topic_title"`    // 帖子标题（冗余存储，方便展示）
	Action       string     `gorm:"size:50;not null;index" json:"action"`    // 操作类型：create/hide/recycle/delete/restore
	ActionTime   time.Time  `gorm:"not null;index" json:"action_time"`       // 操作时间
	ExpireRule   string     `gorm:"size:20" json:"expire_rule"`              // 到期规则（创建时记录）
	ExpireAt     *time.Time `json:"expire_at"`                                // 到期时间（创建时记录）
	CreatedAt    time.Time  `json:"created_at"`                               // 创建时间
	UpdatedAt    time.Time  `json:"updated_at"`                               // 更新时间
}

// GetExpireDuration 根据过期规则获取持续时间
func GetExpireDuration(value int, unit string) time.Duration {
	switch unit {
	case ExpireUnitSecond:
		return time.Duration(value) * time.Second
	case ExpireUnitMinute:
		return time.Duration(value) * time.Minute
	case ExpireUnitHour:
		return time.Duration(value) * time.Hour
	case ExpireUnitDay:
		return time.Duration(value) * 24 * time.Hour
	case ExpireUnitWeek:
		return time.Duration(value) * 7 * 24 * time.Hour
	case ExpireUnitMonth:
		return time.Duration(value) * 30 * 24 * time.Hour
	case ExpireUnitYear:
		return time.Duration(value) * 365 * 24 * time.Hour
	default:
		return time.Duration(value) * 24 * time.Hour
	}
}

// CalculateExpireAt 计算到期时间
func CalculateExpireAt(value int, unit string, rule string) *time.Time {
	if rule == ExpireRulePermanent || value <= 0 {
		return nil
	}
	duration := GetExpireDuration(value, unit)
	expireAt := time.Now().Add(duration)
	return &expireAt
}
