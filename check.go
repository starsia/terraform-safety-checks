package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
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
	Type    string `json:"type"`
	Change  struct {
		Actions []string `json:"actions"`
	} `json:"change"`
}

type Plan struct {
	ResourceChanges []ResourceChange `json:"resource_changes"`
}

type Finding struct {
	Address, Rule, Severity string
}

type Result struct {
	Dir      string
	Findings []Finding
	Err      error
}

type Rule func(ResourceChange) *Finding

func ruleNoDestroyDatabase(rc ResourceChange) *Finding {
	if slices.Contains(
		rc.Change.Actions, "delete") &&
		slices.Contains(DatabaseTypes, rc.Type) {
		return &Finding{
			Address:  rc.Address,
			Rule:     "No Destroy DB",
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

// checkDir stands in for "run terraform plan in dir, then check it".
// delay simulates terraform's wait on cloud APIs, since reading a local file is near-instant.
func checkDir(dir string, delay time.Duration) Result {
	time.Sleep(delay)

	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		return Result{Dir: dir, Err: err}
	}
	var plan Plan
	if err := json.Unmarshal(data, &plan); err != nil {
		return Result{Dir: dir, Err: err}
	}

	var findings []Finding
	for _, rc := range plan.ResourceChanges {
		for _, rule := range rules {
			if finding := rule(rc); finding != nil {
				findings = append(findings, *finding)
			}
		}
	}
	return Result{Dir: dir, Findings: findings}
}

func runSequential(dirs []string, delay time.Duration) []Result {
	var results []Result
	for _, dir := range dirs {
		results = append(results, checkDir(dir, delay))
	}
	return results
}

func runWithChannel(dirs []string, delay time.Duration) []Result {
	// Buffered to len(dirs) so no goroutine blocks on send while main is still in wg.Wait().
	ch := make(chan Result, len(dirs)) // create a buffered channel, sends block only when buffer is full
	var wg sync.WaitGroup
	for _, dir := range dirs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- checkDir(dir, delay)
		}()
	}
	wg.Wait()
	close(ch) // channel only stops when channel is closed. no goroutine is left to send one so will crash

	var results []Result
	for r := range ch {
		results = append(results, r)
	}
	return results
}

func runWithMutex(dirs []string, delay time.Duration) []Result {
	var (
		mu      sync.Mutex
		results []Result
		wg      sync.WaitGroup
	)
	for _, dir := range dirs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := checkDir(dir, delay)
			mu.Lock()
			results = append(results, r)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return results
}

func main() {
	// catch wrong flags early
	force := flag.Bool("f", false, "force through despite findings")
	mode := flag.String("mode", "chan", "how to check directories: seq, chan, or mutex")
	delay := flag.Duration("delay", time.Second, "simulated terraform plan time per directory")
	flag.Parse()

	dirs := flag.Args()
	if len(dirs) == 0 {
		dirs = []string{"."}
	}

	start := time.Now()
	var results []Result
	switch *mode {
	case "seq":
		results = runSequential(dirs, *delay)
	case "chan":
		results = runWithChannel(dirs, *delay)
	case "mutex":
		results = runWithMutex(dirs, *delay)
	default:
		fmt.Fprintf(os.Stderr, "unknown -mode %q (want seq, chan, or mutex)\n", *mode)
		os.Exit(2)
	}
	elapsed := time.Since(start)

	failed := false
	totalFindings := 0
	for _, r := range results {
		if r.Err != nil {
			fmt.Fprintf(os.Stderr, "[%s] error: %v\n", r.Dir, r.Err)
			failed = true
			continue
		}
		if len(r.Findings) == 0 {
			fmt.Printf("[%s] ok\n", r.Dir)
			continue
		}
		for _, f := range r.Findings {
			fmt.Printf("[%s] %s: %s (%s)\n", r.Dir, f.Severity, f.Rule, f.Address)
		}
		totalFindings += len(r.Findings)
	}
	fmt.Printf("checked %d dir(s) in %s (mode=%s)\n", len(dirs), elapsed.Round(time.Millisecond), *mode)

	if failed {
		os.Exit(1)
	}
	if totalFindings > 0 && !*force {
		os.Exit(1)
	}
	if totalFindings > 0 {
		fmt.Printf("forcing through %d finding(s)\n", totalFindings)
	}
}
