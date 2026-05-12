package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type reportFile struct {
	Mode    string       `json:"mode"`
	Config  reportConfig `json:"config"`
	Summary struct {
		Metrics map[string]metric `json:"metrics"`
	} `json:"summary"`
}

type reportConfig struct {
	BaseURL          string `json:"base_url"`
	ChatCount        int    `json:"chat_count"`
	ChatIDStart      int    `json:"chat_id_start"`
	VUs              int    `json:"vus"`
	GetsPerMutation  int    `json:"gets_per_mutation"`
	MutationPoolSize int    `json:"mutation_pool_size"`
	RequestTimeout   string `json:"request_timeout"`
	RampUp           string `json:"ramp_up"`
	StageDuration    string `json:"stage_duration"`
}

type metric struct {
	Values metricValues `json:"values"`
}

type metricValues struct {
	Avg   *float64 `json:"avg"`
	Med   *float64 `json:"med"`
	P95   *float64 `json:"p(95)"`
	P99   *float64 `json:"p(99)"`
	Count *float64 `json:"count"`
	Rate  *float64 `json:"rate"`
}

type modeReport struct {
	File reportFile
}

type requestSpec struct {
	Name           string
	DurationMetric string
	CallsMetric    string
	Status200      string
	Status400      string
	Status404      string
	Status409      string
	Status429      string
	Status500      string
	Status502504   string
	StatusOther    string
}

var requestSpecs = []requestSpec{
	{
		Name:           "GET /links",
		DurationMetric: "get_links_duration",
		CallsMetric:    "get_links_calls",
		Status200:      "get_links_status_200",
		Status400:      "get_links_status_400",
		Status404:      "get_links_status_404",
		Status409:      "get_links_status_409",
		Status429:      "get_links_status_429",
		Status500:      "get_links_status_500",
		Status502504:   "get_links_status_502_504",
		StatusOther:    "get_links_other_errors",
	},
	{
		Name:           "POST /links",
		DurationMetric: "post_links_duration",
		CallsMetric:    "post_links_calls",
		Status200:      "post_links_status_200",
		Status400:      "post_links_status_400",
		Status404:      "post_links_status_404",
		Status409:      "post_links_status_409",
		Status429:      "post_links_status_429",
		Status500:      "post_links_status_500",
		Status502504:   "post_links_status_502_504",
		StatusOther:    "post_links_other_errors",
	},
	{
		Name:           "DELETE /links",
		DurationMetric: "delete_links_duration",
		CallsMetric:    "delete_links_calls",
		Status200:      "delete_links_status_200",
		Status400:      "delete_links_status_400",
		Status404:      "delete_links_status_404",
		Status409:      "delete_links_status_409",
		Status429:      "delete_links_status_429",
		Status500:      "delete_links_status_500",
		Status502504:   "delete_links_status_502_504",
		StatusOther:    "delete_links_other_errors",
	},
}

func main() {
	resultsDir := flag.String("results-dir", "perf/results", "directory with k6 summary files")
	outPath := flag.String("out", filepath.Join("perf", "results", "report.md"), "output markdown report path")

	flag.Parse()

	reports, err := loadReports(*resultsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load reports: %v\n", err)
		os.Exit(1)
	}

	if len(reports) == 0 {
		fmt.Fprintf(os.Stderr, "no summary files found in %s\n", *resultsDir)
		os.Exit(1)
	}

	content := buildMarkdownReport(reports)

	const (
		dirPerm  = 0o755
		filePerm = 0o600
	)

	if err = os.MkdirAll(filepath.Dir(*outPath), dirPerm); err != nil {
		fmt.Fprintf(os.Stderr, "create report dir: %v\n", err)
		os.Exit(1)
	}

	if err = os.WriteFile(*outPath, []byte(content), filePerm); err != nil {
		fmt.Fprintf(os.Stderr, "write report: %v\n", err)
		os.Exit(1)
	}

	fmt.Print(content)
}

func loadReports(resultsDir string) ([]modeReport, error) {
	entries, err := os.ReadDir(resultsDir)
	if err != nil {
		return nil, fmt.Errorf("read results dir: %w", err)
	}

	reports := make([]modeReport, 0, len(entries))

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "-summary.json") {
			continue
		}

		report, loadErr := loadReport(filepath.Join(resultsDir, entry.Name()))
		if loadErr != nil {
			return nil, loadErr
		}

		reports = append(reports, report)
	}

	slices.SortFunc(reports, func(left, right modeReport) int {
		return compareModes(left.File.Mode, right.File.Mode)
	})

	return reports, nil
}

