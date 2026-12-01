package main

import (
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

var logger *zap.Logger             //Zap 原生 Logger，使用结构化日志。
var sugarLogger *zap.SugaredLogger //sugarLogger：SugaredLogger，提供更方便的日志记录方式。
//logger 版本
//logger.Info("用户登录",
//    zap.String("username", "Tom"),
//)
//而 Sugar 版本可以写成：
//sugarLogger.Infof("用户 %s 登录成功", "Tom")

func InitLogger() {
	writeSyncer := getLogWriter()
	encoder := getEncoder()
	core := zapcore.NewCore(encoder, writeSyncer, zapcore.DebugLevel)
	//zap.AddCaller()添加函数调用信息
	logger = zap.New(core, zap.AddCaller())
	sugarLogger = logger.Sugar()
}

func getEncoder() zapcore.Encoder {
	//日志的不同编码形式
	//return zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "ts",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		FunctionKey:    zapcore.OmitKey,
		MessageKey:     "msg",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.ISO8601TimeEncoder,
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	return zapcore.NewConsoleEncoder(encoderConfig) //ConsoleEncoder 会输出更适合人阅读的日志格式
}

//func getLogWriter() zapcore.WriteSyncer {
//	//创建一个新文件，每次都是写入本次执行得到的日志
//	//file, _ := os.Create("./test.log")
//	//日志文件追加
//	file, _ := os.OpenFile("./test.log", os.O_CREATE|os.O_APPEND|os.O_RDWR, 0744)
//	//`|` = 按位或：叠加多个能力，同时生效
//	//`os.O_RDWR`：可读、可写
//	//`os.O_CREATE`：文件不存在 → 自动创建；文件已存在 → 不新建
//	//`os.O_APPEND`：每次写数据**追加到文件末尾**，不会覆盖原有内容
//	return zapcore.AddSync(file)
//}

// 分割文件
func getLogWriter() zapcore.WriteSyncer {
	lumberJackLogger := &lumberjack.Logger{
		Filename:   "./test.log",
		MaxSize:    1,     //单位是M
		MaxBackups: 5,     //备份数量
		MaxAge:     30,    //备份天数
		Compress:   false, //是否压缩
	}
	return zapcore.AddSync(lumberJackLogger)
}

// 演示如何记录日志，如何在普通 Go 代码中使用 Zap。
func simpleHttpGet(url string) {
	//用来向指定 URL 发送 HTTP GET 请求，并获取服务器返回的响应。
	resp, err := http.Get(url) //当 Go 发送 HTTP 请求后，服务器会返回一个响应，resp 就是这个响应对象。
	if err != nil {
		sugarLogger.Error(
			"Error fetching url..",
			zap.String("url", url),
			zap.Error(err))
		return
	}
	defer resp.Body.Close() //关闭 HTTP 响应的请求体（Body），释放相关资源。
	sugarLogger.Info("Success..",
		zap.String("statusCode", resp.Status),
		zap.String("url", url))

}

// GinLogger 接收gin框架默认的日志
func GinLogger(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery
		c.Next() //执行后面的中间件
		//所有中间件执行之后
		cost := time.Since(start)
		logger.Info(path,
			zap.Int("status", c.Writer.Status()),
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.String("query", query),
			zap.String("ip", c.ClientIP()),
			zap.String("user-agent", c.Request.UserAgent()),
			zap.String("errors", c.Errors.ByType(gin.ErrorTypePrivate).String()),
			zap.Duration("cost", cost),
		)
	}
}

// GinRecovery recover掉项目可能出现的panic
func GinRecovery(logger *zap.Logger, stack bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				// Check for a broken connection, as it is not really a
				// condition that warrants a panic stack trace.
				var brokenPipe bool
				if ne, ok := err.(*net.OpError); ok {
					if se, ok := ne.Err.(*os.SyscallError); ok {
						if strings.Contains(strings.ToLower(se.Error()), "broken pipe") {
							brokenPipe = true
						}
					}
				}

				httpRequest, _ := httputil.DumpRequest(c.Request, false)
				if brokenPipe {
					logger.Error(c.Request.URL.Path,
						zap.Any("error", err),
						zap.String("request", string(httpRequest)),
					)
					// If the connection is dead, we can't write a status to it.
					c.Error(err.(error)) // nolint: errcheck
					c.Abort()
					return
				}

				if stack {
					logger.Error("[Recovery from panic]",
						zap.Any("error", err),
						zap.String("request", string(httpRequest)),
						zap.String("stack", string(debug.Stack())),
					)
				} else {
					logger.Error("[Recovery from panic]",
						zap.Any("error", err),
						zap.String("request", string(httpRequest)),
					)
				}
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	}
}

//	func main() {
//		InitLogger()
//		//函数退出前，把缓存里剩下的日志全部刷出去，防止日志丢失
//		defer sugarLogger.Sync()
//		for i := 0; i < 10000; i++ {
//			logger.Info("test for log rotate...")
//		}
//		simpleHttpGet("www.sogo.com")
//		simpleHttpGet("http://www.sogo.com")//就是向sogo发送一个 GET 请求，意思是：我想获取你这个服务器上的资源
//	}
func main() {
	InitLogger()
	r := gin.New()
	//在gin框架中使用自己的zap日志库
	r.Use(GinLogger(logger), GinRecovery(logger, true))
	r.GET("/hello", func(c *gin.Context) {
		c.String(http.StatusOK, "hello world")
	})
	r.Run()
}
