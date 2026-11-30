package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	router := gin.Default()
	router.GET("/", func(c *gin.Context) {
		time.Sleep(5 * time.Second)
		//这里暂停的是处理当前请求的 goroutine
		c.String(http.StatusOK, "Welcome Gin Server")
	})
	//在第 2 秒时，你按下 Ctrl+C，想要关闭服务器。
	//这时候就出现一个问题：
	//如果直接关闭服务器，正在处理的请求可能无法正常完成。
	//所以我们希望：
	//- 停止接收新的请求。
	//- 让正在处理的请求继续执行。
	//- 等待请求处理完成。
	//- 最后关闭服务器。
	srv := &http.Server{
		Addr:    ":8080",
		Handler: router,
	}

	go func() {
		// 开启一个goroutine启动服务，持续监听 8080 端口，处理 HTTP 请求。
		//err != nil 表示服务器启动或运行过程中出现了错误
		//err != http.ErrServerClosed，表示这个错误不是正常关闭服务器时产生的错误。
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %s\n", err)
		}
	}()

	// 等待中断信号来优雅地关闭服务器，为关闭服务器操作设置一个5秒的超时
	quit := make(chan os.Signal, 1) // 创建一个接收信号的通道，类型为chan os.Signal
	//它的作用是接收操作系统发送的信号。我们需要把操作系统发送的关闭信号传递给主goroutine。
	// kill 默认会发送 syscall.SIGTERM 信号，终止信号，通常用于请求程序正常退出
	// kill -2 发送 syscall.SIGINT 信号，我们常用的Ctrl+C就是触发系统SIGINT信号
	// kill -9 发送 syscall.SIGKILL 信号，强制终止进程，但是不能被捕获，所以不需要添加它
	// signal.Notify把收到的 syscall.SIGINT或syscall.SIGTERM 信号转发给quit
	//告诉 Go 程序，如果收到 SIGINT 或 SIGTERM 信号，就把它们发送到 quit 这个 channel 中。
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM) //本身不会阻塞，它只是注册信号监听。
	<-quit                                               //从 quit 通道接收数据。 如果通道里面没有数据，就会阻塞当前 goroutine。
	log.Println("Shutdown Server ...")

	// 创建一个5秒超时的context
	//ctx：带有超时控制能力的 Context。
	//cancel：一个函数，用来提前取消 Context 并释放相关资源。
	//context.Background()，可以把它理解成创建 Context 的起点。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel() //表示函数退出之前执行 cancel()。 这样可以及时释放 Context 相关资源。
	// 5秒内优雅关闭服务（将未处理完的请求处理完再关闭服务），超过5秒就超时退出
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("Server Shutdown: ", err)
	}

	log.Println("Server exiting")
}

//平滑开机
//更新服务器代码或配置后，重新启动服务，同时尽量保证正在处理的请求不受影响。
//func main() {
//	router := gin.Default()
//	router.GET("/", func(c *gin.Context) {
//		time.Sleep(5 * time.Second)
//		c.String(http.StatusOK, "hello gin!")
//	})

//	// 默认endless服务器会监听下列信号：
//	// syscall.SIGHUP, syscall.SIGUSR1, syscall.SIGUSR2, syscall.SIGINT, syscall.SIGTERM和syscall.SIGTSTP
//	// 接收到 SIGHUP 信号将触发`fork/restart` 实现优雅重启（kill -1 pid会发送SIGHUP信号）
//  //fork：创建一个新的进程。 restart：让新进程接管服务器的运行工作。
//	// 接收到 syscall.SIGINT或syscall.SIGTERM 信号将触发优雅关机
//	// 接收到 SIGUSR2 信号将触发HammerTime
//	// SIGUSR1 和 SIGTSTP 被用来触发一些用户自定义的hook函数
//  //使用 endless 启动服务器
//	if err := endless.ListenAndServe(":8080", router); err != nil {
//		log.Fatalf("listen: %s\n", err)
//	}
//	log.Println("Server exiting")
//}
