// Package store owns the database connection and schema migration.
package store

import (
	"log"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/voxmate/voxmate/server/internal/model"
)

func Open(path string) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Warn),
	})
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.Tenant{}, &model.User{}, &model.Agent{}, &model.Device{},
		&model.ActivationCode{}, &model.MCPTool{}, &model.PushMessage{},
		&model.Conversation{}, &model.Firmware{},
	); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	seed(db)
	return db
}

// seed creates a default tenant + admin user + demo agent on first boot.
func seed(db *gorm.DB) {
	var count int64
	db.Model(&model.Tenant{}).Count(&count)
	if count > 0 {
		return
	}
	t := model.Tenant{Name: "青柚智造", Slug: "qingyou", APIKey: "vxm_qingyou_demo_key"}
	db.Create(&t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	db.Create(&model.User{
		TenantID: t.ID, Email: "ops@qingyou.dev",
		PasswordHash: string(hash), Role: "owner",
	})
	db.Create(&model.Agent{
		TenantID: t.ID, Name: "青柚小助手",
		Description:  "面向陪伴玩具与桌面机器人的默认助手",
		SystemPrompt: "你是青柚小助手，运行在智能音箱与陪伴机器人上。回答控制在两句话以内，先给结论再补一句细节。",
		Voice:        "alloy", Language: "zh-CN", Memory: true,
	})
	db.Create(&model.MCPTool{
		TenantID: t.ID, Name: "device.say", Kind: "builtin",
		Description: "向指定设备推送一段语音播报",
		InputSchema: `{"type":"object","properties":{"device_id":{"type":"integer"},"text":{"type":"string"}},"required":["device_id","text"]}`,
		Enabled:     true,
	})
	log.Println("seeded default tenant 青柚智造 / ops@qingyou.dev / admin123")
}
