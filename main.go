package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/go-todo/dbmodel"
	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func seedUser(db *gorm.DB) error {
	const (
		email = "alice@example.com"
		name  = "Alice"
		id    = "u1" // 開発用。将来は UUID を推奨
	)
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)

	// 1) email で既存確認
	var byEmail dbmodel.User
	if err := db.Where("email = ?", email).First(&byEmail).Error; err == nil {
		updates := map[string]interface{}{}
		if byEmail.Name == "" {
			updates["name"] = name
		}
		if byEmail.PasswordHash == "" {
			updates["password_hash"] = string(hash)
		}
		if len(updates) > 0 {
			return db.Model(&byEmail).Updates(updates).Error
		}
		return nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	// 2) email は無い → id で既存確認（u1 が空行などで残ってるケース）
	var byID dbmodel.User
	if err := db.First(&byID, "id = ?", id).Error; err == nil {
		// 既存 u1 を整備して使う
		return db.Model(&byID).Updates(map[string]interface{}{
			"name":          name,
			"email":         email,
			"password_hash": string(hash),
		}).Error
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	// 3) どちらも無い → 新規作成（PK衝突に保険をかける）
	u := dbmodel.User{
		ID:           id,
		Name:         name,
		Email:        email,
		PasswordHash: string(hash),
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}}, // id が居たら何もしない
		DoNothing: true,
	}).Create(&u).Error
}

func main() {

	// DSNは環境変数優先
	dsn := getEnv("MYSQL_DSN", "app:app@tcp(localhost:3306)/go_todo?parseTime=true")
	gormDB, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}
	if err := gormDB.AutoMigrate(&dbmodel.User{}, &dbmodel.Todo{}); err != nil {
		log.Fatal(err)
	}

	seedUser(gormDB)

	// HTTPサーバータイムアウト設定
	addr := getEnv("ADDR", ":8080")
	srv := &http.Server{
		Addr:              addr,
		Handler:           newServer(gormDB),
		ReadTimeout:       10 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// 起動
	go func() {
		log.Printf("🚀 server started at http://localhost%s/playground", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	// 終了
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}
	log.Println("server stopped")
}
