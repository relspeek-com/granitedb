package main

import (
	"fmt"

	"github.com/relspeek-com/granitedb/benchmark"
)

func runBenchmark(config benchmark.Config) error {
	stopCPUProfile, err := startCPUProfile(cpuProfilePath)
	if err != nil {
		return err
	}
	defer stopCPUProfile()
	stopProfileOnSignal(stopCPUProfile)

	reporter := &consoleReporter{heapProfilePath: heapProfilePath}
	config.Reporter = reporter
	fmt.Println("starting GraniteDB benchmark")
	result, err := benchmark.Run(config)
	if err != nil {
		return err
	}
	if reporter.profileErr != nil {
		return reporter.profileErr
	}
	if err := writeJSON(resultPath, result); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", resultPath)
	return nil
}
