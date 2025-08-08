APP_NAME=actiontarget
BIN_DIR=bin
MAIN_PKG=./cmd/actiontarget

.PHONY: all build run test tidy vet clean install service

all: build

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(APP_NAME) $(MAIN_PKG)

run:
	go run $(MAIN_PKG)

test:
	go test ./...

tidy:
	go mod tidy

vet:
	go vet ./...

clean:
	rm -rf $(BIN_DIR)

install: build
	sudo install -m 0755 $(BIN_DIR)/$(APP_NAME) /usr/local/bin/$(APP_NAME)

service:
	@echo "Copying systemd service..."
	sudo cp deploy/$(APP_NAME).service /etc/systemd/system/$(APP_NAME).service
	sudo systemctl daemon-reload
	@echo "To enable: sudo systemctl enable --now $(APP_NAME)"


