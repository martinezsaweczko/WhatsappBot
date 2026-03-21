package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/martinezsaweczko/WhatsappBot/app"
	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/http_server"
	"github.com/martinezsaweczko/WhatsappBot/o11"
	_ "github.com/mattn/go-sqlite3"
)

// func eventHandler(evt interface{}) {
// 	switch v := evt.(type) {
// 	case *events.Message:
// 		fmt.Println("Received a message!", v.Message.GetConversation())
// 	}
// }

// Buildinfo variables set via LDFlags in the Makefile
var (
	version   string
	buildTime string
	appName   string
)

func main() {

	// Create context for the application
	ctx := context.Background()
	// Create an instance of the application
	cfg, err := config.LoadConfig()
	if err != nil {
		fmt.Printf("Configuration error: %v\n", err)
		os.Exit(1)
	}

	// Create logger with config options
	file, errFile := logFilePath(cfg.Log.FilePath)
	if errFile != nil {
		fmt.Printf("Error opening log file: %v\n", errFile)
		os.Exit(1)
	}

	defer file.Close()

	logLevel := parseLogLevel(cfg.Log.Level)
	log := slog.New(slog.NewTextHandler(file, &slog.HandlerOptions{Level: logLevel}))

	httpConf := &http_server.HTTPServerConfig{
		Addr:         cfg.HttpServer.Address,
		Port:         cfg.HttpServer.Port,
		Timeout:      cfg.HttpServer.Timeout,
		ReadTimeout:  cfg.HttpServer.ReadTimeout,
		WriteTimeout: cfg.HttpServer.WriteTimeout,
		Log:          log,
	}

	// Print build info and configuration details to the log
	log.Info("Build Info information", "version", version, "build_time", buildTime, "app_name", appName)
	log.Info("Configuration loaded", "http_address", httpConf.Addr, "http_port", httpConf.Port, "http_timeout", httpConf.Timeout, "http_read_timeout", httpConf.ReadTimeout, "http_write_timeout", httpConf.WriteTimeout, "log_level", cfg.Log.Level, "log_file_path", cfg.Log.FilePath)

	// Set up OpenTelemetry providers.
	otelShutdown, observabilityInst, otelErr := o11.SetupOTelSDK(ctx, &cfg.O11)
	if otelErr != nil {
		log.Error("OpenTelemetry setup error", "error", otelErr)
		os.Exit(1)
	}
	if otelErr != nil {
		log.Error("OpenTelemetry setup error", "error", otelErr)
		os.Exit(1)
	}

	defer otelShutdown(ctx)

	//httpServer is an implementation of the Server interface defined in the app package
	httpServer := httpConf.New()

	app := app.NewApp(*cfg).WithServer(httpServer).WithLog(log).WithObservability(observabilityInst)

	// Run the application
	errApp := app.Run()
	if errApp != nil {
		log.Error("Application error", "error", errApp)
		os.Exit(1)
	}

	log.Info("Application terminated")

	// ctx := context.Background()
	// // Create a device store to store session data in SQLite
	// dbLog := waLog.Stdout("Database", "DEBUG", true)
	// container, err := sqlstore.New(ctx, "sqlite3", "file:whatsapp.db?_foreign_keys=on", dbLog)
	// if err != nil {
	// 	panic(err)
	// }
	// // If you want multiple sessions, remember their JIDs and use .GetDevice(jid) or .GetAllDevices() instead.
	// deviceStore, err := container.GetFirstDevice(ctx)
	// if err != nil {
	// 	panic(err)
	// }
	// clientLog := waLog.Stdout("Client", "DEBUG", true)
	// client := whatsmeow.NewClient(deviceStore, clientLog)
	// client.AddEventHandler(eventHandler)

	// if client.Store.ID == nil {
	// 	// No ID stored, new login
	// 	qrChan, _ := client.GetQRChannel(context.Background())
	// 	err = client.Connect()
	// 	if err != nil {
	// 		panic(err)
	// 	}
	// 	for evt := range qrChan {
	// 		if evt.Event == "code" {
	// 			// Render the QR code here
	// 			// e.g. qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
	// 			// or just manually `echo 2@... | qrencode -t ansiutf8` in a terminal
	// 			fmt.Println("QR code:", evt.Code)
	//             qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
	// 		} else {
	// 			fmt.Println("Login event:", evt.Event)
	// 		}
	// 	}
	// } else {
	// 	// Already logged in, just connect
	// 	err = client.Connect()
	// 	if err != nil {
	// 		panic(err)
	// 	}
	// }

	// // Listen to Ctrl+C (you can also do something else that prevents the program from exiting)
	// c := make(chan os.Signal, 1)
	// signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	// <-c

	// client.Disconnect()
}

func parseLogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo // Default to info if invalid level is provided
	}
}

func logFilePath(filePath string) (*os.File, error) {
	if filePath == "stdout" {
		return os.Stdout, nil
	}
	return os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
}
