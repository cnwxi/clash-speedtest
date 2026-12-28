package main

import (
	"fmt"
	"strconv"
	"strings"
)

// runOptions contains the options exposed by the desktop form.
type runOptions struct {
	config         string
	output         string
	mode           string
	serverURL      string
	userAgent      string
	filter         string
	block          string
	timeout        string
	maxLatency     string
	maxPacketLoss  string
	minDownload    string
	minUpload      string
	earlyStop      string
	parallel       int
	concurrent     int
	downloadSizeMB int
	uploadSizeMB   int
	unlock         string
	unlockRequire  string
	unlockTimeout  string
	rename         bool
	renameTemplate string
	gistToken      string
	gistAddress    string
	repoToken      string
	repoAddress    string
	repoFilePath   string
	repoBranch     string
}

func buildArgs(options runOptions) ([]string, error) {
	if strings.TrimSpace(options.config) == "" {
		return nil, fmt.Errorf("请选择配置文件或填写订阅地址")
	}
	if options.mode != "fast" && options.mode != "download" && options.mode != "full" {
		return nil, fmt.Errorf("测速模式无效")
	}
	if options.parallel < 1 || options.concurrent < 1 {
		return nil, fmt.Errorf("并发数必须大于 0")
	}
	if options.downloadSizeMB < 1 || options.uploadSizeMB < 1 {
		return nil, fmt.Errorf("测速流量必须大于 0 MB")
	}

	args := []string{"-c", strings.TrimSpace(options.config), "-speed-mode", options.mode}
	appendFlag := func(flag, value string) {
		if value = strings.TrimSpace(value); value != "" {
			args = append(args, flag, value)
		}
	}
	appendFlag("-output", options.output)
	appendFlag("-server-url", options.serverURL)
	appendFlag("-ua", options.userAgent)
	appendFlag("-f", options.filter)
	appendFlag("-b", options.block)
	appendFlag("-timeout", options.timeout)
	appendFlag("-max-latency", options.maxLatency)
	appendFlag("-max-packet-loss", options.maxPacketLoss)
	appendFlag("-min-download-speed", options.minDownload)
	appendFlag("-min-upload-speed", options.minUpload)
	appendFlag("-early-stop", options.earlyStop)
	appendFlag("-unlock", options.unlock)
	appendFlag("-unlock-require", options.unlockRequire)
	appendFlag("-unlock-timeout", options.unlockTimeout)
	appendFlag("-rename-template", options.renameTemplate)
	appendFlag("-gist-token", options.gistToken)
	appendFlag("-gist-address", options.gistAddress)
	appendFlag("-repo-token", options.repoToken)
	appendFlag("-repo-address", options.repoAddress)
	appendFlag("-repo-file-path", options.repoFilePath)
	appendFlag("-repo-branch", options.repoBranch)
	if !options.rename {
		args = append(args, "-rename=false")
	}
	args = append(args,
		"-parallel", strconv.Itoa(options.parallel),
		"-concurrent", strconv.Itoa(options.concurrent),
		"-download-size", strconv.Itoa(options.downloadSizeMB*1024*1024),
		"-upload-size", strconv.Itoa(options.uploadSizeMB*1024*1024),
	)
	return args, nil
}
