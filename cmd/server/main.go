package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/oxyuan/ruleloom/internal/httpapi"
	"github.com/oxyuan/ruleloom/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("RULELOOM_ADDR", "127.0.0.1:8080"), "监听地址")
	dbPath := flag.String("db", envOr("RULELOOM_DB", "data/ruleloom.db"), "SQLite 数据库文件")
	webDir := flag.String("web", envOr("RULELOOM_WEB", "web/dist"), "前端构建产物目录")
	flag.Parse()

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer st.Close()

	handler, err := httpapi.NewHandler(st, *webDir)
	if err != nil {
		log.Fatalf("初始化规则配置失败: %v", err)
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("服务关闭失败: %v", err)
		}
	}()
	configLabel := "规则配置已加载"
	if _, err := st.GetConfig(context.Background()); errors.Is(err, store.ErrConfigMissing) {
		configLabel = "规则配置未设置，请在规则配置页导入 ruleset.json"
	} else if err != nil {
		log.Fatalf("读取规则配置失败: %v", err)
	}
	log.Printf("RuleLoom 已启动: http://%s (数据库 %s, 前端目录 %s, %s)", *addr, *dbPath, *webDir, configLabel)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("服务启动失败: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
