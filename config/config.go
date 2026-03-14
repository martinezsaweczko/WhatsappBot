package config

import "flag"


type Config struct {
    HttpServer ServerConfig
}


// Load configuration from file or environment variables
// Parse for stdin
// Return the configuration struct
func LoadConfig() *Config {
    config := &Config{}
    // Initialize HttpServerConfig fields
    config.HttpServer = ServerConfig{}

    var serverAddress string
    var serverPort int
    flag.StringVar(&serverAddress, "http-address", "localhost", "HTTP server address")
    flag.IntVar(&serverPort, "http-port", 8080, "HTTP server port")
    flag.Parse()

    config.HttpServer.Address = serverAddress
    config.HttpServer.Port = serverPort

    return config
}