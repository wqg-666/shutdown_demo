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

// 10（4） 秒是请求处理时间,第2秒按下Ctrl+C,开始启动优雅关机，要求程序在5秒内（限制关机等待时间 5 秒）跑完
// 10-2=8>5,在5秒内跑不完，不能优雅关机（4-2=2<5，可以优雅关机)
// 限制关机等待时间 5 秒，预计 3 秒后请求就能完成
func main() {
	router := gin.Default()
	router.GET("/", func(c *gin.Context) {
		//模拟请求处理耗时,模拟一个耗时较长的业务请求，方便演示优雅关机。
		time.Sleep(10 * time.Second)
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
		Handler: router, //收到 HTTP 请求后交给 Gin 的 router 处理
	}
	//goroutine 1：主 goroutine 负责等待 Ctrl+C 信号，收到信号后执行关机流程。
	//goroutine 2：服务器 goroutine 负责调用 ListenAndServe()，持续监听 8080 端口、接收并处理请求。
	//go 的作用是：让这个函数在新的 goroutine 中运行。
	//如果不使用 go，服务器的 ListenAndServe()一般会一直运行, 就会阻塞主 goroutine，导致主 goroutine 无法继续执行下面的信号监听代码。
	//因此这里必须让服务器在另一个 goroutine 中运行，主 goroutine 才能负责关机管理
	go func() {
		//srv.ListenAndServe()
		//开启一个goroutine启动服务，持续监听 8080 端口，处理 HTTP 请求。收到请求后交给 Handler 处理。持续运行，直到服务器关闭或者发生错误。
		//err != nil 表示服务器启动或运行过程中出现了错误
		//err != http.ErrServerClosed，表示这个错误 不是 正常关闭服务器时产生的错误。
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			//会打印错误并直接终止程序。它适用于服务器启动失败等严重错误。
			log.Fatalf("listen: %s\n", err)
		}
	}()

	//等待中断信号来优雅地关闭服务器
	//创建一个接收信号的通道，类型为os.Signal(也就是操作系统信号)
	quit := make(chan os.Signal, 1)

	//它的作用是接收操作系统发送的信号。我们需要把操作系统发送的关闭信号传递给主goroutine。
	// kill 默认会发送 syscall.SIGTERM 信号，终止信号，通常用于请求程序正常退出
	// kill -2 发送 syscall.SIGINT 信号，我们常用的Ctrl+C就是触发系统SIGINT信号
	// kill -9 发送 syscall.SIGKILL 信号，强制终止进程，但是不能被捕获，所以不需要添加它
	// signal.Notify把收到的 syscall.SIGINT或syscall.SIGTERM 信号转发给quit
	//告诉 Go 程序，如果收到 SIGINT 或 SIGTERM 信号，就把它们发送到 quit 这个 channel 中。

	//注册信号监听,signal.Notify()本身不会阻塞。它只是注册监听规则，相当于提前告诉程序：如果之后收到了这些信号，帮我把信号放到 quit 通道里。
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	//等待退出信号,从 quit 通道接收数据。 如果通道里面没有数据，就会阻塞当前 goroutine。
	<-quit
	//打印一条日志，表示服务器开始执行关闭流程。
	log.Println("Shutdown Server ...")

	//context.Background()，可以把它理解成创建 Context 的起点。它本身没有：超时时间 取消信号 其他附加信息
	//基于一个父 Context 创建一个新的 Context，并设置 5 秒的超时时间。
	//ctx 这是一个带有 5 秒超时限制的 Context。 可以理解为一个计时器管理对象： 从创建开始计时，5 秒之后，Context 就会进入超时状态。
	//cancel 这是一个函数。 调用它可以提前取消这个 Context，释放相关资源。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	//将这个函数延迟执行到当前函数即将返回时执行
	defer cancel() //表示函数退出之前执行 cancel()。 这样可以及时释放 Context 相关资源。即使我们没有等待满 5 秒，程序提前退出时，也会调用 cancel()。

	//srv.Shutdown(ctx)它会尝试优雅地关闭 HTTP 服务器：停止接收新请求，等待正在处理的请求完成，尽可能平稳地关闭服务器，超过5秒就超时退出
	//ctx 这个 Context 的超时时间是 5 秒。 所以，Shutdown(ctx) 最多只会在这个 Context 的期限内等待。
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("Server Shutdown: ", err)
	}

	log.Println("Server exiting")
}

//// 平滑重启
//// 服务器更新代码或配置时，如何尽量不影响正在访问的用户。
//func main() {
//	router := gin.Default()
//	router.GET("/", func(c *gin.Context) {
////模拟程序运行时间
//		time.Sleep(5 * time.Second)
//		c.String(http.StatusOK, "hello gin!")
//	})
//
//	// 默认endless服务器会监听下列信号：
//	// syscall.SIGHUP, syscall.SIGUSR1, syscall.SIGUSR2, syscall.SIGINT, syscall.SIGTERM和syscall.SIGTSTP

//	// 接收到 SIGHUP 信号将触发`fork/restart` 实现优雅重启（kill -1 pid （kill：发送信号的命令。 -1：表示发送 SIGHUP。 pid：目标进程的进程 ID。）会发送SIGHUP信号）
//	//fork：创建一个新的进程。 restart：让新进程接管服务器的运行工作。

//	// 接收到 syscall.SIGINT或syscall.SIGTERM 信号将触发优雅关机
//	// 接收到 SIGUSR2 信号将触发HammerTime，endless 内部用于处理特定重启阶段的信号
//	// SIGUSR1 和 SIGTSTP 被用来触发一些用户自定义的hook函数，Hook 可以理解为：提前注册一个函数，在特定事件发生时执行。

//	//使用 endless 启动服务器
//	if err := endless.ListenAndServe(":8080", router); err != nil {
//		log.Fatalf("listen: %s\n", err)
//	}
////新进程并不是简单地重新创建一个 Gin 路由器就完事了。平滑重启还涉及监听端口的继承、文件描述符传递以及新旧进程之间的协调。
//	log.Println("Server exiting")
//}
