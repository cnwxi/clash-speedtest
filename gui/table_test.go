package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestScanTSV(t *testing.T) {
	var header []string
	var rows [][]string
	err := scanTSV(strings.NewReader("序号\t节点名称\t延迟\n1.\t东京\t25ms\n2.\t新加坡\t31ms\n\nsave config file to: result.yaml\n"),
		func(cells []string) { header = cells },
		func(cells []string) { rows = append(rows, cells) },
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(header, []string{"序号", "节点名称", "延迟"}) {
		t.Fatalf("header = %#v", header)
	}
	if len(rows) != 2 || rows[1][1] != "新加坡" {
		t.Fatalf("rows = %#v", rows)
	}
}
