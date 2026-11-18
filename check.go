package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
)

var DatabaseTypes = []string{
	"aws_db_instance",
	"aws_rds_cluster",
	"aws_rds_cluster_instance",
	"aws_dynamodb_table",
	"aws_elasticache_cluster",
	"aws_elasticache_replication_group",
	"aws_docdb_cluster",
	"aws_docdb_cluster_instance",
	"aws_neptune_cluster",
	"aws_redshift_cluster",
	"aws_memorydb_cluster",
}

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
	var plan Plan
	var data, err = os.ReadFile("./plan.json")
	if err != nil {
		fmt.Printf("Read file failed: %s\n", err)
		os.Exit(1)
	}
	err = json.Unmarshal(data, &plan)
	if err != nil {
		fmt.Println("Unmarshal failed with error:", err)
		os.Exit(1)
	}

	fmt.Println("hello")
	for i := 0; i < len(plan.ResourceChanges); i++ {
		if slices.Contains(
			plan.ResourceChanges[i].Change.Actions, "delete") &&
			slices.Contains(DatabaseTypes, plan.ResourceChanges[i].Type) {
			fmt.Println(plan.ResourceChanges[i])
		}
	}
}