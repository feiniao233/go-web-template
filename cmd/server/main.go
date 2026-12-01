package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go-web-template/internal/bootstrap"
)

// @title   Service API
// @version 1.0
// @produce json
func main() {
	configFile := flag.String("config", os.Getenv("CONFIG_FILE"), "configuration file path")
	flag.Parse()

	//arch:allow-background 进程入口创建由系统信号取消的根 context。
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := bootstrap.Run(ctx, bootstrap.Options{ConfigFile: *configFile}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
