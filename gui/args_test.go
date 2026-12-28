package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildArgs(t *testing.T) {
	options := runOptions{
		config: "subscription.yaml", output: "tested.yaml", mode: "full",
		filter: "HK|JP", block: "trial", timeout: "8s", parallel: 6,
		concurrent: 3, downloadSizeMB: 25, uploadSizeMB: 12, rename: true,
	}
	want := []string{
		"-c", "subscription.yaml", "-speed-mode", "full", "-output", "tested.yaml",
		"-f", "HK|JP", "-b", "trial", "-timeout", "8s", "-parallel", "6",
		"-concurrent", "3", "-download-size", "26214400", "-upload-size", "12582912",
	}
	got, err := buildArgs(options)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildArgs() = %#v, want %#v", got, want)
	}
}

func TestBuildArgsIncludesAdvancedOptions(t *testing.T) {
	options := runOptions{
		config: "config.yaml", mode: "download", parallel: 1, concurrent: 2,
		downloadSizeMB: 10, uploadSizeMB: 5,
		unlock: "netflix,openai", unlockRequire: "netflix", unlockTimeout: "9s",
		maxLatency: "700ms", maxPacketLoss: "10", minDownload: "3", minUpload: "1",
		earlyStop: "8", rename: false, gistToken: "token", gistAddress: "abc123",
		repoToken: "repo-token", repoAddress: "owner/repo", repoFilePath: "out.yaml", repoBranch: "main",
	}
	got, err := buildArgs(options)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got, " ")
	for _, expected := range []string{
		"-unlock netflix,openai", "-unlock-require netflix", "-unlock-timeout 9s",
		"-max-latency 700ms", "-max-packet-loss 10", "-min-download-speed 3",
		"-min-upload-speed 1", "-early-stop 8", "-rename=false", "-gist-token token",
		"-gist-address abc123", "-repo-token repo-token", "-repo-address owner/repo",
		"-repo-file-path out.yaml", "-repo-branch main",
	} {
		if !strings.Contains(joined, expected) {
			t.Errorf("arguments %q do not contain %q", joined, expected)
		}
	}
}

func TestBuildArgsRejectsMissingConfig(t *testing.T) {
	_, err := buildArgs(runOptions{mode: "download", parallel: 1, concurrent: 1, downloadSizeMB: 1, uploadSizeMB: 1})
	if err == nil {
		t.Fatal("buildArgs() succeeded without a config")
	}
}
