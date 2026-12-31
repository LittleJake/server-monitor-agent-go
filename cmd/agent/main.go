package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/LittleJake/server-monitor-agent-go/internal/agent"
	"github.com/LittleJake/server-monitor-agent-go/internal/config"
)

func main() {
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 创建 Agent 实例
	agentInstance, err := agent.NewAgent(cfg)
	if err != nil {
		log.Fatalf("Failed to create agent: %v", err)
	}

	// 监听退出信号
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\nShutting down...")
		agentInstance.Shutdown()
	}()

	// 运行
	if err := agentInstance.Run(); err != nil {
		log.Fatalf("Agent error: %v", err)
	}
}
