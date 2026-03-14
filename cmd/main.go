package main

import (
	"fmt"

	"github.com/martinezsaweczko/WhatsappBot/app"
	"github.com/martinezsaweczko/WhatsappBot/config"
	"github.com/martinezsaweczko/WhatsappBot/http_server"
	_ "github.com/mattn/go-sqlite3"
)

// func eventHandler(evt interface{}) {
// 	switch v := evt.(type) {
// 	case *events.Message:
// 		fmt.Println("Received a message!", v.Message.GetConversation())
// 	}
// }

func main() {

	// Create an instance of the application
	cfg := config.LoadConfig()
	httpConf := &http_server.HTTPServerConfig{
		Addr: cfg.HttpServer.Address,
		Port: cfg.HttpServer.Port,
	}

	//httpServer is an implementation of the Server interface defined in the app package
	httpServer := httpConf.New()
	app := app.NewApp(*cfg).WithServer(httpServer)

	// Run the application
	err := app.Run()
	if err != nil {
		fmt.Printf("Application error: %v\n", err)
	}

	fmt.Println("Application terminated")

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
