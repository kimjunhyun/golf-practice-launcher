# Golf Practice Launcher

A Windows automation API server written in Go for controlling golf simulator applications.

## Features

- HTTP API Server: RESTful endpoints for application control
- Windows Automation: Mouse and keyboard macro execution  
- Configurable: INI-based configuration system
- Multi-mode Support: Silent and console execution modes

## API Endpoints

### Health Check
GET /health - Returns server status

### Launch Application  
POST /run - Launches target application and performs login automation

### Test Launch
GET /run-test - Runs with test credentials

### Exit Application
POST /exit - Performs graceful exit sequence

## Configuration

Edit launcher.ini to configure application settings, timing, and coordinates.

## Building

Standard: go build -o launcher_go.exe .
Silent: go build -ldflags="-H=windowsgui" -o launcher_go_silent.exe .

## Requirements

- Windows OS
- Go 1.19 or later
- Target application (configured in INI file)

## License

This project is provided as-is for educational and automation purposes.
