package main

import (
	"encoding/json"
	"flag"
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

type Rule func(ResourceChange) *Finding

func ruleNoDestroyDatabase(rc ResourceChange) *Finding {
	if slices.Contains(
		rc.Change.Actions, "delete") &&
		slices.Contains(DatabaseTypes, rc.Type) {
			return &Finding{
				Address: rc.Address,
				Rule: "No Destroy DB",
				Severity: "High"}
	}
	return nil
}

func ruleWarnOnReplace(rc ResourceChange) *Finding {
	return nil
}

var rules = []Rule{
	ruleNoDestroyDatabase,
	ruleWarnOnReplace,
}

func main() {
	// catch wrong flags early
	force := flag.Bool("f", false, "force through despite findings")
	flag.Parse()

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

	var findings []Finding

	fmt.Println("hello")
	for _, rc := range plan.ResourceChanges {
		for _, rule := range rules {
			if finding := rule(rc); finding != nil {
				findings = append(findings, *finding)
			}
		}
	}

	fmt.Println(findings)
	if len(findings) == 0 {
		fmt.Println("No significant delete actions deleted, including databases and stateful resources")
		os.Exit(0)
	}
	if !*force {
		os.Exit(1)
	}
	os.Exit(0)

}