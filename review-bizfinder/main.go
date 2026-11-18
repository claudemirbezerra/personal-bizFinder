package main

import "github.com/claudemirbezera/review-bizfinder/cmd"

// @title       Review Bizfinder API
// @version     1.0
// @description Review domain service. Creates and lists reviews. The trusted author is the realm subject UUID in X-User-Id.
// @host        localhost:8081
// @BasePath    /

//go:generate go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go --parseInternal -o docs

func main() {
	cmd.Execute()
}