func loadReport(path string) (modeReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return modeReport{}, fmt.Errorf("read %s: %w", path, err)
	}

	var file reportFile
	if err = json.Unmarshal(data, &file); err != nil {
		return modeReport{}, fmt.Errorf("decode %s: %w", path, err)
	}

	return modeReport{File: file}, nil
}

func buildMarkdownReport(reports []modeReport) string {
	var buffer bytes.Buffer

	buffer.WriteString("# Load Test Report\n\n")
	writeConfigTable(&buffer, reports)
	writeMetricsTable(&buffer, reports)

	return buffer.String()
}

func writeConfigTable(buffer *bytes.Buffer, reports []modeReport) {
	buffer.WriteString("## Config\n\n")
	buffer.WriteString("| Mode | Base URL | Chats | Chat ID Start | VUs | GETs/Mutation | Mutation Pool | Ramp-up | Duration |\n")
	buffer.WriteString("| --- | --- | ---: | ---: | ---: | ---: | ---: | --- | --- |\n")

	for i := range reports {
		cfg := reports[i].File.Config
		fmt.Fprintf(
			buffer,
			"| %s | %s | %d | %d | %d | %d | %d | %s | %s |\n",
			reports[i].File.Mode,
			cfg.BaseURL,
			cfg.ChatCount,
			cfg.ChatIDStart,
			cfg.VUs,
			cfg.GetsPerMutation,
			cfg.MutationPoolSize,
			cfg.RampUp,
			cfg.StageDuration,
		)
	}
}

func writeMetricsTable(buffer *bytes.Buffer, reports []modeReport) {
	buffer.WriteString("\n## Metrics\n\n")
	buffer.WriteString("| Mode | Request | RPS | Avg ms | P50 ms | P95 ms | P99 ms | 200 | 400 | 404 | 409 | 429 | 500 | 502/504 | Other |\n")
	buffer.WriteString("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")

	for i := range reports {
		for j := range requestSpecs {
			spec := &requestSpecs[j]
			duration := reports[i].File.Summary.Metrics[spec.DurationMetric].Values
			calls := reports[i].File.Summary.Metrics[spec.CallsMetric].Values
			status200 := reports[i].File.Summary.Metrics[spec.Status200].Values
			status400 := reports[i].File.Summary.Metrics[spec.Status400].Values
			status404 := reports[i].File.Summary.Metrics[spec.Status404].Values
			status409 := reports[i].File.Summary.Metrics[spec.Status409].Values
			status429 := reports[i].File.Summary.Metrics[spec.Status429].Values
			status500 := reports[i].File.Summary.Metrics[spec.Status500].Values
			status502504 := reports[i].File.Summary.Metrics[spec.Status502504].Values
			statusOther := reports[i].File.Summary.Metrics[spec.StatusOther].Values

			fmt.Fprintf(
				buffer,
				"| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
				reports[i].File.Mode,
				spec.Name,
				formatFloat(calls.Rate),
				formatFloat(duration.Avg),
				formatFloat(duration.Med),
				formatFloat(duration.P95),
				formatFloat(duration.P99),
				formatCount(status200.Count),
				formatCount(status400.Count),
				formatCount(status404.Count),
				formatCount(status409.Count),
				formatCount(status429.Count),
				formatCount(status500.Count),
				formatCount(status502504.Count),
				formatCount(statusOther.Count),
			)
		}
	}
}

func formatFloat(value *float64) string {
	if value == nil {
		return "-"
	}

	return fmt.Sprintf("%.2f", *value)
}

func formatCount(value *float64) string {
	if value == nil {
		return "0"
	}

	return fmt.Sprintf("%.0f", *value)
}

func compareModes(left, right string) int {
	leftOrder := modeOrder(left)
	rightOrder := modeOrder(right)

	if leftOrder != rightOrder {
		if leftOrder < rightOrder {
			return -1
		}

		return 1
	}

	return strings.Compare(left, right)
}

const (
	modeOrderNoCache         = 0
	modeOrderValkey          = 1
	modeOrderClientSideCache = 2
	modeOrderUnknown         = 3
)

func modeOrder(mode string) int {
	switch mode {
	case "no-cache":
		return modeOrderNoCache
	case "valkey":
		return modeOrderValkey
	case "client-side-cache":
		return modeOrderClientSideCache
	default:
		return modeOrderUnknown
	}
}
