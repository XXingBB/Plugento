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

	"github.com/xiaou61/plugento/mcp-gateway/internal/config"
	"github.com/xiaou61/plugento/mcp-gateway/internal/crypto"
	"github.com/xiaou61/plugento/mcp-gateway/internal/gateway"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

func main() {
	cfg := config.Load()
	if os.Getenv("PLUGENTO_MCP_GATEWAY_SECRET_KEY") == "" {
		log.Printf("[warn] PLUGENTO_MCP_GATEWAY_SECRET_KEY 未设置，正在使用开发默认密钥；生产环境必须显式配置")
	}
	if cfg.Token == "" {
		log.Printf("[warn] PLUGENTO_MCP_GATEWAY_TOKEN 未设置，数据面与管理 API 当前无鉴权")
	}
	if cfg.CallbackURL == "" {
		log.Printf("[warn] PLUGENTO_MCP_GATEWAY_CALLBACK_URL 未设置，网关模式产物上传回调暂不可用")
	}
	box, err := crypto.NewBox(cfg.SecretKey)
	if err != nil {
		log.Fatalf("初始化加密器失败: %v", err)
	}
	var st store.Backend
	if cfg.RedisURL != "" {
		redisStore, err := store.OpenRedis(cfg.RedisURL, cfg.RedisPrefix)
		if err != nil {
			log.Fatalf("连接 Redis 失败: %v", err)
		}
		st = redisStore
		defer redisStore.Close()
		log.Printf("[mcp-gateway] 已启用 Redis 共享状态（prefix=%s）", redisStore.Prefix())
	} else {
		localStore, err := store.Open(cfg.DBPath)
		if err != nil {
			log.Fatalf("打开数据库失败: %v", err)
		}
		st = localStore
		defer localStore.Close()
	}
	gw, err := gateway.New(cfg, st, box)
	if err != nil {
		log.Fatalf("初始化 MCP 网关失败: %v", err)
	}
	defer gw.Close()
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           gw.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Printf("plugento-mcp-gateway listening on %s (data=/v1/mcp, admin=/admin/api)", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常: %v", err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
