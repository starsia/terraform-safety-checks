package main

import (
	"fmt"
)

// struct is a collection of fields
type ResourceChange struct {
	Address string `json:"address"`
	Type string `json:"type"`
	Change struct {
		Actions []string `json:"actions"`
	} `json:"change"`
}

type Plan struct {
	ResourceChanges []ResourceChange `json:"resource_changes"`
}

type Finding struct {
	Address, Rule, Severity string
}



func main() {
	fmt.Println("hello")
}