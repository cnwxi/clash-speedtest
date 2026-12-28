package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/test"
)

func TestStartStreamsCLIResultsAndLogsIntoWorkspace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is Unix-specific")
	}
	cli := filepath.Join(t.TempDir(), "fake-clash-speedtest")
	script := "#!/bin/sh\nprintf '序号\\t节点名称\\t类型\\t延迟\\n1.\\t东京-01\\tss\\t42ms\\n2.\\t新加坡-02\\tvless\\t68ms\\n'\nprintf '测试输出日志\\n' >&2\n"
	if err := os.WriteFile(cli, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	application := test.NewApp()
	defer application.Quit()
	if err := lang.AddTranslationsForLocale([]byte(`{"(Select one)":"请选择"}`), fyne.Locale("zh-Hans")); err != nil {
		t.Fatal(err)
	}
	window := application.NewWindow("GUI integration test")
	defer window.Close()
	model := newGUIModel(window)
	window.SetContent(model.content())
	model.cliPath.SetText(cli)
	model.config.SetText("test-config.yaml")
	model.start()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !model.running && len(model.rows) == 2 && model.log.Text == "测试输出日志" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if model.running {
		t.Fatal("GUI still reports a running CLI after it exited")
	}
	if len(model.headers) != 4 {
		t.Fatalf("table headers = %#v, want four CLI columns", model.headers)
	}
	if len(model.rows) != 2 || model.rows[0][1] != "东京-01" || model.rows[1][1] != "新加坡-02" {
		t.Fatalf("table rows = %#v, want both streamed nodes", model.rows)
	}
	if model.log.Text != "测试输出日志" {
		t.Fatalf("CLI log = %q, want stderr line", model.log.Text)
	}
	if model.status.Text != "测速完成，共 2 条结果" {
		t.Fatalf("status = %q, want completed status", model.status.Text)
	}
	if model.empty.Visible() || !model.table.Visible() {
		t.Fatalf("result visibility empty=%v table=%v, want table visible", model.empty.Visible(), model.table.Visible())
	}
}
