package main

import "github.com/claudemirbezera/business-yelp/cmd"

// @title       Business Yelp API
// @version     1.0
// @description API that provides business information and reviews.
// @host        localhost:8080
// @BasePath    /

//go:generate go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go --parseInternal -o docs

func main() {
	cmd.Execute()
}
